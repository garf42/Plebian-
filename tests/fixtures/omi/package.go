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

// Package lays a release's firmware assets in dir as the release publishes them (the zip,
// its .sha256, the JSON naming tag, commit, model and revision): one image built for the
// simulator's model and DIS revision, whose body differs from the image it boots with, so
// the app offers it and the simulator, once updated, runs it. It returns the base
// FetchFirmware takes.
func Package(dir string, cfg Config) (string, error) {
	var z bytes.Buffer
	w := zip.NewWriter(&z)
	f, _ := w.Create("omi.signed.bin")
	f.Write(SignedImage(cfg.Firmware, []byte("Plebian long buzz on Omi CV1 "+cfg.Firmware)))
	f, _ = w.Create("manifest.json")
	f.Write([]byte(`{"format-version":1,"files":[{"image_index":"0","file":"omi.signed.bin"}],"name":"omi"}`))
	if err := w.Close(); err != nil {
		return "", err
	}
	meta, _ := json.Marshal(map[string]string{"tag": "Omi_CV1_v" + cfg.Firmware, "commit": "simulator", "model": "Omi CV 1", "firmware": cfg.Firmware})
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
