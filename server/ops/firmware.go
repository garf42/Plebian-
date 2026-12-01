package ops

import (
	"context"
	"os"
	"path/filepath"

	"plebian/server/firmware"
)

// Firmware is where the release's Omi firmware package lies (n.firmware); the server
// serves it to the app, which installs it on the Omi.
func (r Root) Firmware() string { return r.P("firmware") }

// FetchFirmware lays the release's firmware package under dir: base is the release's
// download URL (or a directory) followed by firmware.Asset. The zip is checked against the
// .sha256 published beside it and read through before anything is kept. dir ends holding
// exactly what the release carries, so a release built without the package leaves none.
func FetchFirmware(ctx context.Context, base, dir string) error {
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	meta, err := readSource(ctx, base+".json")
	if err != nil {
		return err
	}
	pkg, err := fetchCandidate(ctx, base+".zip")
	if err != nil {
		return err
	}
	if _, err := firmware.Parse(pkg, meta); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, firmware.Asset+".zip"), pkg, 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, firmware.Asset+".json"), meta, 0o644)
}
