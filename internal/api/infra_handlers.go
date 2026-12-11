package api

import (
	"net/http"
)

func (s *Server) handleGetBridgeSettings(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var en int
	var relayAddr, slug, token, domain string
	_ = s.DB.QueryRow(`
		SELECT bridge_enabled, bridge_relay_addr, bridge_slug, bridge_token, bridge_domain
		FROM organizations WHERE id = ?
	`, p.OrgID).Scan(&en, &relayAddr, &slug, &token, &domain)

	state := "disconnected"
	publicURL := ""
	lastErr := ""
	if s.Bridge != nil {
		st := s.Bridge.Status()
		state = st.State
		publicURL = st.PublicURL
		lastErr = st.LastError
	} else if slug != "" && domain != "" {
		publicURL = "https://" + slug + "." + domain
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"enabled":    en == 1,
		"relay_addr": relayAddr,
		"slug":       slug,
		"token":      token,
		"domain":     domain,
		"state":      state,
		"public_url": publicURL,
		"last_error": lastErr,
	})
}

func (s *Server) handleUpdateBridgeSettings(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var req struct {
		Enabled   bool   `json:"enabled"`
		RelayAddr string `json:"relay_addr"`
		Slug      string `json:"slug"`
		Token     string `json:"token"`
		Domain    string `json:"domain"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if cleanStr(req.RelayAddr) == "" {
		req.RelayAddr = "relay.miaasd.it:9443"
	}
	if cleanStr(req.Domain) == "" {
		req.Domain = "miaasd.it"
	}
	slug := slugify(req.Slug)
	en := 0
	if req.Enabled {
		en = 1
	}
	_, err := s.DB.Exec(`
		UPDATE organizations
		SET bridge_enabled = ?, bridge_relay_addr = ?, bridge_slug = ?, bridge_token = ?, bridge_domain = ?
		WHERE id = ?
	`, en, cleanStr(req.RelayAddr), slug, cleanStr(req.Token), cleanStr(req.Domain), p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore salvataggio bridge")
		return
	}
	if s.Bridge != nil {
		s.Bridge.Configure(req.Enabled, cleanStr(req.RelayAddr), slug, cleanStr(req.Token), cleanStr(req.Domain))
	}
	s.handleGetBridgeSettings(w, r)
}
