package cloud

import (
	"archive/zip"
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Rinascimento-Tech/miaasd/internal/api"
	"github.com/Rinascimento-Tech/miaasd/internal/auth"
	"github.com/Rinascimento-Tech/miaasd/internal/db"
	"github.com/Rinascimento-Tech/miaasd/internal/storage"
)

var validSlugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,38}[a-z0-9]$`)

var reservedSlugs = map[string]bool{
	"www": true, "relay": true, "admin": true, "api": true, "app": true,
	"mail": true, "smtp": true, "pop": true, "imap": true, "ftp": true,
	"cdn": true, "static": true, "assets": true, "docs": true, "help": true,
	"support": true, "status": true, "billing": true, "checkout": true,
	"stripe": true, "auth": true, "login": true, "signup": true, "cloud": true,
	"staging": true, "dev": true, "ns1": true, "ns2": true, "mx": true,
}

func isValidSignupSlug(slug string) bool {
	return validSlugRe.MatchString(slug) && !reservedSlugs[slug]
}

const (
	DefaultSaaSTrialDays        = 30
	DefaultPoWDifficulty        = 16
	MaxSignupsPerIPPerHour      = 3
	MaxSignupsGlobalPerDay      = 20
	MaxAdminLoginAttemptsPer15m = 10
	adminSessionCookieName      = "miaasd_cloud_admin"
	adminSessionTTL             = 7 * 24 * time.Hour
)

const (
	ApprovalPending  = "pending"
	ApprovalApproved = "approved"
	ApprovalRejected = "rejected"
)

// TenantRecord tracks SaaS subscription, approval, & trial metadata per club (persisted in tenants.json).
type TenantRecord struct {
	Slug                 string    `json:"slug"`
	ClubName             string    `json:"club_name"`
	OwnerName            string    `json:"owner_name,omitempty"`
	OwnerEmail           string    `json:"owner_email"`
	Notes                string    `json:"notes,omitempty"`
	ApprovalStatus       string    `json:"approval_status,omitempty"` // "" or "approved" | "pending" | "rejected"
	ApprovedAt           time.Time `json:"approved_at,omitempty"`
	RejectedAt           time.Time `json:"rejected_at,omitempty"`
	RejectionReason      string    `json:"rejection_reason,omitempty"`
	AcceptedTermsAt      time.Time `json:"accepted_terms_at,omitempty"`
	Plan                 string    `json:"plan"` // saas_trial | saas_monthly | saas_yearly
	CreatedAt            time.Time `json:"created_at"`
	TrialExpiresAt       time.Time `json:"trial_expires_at"`
	PaidUntil            time.Time `json:"paid_until,omitempty"`
	Suspended            bool      `json:"suspended,omitempty"`
	StripeCustomerID     string    `json:"stripe_customer_id,omitempty"`
	StripeSubscriptionID string    `json:"stripe_subscription_id,omitempty"`
	BillingStatus        string      `json:"billing_status,omitempty"`
	CancelAtPeriodEnd    bool        `json:"cancel_at_period_end,omitempty"`
	LastStripeEventID    string      `json:"last_stripe_event_id,omitempty"`
	Quotas               QuotaLimits `json:"quotas,omitempty"`
	UsageMonth           string      `json:"usage_month,omitempty"`
	MonthlyRelayRequests int64       `json:"monthly_relay_requests,omitempty"`
	MonthlyRelayBytes    int64       `json:"monthly_relay_bytes,omitempty"`
	LastBackupAt         time.Time   `json:"last_backup_at,omitempty"`
	LastBackupSizeBytes  int64       `json:"last_backup_size_bytes,omitempty"`
	LastBackupKey        string      `json:"last_backup_key,omitempty"`
	LastBackupError      string      `json:"last_backup_error,omitempty"`
	BackupCount          int         `json:"backup_count,omitempty"`
}

// IsApproved reports whether the tenant has been approved (empty ApprovalStatus is treated as approved for backward compatibility).
func (tr TenantRecord) IsApproved() bool {
	return tr.ApprovalStatus == "" || tr.ApprovalStatus == ApprovalApproved
}

func (tr TenantRecord) EffectiveStatus(now time.Time) string {
	if tr.ApprovalStatus == ApprovalPending {
		return ApprovalPending
	}
	if tr.ApprovalStatus == ApprovalRejected {
		return ApprovalRejected
	}
	if tr.Suspended {
		return "suspended"
	}
	if !tr.PaidUntil.IsZero() && now.Before(tr.PaidUntil) {
		return "active"
	}
	if !tr.TrialExpiresAt.IsZero() && now.Before(tr.TrialExpiresAt) {
		return "trial"
	}
	return "expired"
}

func (tr TenantRecord) DaysRemaining(now time.Time) int {
	until := tr.TrialExpiresAt
	if !tr.PaidUntil.IsZero() && tr.PaidUntil.After(until) {
		until = tr.PaidUntil
	}
	if until.IsZero() || !now.Before(until) {
		return 0
	}
	d := until.Sub(now)
	days := int(d.Hours() / 24)
	if d%(24*time.Hour) > 0 {
		days++
	}
	return days
}

// TenantManager routes <slug>.<baseDomain> requests to isolated per-club SQLite databases (MIAASD_MODE=cloud).
type TenantManager struct {
	BaseDir       string
	BaseDomain    string
	SPAHandler    http.Handler
	AdminToken    string
	WebhookSecret string
	Stripe        StripeConfig
	Mailer        CloudMailer
	Quotas        QuotaConfig
	UnitCosts     UnitCostConfig
	Backup        BackupConfig
	BackupStore   storage.Store
	PowDifficulty int

	mu                    sync.RWMutex
	tenants               map[string]*tenantHandle
	records               map[string]TenantRecord
	processedStripeEvents map[string]time.Time
	lastGlobalBackupAt    time.Time
	signupMu              sync.Mutex
	signupHits       map[string][]time.Time
	adminLoginHits   map[string][]time.Time
	globalSignupHits []time.Time
	powSecret        []byte
	powUsed          map[string]time.Time
}

type tenantHandle struct {
	conn     *sql.DB
	handler  http.Handler
	lastUsed time.Time
	inFlight int
}

func NewTenantManager(baseDir, baseDomain, adminToken string, spaHandler http.Handler) (*TenantManager, error) {
	if err := os.MkdirAll(filepath.Join(baseDir, "tenants"), 0o755); err != nil {
		return nil, err
	}
	powSecret := make([]byte, 32)
	if _, err := rand.Read(powSecret); err != nil {
		return nil, err
	}
	backupCfg, backupStore, backupErr := BackupStoreFromEnv()
	if backupErr != nil {
		log.Printf("cloud backup store init warning: %v", backupErr)
	}
	tm := &TenantManager{
		BaseDir:               baseDir,
		BaseDomain:            strings.ToLower(strings.TrimSpace(baseDomain)),
		SPAHandler:            spaHandler,
		AdminToken:            adminToken,
		WebhookSecret:         os.Getenv("CLOUD_WEBHOOK_SECRET"),
		Stripe:                StripeConfigFromEnv(),
		Mailer:                CloudMailerFromEnv(),
		Quotas:                QuotaConfigFromEnv(),
		UnitCosts:             UnitCostConfigFromEnv(),
		Backup:                backupCfg,
		BackupStore:           backupStore,
		PowDifficulty:         DefaultPoWDifficulty,
		tenants:               map[string]*tenantHandle{},
		records:               map[string]TenantRecord{},
		processedStripeEvents: map[string]time.Time{},
		signupHits:            map[string][]time.Time{},
		adminLoginHits:        map[string][]time.Time{},
		powSecret:             powSecret,
		powUsed:               map[string]time.Time{},
	}
	tm.loadRecords()
	return tm, nil
}

// EvictIdle closes SQLite pools for tenants unused for longer than maxIdle and with no in-flight requests.
func (tm *TenantManager) EvictIdle(maxIdle time.Duration) int {
	cutoff := time.Now().UTC().Add(-maxIdle)
	tm.mu.Lock()
	defer tm.mu.Unlock()
	evicted := 0
	for slug, th := range tm.tenants {
		if th.inFlight == 0 && th.lastUsed.Before(cutoff) {
			_ = th.conn.Close()
			delete(tm.tenants, slug)
			evicted++
		}
	}
	return evicted
}

// StartEvictor runs periodic idle-tenant eviction until stopCh is closed.
func (tm *TenantManager) StartEvictor(stopCh <-chan struct{}, interval, maxIdle time.Duration) {
	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-stopCh:
				return
			case <-t.C:
				tm.EvictIdle(maxIdle)
			}
		}
	}()
}

// Close shuts down all open tenant SQLite pools cleanly.
func (tm *TenantManager) Close() {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	_ = tm.saveRecordsLocked()
	for slug, th := range tm.tenants {
		_ = th.conn.Close()
		delete(tm.tenants, slug)
	}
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
	tm.mu.Lock()
	if h, ok := tm.tenants[slug]; ok {
		h.lastUsed = time.Now().UTC()
		tm.mu.Unlock()
		return h, nil
	}
	defer tm.mu.Unlock()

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
	srv.QuotaProvider = func() api.TenantQuota {
		now := time.Now().UTC()
		tm.mu.RLock()
		rec := tm.records[slug]
		tm.mu.RUnlock()
		lim := tm.EffectiveQuotas(rec, now)
		return api.TenantQuota{
			StorageBytes:  lim.StorageBytes,
			MonthlyEmails: lim.MonthlyEmails,
		}
	}
	th := &tenantHandle{
		conn:     conn,
		handler:  srv.Routes(tm.SPAHandler),
		lastUsed: time.Now().UTC(),
	}
	tm.tenants[slug] = th
	if _, exists := tm.records[slug]; !exists {
		now := time.Now().UTC()
		tm.records[slug] = TenantRecord{
			Slug:           slug,
			ApprovalStatus: ApprovalApproved,
			ApprovedAt:     now,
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

func clientIPFromRequest(r *http.Request) string {
	// Behind Caddy, the real client IP is appended as the rightmost entry in X-Forwarded-For.
	// Reading the rightmost entry prevents clients from spoofing the leftmost entry.
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		parts := strings.Split(xff, ",")
		for i := len(parts) - 1; i >= 0; i-- {
			if ip := strings.TrimSpace(parts[i]); ip != "" {
				return ip
			}
		}
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		return xri
	}
	if h, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return h
	}
	return r.RemoteAddr
}

type powChallenge struct {
	Salt       string `json:"salt"`
	Expires    int64  `json:"expires"`
	Difficulty int    `json:"difficulty"`
	Sig        string `json:"sig"`
}

type powSubmission struct {
	Salt       string `json:"salt"`
	Expires    int64  `json:"expires"`
	Difficulty int    `json:"difficulty"`
	Sig        string `json:"sig"`
	Nonce      uint64 `json:"nonce"`
}

func (tm *TenantManager) signPoW(salt string, expires int64, difficulty int) string {
	mac := hmac.New(sha256.New, tm.powSecret)
	mac.Write([]byte(fmt.Sprintf("%s|%d|%d", salt, expires, difficulty)))
	return hex.EncodeToString(mac.Sum(nil))
}

func (tm *TenantManager) issuePoWChallenge() (powChallenge, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return powChallenge{}, err
	}
	diff := tm.PowDifficulty
	if diff <= 0 {
		diff = DefaultPoWDifficulty
	}
	salt := hex.EncodeToString(raw)
	exp := time.Now().UTC().Add(5 * time.Minute).Unix()
	return powChallenge{
		Salt:       salt,
		Expires:    exp,
		Difficulty: diff,
		Sig:        tm.signPoW(salt, exp, diff),
	}, nil
}

func hasLeadingZeroBits(sum [32]byte, bits int) bool {
	fullBytes := bits / 8
	remBits := bits % 8
	for i := 0; i < fullBytes; i++ {
		if sum[i] != 0 {
			return false
		}
	}
	if remBits > 0 {
		mask := byte(0xff << (8 - remBits))
		if sum[fullBytes]&mask != 0 {
			return false
		}
	}
	return true
}

func (tm *TenantManager) verifyPoWChallenge(sub powSubmission) error {
	now := time.Now().UTC()
	if sub.Salt == "" || sub.Sig == "" {
		return fmt.Errorf("Verifica anti-bot mancante, ricarica la pagina e riprova")
	}
	if sub.Expires < now.Unix() || sub.Expires > now.Add(10*time.Minute).Unix() {
		return fmt.Errorf("Verifica anti-bot scaduta, riprova")
	}
	minDiff := tm.PowDifficulty
	if minDiff <= 0 {
		minDiff = DefaultPoWDifficulty
	}
	if sub.Difficulty < minDiff || sub.Difficulty > 32 {
		return fmt.Errorf("Verifica anti-bot non valida")
	}
	expectedSig := tm.signPoW(sub.Salt, sub.Expires, sub.Difficulty)
	if !hmac.Equal([]byte(sub.Sig), []byte(expectedSig)) {
		return fmt.Errorf("Verifica anti-bot non valida")
	}
	sum := sha256.Sum256([]byte(sub.Salt + ":" + strconv.FormatUint(sub.Nonce, 10)))
	if !hasLeadingZeroBits(sum, sub.Difficulty) {
		return fmt.Errorf("Verifica anti-bot fallita, riprova")
	}

	tm.signupMu.Lock()
	defer tm.signupMu.Unlock()
	if len(tm.powUsed) > 5000 {
		for k, exp := range tm.powUsed {
			if now.After(exp) {
				delete(tm.powUsed, k)
			}
		}
	}
	if _, used := tm.powUsed[sub.Salt]; used {
		return fmt.Errorf("Verifica anti-bot già utilizzata, riprova")
	}
	tm.powUsed[sub.Salt] = time.Unix(sub.Expires, 0).UTC()
	return nil
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

func (tm *TenantManager) allowSignup(r *http.Request) bool {
	ip := clientIPFromRequest(r)
	now := time.Now().UTC()
	cutoff := now.Add(-time.Hour)
	dayCutoff := now.Add(-24 * time.Hour)
	tm.signupMu.Lock()
	defer tm.signupMu.Unlock()

	keptGlobal := tm.globalSignupHits[:0]
	for _, ts := range tm.globalSignupHits {
		if ts.After(dayCutoff) {
			keptGlobal = append(keptGlobal, ts)
		}
	}
	tm.globalSignupHits = keptGlobal
	if len(keptGlobal) >= MaxSignupsGlobalPerDay {
		return false
	}

	if len(tm.signupHits) > 5000 {
		for k, hits := range tm.signupHits {
			kept := hits[:0]
			for _, ts := range hits {
				if ts.After(cutoff) {
					kept = append(kept, ts)
				}
			}
			if len(kept) == 0 {
				delete(tm.signupHits, k)
			} else {
				tm.signupHits[k] = kept
			}
		}
	}
	kept := tm.signupHits[ip][:0]
	for _, ts := range tm.signupHits[ip] {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= MaxSignupsPerIPPerHour {
		tm.signupHits[ip] = kept
		return false
	}
	tm.signupHits[ip] = append(kept, now)
	return true
}

func (tm *TenantManager) recordGlobalSignup() bool {
	now := time.Now().UTC()
	dayCutoff := now.Add(-24 * time.Hour)
	tm.signupMu.Lock()
	defer tm.signupMu.Unlock()
	keptGlobal := tm.globalSignupHits[:0]
	for _, ts := range tm.globalSignupHits {
		if ts.After(dayCutoff) {
			keptGlobal = append(keptGlobal, ts)
		}
	}
	if len(keptGlobal) >= MaxSignupsGlobalPerDay {
		tm.globalSignupHits = keptGlobal
		return false
	}
	tm.globalSignupHits = append(keptGlobal, now)
	return true
}

func (tm *TenantManager) acquireTenant(slug string) (*tenantHandle, func(), error) {
	th, err := tm.getOrOpen(slug)
	if err != nil {
		return nil, nil, err
	}
	tm.mu.Lock()
	th.inFlight++
	th.lastUsed = time.Now().UTC()
	tm.mu.Unlock()
	release := func() {
		tm.mu.Lock()
		th.inFlight--
		th.lastUsed = time.Now().UTC()
		tm.mu.Unlock()
	}
	return th, release, nil
}
func (tm *TenantManager) tenantExists(slug string) bool {
	if !validSlugRe.MatchString(slug) || slug == "www" || slug == "relay" {
		return false
	}
	tm.mu.RLock()
	rec, ok := tm.records[slug]
	tm.mu.RUnlock()
	if ok {
		return rec.IsApproved()
	}
	_, err := os.Stat(filepath.Join(tm.tenantDir(slug), "miaasd.db"))
	return err == nil
}

func (tm *TenantManager) extractTenantSlug(r *http.Request) string {
	host := strings.ToLower(r.Host)
	if idx := strings.Index(host, ":"); idx != -1 {
		host = host[:idx]
	}
	if tm.BaseDomain != "" && strings.HasSuffix(host, "."+tm.BaseDomain) {
		return strings.TrimSuffix(host, "."+tm.BaseDomain)
	}
	if s := r.Header.Get("X-MiaASD-Tenant"); s != "" {
		return strings.ToLower(strings.TrimSpace(s))
	}
	return ""
}

func (tm *TenantManager) handleTenantCloudEndpoints(w http.ResponseWriter, r *http.Request, slug string, th *tenantHandle) bool {
	if r.URL.Path != "/api/cloud/subscription" && r.URL.Path != "/api/cloud/billing/checkout" && r.URL.Path != "/api/cloud/billing/portal" {
		return false
	}
	w.Header().Set("Content-Type", "application/json")
	cookie, err := r.Cookie(auth.SessionCookieName)
	if err != nil {
		http.Error(w, `{"error":"Autenticazione richiesta"}`, http.StatusUnauthorized)
		return true
	}
	principal, err := auth.LookupSession(th.conn, cookie.Value)
	if err != nil {
		http.Error(w, `{"error":"Sessione scaduta o non valida"}`, http.StatusUnauthorized)
		return true
	}

	tm.mu.RLock()
	rec := tm.records[slug]
	tm.mu.RUnlock()
	now := time.Now().UTC()

	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/api/cloud/subscription":
		lim := tm.EffectiveQuotas(rec, now)
		usage := tm.collectTenantUsage(slug, now)
		relayReqs := rec.MonthlyRelayRequests
		relayBytes := rec.MonthlyRelayBytes
		if rec.UsageMonth != now.Format("2006-01") {
			relayReqs = 0
			relayBytes = 0
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"mode":                 "cloud",
			"slug":                 slug,
			"plan":                 rec.Plan,
			"status":               rec.EffectiveStatus(now),
			"billing_status":       rec.BillingStatus,
			"cancel_at_period_end": rec.CancelAtPeriodEnd,
			"days_remaining":       rec.DaysRemaining(now),
			"trial_expires_at":     rec.TrialExpiresAt.Format(time.RFC3339),
			"paid_until":           rec.PaidUntil.Format(time.RFC3339),
			"stripe_enabled":       tm.Stripe.Enabled(),
			"has_customer":         rec.StripeCustomerID != "",
			"pricing":              tm.Stripe.PricingInfo(),
			"quotas": map[string]any{
				"storage_bytes":          lim.StorageBytes,
				"monthly_emails":         lim.MonthlyEmails,
				"monthly_relay_requests": lim.MonthlyRelayRequests,
				"monthly_relay_bytes":    lim.MonthlyRelayBytes,
			},
			"usage": map[string]any{
				"storage_bytes":          usage.TotalStorageBytes,
				"monthly_emails_sent":    usage.MonthlyEmailsSent,
				"monthly_relay_requests": relayReqs,
				"monthly_relay_bytes":    relayBytes,
			},
		})
		return true

	case r.Method == http.MethodPost && r.URL.Path == "/api/cloud/billing/checkout":
		if principal.Role != "admin" {
			http.Error(w, `{"error":"Solo l'amministratore può attivare l'abbonamento"}`, http.StatusForbidden)
			return true
		}
		var req struct {
			Plan string `json:"plan"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req)
		checkoutURL, sessionID, err := tm.createStripeCheckoutSession(rec, req.Plan)
		if err != nil {
			http.Error(w, fmt.Sprintf(`{"error":%q}`, err.Error()), http.StatusBadRequest)
			return true
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"checkout_url": checkoutURL,
			"session_id":   sessionID,
		})
		return true

	case r.Method == http.MethodPost && r.URL.Path == "/api/cloud/billing/portal":
		if principal.Role != "admin" {
			http.Error(w, `{"error":"Solo l'amministratore può gestire la fatturazione"}`, http.StatusForbidden)
			return true
		}
		portalURL, err := tm.createStripePortalSession(rec)
		if err != nil {
			http.Error(w, fmt.Sprintf(`{"error":%q}`, err.Error()), http.StatusBadRequest)
			return true
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"portal_url": portalURL})
		return true
	default:
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		return true
	}
}

func (tm *TenantManager) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/healthz" {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"mode":"cloud"}`))
		return
	}
	// Caddy on-demand TLS check: approves root domain, relay subdomain, and existing tenants
	if r.Method == http.MethodGet && r.URL.Path == "/api/cloud/tls-ask" {
		dom := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("domain")))
		if dom == tm.BaseDomain || dom == "www."+tm.BaseDomain || dom == "relay."+tm.BaseDomain {
			w.WriteHeader(http.StatusOK)
			return
		}
		if tm.BaseDomain != "" && strings.HasSuffix(dom, ".relay."+tm.BaseDomain) {
			relaySlug := strings.TrimSuffix(dom, ".relay."+tm.BaseDomain)
			if validSlugRe.MatchString(relaySlug) {
				w.WriteHeader(http.StatusOK)
				return
			}
		}
		if tm.BaseDomain != "" && strings.HasSuffix(dom, "."+tm.BaseDomain) {
			slug := strings.TrimSuffix(dom, "."+tm.BaseDomain)
			if tm.tenantExists(slug) {
				w.WriteHeader(http.StatusOK)
				return
			}
		}
		http.NotFound(w, r)
		return
	}

	// Public Cloud pricing metadata (available on both root domain and tenant subdomains)
	if r.Method == http.MethodGet && r.URL.Path == "/api/cloud/pricing" {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(tm.Stripe.PricingInfo())
		return
	}

	slug := tm.extractTenantSlug(r)

	// Control plane endpoints on root domain (or admin token)
	if strings.HasPrefix(r.URL.Path, "/api/cloud/") {
		if slug != "" && (r.URL.Path == "/api/cloud/subscription" || r.URL.Path == "/api/cloud/billing/checkout" || r.URL.Path == "/api/cloud/billing/portal") && r.Header.Get("Authorization") == "" {
			if !tm.tenantExists(slug) {
				http.Error(w, `{"error":"Tenant non trovato"}`, http.StatusNotFound)
				return
			}
			th, release, err := tm.acquireTenant(slug)
			if err != nil {
				http.Error(w, `{"error":"Tenant non disponibile"}`, http.StatusNotFound)
				return
			}
			defer release()
			tm.handleTenantCloudEndpoints(w, r, slug, th)
			return
		}
		tm.handleControlPlane(w, r)
		return
	}

	if slug == "" {
		if r.URL.Path == "/guida" || strings.HasPrefix(r.URL.Path, "/guida/") || r.URL.Path == "/llms.txt" || r.URL.Path == "/llms-full.txt" {
			tm.handleDocs(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch r.URL.Path {
		case "/register":
			_, _ = io.WriteString(w, strings.ReplaceAll(saasRegisterHTML, "{{BASE_DOMAIN}}", html.EscapeString(tm.BaseDomain)))
		case "/admin":
			w.Header().Set("Cache-Control", "no-store")
			_, _ = io.WriteString(w, strings.ReplaceAll(saasAdminHTML, "{{BASE_DOMAIN}}", html.EscapeString(tm.BaseDomain)))
		case "/legal/tos":
			_, _ = io.WriteString(w, renderLegalPage("Termini di Servizio", tm.BaseDomain, "tos", legalTosBodyHTML))
		case "/legal/privacy":
			_, _ = io.WriteString(w, renderLegalPage("Informativa Privacy", tm.BaseDomain, "privacy", legalPrivacyBodyHTML))
		case "/legal/dpa":
			_, _ = io.WriteString(w, renderLegalPage("Accordo sul Trattamento Dati (DPA)", tm.BaseDomain, "dpa", legalDpaBodyHTML))
		default:
			_, _ = io.WriteString(w, tm.renderLandingHTML())
		}
		return
	}

	if !tm.tenantExists(slug) {
		http.Error(w, "Tenant non trovato", http.StatusNotFound)
		return
	}

	th, release, err := tm.acquireTenant(slug)
	if err != nil {
		http.Error(w, "Tenant non valido o non disponibile", http.StatusNotFound)
		return
	}
	defer release()

	// Enforce subscription status while ALWAYS allowing backup download (zero lock-in!)
	tm.mu.RLock()
	rec, hasRec := tm.records[slug]
	tm.mu.RUnlock()
	now := time.Now().UTC()
	if hasRec {
		st := rec.EffectiveStatus(now)
		if (st == "expired" || st == "suspended") &&
			r.Method != http.MethodGet && r.URL.Path != "/api/login" && r.URL.Path != "/api/logout" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusPaymentRequired)
			_, _ = w.Write([]byte(`{"error":"Abbonamento Cloud scaduto o sospeso. Attiva l'abbonamento o scarica il backup completo dei tuoi dati."}`))
			return
		}
		// Enforce per-tenant monthly relay/traffic quota while always allowing backup download & auth
		if r.URL.Path != "/api/club/backup" && r.URL.Path != "/api/backup" && r.URL.Path != "/api/login" && r.URL.Path != "/api/logout" {
			if allowed, _, _, _ := tm.checkTenantRelayQuota(slug, now); !allowed {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte(`{"error":"Quota mensile traffico/relay esaurita per questo spazio Cloud. Contatta l'amministratore o scarica il backup."}`))
				return
			}
		}
	}

	cw := &countingResponseWriter{ResponseWriter: w}
	th.handler.ServeHTTP(cw, r)
	reqBytes := r.ContentLength
	if reqBytes < 0 {
		reqBytes = 0
	}
	tm.recordTenantRelayUsage(slug, 1, reqBytes+cw.bytes, now)
}

func (tm *TenantManager) handleControlPlane(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	// Public anti-bot PoW challenge for self-service SaaS signup
	if r.Method == http.MethodGet && r.URL.Path == "/api/cloud/challenge" {
		ch, err := tm.issuePoWChallenge()
		if err != nil {
			http.Error(w, `{"error":"Impossibile generare la verifica anti-bot"}`, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(ch)
		return
	}

	// Public access request (pending admin approval before tenant provisioning)
	if r.Method == http.MethodPost && r.URL.Path == "/api/cloud/signup" {
		if !tm.allowSignup(r) {
			http.Error(w, `{"error":"Troppe richieste, riprova più tardi"}`, http.StatusTooManyRequests)
			return
		}
		var req struct {
			Slug          string        `json:"slug"`
			ClubName      string        `json:"club_name"`
			OwnerName     string        `json:"owner_name"`
			OwnerEmail    string        `json:"owner_email"`
			Notes         string        `json:"notes"`
			AcceptTos     bool          `json:"accept_tos"`
			AcceptPrivacy bool          `json:"accept_privacy"`
			AcceptDPA     bool          `json:"accept_dpa"`
			Website       string        `json:"website"`
			Challenge     powSubmission `json:"challenge"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 16384)).Decode(&req); err != nil {
			http.Error(w, `{"error":"invalid json"}`, http.StatusBadRequest)
			return
		}
		// Honeypot: hidden field must remain empty
		if strings.TrimSpace(req.Website) != "" {
			http.Error(w, `{"error":"Richiesta non valida"}`, http.StatusBadRequest)
			return
		}
		if err := tm.verifyPoWChallenge(req.Challenge); err != nil {
			http.Error(w, fmt.Sprintf(`{"error":%q}`, err.Error()), http.StatusBadRequest)
			return
		}
		if !tm.recordGlobalSignup() {
			http.Error(w, `{"error":"Troppe richieste oggi, riprova domani"}`, http.StatusTooManyRequests)
			return
		}
		if !req.AcceptTos || !req.AcceptPrivacy || !req.AcceptDPA {
			http.Error(w, `{"error":"Devi accettare i Termini di Servizio, l'Informativa Privacy e il DPA (trattamento dati)"}`, http.StatusBadRequest)
			return
		}
		clubName := strings.TrimSpace(req.ClubName)
		if len(clubName) < 2 || len(clubName) > 120 {
			http.Error(w, `{"error":"Inserisci il nome della società (2-120 caratteri)"}`, http.StatusBadRequest)
			return
		}
		ownerName := strings.TrimSpace(req.OwnerName)
		if len(ownerName) > 120 {
			http.Error(w, `{"error":"Il nome del referente è troppo lungo (max 120 caratteri)"}`, http.StatusBadRequest)
			return
		}
		ownerEmail := strings.ToLower(strings.TrimSpace(req.OwnerEmail))
		if !strings.Contains(ownerEmail, "@") || !strings.Contains(ownerEmail, ".") || len(ownerEmail) > 200 {
			http.Error(w, `{"error":"Inserisci un indirizzo email valido"}`, http.StatusBadRequest)
			return
		}
		notes := truncateRunes(strings.TrimSpace(req.Notes), 500)
		slug := strings.ToLower(strings.TrimSpace(req.Slug))
		if !isValidSignupSlug(slug) {
			http.Error(w, `{"error":"Sottodominio non valido o riservato (usa 3-40 caratteri: lettere minuscole, numeri e trattini)"}`, http.StatusBadRequest)
			return
		}
		now := time.Now().UTC()
		rec := TenantRecord{
			Slug:            slug,
			ClubName:        clubName,
			OwnerName:       ownerName,
			OwnerEmail:      ownerEmail,
			Notes:           notes,
			ApprovalStatus:  ApprovalPending,
			AcceptedTermsAt: now,
			Plan:            "saas_trial",
			CreatedAt:       now,
		}
		tm.mu.Lock()
		_, existsInMem := tm.records[slug]
		_, errDisk := os.Stat(filepath.Join(tm.tenantDir(slug), "miaasd.db"))
		if existsInMem || errDisk == nil {
			tm.mu.Unlock()
			http.Error(w, `{"error":"Questo sottodominio è già in uso o in attesa di approvazione"}`, http.StatusConflict)
			return
		}
		tm.records[slug] = rec
		if err := tm.saveRecordsLocked(); err != nil {
			delete(tm.records, slug)
			tm.mu.Unlock()
			http.Error(w, `{"error":"Impossibile salvare la richiesta, riprova più tardi"}`, http.StatusInternalServerError)
			return
		}
		tm.mu.Unlock()

		tm.Mailer.NotifyAdminNewRequest(rec, tm.BaseDomain)

		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"slug":    slug,
			"status":  ApprovalPending,
			"message": "Richiesta inviata! Un amministratore approverà il tuo spazio prima del primo accesso.",
		})
		return
	}

	// Admin cookie session login / logout
	if r.Method == http.MethodPost && r.URL.Path == "/api/cloud/admin/login" {
		if strings.TrimSpace(tm.AdminToken) == "" {
			http.Error(w, `{"error":"admin token not configured"}`, http.StatusServiceUnavailable)
			return
		}
		if !tm.allowAdminLogin(r) {
			http.Error(w, `{"error":"Troppi tentativi, riprova tra 15 minuti"}`, http.StatusTooManyRequests)
			return
		}
		var req struct {
			Token string `json:"token"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
			http.Error(w, `{"error":"invalid json"}`, http.StatusBadRequest)
			return
		}
		got := strings.TrimSpace(req.Token)
		if len(got) != len(tm.AdminToken) || subtle.ConstantTimeCompare([]byte(got), []byte(tm.AdminToken)) != 1 {
			http.Error(w, `{"error":"Token amministratore non valido"}`, http.StatusUnauthorized)
			return
		}
		tm.setAdminCookie(w, r)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
		return
	}
	if r.Method == http.MethodPost && r.URL.Path == "/api/cloud/admin/logout" {
		if !tm.checkAdminCSRF(r) {
			http.Error(w, `{"error":"CSRF check failed"}`, http.StatusForbidden)
			return
		}
		tm.clearAdminCookie(w, r)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
		return
	}

	// Native Stripe webhook (Stripe-Signature HMAC-SHA256)
	if r.Method == http.MethodPost && r.URL.Path == "/api/cloud/billing/stripe-webhook" {
		tm.handleStripeWebhook(w, r)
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

	// Admin-authenticated control plane endpoints (Bearer token or signed HttpOnly cookie, fail-closed)
	if strings.TrimSpace(tm.AdminToken) == "" {
		http.Error(w, `{"error":"admin token not configured"}`, http.StatusServiceUnavailable)
		return
	}
	usedBearer, authed := tm.authenticateAdmin(r)
	if !authed {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}
	if !usedBearer && r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
		if !tm.checkAdminCSRF(r) {
			http.Error(w, `{"error":"CSRF check failed"}`, http.StatusForbidden)
			return
		}
	}

	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/api/cloud/admin/me":
		_ = json.NewEncoder(w).Encode(map[string]any{"authenticated": true, "base_domain": tm.BaseDomain})

	case r.Method == http.MethodGet && r.URL.Path == "/api/cloud/admin/tenants":
		tm.handleAdminListTenants(w, r)

	case r.Method == http.MethodGet && r.URL.Path == "/api/cloud/admin/telemetry":
		_ = json.NewEncoder(w).Encode(tm.BuildTelemetryReport(time.Now().UTC()))

	case r.Method == http.MethodPost && r.URL.Path == "/api/cloud/admin/backups/run":
		if tm.BackupStore == nil {
			http.Error(w, `{"error":"Backup off-site non configurato (imposta CLOUD_BACKUP_S3_BUCKET o CLOUD_BACKUP_DIR)"}`, http.StatusServiceUnavailable)
			return
		}
		results := tm.BackupAllTenants(r.Context())
		okCount, errCount := 0, 0
		for _, res := range results {
			if res.Error != "" {
				errCount++
			} else {
				okCount++
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":      errCount == 0,
			"backed":  okCount,
			"errors":  errCount,
			"results": results,
		})

	case strings.HasPrefix(r.URL.Path, "/api/cloud/admin/tenants/"):
		tm.handleAdminTenantAction(w, r)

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
		// Ensure an existing pending/rejected record is promoted to approved when provisioned by admin
		tm.mu.Lock()
		if rec, ok := tm.records[slug]; ok && !rec.IsApproved() {
			now := time.Now().UTC()
			rec.ApprovalStatus = ApprovalApproved
			rec.ApprovedAt = now
			rec.RejectedAt = time.Time{}
			rec.RejectionReason = ""
			if rec.TrialExpiresAt.IsZero() {
				rec.TrialExpiresAt = now.AddDate(0, 0, DefaultSaaSTrialDays)
			}
			tm.records[slug] = rec
			_ = tm.saveRecordsLocked()
		}
		tm.mu.Unlock()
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
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
			http.Error(w, `{"error":"invalid json"}`, http.StatusBadRequest)
			return
		}
		slug := strings.ToLower(strings.TrimSpace(req.Slug))
		tm.mu.RLock()
		rec, ok := tm.records[slug]
		tm.mu.RUnlock()
		if !ok {
			http.Error(w, `{"error":"tenant not found"}`, http.StatusNotFound)
			return
		}
		checkoutURL, sessionID, err := tm.createStripeCheckoutSession(rec, req.Plan)
		if err != nil {
			http.Error(w, fmt.Sprintf(`{"error":%q}`, err.Error()), http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"slug":         slug,
			"plan":         req.Plan,
			"checkout_url": checkoutURL,
			"session_id":   sessionID,
		})

	default:
		http.NotFound(w, r)
	}
}

//go:embed landing.html
var saasLandingHTML string

//go:embed register.html
var saasRegisterHTML string

//go:embed admin.html
var saasAdminHTML string

func (tm *TenantManager) renderLandingHTML() string {
	p := tm.Stripe.PricingInfo()
	repl := strings.NewReplacer(
		"{{BASE_DOMAIN}}", html.EscapeString(tm.BaseDomain),
		"{{PRICE_MONTHLY}}", formatEuroCompactIT(p.MonthlyCents),
		"{{PRICE_YEARLY}}", formatEuroCompactIT(p.YearlyCents),
		"{{PRICE_YEARLY_MONTHLY}}", formatEuroCompactIT(p.YearlyMonthlyCents),
		"{{YEARLY_SAVINGS_PCT}}", strconv.Itoa(p.YearlySavingsPercent),
		"{{TRIAL_DAYS}}", strconv.Itoa(p.TrialDays),
	)
	return repl.Replace(saasLandingHTML)
}

func (tm *TenantManager) signAdminSession(exp int64) string {
	mac := hmac.New(sha256.New, []byte(tm.AdminToken))
	mac.Write([]byte(fmt.Sprintf("cloud-admin|%d", exp)))
	return hex.EncodeToString(mac.Sum(nil))
}

func (tm *TenantManager) authenticateAdmin(r *http.Request) (usedBearer bool, ok bool) {
	if strings.TrimSpace(tm.AdminToken) == "" {
		return false, false
	}
	wantAuth := "Bearer " + tm.AdminToken
	gotAuth := r.Header.Get("Authorization")
	if len(gotAuth) == len(wantAuth) && subtle.ConstantTimeCompare([]byte(gotAuth), []byte(wantAuth)) == 1 {
		return true, true
	}
	cookie, err := r.Cookie(adminSessionCookieName)
	if err != nil || cookie.Value == "" {
		return false, false
	}
	parts := strings.SplitN(cookie.Value, ".", 2)
	if len(parts) != 2 {
		return false, false
	}
	exp, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || time.Now().UTC().Unix() > exp {
		return false, false
	}
	expected := tm.signAdminSession(exp)
	return false, hmac.Equal([]byte(parts[1]), []byte(expected))
}

func (tm *TenantManager) checkAdminCSRF(r *http.Request) bool {
	// Require non-simple custom header (cannot be forged cross-origin without CORS preflight)
	if r.Header.Get("X-Requested-With") != "MiaASD-Admin" {
		return false
	}
	if sfs := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))); sfs != "" && sfs != "same-origin" && sfs != "none" {
		return false
	}
	if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" && r.Host != "" {
		allowedHTTP := "http://" + r.Host
		allowedHTTPS := "https://" + r.Host
		if !strings.EqualFold(origin, allowedHTTPS) && !strings.EqualFold(origin, allowedHTTP) {
			return false
		}
	}
	return true
}

func isSecureRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")
}

func (tm *TenantManager) setAdminCookie(w http.ResponseWriter, r *http.Request) {
	exp := time.Now().UTC().Add(adminSessionTTL).Unix()
	val := fmt.Sprintf("%d.%s", exp, tm.signAdminSession(exp))
	http.SetCookie(w, &http.Cookie{
		Name:     adminSessionCookieName,
		Value:    val,
		Path:     "/",
		HttpOnly: true,
		Secure:   isSecureRequest(r),
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(adminSessionTTL.Seconds()),
	})
}

func (tm *TenantManager) clearAdminCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     adminSessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   isSecureRequest(r),
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
	})
}

func (tm *TenantManager) allowAdminLogin(r *http.Request) bool {
	ip := clientIPFromRequest(r)
	now := time.Now().UTC()
	cutoff := now.Add(-15 * time.Minute)
	tm.signupMu.Lock()
	defer tm.signupMu.Unlock()
	if len(tm.adminLoginHits) > 5000 {
		for k, hits := range tm.adminLoginHits {
			kept := hits[:0]
			for _, ts := range hits {
				if ts.After(cutoff) {
					kept = append(kept, ts)
				}
			}
			if len(kept) == 0 {
				delete(tm.adminLoginHits, k)
			} else {
				tm.adminLoginHits[k] = kept
			}
		}
	}
	kept := tm.adminLoginHits[ip][:0]
	for _, ts := range tm.adminLoginHits[ip] {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= MaxAdminLoginAttemptsPer15m {
		tm.adminLoginHits[ip] = kept
		return false
	}
	tm.adminLoginHits[ip] = append(kept, now)
	return true
}

func (tm *TenantManager) handleAdminListTenants(w http.ResponseWriter, _ *http.Request) {
	now := time.Now().UTC()
	tm.mu.RLock()
	list := make([]TenantRecord, 0, len(tm.records))
	for _, r := range tm.records {
		list = append(list, r)
	}
	tm.mu.RUnlock()

	sort.Slice(list, func(i, j int) bool {
		// Pending first, then newest created first
		pi := list[i].ApprovalStatus == ApprovalPending
		pj := list[j].ApprovalStatus == ApprovalPending
		if pi != pj {
			return pi
		}
		return list[i].CreatedAt.After(list[j].CreatedAt)
	})

	type item struct {
		TenantRecord
		EffectiveStatus string `json:"effective_status"`
		DaysRemaining   int    `json:"days_remaining"`
		URL             string `json:"url"`
	}
	counts := map[string]int{
		"pending":   0,
		"approved":  0,
		"suspended": 0,
		"rejected":  0,
		"total":     len(list),
	}
	out := make([]item, 0, len(list))
	for _, rec := range list {
		st := rec.EffectiveStatus(now)
		switch st {
		case ApprovalPending:
			counts["pending"]++
		case ApprovalRejected:
			counts["rejected"]++
		case "suspended":
			counts["suspended"]++
		default:
			counts["approved"]++
		}
		out = append(out, item{
			TenantRecord:    rec,
			EffectiveStatus: st,
			DaysRemaining:   rec.DaysRemaining(now),
			URL:             fmt.Sprintf("https://%s.%s", rec.Slug, tm.BaseDomain),
		})
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"tenants": out,
		"counts":  counts,
	})
}

func (tm *TenantManager) handleAdminTenantAction(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/cloud/admin/tenants/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	slug := strings.ToLower(strings.TrimSpace(parts[0]))
	if !validSlugRe.MatchString(slug) {
		http.Error(w, `{"error":"slug non valido"}`, http.StatusBadRequest)
		return
	}

	// DELETE /api/cloud/admin/tenants/<slug> (only for pending or rejected requests)
	if r.Method == http.MethodDelete && len(parts) == 1 {
		tm.mu.Lock()
		rec, ok := tm.records[slug]
		if !ok {
			tm.mu.Unlock()
			http.Error(w, `{"error":"Richiesta non trovata"}`, http.StatusNotFound)
			return
		}
		if rec.IsApproved() {
			tm.mu.Unlock()
			http.Error(w, `{"error":"Non puoi eliminare uno spazio già approvato dal pannello; usa Sospendi"}`, http.StatusConflict)
			return
		}
		delete(tm.records, slug)
		if err := tm.saveRecordsLocked(); err != nil {
			tm.records[slug] = rec
			tm.mu.Unlock()
			http.Error(w, `{"error":"Errore salvataggio"}`, http.StatusInternalServerError)
			return
		}
		tm.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "deleted": slug})
		return
	}

	// GET /api/cloud/admin/tenants/<slug>/backups
	if r.Method == http.MethodGet && len(parts) == 2 && parts[1] == "backups" {
		keys, err := tm.ListTenantBackups(r.Context(), slug)
		if err != nil {
			http.Error(w, fmt.Sprintf(`{"error":%q}`, err.Error()), http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"slug":    slug,
			"backups": keys,
		})
		return
	}

	if r.Method != http.MethodPost || len(parts) != 2 {
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	action := parts[1]
	now := time.Now().UTC()

	switch action {
	case "approve":
		tm.mu.Lock()
		prev, ok := tm.records[slug]
		if !ok {
			tm.mu.Unlock()
			http.Error(w, `{"error":"Richiesta non trovata"}`, http.StatusNotFound)
			return
		}
		wasApproved := prev.IsApproved()
		rec := prev
		rec.ApprovalStatus = ApprovalApproved
		rec.ApprovedAt = now
		rec.RejectedAt = time.Time{}
		rec.RejectionReason = ""
		rec.Suspended = false
		if rec.TrialExpiresAt.IsZero() {
			rec.TrialExpiresAt = now.AddDate(0, 0, DefaultSaaSTrialDays)
		}
		tm.records[slug] = rec
		if err := tm.saveRecordsLocked(); err != nil {
			tm.records[slug] = prev
			tm.mu.Unlock()
			http.Error(w, `{"error":"Errore salvataggio"}`, http.StatusInternalServerError)
			return
		}
		tm.mu.Unlock()

		if _, err := tm.getOrOpen(slug); err != nil {
			tm.mu.Lock()
			tm.records[slug] = prev
			_ = tm.saveRecordsLocked()
			tm.mu.Unlock()
			http.Error(w, fmt.Sprintf(`{"error":%q}`, err.Error()), http.StatusInternalServerError)
			return
		}
		if !wasApproved {
			tm.Mailer.NotifyRequesterApproved(rec, tm.BaseDomain)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":               true,
			"slug":             slug,
			"status":           rec.EffectiveStatus(now),
			"url":              fmt.Sprintf("https://%s.%s", slug, tm.BaseDomain),
			"trial_expires_at": rec.TrialExpiresAt.Format(time.RFC3339),
		})

	case "reject":
		var body struct {
			Reason string `json:"reason"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body)
		reason := truncateRunes(strings.TrimSpace(body.Reason), 300)
		tm.mu.Lock()
		prev, ok := tm.records[slug]
		if !ok {
			tm.mu.Unlock()
			http.Error(w, `{"error":"Richiesta non trovata"}`, http.StatusNotFound)
			return
		}
		if prev.IsApproved() {
			tm.mu.Unlock()
			http.Error(w, `{"error":"Lo spazio è già approvato; usa Sospendi anziché Rifiuta"}`, http.StatusConflict)
			return
		}
		rec := prev
		rec.ApprovalStatus = ApprovalRejected
		rec.RejectedAt = now
		rec.RejectionReason = reason
		tm.records[slug] = rec
		if err := tm.saveRecordsLocked(); err != nil {
			tm.records[slug] = prev
			tm.mu.Unlock()
			http.Error(w, `{"error":"Errore salvataggio"}`, http.StatusInternalServerError)
			return
		}
		tm.mu.Unlock()

		tm.Mailer.NotifyRequesterRejected(rec, reason)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":     true,
			"slug":   slug,
			"status": ApprovalRejected,
		})

	case "suspend", "unsuspend":
		tm.mu.Lock()
		prev, ok := tm.records[slug]
		if !ok {
			tm.mu.Unlock()
			http.Error(w, `{"error":"Spazio non trovato"}`, http.StatusNotFound)
			return
		}
		if !prev.IsApproved() {
			tm.mu.Unlock()
			http.Error(w, `{"error":"Puoi sospendere solo spazi approvati"}`, http.StatusConflict)
			return
		}
		rec := prev
		rec.Suspended = (action == "suspend")
		tm.records[slug] = rec
		if err := tm.saveRecordsLocked(); err != nil {
			tm.records[slug] = prev
			tm.mu.Unlock()
			http.Error(w, `{"error":"Errore salvataggio"}`, http.StatusInternalServerError)
			return
		}
		tm.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":     true,
			"slug":   slug,
			"status": rec.EffectiveStatus(now),
		})

	case "backup":
		if tm.BackupStore == nil {
			http.Error(w, `{"error":"Backup off-site non configurato (imposta CLOUD_BACKUP_S3_BUCKET o CLOUD_BACKUP_DIR)"}`, http.StatusServiceUnavailable)
			return
		}
		tm.mu.RLock()
		_, exists := tm.records[slug]
		tm.mu.RUnlock()
		if !exists {
			http.Error(w, `{"error":"Spazio non trovato"}`, http.StatusNotFound)
			return
		}
		res := tm.BackupTenant(r.Context(), slug)
		if res.Error != "" {
			w.WriteHeader(http.StatusInternalServerError)
		}
		_ = json.NewEncoder(w).Encode(res)

	case "quotas":
		var body struct {
			StorageMB            *int64 `json:"storage_mb"`
			MonthlyEmails        *int   `json:"monthly_emails"`
			MonthlyRelayRequests *int64 `json:"monthly_relay_requests"`
			MonthlyRelayMB       *int64 `json:"monthly_relay_mb"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body); err != nil {
			http.Error(w, `{"error":"invalid json"}`, http.StatusBadRequest)
			return
		}
		tm.mu.Lock()
		prev, ok := tm.records[slug]
		if !ok {
			tm.mu.Unlock()
			http.Error(w, `{"error":"Spazio non trovato"}`, http.StatusNotFound)
			return
		}
		rec := prev
		if body.StorageMB != nil {
			if *body.StorageMB <= 0 {
				rec.Quotas.StorageBytes = 0
			} else {
				rec.Quotas.StorageBytes = *body.StorageMB * 1024 * 1024
			}
		}
		if body.MonthlyEmails != nil {
			if *body.MonthlyEmails <= 0 {
				rec.Quotas.MonthlyEmails = 0
			} else {
				rec.Quotas.MonthlyEmails = *body.MonthlyEmails
			}
		}
		if body.MonthlyRelayRequests != nil {
			if *body.MonthlyRelayRequests <= 0 {
				rec.Quotas.MonthlyRelayRequests = 0
			} else {
				rec.Quotas.MonthlyRelayRequests = *body.MonthlyRelayRequests
			}
		}
		if body.MonthlyRelayMB != nil {
			if *body.MonthlyRelayMB <= 0 {
				rec.Quotas.MonthlyRelayBytes = 0
			} else {
				rec.Quotas.MonthlyRelayBytes = *body.MonthlyRelayMB * 1024 * 1024
			}
		}
		tm.records[slug] = rec
		if err := tm.saveRecordsLocked(); err != nil {
			tm.records[slug] = prev
			tm.mu.Unlock()
			http.Error(w, `{"error":"Errore salvataggio"}`, http.StatusInternalServerError)
			return
		}
		eff := tm.EffectiveQuotas(rec, now)
		tm.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":               true,
			"slug":             slug,
			"custom_quotas":    rec.Quotas,
			"effective_quotas": eff,
		})

	default:
		http.NotFound(w, r)
	}
}
