package api

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"strconv"

	"plebian/server/firmware"
)

// The Omi firmware package this release carries (n.firmware), for the app's firmware card:
// what Omi's app asks Omi's servers for, the owner's server answers.

func (a *Server) firmwarePackage(w http.ResponseWriter) (*firmware.Package, bool) {
	p, err := firmware.Read(a.FirmwareDir)
	if err != nil {
		if a.FirmwareDir != "" && !errors.Is(err, fs.ErrNotExist) && a.Log != nil {
			a.Log.Printf("firmware package: %v", err)
		}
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
	// bootloaders: an array always, empty when the package's JSON names none (the app offers
	// the package only to a pendant whose bootloader digest is in it).
	return map[string]any{"tag": p.Tag, "model": p.Model, "firmware": p.Firmware, "images": images,
		"bootloaders": append([]string{}, p.Bootloaders...)}
}

func (a *Server) firmware(w http.ResponseWriter, r *http.Request, _ string) {
	p, ok := a.firmwarePackage(w)
	if !ok {
		return
	}
	writeJSON(w, packageJSON(p))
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

func (a *Server) firmwareImage(w http.ResponseWriter, r *http.Request, _ string) {
	p, ok := a.firmwarePackage(w)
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
