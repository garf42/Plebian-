package api_test

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"plebian/server/api"
	"plebian/server/firmware"
	"plebian/server/ops"
	"plebian/tests/fixtures/model"
	"plebian/tests/kit"
)

// mcuboot is a minimal MCUboot image (bootutil/image.h): header, body, and the TLV area
// holding the SHA-256 of header and body.
func mcuboot(body []byte) ([]byte, []byte) {
	h := make([]byte, 32)
	binary.LittleEndian.PutUint32(h, 0x96f3b83d)
	binary.LittleEndian.PutUint16(h[8:], 32)
	binary.LittleEndian.PutUint32(h[12:], uint32(len(body)))
	h[20], h[21], h[22] = 3, 0, 24
	img := append(h, body...)
	sum := sha256.Sum256(img)
	img = binary.LittleEndian.AppendUint16(img, 0x6907)
	img = binary.LittleEndian.AppendUint16(img, 4+4+32)
	img = binary.LittleEndian.AppendUint16(img, 0x10)
	img = binary.LittleEndian.AppendUint16(img, 32)
	return append(img, sum[:]...), sum[:]
}

// boots are the bootloaders the release's JSON names: two SHA-256s in lowercase hex (any two:
// the server carries what the JSON names, in its order).
var boots = func() []string {
	a, b := sha256.Sum256([]byte("loader two")), sha256.Sum256([]byte("loader one"))
	return []string{hex.EncodeToString(a[:]), hex.EncodeToString(b[:])}
}()

// release lays a release's firmware assets in dir, as firmware/build.sh and the release
// workflow publish them, and returns the base FetchFirmware takes.
func release(t *testing.T, dir string, img []byte) string {
	return releaseMeta(t, dir, img, `{"tag":"Omi_CV1_v3.0.24","commit":"5c25452e","model":"Omi CV 1","firmware":"3.0.24","bootloaders":["`+boots[0]+`","`+boots[1]+`"]}`)
}

// releaseMeta is release with the package's JSON given.
func releaseMeta(t *testing.T, dir string, img []byte, meta string) string {
	var z bytes.Buffer
	w := zip.NewWriter(&z)
	f, _ := w.Create("omi.signed.bin")
	f.Write(img)
	f, _ = w.Create("manifest.json")
	f.Write([]byte(`{"format-version":1,"files":[{"image_index":"0","file":"omi.signed.bin"}],"name":"omi"}`))
	w.Close()
	base := filepath.Join(dir, firmware.Asset)
	sum := sha256.Sum256(z.Bytes())
	for name, b := range map[string][]byte{
		".zip":        z.Bytes(),
		".zip.sha256": []byte(hex.EncodeToString(sum[:]) + "  " + firmware.Asset + ".zip\n"),
		".json":       []byte(meta),
	} {
		if err := os.WriteFile(base+name, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return base
}

// firmwareServer is a server whose release carries what dir holds, with one paired phone.
func firmwareServer(t *testing.T, dir string) (string, string) {
	k := kit.New(t, "anthropic", model.Script{})
	srv := httptest.NewServer((&api.Server{S: k.S, Clock: k.Clock, FirmwareDir: dir}).Handler())
	t.Cleanup(srv.Close)
	code, err := api.NewPairCode(context.Background(), k.S, "2026-11-27T00:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	pb, _ := json.Marshal(map[string]string{"code": code, "public_key": base64.StdEncoding.EncodeToString(der), "name": "phone"})
	resp, err := http.Post(srv.URL+"/v1/pair", "application/json", bytes.NewReader(pb))
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("pair: %v %v", err, resp)
	}
	var p struct{ Token string }
	json.NewDecoder(resp.Body).Decode(&p)
	resp.Body.Close()
	return srv.URL, p.Token
}

func get(t *testing.T, url, token string) (int, []byte) {
	req, _ := http.NewRequest("GET", url, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r.StatusCode, b
}

// The package the release carries reaches the phone: the tag, the DIS model and firmware
// revision it is for, and each image with the hash the Omi lists for a slot holding it.
func TestFirmwareServedAsTheReleaseCarries(t *testing.T) {
	img, hash := mcuboot(bytes.Repeat([]byte{0x5A}, 4096))
	dir := filepath.Join(t.TempDir(), "firmware")
	if err := ops.FetchFirmware(context.Background(), release(t, t.TempDir(), img), dir); err != nil {
		t.Fatal(err)
	}
	url, token := firmwareServer(t, dir)
	if code, _ := get(t, url+"/v1/firmware", ""); code != http.StatusUnauthorized {
		t.Fatalf("an unpaired client read the firmware package: %d", code)
	}
	code, b := get(t, url+"/v1/firmware", token)
	var got struct {
		Tag, Model, Firmware string
		Bootloaders          []string
		Images               []struct {
			Image   int
			Version string
			Hash    string
			Size    int
		}
	}
	if code != 200 || json.Unmarshal(b, &got) != nil {
		t.Fatalf("GET /v1/firmware: %d %s", code, b)
	}
	if got.Tag != "Omi_CV1_v3.0.24" || got.Model != "Omi CV 1" || got.Firmware != "3.0.24" || len(got.Images) != 1 ||
		got.Images[0].Hash != hex.EncodeToString(hash) || got.Images[0].Version != "3.0.24" || got.Images[0].Size != len(img) {
		t.Fatalf("GET /v1/firmware: %s", b)
	}
	// n.api D21: the bootloaders the package's JSON names, every one, in its order.
	if !slices.Equal(got.Bootloaders, boots) {
		t.Fatalf("GET /v1/firmware serves bootloaders %q; the package names %q: %s", got.Bootloaders, boots, b)
	}
	if code, b := get(t, url+"/v1/firmware/images/0", token); code != 200 || !bytes.Equal(b, img) {
		t.Fatalf("image 0: %d, %d bytes", code, len(b))
	}
	if code, _ := get(t, url+"/v1/firmware/images/1", token); code != http.StatusNotFound {
		t.Fatalf("an image the package does not hold: %d", code)
	}
}

// n.api D21: a package whose JSON names no bootloader (a release built before the key) is
// served with an empty list, never null or without the key, so the app's comparison finds
// no bootloader and offers it to no pendant.
func TestFirmwareNamingNoBootloaderServesEmptyList(t *testing.T) {
	img, _ := mcuboot([]byte{1, 2, 3})
	dir := filepath.Join(t.TempDir(), "firmware")
	base := releaseMeta(t, t.TempDir(), img, `{"tag":"Omi_CV1_v3.0.24","commit":"5c25452e","model":"Omi CV 1","firmware":"3.0.24"}`)
	if err := ops.FetchFirmware(context.Background(), base, dir); err != nil {
		t.Fatal(err)
	}
	url, token := firmwareServer(t, dir)
	code, b := get(t, url+"/v1/firmware", token)
	var got map[string]json.RawMessage
	if code != 200 || json.Unmarshal(b, &got) != nil || string(got["bootloaders"]) != "[]" {
		t.Fatalf("GET /v1/firmware of a package naming no bootloader: %d %s", code, b)
	}
}

// A release CI could not build the package for carries none, whatever an earlier release
// left: the server then has nothing to offer, and the app shows no firmware card.
func TestReleaseWithoutPackageServesNone(t *testing.T) {
	img, _ := mcuboot([]byte{1, 2, 3})
	dir := filepath.Join(t.TempDir(), "firmware")
	if err := ops.FetchFirmware(context.Background(), release(t, t.TempDir(), img), dir); err != nil {
		t.Fatal(err)
	}
	if err := ops.FetchFirmware(context.Background(), filepath.Join(t.TempDir(), firmware.Asset), dir); err == nil {
		t.Fatal("a release without the package fetched one")
	}
	url, token := firmwareServer(t, dir)
	if code, b := get(t, url+"/v1/firmware", token); code != http.StatusNotFound {
		t.Fatalf("a release without the package offers one: %d %s", code, b)
	}
	// A package that does not match its published sha256 is not kept either.
	rel := t.TempDir()
	base := release(t, rel, img)
	os.WriteFile(base+".zip.sha256", []byte("00  x\n"), 0o644)
	if err := ops.FetchFirmware(context.Background(), base, dir); err == nil {
		t.Fatal("a package whose sha256 does not match was taken")
	}
	if code, _ := get(t, url+"/v1/firmware", token); code != http.StatusNotFound {
		t.Fatalf("a package whose sha256 does not match is offered: %d", code)
	}
}
