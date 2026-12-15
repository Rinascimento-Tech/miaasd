package cloud

import (
	"archive/zip"
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/baldarn/miaasd/internal/api"
	"github.com/baldarn/miaasd/internal/db"
	"github.com/baldarn/miaasd/internal/storage"
)

var validSlugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,38}[a-z0-9]$`)

const DefaultSaaSTrialDays = 30

// TenantRecord tracks SaaS subscription & trial metadata per club (persisted in tenants.json).
type TenantRecord struct {
	Slug           string    `json:"slug"`
	ClubName       string    `json:"club_name"`
	OwnerEmail     string    `json:"owner_email"`
	Plan           string    `json:"plan"` // saas_trial | saas_monthly | saas_yearly
	CreatedAt      time.Time `json:"created_at"`
	TrialExpiresAt time.Time `json:"trial_expires_at"`
	PaidUntil      time.Time `json:"paid_until,omitempty"`
	Suspended      bool      `json:"suspended,omitempty"`
}

func (tr TenantRecord) EffectiveStatus(now time.Time) string {
	if tr.Suspended {
		return "suspended"
	}
	if !tr.PaidUntil.IsZero() && now.Before(tr.PaidUntil) {
		return "active"
	}
	if tr.TrialExpiresAt.IsZero() || now.Before(tr.TrialExpiresAt) {
		return "trial"
	}
	return "expired"
}

// TenantManager routes <slug>.<baseDomain> requests to isolated per-club SQLite databases (MIAASD_MODE=cloud).
type TenantManager struct {
	BaseDir       string
	BaseDomain    string
	SPAHandler    http.Handler
	AdminToken    string
	WebhookSecret string

	mu         sync.RWMutex
	tenants    map[string]*tenantHandle
	records    map[string]TenantRecord
	signupMu   sync.Mutex
	signupHits map[string][]time.Time
}

type tenantHandle struct {
	conn    *sql.DB
	handler http.Handler
}

func NewTenantManager(baseDir, baseDomain, adminToken string, spaHandler http.Handler) (*TenantManager, error) {
	if err := os.MkdirAll(filepath.Join(baseDir, "tenants"), 0o755); err != nil {
		return nil, err
	}
	tm := &TenantManager{
		BaseDir:       baseDir,
		BaseDomain:    strings.ToLower(strings.TrimSpace(baseDomain)),
		SPAHandler:    spaHandler,
		AdminToken:    adminToken,
		WebhookSecret: os.Getenv("CLOUD_WEBHOOK_SECRET"),
		tenants:       map[string]*tenantHandle{},
		records:       map[string]TenantRecord{},
		signupHits:    map[string][]time.Time{},
	}
	tm.loadRecords()
	return tm, nil
}

func (tm *TenantManager) recordsPath() string {
	return filepath.Join(tm.BaseDir, "tenants.json")
}

func (tm *TenantManager) loadRecords() {
	b, err := os.ReadFile(tm.recordsPath())
	if err != nil {
		return
	}
	var list []TenantRecord
	if json.Unmarshal(b, &list) == nil {
		for _, r := range list {
			tm.records[r.Slug] = r
		}
	}
}

func (tm *TenantManager) saveRecordsLocked() error {
	list := make([]TenantRecord, 0, len(tm.records))
	for _, r := range tm.records {
		list = append(list, r)
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	tmp := tm.recordsPath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, tm.recordsPath())
}

func (tm *TenantManager) tenantDir(slug string) string {
	return filepath.Join(tm.BaseDir, "tenants", slug)
}

func (tm *TenantManager) getOrOpen(slug string) (*tenantHandle, error) {
	if !validSlugRe.MatchString(slug) {
		return nil, fmt.Errorf("invalid tenant slug %q", slug)
	}
	tm.mu.RLock()
	if h, ok := tm.tenants[slug]; ok {
		tm.mu.RUnlock()
		return h, nil
	}
	tm.mu.RUnlock()

	tm.mu.Lock()
	defer tm.mu.Unlock()
	if h, ok := tm.tenants[slug]; ok {
		return h, nil
	}

	dir := tm.tenantDir(slug)
	dbPath := filepath.Join(dir, "miaasd.db")
	conn, err := db.Open(dbPath)
	if err != nil {
		return nil, err
	}
	cfg := storage.ConfigFromEnv(filepath.Join(dir, "uploads"))
	if cfg.Driver == "s3" {
		cfg.S3Prefix = strings.Trim(cfg.S3Prefix+"/"+slug, "/")
	}
	st, err := storage.New(cfg)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	srv := api.NewServer(conn, dbPath, st)
	th := &tenantHandle{
		conn:    conn,
		handler: srv.Routes(tm.SPAHandler),
	}
	tm.tenants[slug] = th
	if _, exists := tm.records[slug]; !exists {
		now := time.Now().UTC()
		tm.records[slug] = TenantRecord{
			Slug:           slug,
			Plan:           "saas_trial",
			CreatedAt:      now,
			TrialExpiresAt: now.AddDate(0, 0, DefaultSaaSTrialDays),
		}
		_ = tm.saveRecordsLocked()
	}
	return th, nil
}

// ImportBackup replaces a tenant's SQLite database (and optional uploads/) from a local .db or .zip backup.
func (tm *TenantManager) ImportBackup(slug string, filename string, data []byte) error {
	if !validSlugRe.MatchString(slug) {
		return fmt.Errorf("slug non valido")
	}
	dir := tm.tenantDir(slug)
	if err := os.MkdirAll(filepath.Join(dir, "uploads"), 0o755); err != nil {
		return err
	}

	tm.mu.Lock()
	if old, ok := tm.tenants[slug]; ok {
		_ = old.conn.Close()
		delete(tm.tenants, slug)
	}
	tm.mu.Unlock()

	dbPath := filepath.Join(dir, "miaasd.db")
	sqliteMagic := []byte("SQLite format 3\x00")

	if strings.HasSuffix(strings.ToLower(filename), ".zip") || (len(data) >= 4 && data[0] == 'P' && data[1] == 'K') {
		const maxEntryBytes = 128 << 20
		const maxTotalBytes = 256 << 20
		var totalRead int64
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return fmt.Errorf("archivio ZIP non valido: %w", err)
		}
		foundDB := false
		for _, f := range zr.File {
			if f.FileInfo().IsDir() {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				continue
			}
			b, err := io.ReadAll(io.LimitReader(rc, maxEntryBytes+1))
			rc.Close()
			if err != nil {
				continue
			}
			if len(b) > maxEntryBytes {
				return fmt.Errorf("file troppo grande nello ZIP: %s", f.Name)
			}
			totalRead += int64(len(b))
			if totalRead > maxTotalBytes {
				return fmt.Errorf("dimensione totale estratta dallo ZIP oltre il limite")
			}
			if f.Name == "miaasd.db" || strings.HasSuffix(f.Name, ".db") {
				if !bytes.HasPrefix(b, sqliteMagic) {
					return fmt.Errorf("file DB nello ZIP non è un database SQLite valido")
				}
				if err := os.WriteFile(dbPath, b, 0o644); err != nil {
					return err
				}
				foundDB = true
			} else if strings.HasPrefix(f.Name, "uploads/") {
				rel := strings.TrimPrefix(f.Name, "uploads/")
				clean := filepath.Clean(rel)
				if strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
					continue
				}
				dst := filepath.Join(dir, "uploads", clean)
				_ = os.MkdirAll(filepath.Dir(dst), 0o755)
				_ = os.WriteFile(dst, b, 0o644)
			}
		}
		if !foundDB {
			return fmt.Errorf("nessun file miaasd.db trovato nello ZIP")
		}
	} else {
		if !bytes.HasPrefix(data, sqliteMagic) {
			return fmt.Errorf("il file caricato non è un database SQLite valido")
		}
		if err := os.WriteFile(dbPath, data, 0o644); err != nil {
			return err
		}
	}

	_, err := tm.getOrOpen(slug)
	return err
}

func (tm *TenantManager) allowSignup(remoteAddr string) bool {
	ip := remoteAddr
	if h, _, err := net.SplitHostPort(remoteAddr); err == nil {
		ip = h
	}
	now := time.Now().UTC()
	cutoff := now.Add(-time.Hour)
	tm.signupMu.Lock()
	defer tm.signupMu.Unlock()
	kept := tm.signupHits[ip][:0]
	for _, ts := range tm.signupHits[ip] {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= 10 {
		tm.signupHits[ip] = kept
		return false
	}
	tm.signupHits[ip] = append(kept, now)
	return true
}

func (tm *TenantManager) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/healthz" {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"mode":"cloud"}`))
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/cloud/") {
		tm.handleControlPlane(w, r)
		return
	}

	host := strings.ToLower(r.Host)
	if idx := strings.Index(host, ":"); idx != -1 {
		host = host[:idx]
	}
	slug := ""
	if tm.BaseDomain != "" && strings.HasSuffix(host, "."+tm.BaseDomain) {
		slug = strings.TrimSuffix(host, "."+tm.BaseDomain)
	} else if s := r.Header.Get("X-MiaASD-Tenant"); s != "" {
		slug = strings.ToLower(strings.TrimSpace(s))
	}

	if slug == "" {
		// Root domain SaaS landing & self-service 30-day trial signup page
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprintf(w, saasSignupHTML, tm.BaseDomain)
		return
	}

	if !validSlugRe.MatchString(slug) {
		http.Error(w, "Tenant non valido", http.StatusNotFound)
		return
	}
	tm.mu.RLock()
	rec, hasRec := tm.records[slug]
	tm.mu.RUnlock()
	if !hasRec {
		if _, err := os.Stat(filepath.Join(tm.tenantDir(slug), "miaasd.db")); err != nil {
			http.Error(w, "Tenant non trovato", http.StatusNotFound)
			return
		}
	}

	th, err := tm.getOrOpen(slug)
	if err != nil {
		http.Error(w, "Tenant non valido o non disponibile", http.StatusNotFound)
		return
	}

	// Enforce subscription status while ALWAYS allowing backup download (zero lock-in!)
	if hasRec {
		st := rec.EffectiveStatus(time.Now().UTC())
		if (st == "expired" || st == "suspended") &&
			r.Method != http.MethodGet && r.URL.Path != "/api/login" && r.URL.Path != "/api/logout" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusPaymentRequired)
			_, _ = w.Write([]byte(`{"error":"Abbonamento Cloud scaduto o sospeso. Puoi comunque scaricare il backup completo dei tuoi dati in qualsiasi momento."}`))
			return
		}
	}

	th.handler.ServeHTTP(w, r)
}

func (tm *TenantManager) handleControlPlane(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	// Public self-service SaaS signup (30-day free trial, no credit card)
	if r.Method == http.MethodPost && r.URL.Path == "/api/cloud/signup" {
		if !tm.allowSignup(r.RemoteAddr) {
			http.Error(w, `{"error":"Troppe richieste, riprova più tardi"}`, http.StatusTooManyRequests)
			return
		}
		var req struct {
			Slug       string `json:"slug"`
			ClubName   string `json:"club_name"`
			OwnerEmail string `json:"owner_email"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 16384)).Decode(&req); err != nil {
			http.Error(w, `{"error":"invalid json"}`, http.StatusBadRequest)
			return
		}
		slug := strings.ToLower(strings.TrimSpace(req.Slug))
		if !validSlugRe.MatchString(slug) {
			http.Error(w, `{"error":"Sottodominio non valido (usa 3-40 caratteri: lettere minuscole, numeri e trattini)"}`, http.StatusBadRequest)
			return
		}
		now := time.Now().UTC()
		rec := TenantRecord{
			Slug:           slug,
			ClubName:       strings.TrimSpace(req.ClubName),
			OwnerEmail:     strings.ToLower(strings.TrimSpace(req.OwnerEmail)),
			Plan:           "saas_trial",
			CreatedAt:      now,
			TrialExpiresAt: now.AddDate(0, 0, DefaultSaaSTrialDays),
		}
		tm.mu.Lock()
		if _, exists := tm.records[slug]; exists {
			tm.mu.Unlock()
			http.Error(w, `{"error":"Questo sottodominio è già in uso"}`, http.StatusConflict)
			return
		}
		tm.records[slug] = rec
		_ = tm.saveRecordsLocked()
		tm.mu.Unlock()

		if _, err := tm.getOrOpen(slug); err != nil {
			tm.mu.Lock()
			delete(tm.records, slug)
			_ = tm.saveRecordsLocked()
			tm.mu.Unlock()
			http.Error(w, fmt.Sprintf(`{"error":%q}`, err.Error()), http.StatusBadRequest)
			return
		}

		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"slug":             slug,
			"url":              fmt.Sprintf("https://%s.%s", slug, tm.BaseDomain),
			"status":           "trial",
			"trial_expires_at": rec.TrialExpiresAt.Format(time.RFC3339),
		})
		return
	}

	// Billing webhook (HMAC-SHA256 signed, same format as miaasd-relay)
	if r.Method == http.MethodPost && r.URL.Path == "/api/cloud/billing/webhook" {
		if strings.TrimSpace(tm.WebhookSecret) == "" {
			http.Error(w, `{"error":"webhook secret not configured"}`, http.StatusServiceUnavailable)
			return
		}
		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		mac := hmac.New(sha256.New, []byte(tm.WebhookSecret))
		mac.Write(body)
		expected := hex.EncodeToString(mac.Sum(nil))
		got := strings.TrimPrefix(r.Header.Get("X-Cloud-Signature"), "sha256=")
		if got == "" {
			got = strings.TrimPrefix(r.Header.Get("X-Relay-Signature"), "sha256=")
		}
		if !hmac.Equal([]byte(expected), []byte(got)) {
			http.Error(w, `{"error":"invalid signature"}`, http.StatusUnauthorized)
			return
		}
		var payload struct {
			Slug   string `json:"slug"`
			Action string `json:"action"` // activate | renew | suspend | unsuspend
			Plan   string `json:"plan"`
			Days   int    `json:"days"`
		}
		if err := json.Unmarshal(body, &payload); err != nil {
			http.Error(w, `{"error":"invalid json"}`, http.StatusBadRequest)
			return
		}
		tm.mu.Lock()
		rec, ok := tm.records[payload.Slug]
		if !ok {
			tm.mu.Unlock()
			http.Error(w, `{"error":"tenant not found"}`, http.StatusNotFound)
			return
		}
		now := time.Now().UTC()
		switch payload.Action {
		case "activate", "renew":
			if payload.Days <= 0 {
				payload.Days = 30
			}
			base := now
			if rec.PaidUntil.After(base) {
				base = rec.PaidUntil
			}
			rec.PaidUntil = base.AddDate(0, 0, payload.Days)
			if payload.Plan != "" {
				rec.Plan = payload.Plan
			}
			rec.Suspended = false
		case "suspend":
			rec.Suspended = true
		case "unsuspend":
			rec.Suspended = false
		default:
			tm.mu.Unlock()
			http.Error(w, `{"error":"unknown action"}`, http.StatusBadRequest)
			return
		}
		tm.records[payload.Slug] = rec
		_ = tm.saveRecordsLocked()
		tm.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "status": rec.EffectiveStatus(now)})
		return
	}

	// Admin-authenticated control plane endpoints (fail-closed)
	if strings.TrimSpace(tm.AdminToken) == "" {
		http.Error(w, `{"error":"admin token not configured"}`, http.StatusServiceUnavailable)
		return
	}
	wantAuth := "Bearer " + tm.AdminToken
	gotAuth := r.Header.Get("Authorization")
	if len(gotAuth) != len(wantAuth) || subtle.ConstantTimeCompare([]byte(gotAuth), []byte(wantAuth)) != 1 {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/api/cloud/tenants":
		var req struct {
			Slug string `json:"slug"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"error":"invalid json"}`, http.StatusBadRequest)
			return
		}
		slug := strings.ToLower(strings.TrimSpace(req.Slug))
		if _, err := tm.getOrOpen(slug); err != nil {
			http.Error(w, fmt.Sprintf(`{"error":%q}`, err.Error()), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"slug": slug,
			"url":  fmt.Sprintf("https://%s.%s", slug, tm.BaseDomain),
		})

	case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/cloud/tenants/") && strings.HasSuffix(r.URL.Path, "/import-backup"):
		slug := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/cloud/tenants/"), "/import-backup")
		if err := r.ParseMultipartForm(64 << 20); err != nil {
			http.Error(w, `{"error":"invalid multipart upload"}`, http.StatusBadRequest)
			return
		}
		f, hdr, err := r.FormFile("file")
		if err != nil {
			http.Error(w, `{"error":"file field required"}`, http.StatusBadRequest)
			return
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, 64<<20))
		if err != nil {
			http.Error(w, `{"error":"read failed"}`, http.StatusBadRequest)
			return
		}
		if err := tm.ImportBackup(slug, hdr.Filename, data); err != nil {
			http.Error(w, fmt.Sprintf(`{"error":%q}`, err.Error()), http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{
			"status": "migrated",
			"slug":   slug,
			"url":    fmt.Sprintf("https://%s.%s", slug, tm.BaseDomain),
		})

	case r.Method == http.MethodPost && r.URL.Path == "/api/cloud/billing/checkout":
		var req struct {
			Slug string `json:"slug"`
			Plan string `json:"plan"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"slug":           req.Slug,
			"plan":           req.Plan,
			"stripe_enabled": os.Getenv("STRIPE_SECRET_KEY") != "",
			"checkout_url":   fmt.Sprintf("https://%s/billing/checkout?slug=%s&plan=%s", tm.BaseDomain, req.Slug, req.Plan),
		})

	default:
		http.NotFound(w, r)
	}
}

const saasSignupHTML = `<!doctype html>
<html lang="it"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>MiaASD Cloud — Crea la tua ASD in 30 secondi</title>
<style>body{font-family:system-ui,sans-serif;background:#f8fafc;color:#0f172a;display:flex;align-items:center;justify-content:center;min-height:100vh;margin:0;padding:16px}
.card{background:#fff;border:1px solid #e2e8f0;border-radius:16px;padding:32px;max-width:420px;width:100%%;box-shadow:0 1px 3px rgba(0,0,0,.05)}
h1{font-size:22px;margin:0 0 6px}p{font-size:14px;color:#475569;margin:0 0 20px}
input,button{width:100%%;box-sizing:border-box;padding:10px 12px;border-radius:8px;font-size:14px;margin-bottom:12px}
input{border:1px solid #cbd5e1}button{background:#059669;color:#fff;border:0;font-weight:600;cursor:pointer}
.msg{font-size:13px;padding:10px;border-radius:8px;display:none}</style></head>
<body><div class="card"><h1>MiaASD Cloud (SaaS)</h1>
<p>Prova gratuita 30 giorni senza carta di credito. Backup scaricabile in 1 click, zero lock-in.</p>
<form id="f"><input required id="club" placeholder="Nome della tua ASD/SSD">
<input required id="slug" placeholder="Sottodominio (es. volley-firenze)" pattern="[a-z0-9-]{3,40}">
<input required type="email" id="email" placeholder="Email segreteria">
<button type="submit">Crea spazio Cloud (.%s)</button></form>
<div id="msg" class="msg"></div></div>
<script>document.getElementById('f').onsubmit=async e=>{e.preventDefault();const m=document.getElementById('msg');
const r=await fetch('/api/cloud/signup',{method:'POST',headers:{'Content-Type':'application/json'},
body:JSON.stringify({club_name:club.value,slug:slug.value.toLowerCase(),owner_email:email.value})});
const d=await r.json();m.style.display='block';
if(r.ok){m.style.background='#ecfdf5';m.style.color='#065f46';m.innerHTML='Pronto! Apri <a href="'+d.url+'">'+d.url+'</a>';}
else{m.style.background='#fef2f2';m.style.color='#991b1b';m.textContent=d.error||'Errore';}}</script></body></html>`
