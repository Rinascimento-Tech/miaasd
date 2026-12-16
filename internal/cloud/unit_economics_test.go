package cloud

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Rinascimento-Tech/miaasd/internal/storage"
)

func setupTenantAndLogin(t *testing.T, tm *TenantManager, slug, clubName string) *http.Cookie {
	t.Helper()
	// Provision tenant via admin API
	req := httptest.NewRequest(http.MethodPost, "/api/cloud/tenants", bytes.NewBufferString(`{"slug":"`+slug+`"}`))
	req.Header.Set("Authorization", "Bearer admin-tok")
	rec := httptest.NewRecorder()
	tm.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("provision %s = %d: %s", slug, rec.Code, rec.Body.String())
	}

	// Setup org & admin user inside tenant
	setupBody := `{"club_name":"` + clubName + `","admin_name":"Admin","email":"admin@` + slug + `.it","password":"Password123!"}`
	req = httptest.NewRequest(http.MethodPost, "http://"+slug+".miaasd.org/api/setup", bytes.NewBufferString(setupBody))
	req.Host = slug + ".miaasd.org"
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	tm.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
		t.Fatalf("setup %s = %d: %s", slug, rec.Code, rec.Body.String())
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == "miaasd_session" {
			return c
		}
	}
	t.Fatalf("missing session cookie after setup for %s", slug)
	return nil
}

func TestCloudQuotasStorageEmailAndRelay(t *testing.T) {
	tm, err := NewTenantManager(t.TempDir(), "miaasd.org", "admin-tok", nil)
	if err != nil {
		t.Fatalf("NewTenantManager: %v", err)
	}
	defer tm.Close()

	// Set tight trial quotas for fast testing
	tm.Quotas.Trial = QuotaLimits{
		StorageBytes:         2048, // 2 KiB
		MonthlyEmails:        1,
		MonthlyRelayRequests: 5,
		MonthlyRelayBytes:    10 * 1024 * 1024,
	}

	sess := setupTenantAndLogin(t, tm, "quota-club", "ASD Quota")

	// 1. Storage quota: upload a valid 1-pixel PNG (small, under 2 KiB) -> succeeds
	// Minimal valid PNG header + IHDR + IDAT + IEND (actually http.DetectContentType checks PNG magic bytes)
	smallPNG := append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte("a"), 200)...)
	uploadFile := func(payload []byte) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		_ = mw.WriteField("entity_type", "club_logo")
		fw, _ := mw.CreateFormFile("file", "logo.png")
		_, _ = fw.Write(payload)
		_ = mw.Close()
		req := httptest.NewRequest(http.MethodPost, "http://quota-club.miaasd.org/api/attachments", &buf)
		req.Host = "quota-club.miaasd.org"
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.AddCookie(sess)
		rec := httptest.NewRecorder()
		tm.ServeHTTP(rec, req)
		return rec
	}

	if rec := uploadFile(smallPNG); rec.Code != http.StatusCreated {
		t.Fatalf("small upload expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	// Upload exceeding 2 KiB -> 413 Request Entity Too Large
	bigPNG := append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte("b"), 4096)...)
	if rec := uploadFile(bigPNG); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversize upload expected 413, got %d: %s", rec.Code, rec.Body.String())
	}

	// Admin overrides storage quota to 1 MB + raises relay request limit so subsequent checks run cleanly
	qReq := httptest.NewRequest(http.MethodPost, "/api/cloud/admin/tenants/quota-club/quotas",
		bytes.NewBufferString(`{"storage_mb":1,"monthly_emails":1,"monthly_relay_requests":100}`))
	qReq.Header.Set("Authorization", "Bearer admin-tok")
	qRec := httptest.NewRecorder()
	tm.ServeHTTP(qRec, qReq)
	if qRec.Code != http.StatusOK {
		t.Fatalf("admin quota override = %d: %s", qRec.Code, qRec.Body.String())
	}
	if rec := uploadFile(bigPNG); rec.Code != http.StatusCreated {
		t.Fatalf("upload after quota override expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Email quota: seed 1 sent email in current month -> test notification must return 429
	th, release, err := tm.acquireTenant("quota-club")
	if err != nil {
		t.Fatalf("acquireTenant: %v", err)
	}
	var orgID string
	_ = th.conn.QueryRow(`SELECT id FROM organizations LIMIT 1`).Scan(&orgID)
	_, err = th.conn.Exec(`
		INSERT INTO notification_logs (id, org_id, channel, kind, target_id, dedup_key, recipient_email, subject, status, error_msg, sent_at)
		VALUES ('log1', ?, 'email', 'test', '', '', 'a@b.it', 'Subj', 'sent', '', ?)
	`, orgID, time.Now().UTC().Format(time.RFC3339))
	release()
	if err != nil {
		t.Fatalf("seed notification log: %v", err)
	}

	emailReq := httptest.NewRequest(http.MethodPost, "http://quota-club.miaasd.org/api/notifications/test", bytes.NewBufferString(`{"to":"a@b.it"}`))
	emailReq.Host = "quota-club.miaasd.org"
	emailReq.Header.Set("Content-Type", "application/json")
	emailReq.AddCookie(sess)
	emailRec := httptest.NewRecorder()
	tm.ServeHTTP(emailRec, emailReq)
	if emailRec.Code != http.StatusTooManyRequests {
		t.Fatalf("email over quota expected 429, got %d: %s", emailRec.Code, emailRec.Body.String())
	}

	// 3. Relay/traffic quota: cap at 1 request (already exceeded) -> normal API returns 429, /api/backup STILL works!
	qReq2 := httptest.NewRequest(http.MethodPost, "/api/cloud/admin/tenants/quota-club/quotas",
		bytes.NewBufferString(`{"monthly_relay_requests":1}`))
	qReq2.Header.Set("Authorization", "Bearer admin-tok")
	qRec2 := httptest.NewRecorder()
	tm.ServeHTTP(qRec2, qReq2)
	if qRec2.Code != http.StatusOK {
		t.Fatalf("set tight relay quota = %d", qRec2.Code)
	}

	apiReq := httptest.NewRequest(http.MethodGet, "http://quota-club.miaasd.org/api/club", nil)
	apiReq.Host = "quota-club.miaasd.org"
	apiReq.AddCookie(sess)
	apiRec := httptest.NewRecorder()
	tm.ServeHTTP(apiRec, apiReq)
	if apiRec.Code != http.StatusTooManyRequests {
		t.Fatalf("normal request over relay quota expected 429, got %d: %s", apiRec.Code, apiRec.Body.String())
	}

	backupReq := httptest.NewRequest(http.MethodGet, "http://quota-club.miaasd.org/api/club/backup?format=db", nil)
	backupReq.Host = "quota-club.miaasd.org"
	backupReq.AddCookie(sess)
	backupRec := httptest.NewRecorder()
	tm.ServeHTTP(backupRec, backupReq)
	if backupRec.Code != http.StatusOK {
		t.Fatalf("backup download must bypass relay quota, got %d: %s", backupRec.Code, backupRec.Body.String())
	}
}

func TestCloudAutomatedBackupsRetentionAndTelemetry(t *testing.T) {
	tm, err := NewTenantManager(t.TempDir(), "miaasd.org", "admin-tok", nil)
	if err != nil {
		t.Fatalf("NewTenantManager: %v", err)
	}
	defer tm.Close()

	backupDir := t.TempDir()
	bStore, err := storage.NewLocalFS(backupDir)
	if err != nil {
		t.Fatalf("NewLocalFS: %v", err)
	}
	tm.ConfigureBackup(BackupConfig{
		Enabled:   true,
		Interval:  24 * time.Hour,
		Retention: 2,
		Driver:    "local",
	}, bStore)

	setupTenantAndLogin(t, tm, "club-paid", "ASD Paid")
	setupTenantAndLogin(t, tm, "club-trial", "ASD Trial")

	// Mark club-paid as active monthly subscriber
	tm.mu.Lock()
	rec := tm.records["club-paid"]
	rec.Plan = "saas_monthly"
	rec.PaidUntil = time.Now().UTC().AddDate(0, 1, 0)
	rec.ClubName = "ASD Paid"
	tm.records["club-paid"] = rec
	recT := tm.records["club-trial"]
	recT.ClubName = "ASD Trial"
	tm.records["club-trial"] = recT
	_ = tm.saveRecordsLocked()
	tm.mu.Unlock()

	// Run 3 backups for club-paid -> retention=2 should prune the oldest
	var lastKey string
	for i := 0; i < 3; i++ {
		res := tm.BackupTenant(context.Background(), "club-paid")
		if res.Error != "" {
			t.Fatalf("backup #%d failed: %s", i+1, res.Error)
		}
		if res.SizeBytes <= 0 || res.Key == "" {
			t.Fatalf("unexpected backup result: %+v", res)
		}
		lastKey = res.Key
		time.Sleep(5 * time.Millisecond)
	}

	keys, err := tm.ListTenantBackups(context.Background(), "club-paid")
	if err != nil {
		t.Fatalf("ListTenantBackups: %v", err)
	}
	if len(keys) != 2 {
		t.Fatalf("expected retention=2 backups, got %d (%v)", len(keys), keys)
	}

	// Verify the latest backup is valid gzip containing a valid SQLite 3 database
	rc, err := bStore.Get(context.Background(), lastKey)
	if err != nil {
		t.Fatalf("get backup %s: %v", lastKey, err)
	}
	gz, err := gzip.NewReader(rc)
	if err != nil {
		rc.Close()
		t.Fatalf("gzip reader: %v", err)
	}
	rawDB, err := io.ReadAll(io.LimitReader(gz, 1<<20))
	_ = gz.Close()
	_ = rc.Close()
	if err != nil {
		t.Fatalf("read gzipped db: %v", err)
	}
	if !bytes.HasPrefix(rawDB, []byte("SQLite format 3\x00")) {
		t.Fatalf("decompressed backup is not valid SQLite 3")
	}

	// Trigger backup-all via admin HTTP API
	runReq := httptest.NewRequest(http.MethodPost, "/api/cloud/admin/backups/run", nil)
	runReq.Header.Set("Authorization", "Bearer admin-tok")
	runRec := httptest.NewRecorder()
	tm.ServeHTTP(runRec, runReq)
	if runRec.Code != http.StatusOK {
		t.Fatalf("admin backups/run = %d: %s", runRec.Code, runRec.Body.String())
	}
	var runResp struct {
		OK     bool `json:"ok"`
		Backed int  `json:"backed"`
		Errors int  `json:"errors"`
	}
	_ = json.Unmarshal(runRec.Body.Bytes(), &runResp)
	if !runResp.OK || runResp.Backed != 2 || runResp.Errors != 0 {
		t.Fatalf("unexpected backups/run response: %+v", runResp)
	}

	// Fetch cost-per-club telemetry via admin HTTP API
	telReq := httptest.NewRequest(http.MethodGet, "/api/cloud/admin/telemetry", nil)
	telReq.Header.Set("Authorization", "Bearer admin-tok")
	telRec := httptest.NewRecorder()
	tm.ServeHTTP(telRec, telReq)
	if telRec.Code != http.StatusOK {
		t.Fatalf("admin telemetry = %d: %s", telRec.Code, telRec.Body.String())
	}
	var report TelemetryReport
	if err := json.Unmarshal(telRec.Body.Bytes(), &report); err != nil {
		t.Fatalf("decode telemetry: %v", err)
	}
	if report.Summary.TotalClubs != 2 || report.Summary.PaidClubs != 1 || report.Summary.TrialClubs != 1 {
		t.Fatalf("unexpected club counts: %+v", report.Summary)
	}
	if report.Summary.MRRCents != DefaultMonthlyPriceCents {
		t.Fatalf("expected MRR=%d, got %d", DefaultMonthlyPriceCents, report.Summary.MRRCents)
	}
	if !report.Summary.BackupConfigured || report.Summary.BackupDriver != "local" {
		t.Fatalf("expected backup configured local, got %+v", report.Summary)
	}
	if report.Summary.TotalEstimatedCostCents <= 0 {
		t.Fatalf("expected positive estimated cost, got %d", report.Summary.TotalEstimatedCostCents)
	}
	if len(report.Tenants) != 2 {
		t.Fatalf("expected 2 tenants in telemetry, got %d", len(report.Tenants))
	}

	// Verify /admin HTML renders the new Unit Economics & Backup tab
	admReq := httptest.NewRequest(http.MethodGet, "http://miaasd.org/admin", nil)
	admReq.Host = "miaasd.org"
	admRec := httptest.NewRecorder()
	tm.ServeHTTP(admRec, admReq)
	if admRec.Code != http.StatusOK || !strings.Contains(admRec.Body.String(), "Unit Economics") {
		t.Fatalf("expected /admin to include Unit Economics view")
	}
}
