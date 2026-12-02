package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"plebian/server/config"
	"plebian/server/models"
	"plebian/server/store"
)

// ModelSetup handles the Model card: an endpoint answers a listing, the owner picks.
type ModelSetup struct {
	A       *Server
	Secrets *config.Secrets
	HTTP    *http.Client
}

func (m *ModelSetup) routes(ctx context.Context) []models.Route {
	var rs []models.Route
	json.Unmarshal([]byte(m.A.S.Setting(ctx, "routes")), &rs)
	return rs
}

func (m *ModelSetup) providers(ctx context.Context) map[string]providerEntry {
	ps := map[string]providerEntry{}
	json.Unmarshal([]byte(m.A.S.Setting(ctx, "providers")), &ps)
	return ps
}

type providerEntry struct {
	Provider models.Provider    `json:"provider"`
	Models   []models.ModelInfo `json:"models"`
}

func (m *ModelSetup) Handle(w http.ResponseWriter, r *http.Request) bool {
	ctx := r.Context()
	switch r.PathValue("card") {
	case "model":
		var req struct {
			BaseURL string `json:"base_url"`
			APIKey  string `json:"api_key"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&req); err != nil {
			http.Error(w, "", http.StatusBadRequest)
			return true
		}
		dctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		p, ms, err := models.Detect(dctx, req.BaseURL, req.APIKey, m.HTTP)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return true
		}
		if err := m.Secrets.Set("provider:"+p.ID, req.APIKey); err != nil {
			http.Error(w, "", http.StatusInternalServerError)
			return true
		}
		ps := m.providers(ctx)
		ps[p.ID] = providerEntry{Provider: p, Models: ms}
		b, _ := json.Marshal(ps)
		m.A.S.SetSetting(ctx, "providers", string(b))
		writeJSON(w, map[string]any{"provider_id": p.ID, "format": p.Format, "models": ms})
	case "model/select":
		var req struct {
			ProviderID string `json:"provider_id"`
			Model      string `json:"model"`
			Role       string `json:"role"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&req); err != nil {
			http.Error(w, "", http.StatusBadRequest)
			return true
		}
		if err := SelectModel(ctx, m.A.S, req.ProviderID, req.Model, req.Role); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return true
		}
		if m.A.Hooks.Wake != nil {
			m.A.Hooks.Wake()
		}
		writeJSON(w, map[string]bool{"ok": true})
	case "search":
		// The results page search reads; empty returns to the keyless default.
		var req struct {
			URL string `json:"url"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&req); err != nil {
			http.Error(w, "", http.StatusBadRequest)
			return true
		}
		if req.URL != "" && !strings.HasPrefix(req.URL, "http://") && !strings.HasPrefix(req.URL, "https://") {
			http.Error(w, "the results URL must be http(s)", http.StatusBadRequest)
			return true
		}
		m.A.S.SetSetting(ctx, "search_url", req.URL)
		writeJSON(w, map[string]bool{"ok": true})
	default:
		return false
	}
	return true
}

// ModelRoute is the route to a model the owner's connected provider lists; with secrets,
// carrying the provider's key.
func ModelRoute(ctx context.Context, s *store.Store, secrets *config.Secrets, provider, model string) (models.Route, error) {
	ps := map[string]providerEntry{}
	json.Unmarshal([]byte(s.Setting(ctx, "providers")), &ps)
	pe, ok := ps[provider]
	if !ok {
		return models.Route{}, errors.New("unknown provider")
	}
	for _, mi := range pe.Models {
		if mi.ID == model {
			rt := models.Route{Provider: pe.Provider, Model: mi}
			if secrets != nil {
				rt.Provider.Key = secrets.Get("provider:" + provider)
			}
			return rt, nil
		}
	}
	return models.Route{}, errors.New("model not in the provider's listing")
}

// SelectModel puts a model the owner's connected provider lists in a role: Settings → Model's
// choice and a deployed model switch from the brief (role main) are this one call.
func SelectModel(ctx context.Context, s *store.Store, provider, model, role string) error {
	rt, err := ModelRoute(ctx, s, nil, provider, model)
	if err != nil {
		return err
	}
	SetRole(ctx, s, rt, role)
	return nil
}

// ModelSwitcher is the brief's deployed model switch (n.ops Brief.SwitchModel): SelectModel
// with role main, then wake, so the loop's next turn runs on the new main.
func ModelSwitcher(s *store.Store, wake func()) func(ctx context.Context, provider, model string) error {
	return func(ctx context.Context, provider, model string) error {
		if err := SelectModel(ctx, s, provider, model, "main"); err != nil {
			return err
		}
		wake()
		return nil
	}
}

// SetRole puts a route in a role: main (the first route), fallback (the second; choosing
// again replaces it, PL-08: one provider to fall back on), or another role's own setting.
// The key stays in the secrets (Provider.Key is never marshalled).
func SetRole(ctx context.Context, s *store.Store, rt models.Route, role string) {
	var rs []models.Route
	json.Unmarshal([]byte(s.Setting(ctx, "routes")), &rs)
	switch role {
	case "", "main":
		if len(rs) == 0 {
			rs = []models.Route{rt}
		} else {
			rs[0] = rt
		}
	case "fallback":
		if len(rs) < 2 {
			rs = append(rs, rt)
		} else {
			rs[1] = rt
		}
	default:
		b, _ := json.Marshal(rt)
		s.SetSetting(ctx, "route:"+role, string(b))
		return
	}
	b, _ := json.Marshal(rs)
	s.SetSetting(ctx, "routes", string(b))
}

// Cards are the statuses of the cards this server keeps (feeds add their own).
func (m *ModelSetup) Cards(ctx context.Context) []map[string]any {
	card := func(id, status string, required bool) map[string]any {
		return map[string]any{"id": id, "status": status, "required": required}
	}
	var devices int
	m.A.S.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM devices`).Scan(&devices)
	model := "not set"
	if rs := m.routes(ctx); len(rs) > 0 {
		model = rs[0].Model.ID
		if len(rs) > 1 {
			model += fmt.Sprintf(" + %d fallback", len(rs)-1)
		}
	}
	omi := "not paired"
	var st struct {
		Connected bool `json:"connected"`
		Battery   int  `json:"battery"`
	}
	if json.Unmarshal([]byte(m.A.S.Setting(ctx, "omi_state")), &st) == nil {
		omi = "out of range"
		if st.Connected {
			omi = fmt.Sprintf("connected, battery %d%%", st.Battery)
		}
	}
	storage := "this disk"
	if m.A.S.Setting(ctx, "bucket") != "" {
		storage = "bucket"
	}
	or := func(k, none string) string {
		if v := m.A.S.Setting(ctx, k); v != "" {
			return v
		}
		return none
	}
	// The model card also names each role's model and lists what the connected
	// endpoints offer, so a role can be changed by cycling that listing.
	mc := card("model", model, true)
	roles := map[string]string{}
	if rs := m.routes(ctx); len(rs) > 0 {
		roles["main"] = rs[0].Model.ID
		if len(rs) > 1 {
			roles["fallback"] = rs[1].Model.ID
		}
	}
	for _, role := range []string{"sub", "stand_in"} {
		var rt models.Route
		if json.Unmarshal([]byte(m.A.S.Setting(ctx, "route:"+role)), &rt) == nil && rt.Model.ID != "" {
			roles[role] = rt.Model.ID
		}
	}
	listing := []map[string]any{}
	ps := m.providers(ctx)
	ids := make([]string, 0, len(ps))
	for id := range ps {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		for _, mi := range ps[id].Models {
			listing = append(listing, map[string]any{"provider_id": id, "id": mi.ID, "context": mi.Context})
		}
	}
	mc["roles"], mc["models"] = roles, listing
	return []map[string]any{
		card("server", Version, true),
		card("pair", fmt.Sprintf("%d devices", devices), true),
		mc,
		card("omi", omi, false),
		card("storage", storage, false),
		card("backups", or("backups_status", "not set"), false),
		card("updates", or("updates_status", "not set"), false),
	}
}
