package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func validatePublicRelayURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return errors.New("URL relay non valido")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("schema URL relay non consentito")
	}
	host := u.Hostname()
	if host == "" || strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".local") {
		return errors.New("host relay non consentito")
	}
	if ip := net.ParseIP(host); ip != nil {
		if isPrivateOrLoopbackIP(ip) {
			return errors.New("indirizzo IP relay privato o loopback non consentito")
		}
		return nil
	}
	ips, err := net.LookupIP(host)
	if err == nil {
		for _, ip := range ips {
			if isPrivateOrLoopbackIP(ip) {
				return errors.New("host relay risolve a un indirizzo privato non consentito")
			}
		}
	}
	return nil
}

func isPrivateOrLoopbackIP(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified()
}

func normalizeRelayURL(raw string) string {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	if raw == "" || raw == "relay.miaasd.it:9443" || raw == "https://relay.miaasd.it" || raw == "relay.miaasd.org:9443" {
		return "https://relay.miaasd.org"
	}
	if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		return "https://" + raw
	}
	return raw
}

func (s *Server) handleGetBridgeSettings(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var en int
	var relayAddr, slug, token, domain string
	_ = s.DB.QueryRow(`
		SELECT bridge_enabled, bridge_relay_addr, bridge_slug, bridge_token, bridge_domain
		FROM organizations WHERE id = ?
	`, p.OrgID).Scan(&en, &relayAddr, &slug, &token, &domain)

	relayURL := normalizeRelayURL(relayAddr)
	if domain == "" || domain == "miaasd.it" || domain == "miaasd.org" || domain == "relay.miaasd.it" {
		domain = "relay.miaasd.org"
	}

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
		"relay_url":  relayURL,
		"slug":       slug,
		"token":      "",
		"has_token":  token != "",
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
		RelayURL  string `json:"relay_url"`
		RelayAddr string `json:"relay_addr"`
		Slug      string `json:"slug"`
		Token     string `json:"token"`
		Domain    string `json:"domain"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	relayURL := req.RelayURL
	if relayURL == "" {
		relayURL = req.RelayAddr
	}
	relayURL = normalizeRelayURL(relayURL)
	if !s.AllowLocalRelay {
		if err := validatePublicRelayURL(relayURL); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if cleanStr(req.Domain) == "" {
		req.Domain = "relay.miaasd.org"
	}
	slug := slugify(req.Slug)
	token := cleanStr(req.Token)
	if token == "" {
		_ = s.DB.QueryRow(`SELECT bridge_token FROM organizations WHERE id = ?`, p.OrgID).Scan(&token)
	}
	en := 0
	if req.Enabled {
		en = 1
	}
	_, err := s.DB.Exec(`
		UPDATE organizations
		SET bridge_enabled = ?, bridge_relay_addr = ?, bridge_slug = ?, bridge_token = ?, bridge_domain = ?
		WHERE id = ?
	`, en, relayURL, slug, token, cleanStr(req.Domain), p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore salvataggio bridge")
		return
	}
	if s.Bridge != nil {
		s.Bridge.Configure(req.Enabled, relayURL, slug, token, cleanStr(req.Domain))
	}
	s.handleGetBridgeSettings(w, r)
}

// handleStartBridgeTrial provisions a free 30-day relay trial on miaasd-relay in 1 click (mirrors confluo-relay).
func (s *Server) handleStartBridgeTrial(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var req struct {
		RelayURL string `json:"relay_url"`
		Slug     string `json:"slug"`
	}
	_ = decodeJSON(r, &req)
	relayURL := normalizeRelayURL(req.RelayURL)
	if !s.AllowLocalRelay {
		if err := validatePublicRelayURL(relayURL); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	if cleanStr(req.Slug) == "" {
		var name string
		_ = s.DB.QueryRow(`SELECT name FROM organizations WHERE id = ?`, p.OrgID).Scan(&name)
		req.Slug = slugify(name)
	}

	payload, _ := json.Marshal(map[string]string{"slug": slugify(req.Slug)})
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Post(relayURL+"/api/v1/trials", "application/json", bytes.NewReader(payload))
	if err != nil {
		writeError(w, http.StatusBadGateway, "Impossibile contattare il relay")
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		writeError(w, http.StatusBadGateway, "Relay ha rifiutato la prova")
		return
	}

	var tr struct {
		Slug           string `json:"slug"`
		Domain         string `json:"domain"`
		PublicURL      string `json:"public_url"`
		Token          string `json:"token"`
		TrialExpiresAt string `json:"trial_expires_at"`
		CheckoutURL    string `json:"checkout_url"`
	}
	if err := json.Unmarshal(body, &tr); err != nil || tr.Token == "" {
		writeError(w, http.StatusBadGateway, "Risposta relay non valida")
		return
	}

	baseDomain := strings.TrimPrefix(tr.Domain, tr.Slug+".")
	if baseDomain == "" {
		baseDomain = "relay.miaasd.org"
	}

	_, _ = s.DB.Exec(`
		UPDATE organizations
		SET bridge_enabled = 1, bridge_relay_addr = ?, bridge_slug = ?, bridge_token = ?, bridge_domain = ?
		WHERE id = ?
	`, relayURL, tr.Slug, tr.Token, baseDomain, p.OrgID)

	if s.Bridge != nil {
		s.Bridge.Configure(true, relayURL, tr.Slug, tr.Token, baseDomain)
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"enabled":          true,
		"relay_url":        relayURL,
		"slug":             tr.Slug,
		"public_url":       tr.PublicURL,
		"trial_expires_at": tr.TrialExpiresAt,
		"checkout_url":     tr.CheckoutURL,
	})
}
