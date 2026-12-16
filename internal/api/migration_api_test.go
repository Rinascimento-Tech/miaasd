package api_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/Rinascimento-Tech/miaasd/internal/api"
	"github.com/Rinascimento-Tech/miaasd/internal/db"
)

func TestCompetitorMigrationImportAndRollback(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()
	srv := api.NewServer(conn, ":memory:")
	handler := srv.Routes(nil)

	// Setup org & admin session
	setupRec := doJSON(t, handler, http.MethodPost, "/api/setup", map[string]any{
		"club_name":   "ASD Migration Test",
		"season_name": "2026/27",
		"admin_name":  "Admin",
		"email":       "mig@test.it",
		"password":    "secret123",
	}, nil)
	if setupRec.Code != http.StatusCreated {
		t.Fatalf("setup failed: %d %s", setupRec.Code, setupRec.Body.String())
	}
	cookies := setupRec.Result().Cookies()

	// 1. GET /api/import/presets
	presetsRec := doJSON(t, handler, http.MethodGet, "/api/import/presets", nil, cookies)
	if presetsRec.Code != http.StatusOK {
		t.Fatalf("presets failed: %d %s", presetsRec.Code, presetsRec.Body.String())
	}
	var presets []struct {
		ID          string   `json:"id"`
		Name        string   `json:"name"`
		ExportSteps []string `json:"export_steps"`
	}
	if err := json.Unmarshal(presetsRec.Body.Bytes(), &presets); err != nil {
		t.Fatalf("decode presets: %v", err)
	}
	if len(presets) != 10 {
		t.Fatalf("expected 10 presets, got %d", len(presets))
	}

	uploadFixture := func(endpoint, filename string, data []byte, fields map[string]string) *httptest.ResponseRecorder {
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		fw, _ := mw.CreateFormFile("file", filename)
		_, _ = fw.Write(data)
		for k, v := range fields {
			_ = mw.WriteField(k, v)
		}
		_ = mw.Close()
		req := httptest.NewRequest(http.MethodPost, endpoint, &body)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		for _, c := range cookies {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// 2. Preview AssoFacile fixture -> auto-detect + dry-run counts
	afData, err := os.ReadFile(filepath.Join("..", "migration", "testdata", "assofacile_soci.csv"))
	if err != nil {
		t.Fatalf("read assofacile fixture: %v", err)
	}
	prevRec := uploadFixture("/api/import/preview", "assofacile_soci.csv", afData, map[string]string{"preset": "auto"})
	if prevRec.Code != http.StatusOK {
		t.Fatalf("preview failed: %d %s", prevRec.Code, prevRec.Body.String())
	}
	var prevResp struct {
		PresetID     string `json:"preset_id"`
		AutoDetected bool   `json:"auto_detected"`
		DryRun       struct {
			AthletesCreate     int `json:"athletes_create"`
			GroupsCreate       int `json:"groups_create"`
			MedicalCertsCreate int `json:"medical_certs_create"`
			OrdersCreate       int `json:"orders_create"`
			TransactionsCreate int `json:"transactions_create"`
			LibroSociCreate    int `json:"libro_soci_create"`
		} `json:"dry_run"`
	}
	if err := json.Unmarshal(prevRec.Body.Bytes(), &prevResp); err != nil {
		t.Fatalf("decode preview: %v", err)
	}
	if prevResp.PresetID != "assofacile" || !prevResp.AutoDetected {
		t.Fatalf("expected assofacile auto-detect, got %+v", prevResp)
	}
	if prevResp.DryRun.AthletesCreate != 2 || prevResp.DryRun.GroupsCreate != 2 ||
		prevResp.DryRun.MedicalCertsCreate != 2 || prevResp.DryRun.OrdersCreate != 2 ||
		prevResp.DryRun.TransactionsCreate != 2 || prevResp.DryRun.LibroSociCreate != 2 {
		t.Fatalf("unexpected dry_run: %+v", prevResp.DryRun)
	}

	// 3. Commit AssoFacile fixture (multi-entity transaction)
	commitRec := uploadFixture("/api/import/commit", "assofacile_soci.csv", afData, map[string]string{
		"preset":         "auto",
		"duplicate_mode": "skip",
	})
	if commitRec.Code != http.StatusOK {
		t.Fatalf("commit failed: %d %s", commitRec.Code, commitRec.Body.String())
	}
	var commitResp struct {
		Created             int `json:"created"`
		Updated             int `json:"updated"`
		Skipped             int `json:"skipped"`
		GroupsCreated       int `json:"groups_created"`
		MedicalCertsCreated int `json:"medical_certs_created"`
		OrdersCreated       int `json:"orders_created"`
		TransactionsCreated int `json:"transactions_created"`
		LibroSociCreated    int `json:"libro_soci_created"`
	}
	if err := json.Unmarshal(commitRec.Body.Bytes(), &commitResp); err != nil {
		t.Fatalf("decode commit: %v", err)
	}
	if commitResp.Created != 2 || commitResp.GroupsCreated != 2 || commitResp.MedicalCertsCreated != 2 ||
		commitResp.OrdersCreated != 2 || commitResp.TransactionsCreated != 2 || commitResp.LibroSociCreated != 2 {
		t.Fatalf("unexpected commit result: %+v", commitResp)
	}

	// Verify Libro Soci & Orders were actually created in DB
	lsRec := doJSON(t, handler, http.MethodGet, "/api/governance/libro-soci", nil, cookies)
	if lsRec.Code != http.StatusOK {
		t.Fatalf("libro-soci list: %d %s", lsRec.Code, lsRec.Body.String())
	}
	var lsItems []map[string]any
	_ = json.Unmarshal(lsRec.Body.Bytes(), &lsItems)
	if len(lsItems) != 2 {
		t.Fatalf("expected 2 libro_soci entries, got %d", len(lsItems))
	}

	ordersRec := doJSON(t, handler, http.MethodGet, "/api/orders", nil, cookies)
	var orderItems []map[string]any
	_ = json.Unmarshal(ordersRec.Body.Bytes(), &orderItems)
	if len(orderItems) != 2 {
		t.Fatalf("expected 2 orders, got %d", len(orderItems))
	}

	// 4. Duplicate handling: re-import with duplicate_mode=update (no duplicate med certs, orders, or libro soci)
	updRec := uploadFixture("/api/import/commit", "assofacile_soci.csv", afData, map[string]string{
		"preset":            "assofacile",
		"duplicate_mode":    "update",
		"import_fees":       "true",
		"import_libro_soci": "true",
	})
	if updRec.Code != http.StatusOK {
		t.Fatalf("update commit failed: %d %s", updRec.Code, updRec.Body.String())
	}
	var updResp struct {
		Created             int `json:"created"`
		Updated             int `json:"updated"`
		MedicalCertsCreated int `json:"medical_certs_created"`
		OrdersCreated       int `json:"orders_created"`
		LibroSociCreated    int `json:"libro_soci_created"`
	}
	_ = json.Unmarshal(updRec.Body.Bytes(), &updResp)
	if updResp.Updated != 2 || updResp.Created != 0 || updResp.MedicalCertsCreated != 0 || updResp.OrdersCreated != 0 || updResp.LibroSociCreated != 0 {
		t.Fatalf("unexpected update result: %+v", updResp)
	}

	// 5. Rollback on fatal DB error: drop a trigger that aborts on the 2nd athlete insert
	_, err = srv.DB.Exec(`
		CREATE TRIGGER test_abort_second_athlete
		BEFORE INSERT ON athletes
		WHEN NEW.tax_code = 'VRDLCU10A01F205Z'
		BEGIN
			SELECT RAISE(ABORT, 'simulated fatal db error');
		END;
	`)
	if err != nil {
		t.Fatalf("create trigger: %v", err)
	}
	goleeData, err := os.ReadFile(filepath.Join("..", "migration", "testdata", "golee_tesserati.csv"))
	if err != nil {
		t.Fatalf("read golee fixture: %v", err)
	}
	failRec := uploadFixture("/api/import/commit", "golee_tesserati.csv", goleeData, map[string]string{"preset": "auto"})
	if failRec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 on fatal DB error, got %d %s", failRec.Code, failRec.Body.String())
	}
	// Verify the 1st athlete from Golee (BNCGLI12C55F205X) was rolled back!
	var count int
	_ = srv.DB.QueryRow(`SELECT COUNT(*) FROM athletes WHERE tax_code = 'BNCGLI12C55F205X'`).Scan(&count)
	if count != 0 {
		t.Fatalf("expected transaction rollback (0 rows for BNCGLI12C55F205X), found %d", count)
	}
}
