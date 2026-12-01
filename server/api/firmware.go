package api

import (
	"encoding/hex"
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

func (a *Server) firmware(w http.ResponseWriter, r *http.Request, _ string) {
	p, ok := a.firmwarePackage(w)
	if !ok {
		return
	}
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
	writeJSON(w, map[string]any{"tag": p.Tag, "model": p.Model, "firmware": p.Firmware, "images": images})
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
