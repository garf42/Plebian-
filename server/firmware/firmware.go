// Package firmware reads the Omi firmware package a release carries (n.firmware): the OTA
// zip Omi's own packaging makes (cv1_release.py: manifest.json and MCUboot-signed images),
// built by CI from the Omi tag firmware/omi.pin names with Plebian's one change, beside a
// JSON naming that tag, the commit built, the DIS model and firmware revision the package is
// for, and the bootloaders a pendant may run to be offered it (firmware/build.sh writes both).
// A JSON without "bootloaders" names none, so its package is offered to no pendant.
package firmware

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
)

// Asset is the release assets' name: Asset+".zip" (with its .sha256) and Asset+".json".
const Asset = "plebian-omi-firmware"

// Meta is the release's plebian-omi-firmware.json.
type Meta struct {
	Tag      string `json:"tag"`
	Commit   string `json:"commit"`
	Model    string `json:"model"`    // the DIS model number the package is for
	Firmware string `json:"firmware"` // the DIS firmware revision it is for
	// The bootloaders a pendant may run to be offered the package: the SHA-256 of the installed
	// bootloader region, as 64 lowercase hex characters, that the tag's
	// omi/firmware/bootloader/cv1-bootloader-policy.json approves (approved_boot_sha256), in
	// its order. The pendant reports its own on 19B10043 (omi/firmware/docs/gatt-map.md,
	// "Installed bootloader identity").
	Bootloaders []string `json:"bootloaders"`
}

// sha256Hex is a SHA-256 digest (32 bytes) as 64 lowercase hex characters.
var sha256Hex = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Image is one MCUboot image of the package, as the Omi's SMP image list reports a slot.
type Image struct {
	Index   int    // the MCUboot image number (0: the application core)
	Version string // the image header's version
	Hash    []byte // the image's SHA-256 TLV: what the device lists for a slot holding it
	Data    []byte
}

// Package is a release's firmware package.
type Package struct {
	Meta
	Images []Image
}

// MCUboot's image format (bootutil/image.h, mcu-tools/mcuboot as NCS v2.9.0 carries it).
const (
	imageMagic   = 0x96f3b83d
	headerSize   = 32
	tlvInfoMagic = 0x6907
	tlvProtMagic = 0x6908
	tlvSHA256    = 0x10
)

// parseImage reads an MCUboot image's version and SHA-256 TLV.
func parseImage(b []byte) (version string, hash []byte, err error) {
	if len(b) < headerSize || binary.LittleEndian.Uint32(b) != imageMagic {
		return "", nil, errors.New("not an MCUboot image")
	}
	hdr, prot, size := int(binary.LittleEndian.Uint16(b[8:])), int(binary.LittleEndian.Uint16(b[10:])), int(binary.LittleEndian.Uint32(b[12:]))
	version = fmt.Sprintf("%d.%d.%d", b[20], b[21], binary.LittleEndian.Uint16(b[22:]))
	if build := binary.LittleEndian.Uint32(b[24:]); build != 0 {
		version += "." + strconv.FormatUint(uint64(build), 10)
	}
	off := hdr + size + prot // the unprotected TLV area follows the protected one
	if off+4 > len(b) || binary.LittleEndian.Uint16(b[off:]) != tlvInfoMagic {
		return "", nil, errors.New("the image has no TLV area")
	}
	if prot > 0 && binary.LittleEndian.Uint16(b[hdr+size:]) != tlvProtMagic {
		return "", nil, errors.New("the image's protected TLV area is malformed")
	}
	end := off + int(binary.LittleEndian.Uint16(b[off+2:]))
	if end > len(b) {
		return "", nil, errors.New("the image's TLV area runs past its end")
	}
	for p := off + 4; p+4 <= end; {
		typ, n := binary.LittleEndian.Uint16(b[p:]), int(binary.LittleEndian.Uint16(b[p+2:]))
		if p+4+n > end {
			break
		}
		if typ == tlvSHA256 && n == 32 {
			return version, append([]byte{}, b[p+4:p+4+n]...), nil
		}
		p += 4 + n
	}
	return "", nil, errors.New("the image has no SHA-256 TLV")
}

// Parse reads a package from its zip and its JSON.
func Parse(zipBytes, metaJSON []byte) (*Package, error) {
	var p Package
	if err := json.Unmarshal(metaJSON, &p.Meta); err != nil {
		return nil, fmt.Errorf("%s.json: %w", Asset, err)
	}
	if p.Tag == "" || p.Model == "" || p.Firmware == "" {
		return nil, fmt.Errorf("%s.json names no tag, model or firmware revision", Asset)
	}
	for _, d := range p.Bootloaders {
		if !sha256Hex.MatchString(d) {
			return nil, fmt.Errorf("%s.json names a bootloader %q, not a SHA-256 in lowercase hex", Asset, d)
		}
	}
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return nil, err
	}
	read := func(name string) ([]byte, error) {
		f, err := zr.Open(name)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return io.ReadAll(io.LimitReader(f, 64<<20))
	}
	mb, err := read("manifest.json")
	if err != nil {
		return nil, err
	}
	var m struct {
		Files []struct {
			ImageIndex json.Number `json:"image_index"` // a string in NCS's manifests
			File       string      `json:"file"`
		} `json:"files"`
	}
	if err := json.Unmarshal(mb, &m); err != nil {
		return nil, fmt.Errorf("manifest.json: %w", err)
	}
	for _, f := range m.Files {
		idx, err := strconv.Atoi(f.ImageIndex.String())
		if err != nil {
			return nil, fmt.Errorf("manifest.json: image_index %q", f.ImageIndex)
		}
		data, err := read(f.File)
		if err != nil {
			return nil, err
		}
		v, h, err := parseImage(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.File, err)
		}
		p.Images = append(p.Images, Image{Index: idx, Version: v, Hash: h, Data: data})
	}
	if len(p.Images) == 0 {
		return nil, errors.New("the package holds no image")
	}
	return &p, nil
}

// Read reads the package laid under dir, or returns os.ErrNotExist when there is none.
func Read(dir string) (*Package, error) {
	z, err := os.ReadFile(filepath.Join(dir, Asset+".zip"))
	if err != nil {
		return nil, err
	}
	j, err := os.ReadFile(filepath.Join(dir, Asset+".json"))
	if err != nil {
		return nil, err
	}
	return Parse(z, j)
}
