package api

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"slices"
	"strconv"

	"plebian/server/firmware"
)

// The Omi firmware package this release carries (n.firmware), for the app's firmware card:
// what Omi's app asks Omi's servers for, the owner's server answers.

// firmwarePackage is the package, when the release carries one and offered takes it; every
// other case gets the one "no package" answer (404), written here alone, so a package held
// back reads exactly as a release carrying none.
func (a *Server) firmwarePackage(w http.ResponseWriter, offered func(*firmware.Package) bool) (*firmware.Package, bool) {
	p, err := firmware.Read(a.FirmwareDir)
	if err != nil {
		if a.FirmwareDir != "" && !errors.Is(err, fs.ErrNotExist) && a.Log != nil {
			a.Log.Printf("firmware package: %v", err)
		}
		p = nil
	}
	if p == nil || !offered(p) {
		http.Error(w, "", http.StatusNotFound)
		return nil, false
	}
	return p, true
}

// packageJSON is GET /v1/firmware's body, and the Omi's live state's firmware_package.
func packageJSON(p *firmware.Package) map[string]any {
	type image struct {
		Image   int    `json:"image"`
		Version string `json:"version"`
		Hash    string `json:"hash"`
		Size    int    `json:"size"`
	}
	images := make([]image, 0, len(p.Images))
	for _, im := range p.Images {
		images = append(images, image{im.Index, im.Version, hex.EncodeToString(im.Hash), len(im.Data)})
	}
	// bootloaders: an array always, empty when the package's JSON names none (the package is
	// then offered to no pendant).
	return map[string]any{"tag": p.Tag, "model": p.Model, "firmware": p.Firmware, "images": images,
		"bootloaders": append([]string{}, p.Bootloaders...)}
}

// firmware answers a phone naming its pendant's measured bootloader digest (?bootloader=, as
// Omi's app sends bootloader_sha256 with its firmware lookup, Omi_CV1_v3.0.26
// app/lib/backend/http/api/device.dart latestFirmwareVersionUri) with the package only when
// the package names that digest: on a CV1 with a stock MCUboot an image uploaded over
// Bluetooth can be erased instead of installed. Every other request (no digest, a malformed
// one, one the package does not name, an app built before the gate, which sends none) reads
// "no package", so the server, which updates by itself while the app is installed by hand,
// never offers a package to an app that does not check the pendant's bootloader. Parse admits
// only 64 lowercase hex digests, so no malformed or empty value can match one.
func (a *Server) firmware(w http.ResponseWriter, r *http.Request, _ string) {
	p, ok := a.firmwarePackage(w, named(r))
	if !ok {
		return
	}
	writeJSON(w, packageJSON(p))
}

// named is the one gate the package and its images pass: the request names a bootloader digest
// the package names.
func named(r *http.Request) func(*firmware.Package) bool {
	boot := r.URL.Query().Get("bootloader")
	return func(p *firmware.Package) bool { return slices.Contains(p.Bootloaders, boot) }
}

// Omi is the Omi's live state as the agent's omi skill reads it (n.tools, `use`): the app's
// last report of the Omi (POST /v1/omi/state, kept with the state it means and when it
// came) and the firmware package this release carries (GET /v1/firmware's body), each null
// when there is none.
func (a *Server) Omi(ctx context.Context) []byte {
	var omi, pkg any
	json.Unmarshal([]byte(a.S.Setting(ctx, "omi_state")), &omi)
	if p, err := firmware.Read(a.FirmwareDir); err == nil {
		pkg = packageJSON(p)
	}
	b, _ := json.Marshal(map[string]any{"omi": omi, "firmware_package": pkg})
	return b
}

// firmwareImage serves an image of the package to the phones the package goes to (named): an
// app built before the gate can still show an offer the release before made it, and fetches
// that offer's images with no digest once the server has updated under it.
func (a *Server) firmwareImage(w http.ResponseWriter, r *http.Request, _ string) {
	p, ok := a.firmwarePackage(w, named(r))
	if !ok {
		return
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	for _, im := range p.Images {
		if err == nil && im.Index == n {
			w.Header().Set("content-type", "application/octet-stream")
			w.Write(im.Data)
			return
		}
	}
	http.Error(w, "", http.StatusNotFound)
}
