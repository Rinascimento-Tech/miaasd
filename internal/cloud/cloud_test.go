package cloud

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/baldarn/miaasd/internal/db"
)

func TestCloudMultiTenantIsolationAndBackupImport(t *testing.T) {
	tm, err := NewTenantManager(t.TempDir(), "miaasd.it", "admin-tok", nil)
	if err != nil {
		t.Fatalf("NewTenantManager: %v", err)
	}

	// Provision tenant "club-a"
	req := httptest.NewRequest(http.MethodPost, "/api/cloud/tenants", bytes.NewBufferString(`{"slug":"club-a"}`))
	req.Header.Set("Authorization", "Bearer admin-tok")
	rec := httptest.NewRecorder()
	tm.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("provision tenant = %d: %s", rec.Code, rec.Body.String())
	}

	// Route request to club-a.miaasd.it/api/status
	req = httptest.NewRequest(http.MethodGet, "http://club-a.miaasd.it/api/status", nil)
	req.Host = "club-a.miaasd.it"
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
	req = httptest.NewRequest(http.MethodGet, "http://club-a.miaasd.it/api/status", nil)
	req.Host = "club-a.miaasd.it"
	rec = httptest.NewRecorder()
	tm.ServeHTTP(rec, req)
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if st.NeedsSetup {
		t.Fatalf("expected imported tenant to have needs_setup=false")
	}

	// Self-service SaaS signup (30-day trial without admin token)
	signupReq := httptest.NewRequest(http.MethodPost, "/api/cloud/signup", bytes.NewBufferString(`{"club_name":"ASD Nuova","slug":"asd-nuova","owner_email":"info@nuova.it"}`))
	signupRec := httptest.NewRecorder()
	tm.ServeHTTP(signupRec, signupReq)
	if signupRec.Code != http.StatusCreated {
		t.Fatalf("saas signup = %d: %s", signupRec.Code, signupRec.Body.String())
	}

	// Suspend via billing webhook -> mutations blocked (402), GET still allowed (zero lock-in)
	whReq := httptest.NewRequest(http.MethodPost, "/api/cloud/billing/webhook", bytes.NewBufferString(`{"slug":"asd-nuova","action":"suspend"}`))
	whRec := httptest.NewRecorder()
	tm.ServeHTTP(whRec, whReq)
	if whRec.Code != http.StatusOK {
		t.Fatalf("suspend webhook = %d", whRec.Code)
	}
	mutReq := httptest.NewRequest(http.MethodPost, "http://asd-nuova.miaasd.it/api/groups", bytes.NewBufferString(`{"name":"Test"}`))
	mutReq.Host = "asd-nuova.miaasd.it"
	mutRec := httptest.NewRecorder()
	tm.ServeHTTP(mutRec, mutReq)
	if mutRec.Code != http.StatusPaymentRequired {
		t.Fatalf("expected 402 for suspended tenant mutation, got %d", mutRec.Code)
	}
}
