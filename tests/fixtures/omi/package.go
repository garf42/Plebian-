package omi

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
)

// Asset is the name the release publishes the firmware package under (server/firmware.Asset,
// .github/workflows/release.yml).
const Asset = "plebian-omi-firmware"

// ImageBytes is the size of the image Omi's own release ships at the pinned tag: omi.signed.bin
// in Omi_CV1_OTA_v3.0.26.zip (sha256 57428891…d64c7), 269,100 bytes. The package's image is
// that size, so the update the app runs against the simulator moves what an update of the
// real Omi moves: a hundred and more upload requests, data with two-byte CBOR lengths,
// offsets past 65,535 (n.firmware D12: a 107-byte image fit one request and let a codec that
// misorders two-byte lengths through).
const ImageBytes = 269100

// Package lays a release's firmware assets in dir as the release publishes them (the zip,
// its .sha256, the JSON naming tag, commit, model, revision and the bootloaders the tag
// approves): one image of ImageBytes
// built for the simulator's model and DIS revision, whose body differs from the image it
// boots with, so the app offers it and the simulator, once updated, runs it. It returns the
// base FetchFirmware takes.
func Package(dir string, cfg Config) (string, error) {
	seed := []byte("Plebian long buzz on Omi CV1 " + cfg.Firmware + "\n")
	body := bytes.Repeat(seed, ImageBytes/len(seed)+1)[:ImageBytes-len(SignedImage(cfg.Firmware, nil))]
	var z bytes.Buffer
	w := zip.NewWriter(&z)
	f, _ := w.Create("omi.signed.bin")
	f.Write(SignedImage(cfg.Firmware, body))
	f, _ = w.Create("manifest.json")
	f.Write([]byte(`{"format-version":1,"files":[{"image_index":"0","file":"omi.signed.bin"}],"name":"omi"}`))
	if err := w.Close(); err != nil {
		return "", err
	}
	// "bootloaders": the tag's policy's approved loaders, as firmware/build.sh writes them.
	meta, _ := json.Marshal(map[string]any{"tag": "Omi_CV1_v" + cfg.Firmware, "commit": "simulator", "model": "Omi CV 1", "firmware": cfg.Firmware,
		"bootloaders": ApprovedBootSHA256})
	sum := sha256.Sum256(z.Bytes())
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	base := filepath.Join(dir, Asset)
	for name, b := range map[string][]byte{
		".zip":        z.Bytes(),
		".zip.sha256": []byte(hex.EncodeToString(sum[:]) + "  " + Asset + ".zip\n"),
		".json":       meta,
	} {
		if err := os.WriteFile(base+name, b, 0o644); err != nil {
			return "", err
		}
	}
	return base, nil
}
