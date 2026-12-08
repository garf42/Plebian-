package firmware

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// signed builds an MCUboot image as imgtool lays one out: header, body, an optional
// protected TLV area, and the TLV area with the SHA-256 of all before it.
func signed(major, minor uint8, rev uint16, build uint32, body []byte, prot bool) []byte {
	var protArea []byte
	if prot {
		protArea = binary.LittleEndian.AppendUint16(nil, tlvProtMagic)
		protArea = binary.LittleEndian.AppendUint16(protArea, 4+4+4)
		protArea = append(protArea, 0x50, 0, 4, 0, 1, 2, 3, 4) // a dependency-like TLV
	}
	h := make([]byte, headerSize)
	binary.LittleEndian.PutUint32(h, imageMagic)
	binary.LittleEndian.PutUint16(h[8:], headerSize)
	binary.LittleEndian.PutUint16(h[10:], uint16(len(protArea)))
	binary.LittleEndian.PutUint32(h[12:], uint32(len(body)))
	h[20], h[21] = major, minor
	binary.LittleEndian.PutUint16(h[22:], rev)
	binary.LittleEndian.PutUint32(h[24:], build)
	img := append(append(h, body...), protArea...)
	sum := sha256.Sum256(img)
	tlvs := []byte{0x20, 0, 8, 0, 9, 9, 9, 9, 9, 9, 9, 9} // a signature-like TLV before the hash
	tlvs = binary.LittleEndian.AppendUint16(tlvs, tlvSHA256)
	tlvs = binary.LittleEndian.AppendUint16(tlvs, 32)
	tlvs = append(tlvs, sum[:]...)
	area := binary.LittleEndian.AppendUint16(nil, tlvInfoMagic)
	area = binary.LittleEndian.AppendUint16(area, uint16(4+len(tlvs)))
	return append(append(img, area...), tlvs...)
}

func ota(t *testing.T, files map[string][]byte, manifest string) []byte {
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for name, data := range files {
		f, _ := w.Create(name)
		f.Write(data)
	}
	f, _ := w.Create("manifest.json")
	f.Write([]byte(manifest))
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

const meta = `{"tag":"Omi_CV1_v3.0.24","commit":"5c25452e","model":"Omi CV 1","firmware":"3.0.24"}`

// The package reads as the device will list it: the image's version and its SHA-256 TLV.
func TestParseReadsWhatTheDeviceLists(t *testing.T) {
	for _, prot := range []bool{false, true} {
		img := signed(3, 0, 24, 0, bytes.Repeat([]byte{0xA5}, 1000), prot)
		z := ota(t, map[string][]byte{"omi.signed.bin": img},
			`{"format-version":1,"files":[{"image_index":"0","file":"omi.signed.bin","size":`+strconv.Itoa(len(img))+`}]}`)
		p, err := Parse(z, []byte(meta))
		if err != nil {
			t.Fatal(err)
		}
		want := sha256.Sum256(img[:headerSize+1000+map[bool]int{false: 0, true: 12}[prot]])
		if len(p.Images) != 1 || p.Images[0].Version != "3.0.24" || !bytes.Equal(p.Images[0].Hash, want[:]) || !bytes.Equal(p.Images[0].Data, img) {
			t.Fatalf("protected TLVs %v: got %+v", prot, p.Images)
		}
		if p.Model != "Omi CV 1" || p.Firmware != "3.0.24" || p.Tag != "Omi_CV1_v3.0.24" {
			t.Fatalf("meta: %+v", p.Meta)
		}
	}
	if v, _, _ := parseImage(signed(3, 0, 24, 7, []byte{1}, false)); v != "3.0.24.7" {
		t.Fatalf("a build number is the version's fourth part, as img_mgmt lists it: %q", v)
	}
}

func TestParseRefusesWhatIsNoPackage(t *testing.T) {
	img := signed(3, 0, 24, 0, []byte{1, 2, 3}, false)
	man := `{"format-version":1,"files":[{"image_index":"0","file":"omi.signed.bin"}]}`
	cases := map[string]func() ([]byte, []byte){
		"no meta":   func() ([]byte, []byte) { return ota(t, map[string][]byte{"omi.signed.bin": img}, man), []byte(`{}`) },
		"not a zip": func() ([]byte, []byte) { return []byte("<html>"), []byte(meta) },
		"no image":  func() ([]byte, []byte) { return ota(t, nil, `{"files":[]}`), []byte(meta) },
		"not MCUboot": func() ([]byte, []byte) {
			return ota(t, map[string][]byte{"omi.signed.bin": []byte("hello")}, man), []byte(meta)
		},
		"truncated TLVs": func() ([]byte, []byte) {
			return ota(t, map[string][]byte{"omi.signed.bin": img[:len(img)-20]}, man), []byte(meta)
		},
		"missing file": func() ([]byte, []byte) { return ota(t, nil, man), []byte(meta) },
	}
	for name, c := range cases {
		z, m := c()
		if _, err := Parse(z, m); err == nil {
			t.Errorf("%s: parsed", name)
		}
	}
}

// The package's JSON names the bootloaders a pendant may run to be offered it, read in the
// JSON's order; a JSON without the key names none; one naming anything but a SHA-256 in
// lowercase hex is no package.
func TestParseReadsBootloaders(t *testing.T) {
	z := ota(t, map[string][]byte{"omi.signed.bin": signed(3, 0, 24, 0, []byte{1}, false)},
		`{"format-version":1,"files":[{"image_index":"0","file":"omi.signed.bin"}]}`)
	a, b := sha256.Sum256([]byte("a")), sha256.Sum256([]byte("b"))
	d1, d2 := hex.EncodeToString(b[:]), hex.EncodeToString(a[:])
	with := func(list string) []byte { return []byte(meta[:len(meta)-1] + `,"bootloaders":` + list + `}`) }
	p, err := Parse(z, with(`["`+d1+`","`+d2+`"]`))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(p.Bootloaders, []string{d1, d2}) {
		t.Fatalf("bootloaders %q; the JSON names %q", p.Bootloaders, []string{d1, d2})
	}
	if p, err := Parse(z, []byte(meta)); err != nil || len(p.Bootloaders) != 0 {
		t.Fatalf("a JSON without bootloaders: %v", err)
	}
	for _, bad := range []string{`["` + strings.ToUpper(d1) + `"]`, `["` + d1[:63] + `"]`, `["` + d1 + `\n"]`, `[""]`, `"` + d1 + `"`, `[1]`} {
		if _, err := Parse(z, with(bad)); err == nil {
			t.Errorf("bootloaders %s: parsed", bad)
		}
	}
}
