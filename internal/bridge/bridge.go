package bridge

import (
	"bufio"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

var validBridgeSlugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,40}$`)

func sanitizeBridgeSlug(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	var b strings.Builder
	lastDash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash && b.Len() > 0 {
			b.WriteByte('-')
			lastDash = true
		}
		if b.Len() >= 40 {
			break
		}
	}
	res := strings.Trim(b.String(), "-")
	if !validBridgeSlugRe.MatchString(res) {
		return ""
	}
	return res
}

func isHopByHopHeader(k string) bool {
	switch strings.ToLower(k) {
	case "connection", "keep-alive", "proxy-authenticate", "proxy-authorization", "te", "trailers", "transfer-encoding", "upgrade":
		return true
	}
	return false
}

const (
	UpgradeProtocol  = "miaasd-tunnel-v1"
	MaxFrameBytes    = 32 * 1024 * 1024
	MaxBodyBytes     = 20 * 1024 * 1024
	DefaultTrialDays = 30
)

// TunnelFrame is a length-prefixed JSON frame exchanged over a hijacked HTTP/1.1 Upgrade connection.
type TunnelFrame struct {
	Type    string              `json:"type"` // req | resp | ping | pong
	ID      string              `json:"id,omitempty"`
	Method  string              `json:"method,omitempty"`
	Path    string              `json:"path,omitempty"`
	Query   string              `json:"query,omitempty"`
	Status  int                 `json:"status,omitempty"`
	Headers map[string][]string `json:"headers,omitempty"`
	Body    []byte              `json:"body,omitempty"`
	Error   string              `json:"error,omitempty"`
}

type FrameConn struct {
	raw net.Conn
	r   *bufio.Reader
	wmu sync.Mutex
}

func NewFrameConn(raw net.Conn, br *bufio.Reader) *FrameConn {
	if br == nil {
		br = bufio.NewReader(raw)
	}
	return &FrameConn{raw: raw, r: br}
}

func (c *FrameConn) Close() error { return c.raw.Close() }

func (c *FrameConn) WriteFrame(f TunnelFrame) error {
	payload, err := json.Marshal(f)
	if err != nil {
		return err
	}
	if len(payload) > MaxFrameBytes {
		return fmt.Errorf("frame too large: %d", len(payload))
	}
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(payload)))
	c.wmu.Lock()
	defer c.wmu.Unlock()
	_ = c.raw.SetWriteDeadline(time.Now().Add(30 * time.Second))
	if _, err := c.raw.Write(hdr[:]); err != nil {
		return err
	}
	_, err = c.raw.Write(payload)
	return err
}

func (c *FrameConn) ReadFrame() (TunnelFrame, error) {
	_ = c.raw.SetReadDeadline(time.Now().Add(90 * time.Second))
	var hdr [4]byte
	if _, err := io.ReadFull(c.r, hdr[:]); err != nil {
		return TunnelFrame{}, err
	}
	size := binary.BigEndian.Uint32(hdr[:])
	if size == 0 || size > MaxFrameBytes {
		return TunnelFrame{}, errors.New("invalid frame size")
	}
	buf := make([]byte, size)
	if _, err := io.ReadFull(c.r, buf); err != nil {
		return TunnelFrame{}, err
	}
	var f TunnelFrame
	if err := json.Unmarshal(buf, &f); err != nil {
		return TunnelFrame{}, err
	}
	return f, nil
}

// --- Persistent Account Store (mirrors confluo-relay accounts.json) ---

type Account struct {
	Slug                 string    `json:"slug"`
	TokenHash            string    `json:"token_hash"`
	CreatedAt            time.Time `json:"created_at"`
	TrialExpiresAt       time.Time `json:"trial_expires_at"`
	PaidUntil            time.Time `json:"paid_until,omitempty"`
	Suspended            bool      `json:"suspended,omitempty"`
	UsageMonth           string    `json:"usage_month,omitempty"`
	MonthlyRequests      int64     `json:"monthly_requests,omitempty"`
	MonthlyBytes         int64     `json:"monthly_bytes,omitempty"`
	QuotaMonthlyRequests int64     `json:"quota_monthly_requests,omitempty"`
	QuotaMonthlyBytes    int64     `json:"quota_monthly_bytes,omitempty"`
}

func (a Account) EffectiveStatus(now time.Time) string {
	if a.Suspended {
		return "suspended"
	}
	if !a.PaidUntil.IsZero() && now.Before(a.PaidUntil) {
		return "active"
	}
	if now.Before(a.TrialExpiresAt) {
		return "trial"
	}
	return "expired"
}

func (a Account) DaysRemaining(now time.Time) int {
	until := a.TrialExpiresAt
	if !a.PaidUntil.IsZero() && a.PaidUntil.After(until) {
		until = a.PaidUntil
	}
	if !now.Before(until) {
		return 0
	}
	d := until.Sub(now)
	days := int(d.Hours() / 24)
	if d%(24*time.Hour) > 0 {
		days++
	}
	return days
}

type AccountStore struct {
	mu       sync.RWMutex
	path     string
	accounts map[string]Account
	nowFunc  func() time.Time
}

func NewAccountStore(path string) (*AccountStore, error) {
	s := &AccountStore{
		path:     path,
		accounts: map[string]Account{},
		nowFunc:  time.Now,
	}
	if path != "" {
		if b, err := os.ReadFile(path); err == nil {
			var list []Account
			if json.Unmarshal(b, &list) == nil {
				for _, a := range list {
					s.accounts[a.Slug] = a
				}
			}
		} else if !os.IsNotExist(err) {
			return nil, err
		}
	}
	return s, nil
}

func (s *AccountStore) Now() time.Time {
	s.mu.RLock()
	fn := s.nowFunc
	s.mu.RUnlock()
	return fn().UTC()
}

func hashToken(tok string) string {
	h := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(h[:])
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (s *AccountStore) saveLocked() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	list := make([]Account, 0, len(s.accounts))
	for _, a := range s.accounts {
		list = append(list, a)
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *AccountStore) CreateTrial(preferredSlug string) (Account, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	slug := sanitizeBridgeSlug(preferredSlug)
	if slug == "" {
		rnd, err := randomHex(4)
		if err != nil {
			return Account{}, "", err
		}
		slug = "asd-" + rnd
	}
	baseSlug := slug
	for i := 0; i < 16; i++ {
		if _, exists := s.accounts[slug]; !exists {
			break
		}
		rnd, err := randomHex(3)
		if err != nil {
			return Account{}, "", err
		}
		slug = baseSlug + "-" + rnd
	}
	if _, exists := s.accounts[slug]; exists {
		return Account{}, "", errors.New("could not allocate unique slug")
	}
	tok, err := randomHex(24)
	if err != nil {
		return Account{}, "", err
	}
	now := s.nowFunc().UTC()
	acc := Account{
		Slug:           slug,
		TokenHash:      hashToken(tok),
		CreatedAt:      now,
		TrialExpiresAt: now.AddDate(0, 0, DefaultTrialDays),
	}
	s.accounts[slug] = acc
	if err := s.saveLocked(); err != nil {
		return Account{}, "", err
	}
	return acc, tok, nil
}

func (s *AccountStore) GetBySlug(slug string) (Account, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	acc, ok := s.accounts[slug]
	return acc, ok
}

func (s *AccountStore) Authenticate(token string) (Account, bool) {
	if token == "" {
		return Account{}, false
	}
	want := hashToken(token)
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, a := range s.accounts {
		if subtle.ConstantTimeCompare([]byte(a.TokenHash), []byte(want)) == 1 {
			return a, true
		}
	}
	return Account{}, false
}

func (s *AccountStore) ApplyBilling(slug, action string, days int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	acc, ok := s.accounts[slug]
	if !ok {
		return fmt.Errorf("account not found")
	}
	now := s.nowFunc().UTC()
	switch action {
	case "activate", "renew":
		if days <= 0 {
			days = 30
		}
		base := now
		if acc.PaidUntil.After(base) {
			base = acc.PaidUntil
		}
		acc.PaidUntil = base.AddDate(0, 0, days)
		acc.Suspended = false
	case "suspend":
		acc.Suspended = true
	case "unsuspend":
		acc.Suspended = false
	default:
		return fmt.Errorf("unknown billing action %q", action)
	}
	s.accounts[slug] = acc
	return s.saveLocked()
}

// CheckQuota reports whether the account is within its monthly request and bandwidth quotas.
func (s *AccountStore) CheckQuota(slug string, defaultMaxReqs, defaultMaxBytes int64) (allowed bool, usedReqs, maxReqs, usedBytes, maxBytes int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	acc, ok := s.accounts[slug]
	if !ok {
		return true, 0, defaultMaxReqs, 0, defaultMaxBytes
	}
	month := s.nowFunc().UTC().Format("2006-01")
	if acc.UsageMonth != month {
		acc.UsageMonth = month
		acc.MonthlyRequests = 0
		acc.MonthlyBytes = 0
		s.accounts[slug] = acc
	}
	maxReqs = defaultMaxReqs
	if acc.QuotaMonthlyRequests > 0 {
		maxReqs = acc.QuotaMonthlyRequests
	}
	maxBytes = defaultMaxBytes
	if acc.QuotaMonthlyBytes > 0 {
		maxBytes = acc.QuotaMonthlyBytes
	}
	if maxReqs > 0 && acc.MonthlyRequests >= maxReqs {
		return false, acc.MonthlyRequests, maxReqs, acc.MonthlyBytes, maxBytes
	}
	if maxBytes > 0 && acc.MonthlyBytes >= maxBytes {
		return false, acc.MonthlyRequests, maxReqs, acc.MonthlyBytes, maxBytes
	}
	return true, acc.MonthlyRequests, maxReqs, acc.MonthlyBytes, maxBytes
}

// RecordUsage increments the monthly request and bandwidth counters for an account.
func (s *AccountStore) RecordUsage(slug string, addReqs, addBytes int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	acc, ok := s.accounts[slug]
	if !ok {
		return
	}
	month := s.nowFunc().UTC().Format("2006-01")
	if acc.UsageMonth != month {
		acc.UsageMonth = month
		acc.MonthlyRequests = 0
		acc.MonthlyBytes = 0
	}
	acc.MonthlyRequests += addReqs
	acc.MonthlyBytes += addBytes
	s.accounts[slug] = acc
	_ = s.saveLocked()
}

// SetQuotas overrides the monthly request and bandwidth quotas for a specific account (0 = default).
func (s *AccountStore) SetQuotas(slug string, maxReqs, maxBytes int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	acc, ok := s.accounts[slug]
	if !ok {
		return fmt.Errorf("account not found")
	}
	if maxReqs < 0 {
		maxReqs = 0
	}
	if maxBytes < 0 {
		maxBytes = 0
	}
	acc.QuotaMonthlyRequests = maxReqs
	acc.QuotaMonthlyBytes = maxBytes
	s.accounts[slug] = acc
	return s.saveLocked()
}

// --- Relay Server (single HTTP/443 port behind Caddy, mirrors confluo-relay) ---

type RelayConfig struct {
	BaseDomain             string
	CheckoutBase           string
	WebhookSecret          string
	RequestTimeout         time.Duration
	DefaultMonthlyRequests int64 // 0 = unlimited
	DefaultMonthlyBytes    int64 // 0 = unlimited
}

type relaySession struct {
	slug    string
	conn    *FrameConn
	mu      sync.Mutex
	pending map[string]chan TunnelFrame
	closed  chan struct{}
}

func (rs *relaySession) readLoop(onClose func()) {
	defer func() {
		rs.mu.Lock()
		for id, ch := range rs.pending {
			close(ch)
			delete(rs.pending, id)
		}
		rs.mu.Unlock()
		close(rs.closed)
		_ = rs.conn.Close()
		onClose()
	}()
	for {
		f, err := rs.conn.ReadFrame()
		if err != nil {
			return
		}
		switch f.Type {
		case "ping":
			_ = rs.conn.WriteFrame(TunnelFrame{Type: "pong"})
		case "resp":
			rs.mu.Lock()
			ch, ok := rs.pending[f.ID]
			if ok {
				delete(rs.pending, f.ID)
			}
			rs.mu.Unlock()
			if ok {
				ch <- f
				close(ch)
			}
		}
	}
}

func (rs *relaySession) roundTrip(req TunnelFrame, timeout time.Duration) (TunnelFrame, error) {
	ch := make(chan TunnelFrame, 1)
	rs.mu.Lock()
	select {
	case <-rs.closed:
		rs.mu.Unlock()
		return TunnelFrame{}, errors.New("tunnel closed")
	default:
		rs.pending[req.ID] = ch
	}
	rs.mu.Unlock()

	if err := rs.conn.WriteFrame(req); err != nil {
		rs.mu.Lock()
		delete(rs.pending, req.ID)
		rs.mu.Unlock()
		return TunnelFrame{}, err
	}
	t := time.NewTimer(timeout)
	defer t.Stop()
	select {
	case resp, ok := <-ch:
		if !ok {
			return TunnelFrame{}, errors.New("tunnel disconnected")
		}
		return resp, nil
	case <-t.C:
		rs.mu.Lock()
		delete(rs.pending, req.ID)
		rs.mu.Unlock()
		return TunnelFrame{}, errors.New("upstream timeout")
	}
}

type RelayServer struct {
	cfg       RelayConfig
	store     *AccountStore
	mu        sync.RWMutex
	sessions  map[string]*relaySession
	trialMu   sync.Mutex
	trialHits map[string][]time.Time
}

func NewRelayServer(cfg RelayConfig, st *AccountStore) *RelayServer {
	if cfg.BaseDomain == "" {
		cfg.BaseDomain = "relay.miaasd.org"
	}
	if cfg.CheckoutBase == "" {
		cfg.CheckoutBase = "https://miaasd.org/billing/checkout?plan=bridge&slug="
	}
	if cfg.RequestTimeout <= 0 {
		cfg.RequestTimeout = 30 * time.Second
	}
	return &RelayServer{
		cfg:       cfg,
		store:     st,
		sessions:  map[string]*relaySession{},
		trialHits: map[string][]time.Time{},
	}
}

func stripPort(host string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		return strings.ToLower(h)
	}
	return strings.ToLower(host)
}

func bearerToken(r *http.Request) string {
	a := r.Header.Get("Authorization")
	if len(a) > 7 && strings.EqualFold(a[:7], "Bearer ") {
		return strings.TrimSpace(a[7:])
	}
	return ""
}

func (s *RelayServer) extractSlug(host string) (string, bool) {
	suffix := "." + strings.ToLower(s.cfg.BaseDomain)
	if !strings.HasSuffix(host, suffix) {
		return "", false
	}
	slug := strings.TrimSuffix(host, suffix)
	if slug == "" || strings.Contains(slug, ".") {
		return "", false
	}
	return slug, true
}

func (s *RelayServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if slug, ok := s.extractSlug(stripPort(r.Host)); ok {
		s.handleSubdomainProxy(w, r, slug)
		return
	}
	switch {
	case r.URL.Path == "/healthz" && r.Method == http.MethodGet:
		writeJSONResp(w, http.StatusOK, map[string]any{"ok": true})
	case r.URL.Path == "/api/v1/trials" && r.Method == http.MethodPost:
		s.handleCreateTrial(w, r)
	case r.URL.Path == "/api/v1/status" && r.Method == http.MethodGet:
		s.handleStatus(w, r)
	case r.URL.Path == "/api/v1/webhooks/billing" && r.Method == http.MethodPost:
		s.handleBillingWebhook(w, r)
	case r.URL.Path == "/tunnel/connect" && r.Method == http.MethodGet:
		s.handleTunnelConnect(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (s *RelayServer) allowTrial(remoteAddr string) bool {
	ip := stripPort(remoteAddr)
	now := s.store.Now()
	cutoff := now.Add(-time.Hour)
	s.trialMu.Lock()
	defer s.trialMu.Unlock()
	kept := s.trialHits[ip][:0]
	for _, ts := range s.trialHits[ip] {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= 10 {
		s.trialHits[ip] = kept
		return false
	}
	s.trialHits[ip] = append(kept, now)
	return true
}

func (s *RelayServer) handleCreateTrial(w http.ResponseWriter, r *http.Request) {
	if !s.allowTrial(r.RemoteAddr) {
		writeJSONResp(w, http.StatusTooManyRequests, map[string]any{"error": "too many trial requests"})
		return
	}
	var req struct {
		Slug string `json:"slug"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&req)
	acc, token, err := s.store.CreateTrial(req.Slug)
	if err != nil {
		writeJSONResp(w, http.StatusInternalServerError, map[string]any{"error": "failed to provision trial"})
		return
	}
	domain := fmt.Sprintf("%s.%s", acc.Slug, s.cfg.BaseDomain)
	writeJSONResp(w, http.StatusCreated, map[string]any{
		"slug":             acc.Slug,
		"domain":           domain,
		"public_url":       "https://" + domain,
		"token":            token,
		"status":           "trial",
		"days_remaining":   acc.DaysRemaining(s.store.Now()),
		"trial_expires_at": acc.TrialExpiresAt.Format(time.RFC3339),
		"checkout_url":     s.cfg.CheckoutBase + acc.Slug,
	})
}

func (s *RelayServer) handleStatus(w http.ResponseWriter, r *http.Request) {
	acc, ok := s.store.Authenticate(bearerToken(r))
	if !ok {
		writeJSONResp(w, http.StatusUnauthorized, map[string]any{"error": "invalid relay token"})
		return
	}
	now := s.store.Now()
	s.mu.RLock()
	_, connected := s.sessions[acc.Slug]
	s.mu.RUnlock()
	domain := fmt.Sprintf("%s.%s", acc.Slug, s.cfg.BaseDomain)
	maxReqs := s.cfg.DefaultMonthlyRequests
	if acc.QuotaMonthlyRequests > 0 {
		maxReqs = acc.QuotaMonthlyRequests
	}
	maxBytes := s.cfg.DefaultMonthlyBytes
	if acc.QuotaMonthlyBytes > 0 {
		maxBytes = acc.QuotaMonthlyBytes
	}
	writeJSONResp(w, http.StatusOK, map[string]any{
		"slug":                   acc.Slug,
		"domain":                 domain,
		"public_url":             "https://" + domain,
		"status":                 acc.EffectiveStatus(now),
		"days_remaining":         acc.DaysRemaining(now),
		"connected":              connected,
		"trial_expires_at":       acc.TrialExpiresAt.Format(time.RFC3339),
		"checkout_url":           s.cfg.CheckoutBase + acc.Slug,
		"usage_month":            acc.UsageMonth,
		"monthly_requests":       acc.MonthlyRequests,
		"monthly_bytes":          acc.MonthlyBytes,
		"quota_monthly_requests": maxReqs,
		"quota_monthly_bytes":    maxBytes,
	})
}

func (s *RelayServer) handleBillingWebhook(w http.ResponseWriter, r *http.Request) {
	if strings.TrimSpace(s.cfg.WebhookSecret) == "" {
		writeJSONResp(w, http.StatusServiceUnavailable, map[string]any{"error": "webhook secret not configured"})
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeJSONResp(w, http.StatusBadRequest, map[string]any{"error": "read failed"})
		return
	}
	mac := hmac.New(sha256.New, []byte(s.cfg.WebhookSecret))
	mac.Write(body)
	expected := hex.EncodeToString(mac.Sum(nil))
	got := strings.TrimPrefix(r.Header.Get("X-Relay-Signature"), "sha256=")
	if !hmac.Equal([]byte(expected), []byte(got)) {
		writeJSONResp(w, http.StatusUnauthorized, map[string]any{"error": "invalid signature"})
		return
	}
	var payload struct {
		Slug   string `json:"slug"`
		Action string `json:"action"` // activate | renew | suspend | unsuspend
		Days   int    `json:"days"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		writeJSONResp(w, http.StatusBadRequest, map[string]any{"error": "invalid json"})
		return
	}
	if err := s.store.ApplyBilling(payload.Slug, payload.Action, payload.Days); err != nil {
		writeJSONResp(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if payload.Action == "suspend" {
		s.mu.Lock()
		if sess, ok := s.sessions[payload.Slug]; ok {
			_ = sess.conn.Close()
			delete(s.sessions, payload.Slug)
		}
		s.mu.Unlock()
	}
	writeJSONResp(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *RelayServer) handleTunnelConnect(w http.ResponseWriter, r *http.Request) {
	if !strings.EqualFold(r.Header.Get("Upgrade"), UpgradeProtocol) {
		writeJSONResp(w, http.StatusUpgradeRequired, map[string]any{"error": "upgrade required: " + UpgradeProtocol})
		return
	}
	acc, ok := s.store.Authenticate(bearerToken(r))
	if !ok {
		writeJSONResp(w, http.StatusUnauthorized, map[string]any{"error": "invalid token"})
		return
	}
	st := acc.EffectiveStatus(s.store.Now())
	if st != "trial" && st != "active" {
		writeJSONResp(w, http.StatusPaymentRequired, map[string]any{"error": "subscription " + st})
		return
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		writeJSONResp(w, http.StatusInternalServerError, map[string]any{"error": "hijacking unsupported"})
		return
	}
	rawConn, brw, err := hj.Hijack()
	if err != nil {
		return
	}
	_, _ = brw.WriteString("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: " + UpgradeProtocol + "\r\n\r\n")
	if err := brw.Flush(); err != nil {
		_ = rawConn.Close()
		return
	}

	fc := NewFrameConn(rawConn, brw.Reader)
	sess := &relaySession{
		slug:    acc.Slug,
		conn:    fc,
		pending: map[string]chan TunnelFrame{},
		closed:  make(chan struct{}),
	}
	s.mu.Lock()
	if old, exists := s.sessions[acc.Slug]; exists {
		_ = old.conn.Close()
	}
	s.sessions[acc.Slug] = sess
	s.mu.Unlock()

	sess.readLoop(func() {
		s.mu.Lock()
		if s.sessions[acc.Slug] == sess {
			delete(s.sessions, acc.Slug)
		}
		s.mu.Unlock()
	})
}

func (s *RelayServer) handleSubdomainProxy(w http.ResponseWriter, r *http.Request, slug string) {
	if acc, ok := s.store.GetBySlug(slug); ok {
		st := acc.EffectiveStatus(s.store.Now())
		if st != "trial" && st != "active" {
			s.mu.Lock()
			if sess, connected := s.sessions[slug]; connected {
				_ = sess.conn.Close()
				delete(s.sessions, slug)
			}
			s.mu.Unlock()
			http.Error(w, "Club bridge subscription "+st, http.StatusPaymentRequired)
			return
		}
		if allowed, _, _, _, _ := s.store.CheckQuota(slug, s.cfg.DefaultMonthlyRequests, s.cfg.DefaultMonthlyBytes); !allowed {
			http.Error(w, "Club bridge monthly quota exceeded", http.StatusTooManyRequests)
			return
		}
	}
	s.mu.RLock()
	sess, ok := s.sessions[slug]
	s.mu.RUnlock()
	if !ok {
		http.Error(w, "Club bridge offline", http.StatusBadGateway)
		return
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, MaxBodyBytes))
	reqID, _ := randomHex(8)
	reqHeaders := make(map[string][]string, len(r.Header))
	for k, vals := range r.Header {
		if isHopByHopHeader(k) {
			continue
		}
		reqHeaders[k] = append([]string(nil), vals...)
	}
	escapedPath := r.URL.EscapedPath()
	if escapedPath == "" {
		escapedPath = "/"
	}
	resp, err := sess.roundTrip(TunnelFrame{
		Type:    "req",
		ID:      reqID,
		Method:  r.Method,
		Path:    escapedPath,
		Query:   r.URL.RawQuery,
		Headers: reqHeaders,
		Body:    body,
	}, s.cfg.RequestTimeout)
	if err != nil {
		http.Error(w, "Tunnel error: "+err.Error(), http.StatusBadGateway)
		return
	}
	for k, vals := range resp.Headers {
		if isHopByHopHeader(k) {
			continue
		}
		for _, v := range vals {
			w.Header().Add(k, v)
		}
	}
	status := resp.Status
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	_, _ = w.Write(resp.Body)
	s.store.RecordUsage(slug, 1, int64(len(body)+len(resp.Body)))
}

func writeJSONResp(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// --- Embedded Bridge Client (runs inside MiaASD, connects over HTTPS/443 HTTP Upgrade) ---

type ClientStatus struct {
	Enabled   bool   `json:"enabled"`
	State     string `json:"state"` // disconnected | connecting | connected | error
	PublicURL string `json:"public_url"`
	RelayURL  string `json:"relay_url"`
	Slug      string `json:"slug"`
	LastError string `json:"last_error"`
}

type Client struct {
	mu      sync.RWMutex
	status  ClientStatus
	cancel  context.CancelFunc
	handler http.Handler
}

func NewClient(handler http.Handler) *Client {
	return &Client{
		handler: handler,
		status:  ClientStatus{State: "disconnected"},
	}
}

func (c *Client) Status() ClientStatus {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.status
}

func (c *Client) Configure(enabled bool, relayURL, slug, token, publicDomain string) {
	c.mu.Lock()
	if c.cancel != nil {
		c.cancel()
		c.cancel = nil
	}
	relayURL = strings.TrimRight(strings.TrimSpace(relayURL), "/")
	if relayURL != "" && !strings.HasPrefix(relayURL, "http://") && !strings.HasPrefix(relayURL, "https://") {
		relayURL = "https://" + relayURL
	}
	slug = strings.ToLower(strings.TrimSpace(slug))
	if publicDomain == "" {
		publicDomain = "relay.miaasd.org"
	}
	pubURL := ""
	if slug != "" {
		pubURL = fmt.Sprintf("https://%s.%s", slug, publicDomain)
	}
	c.status = ClientStatus{
		Enabled:   enabled,
		State:     "disconnected",
		PublicURL: pubURL,
		RelayURL:  relayURL,
		Slug:      slug,
	}
	if !enabled || relayURL == "" || token == "" {
		c.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	c.status.State = "connecting"
	c.mu.Unlock()

	go c.loop(ctx, relayURL, token)
}

func (c *Client) Stop() {
	c.mu.Lock()
	if c.cancel != nil {
		c.cancel()
		c.cancel = nil
	}
	c.status.State = "disconnected"
	c.mu.Unlock()
}

func (c *Client) loop(ctx context.Context, relayURL, token string) {
	backoff := time.Second
	for {
		if ctx.Err() != nil {
			return
		}
		err := c.connectOnce(ctx, relayURL, token)
		if ctx.Err() != nil {
			return
		}
		c.mu.Lock()
		c.status.State = "error"
		if err != nil {
			c.status.LastError = err.Error()
		}
		c.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		if backoff < 30*time.Second {
			backoff *= 2
		}
	}
}

func (c *Client) connectOnce(ctx context.Context, relayURL, token string) error {
	u, err := url.Parse(relayURL)
	if err != nil {
		return err
	}
	host := u.Host
	if !strings.Contains(host, ":") {
		if u.Scheme == "https" {
			host += ":443"
		} else {
			host += ":80"
		}
	}
	dialer := &net.Dialer{Timeout: 15 * time.Second}
	var rawConn net.Conn
	if u.Scheme == "https" {
		tlsDialer := &tls.Dialer{
			NetDialer: dialer,
			Config: &tls.Config{
				ServerName: u.Hostname(),
				MinVersion: tls.VersionTLS12,
			},
		}
		rawConn, err = tlsDialer.DialContext(ctx, "tcp", host)
	} else {
		rawConn, err = dialer.DialContext(ctx, "tcp", host)
	}
	if err != nil {
		return err
	}
	defer rawConn.Close()

	if strings.ContainsAny(u.Host, "\r\n") || strings.ContainsAny(token, "\r\n") {
		return errors.New("invalid relay host or token")
	}

	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			_ = rawConn.Close()
		case <-done:
		}
	}()

	reqStr := fmt.Sprintf(
		"GET /tunnel/connect HTTP/1.1\r\nHost: %s\r\nConnection: Upgrade\r\nUpgrade: %s\r\nAuthorization: Bearer %s\r\n\r\n",
		u.Host, UpgradeProtocol, token,
	)
	if _, err := io.WriteString(rawConn, reqStr); err != nil {
		return err
	}

	br := bufio.NewReader(rawConn)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodGet})
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		resp.Body.Close()
		return fmt.Errorf("relay rejected upgrade (%d): %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}

	fc := NewFrameConn(rawConn, br)
	c.mu.Lock()
	c.status.State = "connected"
	c.status.LastError = ""
	c.mu.Unlock()

	// Heartbeat ping every 25s
	go func() {
		t := time.NewTicker(25 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				if err := fc.WriteFrame(TunnelFrame{Type: "ping"}); err != nil {
					_ = fc.Close()
					return
				}
			}
		}
	}()

	for {
		frame, err := fc.ReadFrame()
		if err != nil {
			return err
		}
		if frame.Type != "req" {
			continue
		}
		go func(f TunnelFrame) {
			defer func() {
				if rec := recover(); rec != nil {
					_ = fc.WriteFrame(TunnelFrame{
						Type:   "resp",
						ID:     f.ID,
						Status: http.StatusInternalServerError,
						Body:   []byte("internal bridge error"),
					})
				}
			}()
			c.mu.RLock()
			h := c.handler
			c.mu.RUnlock()
			if h == nil {
				return
			}
			target := f.Path
			if target == "" {
				target = "/"
			}
			if !strings.HasPrefix(target, "/") {
				target = "/" + target
			}
			if f.Query != "" {
				target += "?" + f.Query
			}
			req, err := http.NewRequestWithContext(ctx, f.Method, "http://localhost"+target, bytes.NewReader(f.Body))
			if err != nil {
				_ = fc.WriteFrame(TunnelFrame{
					Type:   "resp",
					ID:     f.ID,
					Status: http.StatusBadRequest,
					Body:   []byte("bad request target"),
				})
				return
			}
			for k, vals := range f.Headers {
				if isHopByHopHeader(k) {
					continue
				}
				for _, v := range vals {
					req.Header.Add(k, v)
				}
			}
			if hostHdr := req.Header.Get("Host"); hostHdr != "" {
				req.Host = hostHdr
			}
			req.Header.Set("X-Forwarded-Proto", "https")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			res := rec.Result()
			rb, _ := io.ReadAll(res.Body)
			res.Body.Close()
			_ = fc.WriteFrame(TunnelFrame{
				Type:    "resp",
				ID:      f.ID,
				Status:  res.StatusCode,
				Headers: res.Header,
				Body:    rb,
			})
		}(frame)
	}
}
