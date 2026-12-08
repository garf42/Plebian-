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
	"reflect"
	"slices"
	"strings"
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
	a := fetch(t, url, token)
	return a.code, a.body
}

// answer is an HTTP answer as a client can tell answers apart: status, content type, body.
type answer struct {
	code  int
	ctype string
	body  []byte
}

func fetch(t *testing.T, url, token string) answer {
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
	return answer{r.StatusCode, r.Header.Get("content-type"), b}
}

// noPackage is GET /v1/firmware's answer from a server whose release carries no package: what
// every request the package is not offered to must read, byte for byte.
func noPackage(t *testing.T) answer {
	url, token := firmwareServer(t, filepath.Join(t.TempDir(), "none"))
	a := fetch(t, url+"/v1/firmware?bootloader="+boots[0], token)
	if a.code != http.StatusNotFound {
		t.Fatalf("a release without a package answered %d %s", a.code, a.body)
	}
	return a
}

// offer is GET /v1/firmware for a pendant whose bootloader digest is boot.
func offer(t *testing.T, url, token, boot string) answer {
	return fetch(t, url+"/v1/firmware?bootloader="+boot, token)
}

// The package the release carries reaches a phone whose pendant runs a bootloader it names:
// the tag, the DIS model and firmware revision it is for, and each image with the hash the
// Omi lists for a slot holding it.
func TestFirmwareServedAsTheReleaseCarries(t *testing.T) {
	img, hash := mcuboot(bytes.Repeat([]byte{0x5A}, 4096))
	dir := filepath.Join(t.TempDir(), "firmware")
	if err := ops.FetchFirmware(context.Background(), release(t, t.TempDir(), img), dir); err != nil {
		t.Fatal(err)
	}
	url, token := firmwareServer(t, dir)
	if a := offer(t, url, "", boots[0]); a.code != http.StatusUnauthorized {
		t.Fatalf("an unpaired client read the firmware package: %d", a.code)
	}
	// Each bootloader the package names is offered it, the last as the first.
	for _, boot := range boots {
		a := offer(t, url, token, boot)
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
		if a.code != 200 || json.Unmarshal(a.body, &got) != nil {
			t.Fatalf("GET /v1/firmware?bootloader=%s: %d %s", boot, a.code, a.body)
		}
		if got.Tag != "Omi_CV1_v3.0.24" || got.Model != "Omi CV 1" || got.Firmware != "3.0.24" || len(got.Images) != 1 ||
			got.Images[0].Hash != hex.EncodeToString(hash) || got.Images[0].Version != "3.0.24" || got.Images[0].Size != len(img) {
			t.Fatalf("GET /v1/firmware: %s", a.body)
		}
		// n.api D21: the bootloaders the package's JSON names, every one, in its order.
		if !slices.Equal(got.Bootloaders, boots) {
			t.Fatalf("GET /v1/firmware serves bootloaders %q; the package names %q: %s", got.Bootloaders, boots, a.body)
		}
	}
	// The images go to the same phones the package does: one naming a bootloader it names.
	for _, boot := range boots {
		if code, b := get(t, url+"/v1/firmware/images/0?bootloader="+boot, token); code != 200 || !bytes.Equal(b, img) {
			t.Fatalf("image 0 for %s: %d, %d bytes", boot, code, len(b))
		}
	}
	if code, _ := get(t, url+"/v1/firmware/images/1?bootloader="+boots[0], token); code != http.StatusNotFound {
		t.Fatalf("an image the package does not hold: %d", code)
	}
}

// n.api D22: the package goes only to a phone naming a bootloader the package names. An app
// built before the gate (which names none), a pendant on an unapproved or unknown bootloader,
// and any malformed digest read the answer of a release carrying no package, byte for byte,
// so none of them is offered an image a stock MCUboot can erase instead of install.
func TestFirmwareOfferedOnlyToANamedBootloader(t *testing.T) {
	none := noPackage(t)
	img, _ := mcuboot([]byte{1, 2, 3})
	dir := filepath.Join(t.TempDir(), "firmware")
	if err := ops.FetchFirmware(context.Background(), release(t, t.TempDir(), img), dir); err != nil {
		t.Fatal(err)
	}
	url, token := firmwareServer(t, dir)
	other := sha256.Sum256([]byte("a stock loader"))
	for name, query := range map[string]string{
		"no parameter (an older app)":    "",
		"an empty digest":                "?bootloader=",
		"a digest the package names not": "?bootloader=" + hex.EncodeToString(other[:]),
		"an uppercase digest":            "?bootloader=" + strings.ToUpper(boots[0]),
		"a digest one character short":   "?bootloader=" + boots[0][:63],
		"a digest one character long":    "?bootloader=" + boots[0] + "0",
		"a digest with spaces":           "?bootloader=%20" + boots[0],
		"the digest under another name":  "?bootloader_sha256=" + boots[0],
		"all zeroes (status 2, unread)":  "?bootloader=" + strings.Repeat("0", 64),
	} {
		// n.api D24: the images too. An app built before the gate that still shows an offer
		// made by the release before (the server updated under it) fetches them with no digest.
		for _, path := range []string{"/v1/firmware", "/v1/firmware/images/0"} {
			if a := fetch(t, url+path+query, token); !reflect.DeepEqual(a, none) {
				t.Errorf("%s: GET %s%s answered %d %q %d bytes, want the no-package answer %d %q %q",
					name, path, query, a.code, a.ctype, len(a.body), none.code, none.ctype, none.body)
			}
		}
	}
	// The live state is not the phone's offer: it stays the package's.
	var live struct {
		Package *struct{ Tag string } `json:"firmware_package"`
	}
	k := kit.New(t, "anthropic", model.Script{})
	if json.Unmarshal((&api.Server{S: k.S, FirmwareDir: dir}).Omi(context.Background()), &live); live.Package == nil {
		t.Fatal("the live state lost the firmware package")
	}
}

// n.api D21: a package whose JSON names no bootloader (a release built before the key) is
// offered to no pendant, whatever digest the phone names, and its live state carries an empty
// list, never null or without the key.
func TestFirmwareNamingNoBootloaderServesEmptyList(t *testing.T) {
	none := noPackage(t)
	img, _ := mcuboot([]byte{1, 2, 3})
	dir := filepath.Join(t.TempDir(), "firmware")
	base := releaseMeta(t, t.TempDir(), img, `{"tag":"Omi_CV1_v3.0.24","commit":"5c25452e","model":"Omi CV 1","firmware":"3.0.24"}`)
	if err := ops.FetchFirmware(context.Background(), base, dir); err != nil {
		t.Fatal(err)
	}
	url, token := firmwareServer(t, dir)
	if a := offer(t, url, token, boots[0]); !reflect.DeepEqual(a, none) {
		t.Fatalf("GET /v1/firmware of a package naming no bootloader: %d %s", a.code, a.body)
	}
	k := kit.New(t, "anthropic", model.Script{})
	var got struct {
		Package map[string]json.RawMessage `json:"firmware_package"`
	}
	b := (&api.Server{S: k.S, FirmwareDir: dir}).Omi(context.Background())
	if json.Unmarshal(b, &got) != nil || string(got.Package["bootloaders"]) != "[]" {
		t.Fatalf("the live state of a package naming no bootloader: %s", b)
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
	if a := offer(t, url, token, boots[0]); a.code != http.StatusNotFound {
		t.Fatalf("a release without the package offers one: %d %s", a.code, a.body)
	}
	// A package that does not match its published sha256 is not kept either.
	rel := t.TempDir()
	base := release(t, rel, img)
	os.WriteFile(base+".zip.sha256", []byte("00  x\n"), 0o644)
	if err := ops.FetchFirmware(context.Background(), base, dir); err == nil {
		t.Fatal("a package whose sha256 does not match was taken")
	}
	if a := offer(t, url, token, boots[0]); a.code != http.StatusNotFound {
		t.Fatalf("a package whose sha256 does not match is offered: %d", a.code)
	}
}

// A release whose JSON names a bootloader that is not a SHA-256 in lowercase hex (n.firmware's
// Parse refuses it) carries no package, whatever an earlier release laid: the fetch fails and
// a phone naming a bootloader the JSON also names, well formed, is offered nothing.
func TestReleaseWithMalformedBootloadersServesNone(t *testing.T) {
	none := noPackage(t)
	img, _ := mcuboot([]byte{1, 2, 3})
	dir := filepath.Join(t.TempDir(), "firmware")
	if err := ops.FetchFirmware(context.Background(), release(t, t.TempDir(), img), dir); err != nil {
		t.Fatal(err)
	}
	url, token := firmwareServer(t, dir)
	if a := offer(t, url, token, boots[0]); a.code != 200 {
		t.Fatalf("the earlier package is not offered: %d %s", a.code, a.body)
	}
	base := releaseMeta(t, t.TempDir(), img, `{"tag":"Omi_CV1_v3.0.24","commit":"5c25452e","model":"Omi CV 1","firmware":"3.0.24","bootloaders":["`+boots[0]+`","`+strings.ToUpper(boots[1])+`"]}`)
	if err := ops.FetchFirmware(context.Background(), base, dir); err == nil {
		t.Fatal("a release naming a malformed bootloader fetched its package")
	}
	if a := offer(t, url, token, boots[0]); !reflect.DeepEqual(a, none) {
		t.Fatalf("after a release naming a malformed bootloader GET /v1/firmware answered %d %s", a.code, a.body)
	}
}
