package cloud

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/Rinascimento-Tech/miaasd/internal/db"
)

func solveTestPoW(t *testing.T, tm *TenantManager) powSubmission {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/cloud/challenge", nil)
	rec := httptest.NewRecorder()
	tm.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("challenge = %d: %s", rec.Code, rec.Body.String())
	}
	var ch powChallenge
	if err := json.Unmarshal(rec.Body.Bytes(), &ch); err != nil {
		t.Fatalf("decode challenge: %v", err)
	}
	for nonce := uint64(0); nonce < 1_000_000; nonce++ {
		sum := sha256.Sum256([]byte(ch.Salt + ":" + strconv.FormatUint(nonce, 10)))
		if hasLeadingZeroBits(sum, ch.Difficulty) {
			return powSubmission{
				Salt:       ch.Salt,
				Expires:    ch.Expires,
				Difficulty: ch.Difficulty,
				Sig:        ch.Sig,
				Nonce:      nonce,
			}
		}
	}
	t.Fatalf("failed to solve test PoW")
	return powSubmission{}
}

func TestCloudMultiTenantIsolationAndBackupImport(t *testing.T) {
	tm, err := NewTenantManager(t.TempDir(), "miaasd.org", "admin-tok", nil)
	if err != nil {
		t.Fatalf("NewTenantManager: %v", err)
	}
	tm.PowDifficulty = 8

	// Provision tenant "club-a"
	req := httptest.NewRequest(http.MethodPost, "/api/cloud/tenants", bytes.NewBufferString(`{"slug":"club-a"}`))
	req.Header.Set("Authorization", "Bearer admin-tok")
	rec := httptest.NewRecorder()
	tm.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("provision tenant = %d: %s", rec.Code, rec.Body.String())
	}

	// Route request to club-a.miaasd.org/api/status
	req = httptest.NewRequest(http.MethodGet, "http://club-a.miaasd.org/api/status", nil)
	req.Host = "club-a.miaasd.org"
	rec = httptest.NewRecorder()
	tm.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("tenant status = %d", rec.Code)
	}
	var st struct{ NeedsSetup bool `json:"needs_setup"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if !st.NeedsSetup {
		t.Fatalf("expected fresh tenant to need setup")
	}

	// Create a local SQLite backup file and upload it via 1-click Local -> Cloud import
	srcDBPath := filepath.Join(t.TempDir(), "local.db")
	srcConn, err := db.Open(srcDBPath)
	if err != nil {
		t.Fatalf("open src db: %v", err)
	}
	_, _ = srcConn.Exec(`INSERT INTO organizations (id, name, created_at) VALUES ('org1', 'Imported ASD', '2026-01-01T00:00:00Z')`)
	_, _ = srcConn.Exec(`INSERT INTO users (id, org_id, email, name, role, password_hash, created_at) VALUES ('u1', 'org1', 'a@b.it', 'Admin', 'admin', 'x', '2026-01-01T00:00:00Z')`)
	srcConn.Close()

	dbBytes, _ := os.ReadFile(srcDBPath)
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "miaasd-backup.db")
	_, _ = fw.Write(dbBytes)
	_ = mw.Close()

	req = httptest.NewRequest(http.MethodPost, "/api/cloud/tenants/club-a/import-backup", &body)
	req.Header.Set("Authorization", "Bearer admin-tok")
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec = httptest.NewRecorder()
	tm.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("import backup = %d: %s", rec.Code, rec.Body.String())
	}

	// After import, club-a already has a user so needs_setup must be false
	req = httptest.NewRequest(http.MethodGet, "http://club-a.miaasd.org/api/status", nil)
	req.Host = "club-a.miaasd.org"
	rec = httptest.NewRecorder()
	tm.ServeHTTP(rec, req)
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if st.NeedsSetup {
		t.Fatalf("expected imported tenant to have needs_setup=false")
	}

	// Public access request (pending admin approval, with solved PoW & legal consent)
	pow := solveTestPoW(t, tm)
	signupPayload, _ := json.Marshal(map[string]any{
		"club_name":      "ASD Nuova",
		"slug":           "asd-nuova",
		"owner_name":     "Mario Rossi",
		"owner_email":    "info@nuova.it",
		"accept_tos":     true,
		"accept_privacy": true,
		"accept_dpa":     true,
		"challenge":      pow,
	})
	signupReq := httptest.NewRequest(http.MethodPost, "/api/cloud/signup", bytes.NewReader(signupPayload))
	signupRec := httptest.NewRecorder()
	tm.ServeHTTP(signupRec, signupReq)
	if signupRec.Code != http.StatusAccepted {
		t.Fatalf("saas signup = %d: %s", signupRec.Code, signupRec.Body.String())
	}

	// While pending, tenant must NOT be routable, must NOT pass tls-ask, and must NOT have a SQLite DB
	pendReq := httptest.NewRequest(http.MethodGet, "http://asd-nuova.miaasd.org/api/status", nil)
	pendReq.Host = "asd-nuova.miaasd.org"
	pendRec := httptest.NewRecorder()
	tm.ServeHTTP(pendRec, pendReq)
	if pendRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for pending tenant, got %d", pendRec.Code)
	}
	pendTLS := httptest.NewRecorder()
	tm.ServeHTTP(pendTLS, httptest.NewRequest(http.MethodGet, "/api/cloud/tls-ask?domain=asd-nuova.miaasd.org", nil))
	if pendTLS.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on tls-ask for pending tenant, got %d", pendTLS.Code)
	}
	if _, err := os.Stat(filepath.Join(tm.tenantDir("asd-nuova"), "miaasd.db")); err == nil {
		t.Fatalf("expected no SQLite DB to be provisioned while tenant is pending")
	}

	// Approve pending tenant via admin API -> provisions DB and activates 30-day trial
	appReq := httptest.NewRequest(http.MethodPost, "/api/cloud/admin/tenants/asd-nuova/approve", nil)
	appReq.Header.Set("Authorization", "Bearer admin-tok")
	appRec := httptest.NewRecorder()
	tm.ServeHTTP(appRec, appReq)
	if appRec.Code != http.StatusOK {
		t.Fatalf("approve tenant = %d: %s", appRec.Code, appRec.Body.String())
	}

	// Unknown subdomain must return 404 without auto-provisioning a DB
	unkReq := httptest.NewRequest(http.MethodGet, "http://non-esiste.miaasd.org/api/status", nil)
	unkReq.Host = "non-esiste.miaasd.org"
	unkRec := httptest.NewRecorder()
	tm.ServeHTTP(unkRec, unkReq)
	if unkRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown tenant, got %d", unkRec.Code)
	}

	// Webhook must fail-closed when WebhookSecret is empty
	whBody := []byte(`{"slug":"asd-nuova","action":"suspend"}`)
	whReq := httptest.NewRequest(http.MethodPost, "/api/cloud/billing/webhook", bytes.NewReader(whBody))
	whRec := httptest.NewRecorder()
	tm.ServeHTTP(whRec, whReq)
	if whRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when webhook secret missing, got %d", whRec.Code)
	}

	// Suspend via signed billing webhook -> mutations blocked (402), GET still allowed (zero lock-in)
	tm.WebhookSecret = "whsec-cloud-test"
	mac := hmac.New(sha256.New, []byte(tm.WebhookSecret))
	mac.Write(whBody)
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	whReq = httptest.NewRequest(http.MethodPost, "/api/cloud/billing/webhook", bytes.NewReader(whBody))
	whReq.Header.Set("X-Cloud-Signature", sig)
	whRec = httptest.NewRecorder()
	tm.ServeHTTP(whRec, whReq)
	if whRec.Code != http.StatusOK {
		t.Fatalf("suspend webhook = %d", whRec.Code)
	}
	mutReq := httptest.NewRequest(http.MethodPost, "http://asd-nuova.miaasd.org/api/groups", bytes.NewBufferString(`{"name":"Test"}`))
	mutReq.Host = "asd-nuova.miaasd.org"
	mutRec := httptest.NewRecorder()
	tm.ServeHTTP(mutRec, mutReq)
	if mutRec.Code != http.StatusPaymentRequired {
		t.Fatalf("expected 402 for suspended tenant mutation, got %d", mutRec.Code)
	}

	// Caddy on-demand TLS check: approves root and existing tenant, rejects unknown
	for _, tc := range []struct {
		dom  string
		want int
	}{
		{"miaasd.org", http.StatusOK},
		{"asd-nuova.miaasd.org", http.StatusOK},
		{"sconosciuto.miaasd.org", http.StatusNotFound},
		{"evil.com", http.StatusNotFound},
	} {
		r := httptest.NewRequest(http.MethodGet, "/api/cloud/tls-ask?domain="+tc.dom, nil)
		w := httptest.NewRecorder()
		tm.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Fatalf("tls-ask %q = %d, want %d", tc.dom, w.Code, tc.want)
		}
	}

	// Stripe Checkout + Stripe Webhook signature verification
	stripeMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/checkout/sessions" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"cs_test_123","url":"https://checkout.stripe.com/c/pay/cs_test_123"}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer stripeMock.Close()

	tm.Stripe = StripeConfig{
		SecretKey:     "sk_test_123",
		WebhookSecret: "whsec_stripe_test",
		PriceMonthly:  "price_monthly_1",
		PriceYearly:   "price_yearly_1",
		APIBase:       stripeMock.URL,
	}

	coReq := httptest.NewRequest(http.MethodPost, "/api/cloud/billing/checkout", bytes.NewBufferString(`{"slug":"asd-nuova","plan":"monthly"}`))
	coReq.Header.Set("Authorization", "Bearer admin-tok")
	coRec := httptest.NewRecorder()
	tm.ServeHTTP(coRec, coReq)
	if coRec.Code != http.StatusOK {
		t.Fatalf("stripe checkout = %d: %s", coRec.Code, coRec.Body.String())
	}

	stripeEvt := []byte(`{"type":"checkout.session.completed","data":{"object":{"client_reference_id":"asd-nuova","customer":"cus_123","subscription":"sub_123","metadata":{"slug":"asd-nuova","plan":"saas_monthly"}}}}`)
	ts := time.Now().UTC().Unix()
	mac2 := hmac.New(sha256.New, []byte(tm.Stripe.WebhookSecret))
	mac2.Write([]byte(fmt.Sprintf("%d.", ts)))
	mac2.Write(stripeEvt)
	stripeSig := fmt.Sprintf("t=%d,v1=%s", ts, hex.EncodeToString(mac2.Sum(nil)))

	swReq := httptest.NewRequest(http.MethodPost, "/api/cloud/billing/stripe-webhook", bytes.NewReader(stripeEvt))
	swReq.Header.Set("Stripe-Signature", stripeSig)
	swRec := httptest.NewRecorder()
	tm.ServeHTTP(swRec, swReq)
	if swRec.Code != http.StatusOK {
		t.Fatalf("stripe webhook = %d: %s", swRec.Code, swRec.Body.String())
	}

	// After checkout.session.completed, tenant is active again (no longer 402)
	mutReq2 := httptest.NewRequest(http.MethodPost, "http://asd-nuova.miaasd.org/api/groups", bytes.NewBufferString(`{"name":"Test"}`))
	mutReq2.Host = "asd-nuova.miaasd.org"
	mutRec2 := httptest.NewRecorder()
	tm.ServeHTTP(mutRec2, mutReq2)
	if mutRec2.Code == http.StatusPaymentRequired {
		t.Fatalf("expected active tenant after Stripe webhook, still got 402")
	}

	// Idle eviction closes open tenant handles cleanly
	if evicted := tm.EvictIdle(0); evicted == 0 {
		t.Fatalf("expected at least 1 evicted idle tenant")
	}

	// Root domain serves promotional landing page with base domain injected
	landReq := httptest.NewRequest(http.MethodGet, "http://miaasd.org/", nil)
	landReq.Host = "miaasd.org"
	landRec := httptest.NewRecorder()
	tm.ServeHTTP(landRec, landReq)
	if landRec.Code != http.StatusOK {
		t.Fatalf("root landing = %d", landRec.Code)
	}
	landBody := landRec.Body.String()
	if !bytes.Contains([]byte(landBody), []byte("miaasd.org")) || !bytes.Contains([]byte(landBody), []byte("/api/cloud/signup")) {
		t.Fatalf("landing page missing expected domain or signup endpoint")
	}
	if bytes.Contains([]byte(landBody), []byte("{{BASE_DOMAIN}}")) {
		t.Fatalf("landing page contains unreplaced template placeholder")
	}
}

func TestCloudSignupAntiBot(t *testing.T) {
	tm, err := NewTenantManager(t.TempDir(), "miaasd.org", "admin-tok", nil)
	if err != nil {
		t.Fatalf("NewTenantManager: %v", err)
	}
	tm.PowDifficulty = 8

	// 1. Missing PoW rejected
	req := httptest.NewRequest(http.MethodPost, "/api/cloud/signup", bytes.NewBufferString(`{"club_name":"Bot Club","slug":"bot-club","owner_email":"bot@example.com"}`))
	req.Header.Set("X-Forwarded-For", "198.51.100.1")
	rec := httptest.NewRecorder()
	tm.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing PoW = %d, want 400", rec.Code)
	}

	// 2. Honeypot filled rejected even with valid PoW
	pow := solveTestPoW(t, tm)
	hpBody, _ := json.Marshal(map[string]any{
		"club_name":   "Bot Club",
		"slug":        "bot-hp",
		"owner_email": "bot@example.com",
		"website":     "https://spam.example",
		"challenge":   pow,
	})
	req = httptest.NewRequest(http.MethodPost, "/api/cloud/signup", bytes.NewReader(hpBody))
	req.Header.Set("X-Forwarded-For", "198.51.100.2")
	rec = httptest.NewRecorder()
	tm.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("honeypot = %d, want 400", rec.Code)
	}

	// 3. Reserved slug rejected
	resBody, _ := json.Marshal(map[string]any{
		"club_name":   "Admin Club",
		"slug":        "admin",
		"owner_email": "admin@example.com",
		"challenge":   pow,
	})
	req = httptest.NewRequest(http.MethodPost, "/api/cloud/signup", bytes.NewReader(resBody))
	req.Header.Set("X-Forwarded-For", "198.51.100.3")
	rec = httptest.NewRecorder()
	tm.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("reserved slug = %d, want 400", rec.Code)
	}

	// 4. Replaying the same PoW salt is rejected
	replayBody, _ := json.Marshal(map[string]any{
		"club_name":   "Replay Club",
		"slug":        "replay-club",
		"owner_email": "replay@example.com",
		"challenge":   pow,
	})
	req = httptest.NewRequest(http.MethodPost, "/api/cloud/signup", bytes.NewReader(replayBody))
	req.Header.Set("X-Forwarded-For", "198.51.100.4")
	rec = httptest.NewRecorder()
	tm.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("replayed PoW = %d, want 400", rec.Code)
	}

	// 5. X-Forwarded-For leftmost spoofing cannot bypass per-IP limit (3/hour)
	for i := 0; i < 4; i++ {
		p := solveTestPoW(t, tm)
		body, _ := json.Marshal(map[string]any{
			"club_name":      fmt.Sprintf("Club %d", i),
			"slug":           fmt.Sprintf("club-xff-%d", i),
			"owner_email":    fmt.Sprintf("club%d@example.com", i),
			"accept_tos":     true,
			"accept_privacy": true,
			"accept_dpa":     true,
			"challenge":      p,
		})
		r := httptest.NewRequest(http.MethodPost, "/api/cloud/signup", bytes.NewReader(body))
		r.Header.Set("X-Forwarded-For", fmt.Sprintf("10.0.0.%d, 198.51.100.99", i+1))
		w := httptest.NewRecorder()
		tm.ServeHTTP(w, r)
		if i < 3 && w.Code != http.StatusAccepted {
			t.Fatalf("signup %d = %d, want 202: %s", i, w.Code, w.Body.String())
		}
		if i == 3 && w.Code != http.StatusTooManyRequests {
			t.Fatalf("4th spoofed XFF signup = %d, want 429", w.Code)
		}
	}
}

func TestCloudApprovalGateAndAdminUI(t *testing.T) {
	tm, err := NewTenantManager(t.TempDir(), "miaasd.org", "secret-admin-tok", nil)
	if err != nil {
		t.Fatalf("NewTenantManager: %v", err)
	}
	tm.PowDifficulty = 8

	// 1. Legal consent checkboxes required (including DPA)
	pow := solveTestPoW(t, tm)
	noConsent, _ := json.Marshal(map[string]any{
		"club_name":      "ASD NoConsent",
		"slug":           "no-consent",
		"owner_email":    "nc@example.com",
		"accept_tos":     true,
		"accept_privacy": true,
		"accept_dpa":     false,
		"challenge":      pow,
	})
	w := httptest.NewRecorder()
	tm.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/cloud/signup", bytes.NewReader(noConsent)))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("missing legal consent = %d, want 400", w.Code)
	}

	// 2. Submit valid pending request
	pow2 := solveTestPoW(t, tm)
	reqBody, _ := json.Marshal(map[string]any{
		"club_name":      "ASD Judo Test",
		"slug":           "judo-test",
		"owner_name":     "Laura Bianchi",
		"owner_email":    "laura@judotest.it",
		"notes":          "80 atleti",
		"accept_tos":     true,
		"accept_privacy": true,
		"accept_dpa":     true,
		"challenge":      pow2,
	})
	w = httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/cloud/signup", bytes.NewReader(reqBody))
	r.Header.Set("X-Forwarded-For", "198.51.100.10")
	tm.ServeHTTP(w, r)
	if w.Code != http.StatusAccepted {
		t.Fatalf("valid signup = %d: %s", w.Code, w.Body.String())
	}

	// 3. Duplicate pending slug rejected with 409
	pow3 := solveTestPoW(t, tm)
	dupBody, _ := json.Marshal(map[string]any{
		"club_name":      "Altro Club",
		"slug":           "judo-test",
		"owner_email":    "altro@example.com",
		"accept_tos":     true,
		"accept_privacy": true,
		"accept_dpa":     true,
		"challenge":      pow3,
	})
	w = httptest.NewRecorder()
	r = httptest.NewRequest(http.MethodPost, "/api/cloud/signup", bytes.NewReader(dupBody))
	r.Header.Set("X-Forwarded-For", "198.51.100.11")
	tm.ServeHTTP(w, r)
	if w.Code != http.StatusConflict {
		t.Fatalf("duplicate pending slug = %d, want 409", w.Code)
	}

	// 4. Admin login via cookie session
	badLogin := httptest.NewRecorder()
	tm.ServeHTTP(badLogin, httptest.NewRequest(http.MethodPost, "/api/cloud/admin/login", bytes.NewBufferString(`{"token":"wrong"}`)))
	if badLogin.Code != http.StatusUnauthorized {
		t.Fatalf("wrong admin token = %d, want 401", badLogin.Code)
	}
	goodLogin := httptest.NewRecorder()
	loginReq := httptest.NewRequest(http.MethodPost, "/api/cloud/admin/login", bytes.NewBufferString(`{"token":"secret-admin-tok"}`))
	loginReq.Header.Set("X-Forwarded-Proto", "https")
	tm.ServeHTTP(goodLogin, loginReq)
	if goodLogin.Code != http.StatusOK {
		t.Fatalf("valid admin login = %d: %s", goodLogin.Code, goodLogin.Body.String())
	}
	cookies := goodLogin.Result().Cookies()
	if len(cookies) == 0 || cookies[0].Name != adminSessionCookieName || !cookies[0].HttpOnly || !cookies[0].Secure {
		t.Fatalf("expected Secure HttpOnly admin session cookie, got %+v", cookies)
	}
	adminCookie := cookies[0]

	// 5. List tenants using admin cookie
	listReq := httptest.NewRequest(http.MethodGet, "/api/cloud/admin/tenants", nil)
	listReq.AddCookie(adminCookie)
	listRec := httptest.NewRecorder()
	tm.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("admin list = %d: %s", listRec.Code, listRec.Body.String())
	}
	var listResp struct {
		Counts map[string]int `json:"counts"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if listResp.Counts["pending"] != 1 {
		t.Fatalf("expected pending=1, got %+v", listResp.Counts)
	}

	// 6. CSRF check blocks cookie-authenticated mutation without X-Requested-With or with cross-subdomain Origin
	csrfBad := httptest.NewRequest(http.MethodPost, "/api/cloud/admin/tenants/judo-test/reject", bytes.NewBufferString(`{}`))
	csrfBad.AddCookie(adminCookie)
	csrfRec := httptest.NewRecorder()
	tm.ServeHTTP(csrfRec, csrfBad)
	if csrfRec.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF header = %d, want 403", csrfRec.Code)
	}
	csrfOrigin := httptest.NewRequest(http.MethodPost, "https://miaasd.org/api/cloud/admin/tenants/judo-test/reject", bytes.NewBufferString(`{}`))
	csrfOrigin.Host = "miaasd.org"
	csrfOrigin.Header.Set("X-Requested-With", "MiaASD-Admin")
	csrfOrigin.Header.Set("Origin", "https://evil-tenant.miaasd.org")
	csrfOrigin.AddCookie(adminCookie)
	csrfOriginRec := httptest.NewRecorder()
	tm.ServeHTTP(csrfOriginRec, csrfOrigin)
	if csrfOriginRec.Code != http.StatusForbidden {
		t.Fatalf("cross-subdomain Origin = %d, want 403", csrfOriginRec.Code)
	}

	// Reject request, then delete it to free slug
	rejReq := httptest.NewRequest(http.MethodPost, "/api/cloud/admin/tenants/judo-test/reject", bytes.NewBufferString(`{"reason":"Dati incompleti"}`))
	rejReq.Header.Set("X-Requested-With", "MiaASD-Admin")
	rejReq.AddCookie(adminCookie)
	rejRec := httptest.NewRecorder()
	tm.ServeHTTP(rejRec, rejReq)
	if rejRec.Code != http.StatusOK {
		t.Fatalf("reject = %d: %s", rejRec.Code, rejRec.Body.String())
	}
	if tm.tenantExists("judo-test") {
		t.Fatalf("rejected tenant must not exist for routing/TLS")
	}

	delReq := httptest.NewRequest(http.MethodDelete, "/api/cloud/admin/tenants/judo-test", nil)
	delReq.Header.Set("X-Requested-With", "MiaASD-Admin")
	delReq.AddCookie(adminCookie)
	delRec := httptest.NewRecorder()
	tm.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("delete rejected = %d: %s", delRec.Code, delRec.Body.String())
	}

	// 7. Backward compatibility: legacy record with empty ApprovalStatus is treated as approved
	tm.mu.Lock()
	tm.records["legacy-asd"] = TenantRecord{
		Slug:           "legacy-asd",
		ClubName:       "Legacy ASD",
		CreatedAt:      time.Now().UTC(),
		TrialExpiresAt: time.Now().UTC().AddDate(0, 0, 15),
	}
	tm.mu.Unlock()
	if !tm.tenantExists("legacy-asd") {
		t.Fatalf("legacy tenant with empty ApprovalStatus must remain approved")
	}
	// Safety: cannot DELETE an approved tenant via web admin endpoint
	delApproved := httptest.NewRequest(http.MethodDelete, "/api/cloud/admin/tenants/legacy-asd", nil)
	delApproved.Header.Set("X-Requested-With", "MiaASD-Admin")
	delApproved.AddCookie(adminCookie)
	delAppRec := httptest.NewRecorder()
	tm.ServeHTTP(delAppRec, delApproved)
	if delAppRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 deleting approved tenant, got %d", delAppRec.Code)
	}

	// 8. Root domain serves /register, /admin, /legal/tos, /legal/privacy, /legal/dpa
	for _, path := range []string{"/register", "/admin", "/legal/tos", "/legal/privacy", "/legal/dpa"} {
		pr := httptest.NewRequest(http.MethodGet, "http://miaasd.org"+path, nil)
		pr.Host = "miaasd.org"
		pw := httptest.NewRecorder()
		tm.ServeHTTP(pw, pr)
		if pw.Code != http.StatusOK {
			t.Fatalf("GET %s = %d, want 200", path, pw.Code)
		}
		if bytes.Contains(pw.Body.Bytes(), []byte("{{BASE_DOMAIN}}")) {
			t.Fatalf("GET %s contains unreplaced placeholder", path)
		}
		if path == "/legal/privacy" || path == "/legal/tos" || path == "/legal/dpa" {
			if !bytes.Contains(pw.Body.Bytes(), []byte("07489860481")) || !bytes.Contains(pw.Body.Bytes(), []byte("Firenze")) {
				t.Fatalf("GET %s missing controller VAT or Florence reference", path)
			}
		}
	}
}

func signTestStripeWebhook(payload []byte, secret string, ts int64) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(ts, 10)))
	mac.Write([]byte("."))
	mac.Write(payload)
	return fmt.Sprintf("t=%d,v1=%s", ts, hex.EncodeToString(mac.Sum(nil)))
}

func TestCloudPricingAndLandingPage(t *testing.T) {
	tm, err := NewTenantManager(t.TempDir(), "miaasd.org", "admin-tok", nil)
	if err != nil {
		t.Fatalf("NewTenantManager: %v", err)
	}
	tm.Stripe = StripeConfig{
		SecretKey:         "sk_test_123",
		PriceMonthly:      "price_monthly_7",
		PriceYearly:       "price_yearly_69",
		MonthlyPriceCents: 700,
		YearlyPriceCents:  6900,
		Currency:          "EUR",
	}

	// 1. Public pricing API
	req := httptest.NewRequest(http.MethodGet, "http://miaasd.org/api/cloud/pricing", nil)
	req.Host = "miaasd.org"
	rec := httptest.NewRecorder()
	tm.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/cloud/pricing = %d: %s", rec.Code, rec.Body.String())
	}
	var p PricingInfo
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("decode pricing: %v", err)
	}
	if p.MonthlyCents != 700 || p.YearlyCents != 6900 || p.YearlySavingsPercent != 18 || p.TrialDays != 30 {
		t.Fatalf("unexpected pricing info: %+v", p)
	}
	if !p.StripeEnabled || !p.MonthlyEnabled || !p.YearlyEnabled {
		t.Fatalf("expected stripe monthly & yearly enabled: %+v", p)
	}

	// 2. Landing page renders near-cost prices without unreplaced placeholders
	landReq := httptest.NewRequest(http.MethodGet, "http://miaasd.org/", nil)
	landReq.Host = "miaasd.org"
	landRec := httptest.NewRecorder()
	tm.ServeHTTP(landRec, landReq)
	if landRec.Code != http.StatusOK {
		t.Fatalf("GET / = %d", landRec.Code)
	}
	body := landRec.Body.Bytes()
	if bytes.Contains(body, []byte("{{")) {
		t.Fatalf("landing page contains unreplaced template placeholder")
	}
	for _, want := range []string{"€7", "€69", "5,75", "18%", "30 giorni"} {
		if !bytes.Contains(body, []byte(want)) {
			t.Fatalf("landing page missing expected pricing copy %q", want)
		}
	}
}

func TestCloudStripeLifecycleAndIdempotency(t *testing.T) {
	tm, err := NewTenantManager(t.TempDir(), "miaasd.org", "admin-tok", nil)
	if err != nil {
		t.Fatalf("NewTenantManager: %v", err)
	}
	tm.Stripe = StripeConfig{
		SecretKey:         "sk_test_123",
		WebhookSecret:     "whsec_test_secret",
		PriceMonthly:      "price_monthly_7",
		PriceYearly:       "price_yearly_69",
		MonthlyPriceCents: 700,
		YearlyPriceCents:  6900,
		Currency:          "EUR",
	}

	// Provision tenant
	provReq := httptest.NewRequest(http.MethodPost, "/api/cloud/tenants", bytes.NewBufferString(`{"slug":"asd-billing"}`))
	provReq.Header.Set("Authorization", "Bearer admin-tok")
	provRec := httptest.NewRecorder()
	tm.ServeHTTP(provRec, provReq)
	if provRec.Code != http.StatusCreated {
		t.Fatalf("provision = %d: %s", provRec.Code, provRec.Body.String())
	}

	sendWebhook := func(payload map[string]any) map[string]any {
		raw, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/api/cloud/billing/stripe-webhook", bytes.NewReader(raw))
		req.Header.Set("Stripe-Signature", signTestStripeWebhook(raw, tm.Stripe.WebhookSecret, time.Now().UTC().Unix()))
		rec := httptest.NewRecorder()
		tm.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("webhook %v = %d: %s", payload["type"], rec.Code, rec.Body.String())
		}
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out
	}

	// 1. checkout.session.completed activates yearly plan
	checkoutEvt := map[string]any{
		"id":   "evt_checkout_1",
		"type": "checkout.session.completed",
		"data": map[string]any{
			"object": map[string]any{
				"client_reference_id": "asd-billing",
				"customer":            "cus_123",
				"subscription":        "sub_123",
				"metadata":            map[string]string{"slug": "asd-billing", "plan": "saas_yearly"},
			},
		},
	}
	sendWebhook(checkoutEvt)
	tm.mu.RLock()
	rec1 := tm.records["asd-billing"]
	tm.mu.RUnlock()
	if rec1.Plan != "saas_yearly" || rec1.BillingStatus != "active" || rec1.EffectiveStatus(time.Now().UTC()) != "active" {
		t.Fatalf("unexpected record after checkout: %+v", rec1)
	}
	paidUntilAfterFirst := rec1.PaidUntil

	// 2. Duplicate delivery of evt_checkout_1 must be idempotent (must NOT double-extend PaidUntil)
	dupOut := sendWebhook(checkoutEvt)
	if dupOut["duplicate"] != true {
		t.Fatalf("expected duplicate=true on replay, got %+v", dupOut)
	}
	tm.mu.RLock()
	recAfterDup := tm.records["asd-billing"]
	tm.mu.RUnlock()
	if !recAfterDup.PaidUntil.Equal(paidUntilAfterFirst) {
		t.Fatalf("duplicate webhook modified PaidUntil: %v vs %v", recAfterDup.PaidUntil, paidUntilAfterFirst)
	}

	// 3. invoice.payment_failed marks past_due without immediate suspension
	sendWebhook(map[string]any{
		"id":   "evt_fail_1",
		"type": "invoice.payment_failed",
		"data": map[string]any{
			"object": map[string]any{
				"customer":     "cus_123",
				"subscription": "sub_123",
			},
		},
	})
	tm.mu.RLock()
	recFail := tm.records["asd-billing"]
	tm.mu.RUnlock()
	if recFail.BillingStatus != "past_due" || recFail.Suspended {
		t.Fatalf("expected past_due without immediate suspension, got %+v", recFail)
	}

	// 4. customer.subscription.updated syncs plan change to monthly + cancel_at_period_end
	nextEnd := time.Now().UTC().AddDate(0, 1, 0).Unix()
	sendWebhook(map[string]any{
		"id":   "evt_sub_upd_1",
		"type": "customer.subscription.updated",
		"data": map[string]any{
			"object": map[string]any{
				"id":                   "sub_123",
				"customer":             "cus_123",
				"status":               "active",
				"cancel_at_period_end": true,
				"current_period_end":   nextEnd,
				"items": map[string]any{
					"data": []map[string]any{
						{"price": map[string]any{"id": "price_monthly_7"}},
					},
				},
			},
		},
	})
	tm.mu.RLock()
	recUpd := tm.records["asd-billing"]
	tm.mu.RUnlock()
	if recUpd.Plan != "saas_monthly" || !recUpd.CancelAtPeriodEnd || recUpd.BillingStatus != "active" {
		t.Fatalf("expected monthly plan + cancel_at_period_end=true, got %+v", recUpd)
	}

	// 5. invoice.paid restores yearly plan when price_yearly is billed
	yearEnd := time.Now().UTC().AddDate(1, 0, 0).Unix()
	sendWebhook(map[string]any{
		"id":   "evt_inv_paid_1",
		"type": "invoice.paid",
		"data": map[string]any{
			"object": map[string]any{
				"customer":     "cus_123",
				"subscription": "sub_123",
				"lines": map[string]any{
					"data": []map[string]any{
						{
							"period": map[string]any{"end": yearEnd},
							"price":  map[string]any{"id": "price_yearly_69"},
						},
					},
				},
			},
		},
	})
	tm.mu.RLock()
	recPaid := tm.records["asd-billing"]
	tm.mu.RUnlock()
	if recPaid.Plan != "saas_yearly" || recPaid.BillingStatus != "active" || recPaid.Suspended {
		t.Fatalf("expected active saas_yearly after invoice.paid, got %+v", recPaid)
	}

	// 6. customer.subscription.deleted suspends tenant
	sendWebhook(map[string]any{
		"id":   "evt_sub_del_1",
		"type": "customer.subscription.deleted",
		"data": map[string]any{
			"object": map[string]any{
				"id":       "sub_123",
				"customer": "cus_123",
			},
		},
	})
	tm.mu.RLock()
	recDel := tm.records["asd-billing"]
	tm.mu.RUnlock()
	if !recDel.Suspended || recDel.BillingStatus != "canceled" || recDel.EffectiveStatus(time.Now().UTC()) != "suspended" {
		t.Fatalf("expected suspended+canceled after deletion, got %+v", recDel)
	}
}
