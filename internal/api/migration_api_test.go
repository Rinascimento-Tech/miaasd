package api_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Rinascimento-Tech/miaasd/internal/api"
	"github.com/Rinascimento-Tech/miaasd/internal/db"
	"github.com/Rinascimento-Tech/miaasd/internal/storage"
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

func TestGoleeZIPHistoricalInstallmentsPDFsAndDryRunDiff(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()
	srv := api.NewServer(conn, ":memory:")
	uploadDir := t.TempDir()
	st, err := storage.NewLocalFS(uploadDir)
	if err != nil {
		t.Fatalf("NewLocalFS: %v", err)
	}
	srv.Store = st
	handler := srv.Routes(nil)

	setupRec := doJSON(t, handler, http.MethodPost, "/api/setup", map[string]any{
		"club_name":   "ASD Golee Migration",
		"season_name": "2026/27",
		"admin_name":  "Admin",
		"email":       "golee@test.it",
		"password":    "secret123",
	}, nil)
	if setupRec.Code != http.StatusCreated {
		t.Fatalf("setup failed: %d %s", setupRec.Code, setupRec.Body.String())
	}
	cookies := setupRec.Result().Cookies()

	upload := func(endpoint, filename string, data []byte, fields map[string]string) *httptest.ResponseRecorder {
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

	pdfBytes := []byte("%PDF-1.4\n1 0 obj\n<<>>\nendobj\n%%EOF\n")
	buildZip := func(emailGiulia, phoneGiulia string) []byte {
		var zipBuf bytes.Buffer
		zw := zip.NewWriter(&zipBuf)
		add := func(name string, b []byte) {
			f, _ := zw.Create(name)
			_, _ = f.Write(b)
		}
		add("tesserati.csv", []byte(strings.Join([]string{
			"ID Tesserato;Cognome;Nome;Codice Fiscale;Email;Cellulare;Tipologia visita medica;Scadenza visita medica;Squadre assegnate",
			"GOL-1;Bianchi;Giulia;BNCGLI12C55F205X;" + emailGiulia + ";" + phoneGiulia + ";Agonistico;15/10/2026;Under 15",
		}, "\n")))
		add("rate_storiche.csv", []byte(strings.Join([]string{
			"Codice Fiscale;Stagione sportiva;Quota stagionale;Descrizione rata;Importo rata;Importo pagato rata;Stato rata;Scadenza rata;Data pagamento;Modalita versamento;Numero ricevuta",
			"BNCGLI12C55F205X;2025/26;Quota 2025/26;Rata 1;150,00;150,00;Pagato;15/09/2025;10/09/2025;Bonifico;RIC-2025-001",
			"BNCGLI12C55F205X;2025/26;Quota 2025/26;Rata 2;150,00;150,00;Pagato;15/01/2026;12/01/2026;POS;RIC-2026-002",
			"BNCGLI12C55F205X;2026/27;Quota 2026/27;Rata 1;180,00;0,00;Da pagare;15/09/2026;;;",
		}, "\n")))
		add("visite_mediche/BNCGLI12C55F205X.pdf", pdfBytes)
		add("ricevute/RIC-2025-001.pdf", pdfBytes)
		_ = zw.Close()
		return zipBuf.Bytes()
	}

	zipV1 := buildZip("giulia.old@example.test", "3331110000")

	// 1. Dry-run preview on fresh DB
	prevRec := upload("/api/import/preview", "golee_full.zip", zipV1, map[string]string{"preset": "auto"})
	if prevRec.Code != http.StatusOK {
		t.Fatalf("preview failed: %d %s", prevRec.Code, prevRec.Body.String())
	}
	var prev struct {
		PresetID string `json:"preset_id"`
		DryRun   struct {
			AthletesCreate     int `json:"athletes_create"`
			MedicalCertsCreate int `json:"medical_certs_create"`
			MedicalPDFsAttach  int `json:"medical_pdfs_attach"`
			SeasonsCreate      int `json:"seasons_create"`
			OrdersCreate       int `json:"orders_create"`
			TransactionsCreate int `json:"transactions_create"`
			ReceiptPDFsAttach  int `json:"receipt_pdfs_attach"`
			DiffTotal          int `json:"diff_total"`
			DiffItems          []struct {
				Action            string   `json:"action"`
				AthleteName       string   `json:"athlete_name"`
				MedicalPDF        string   `json:"medical_pdf"`
				InstallmentsToAdd []string `json:"installments_to_add"`
				ReceiptPDFs       []string `json:"receipt_pdfs"`
				FieldChanges      []struct {
					Field string `json:"field"`
					Old   string `json:"old"`
					New   string `json:"new"`
				} `json:"field_changes"`
			} `json:"diff_items"`
		} `json:"dry_run"`
	}
	if err := json.Unmarshal(prevRec.Body.Bytes(), &prev); err != nil {
		t.Fatalf("decode preview: %v", err)
	}
	if prev.PresetID != "golee" {
		t.Fatalf("expected golee preset, got %q", prev.PresetID)
	}
	dr := prev.DryRun
	if dr.AthletesCreate != 1 || dr.SeasonsCreate != 1 || dr.OrdersCreate != 3 || dr.TransactionsCreate != 2 ||
		dr.MedicalCertsCreate != 1 || dr.MedicalPDFsAttach != 1 || dr.ReceiptPDFsAttach != 1 {
		t.Fatalf("unexpected dry_run summary: %+v", dr)
	}
	if dr.DiffTotal != 1 || len(dr.DiffItems) != 1 || dr.DiffItems[0].Action != "create" ||
		dr.DiffItems[0].MedicalPDF != "BNCGLI12C55F205X.pdf" || len(dr.DiffItems[0].InstallmentsToAdd) != 3 || len(dr.DiffItems[0].ReceiptPDFs) != 1 {
		t.Fatalf("unexpected diff_items: %+v", dr.DiffItems)
	}

	// 2. Commit Golee ZIP bundle
	commitRec := upload("/api/import/commit", "golee_full.zip", zipV1, map[string]string{"preset": "auto"})
	if commitRec.Code != http.StatusOK {
		t.Fatalf("commit failed: %d %s", commitRec.Code, commitRec.Body.String())
	}
	var cres struct {
		Created             int `json:"created"`
		SeasonsCreated      int `json:"seasons_created"`
		OrdersCreated       int `json:"orders_created"`
		TransactionsCreated int `json:"transactions_created"`
		MedicalCertsCreated int `json:"medical_certs_created"`
		MedicalPDFsAttached int `json:"medical_pdfs_attached"`
		ReceiptPDFsAttached int `json:"receipt_pdfs_attached"`
	}
	_ = json.Unmarshal(commitRec.Body.Bytes(), &cres)
	if cres.Created != 1 || cres.SeasonsCreated != 1 || cres.OrdersCreated != 3 || cres.TransactionsCreated != 2 ||
		cres.MedicalCertsCreated != 1 || cres.MedicalPDFsAttached != 1 || cres.ReceiptPDFsAttached != 1 {
		t.Fatalf("unexpected commit result: %+v", cres)
	}

	// Verify medical PDF is linked and downloadable
	var medAttID string
	if err := srv.DB.QueryRow(`SELECT attachment_id FROM medical_certificates WHERE expires_at = '2026-10-15'`).Scan(&medAttID); err != nil || medAttID == "" {
		t.Fatalf("expected linked medical attachment_id, got %q err=%v", medAttID, err)
	}
	dlReq := httptest.NewRequest(http.MethodGet, "/api/attachments/"+medAttID, nil)
	for _, c := range cookies {
		dlReq.AddCookie(c)
	}
	dlRec := httptest.NewRecorder()
	handler.ServeHTTP(dlRec, dlReq)
	if dlRec.Code != http.StatusOK || !bytes.HasPrefix(dlRec.Body.Bytes(), []byte("%PDF-")) {
		t.Fatalf("expected downloadable PDF, got %d %q", dlRec.Code, dlRec.Body.String())
	}

	// Verify historical season was created as inactive
	var histActive int
	if err := srv.DB.QueryRow(`SELECT is_active FROM seasons WHERE name = '2025/26'`).Scan(&histActive); err != nil || histActive != 0 {
		t.Fatalf("expected inactive historical season 2025/26, got active=%d err=%v", histActive, err)
	}

	// 3. Dry-run diff preview for update mode with changed email & phone
	zipV2 := buildZip("giulia.new@example.test", "3339998888")
	prevUpdRec := upload("/api/import/preview", "golee_full.zip", zipV2, map[string]string{
		"preset":         "golee",
		"duplicate_mode": "update",
	})
	if prevUpdRec.Code != http.StatusOK {
		t.Fatalf("update preview failed: %d %s", prevUpdRec.Code, prevUpdRec.Body.String())
	}
	var prevUpd struct {
		DryRun struct {
			AthletesUpdate     int `json:"athletes_update"`
			OrdersCreate       int `json:"orders_create"`
			TransactionsCreate int `json:"transactions_create"`
			MedicalPDFsAttach  int `json:"medical_pdfs_attach"`
			ReceiptPDFsAttach  int `json:"receipt_pdfs_attach"`
			DiffItems          []struct {
				Action       string `json:"action"`
				FieldChanges []struct {
					Field string `json:"field"`
					Old   string `json:"old"`
					New   string `json:"new"`
				} `json:"field_changes"`
			} `json:"diff_items"`
		} `json:"dry_run"`
	}
	_ = json.Unmarshal(prevUpdRec.Body.Bytes(), &prevUpd)
	if prevUpd.DryRun.AthletesUpdate != 1 || prevUpd.DryRun.OrdersCreate != 0 || prevUpd.DryRun.TransactionsCreate != 0 ||
		prevUpd.DryRun.MedicalPDFsAttach != 0 || prevUpd.DryRun.ReceiptPDFsAttach != 0 {
		t.Fatalf("expected idempotent update dry-run, got %+v", prevUpd.DryRun)
	}
	if len(prevUpd.DryRun.DiffItems) != 1 || prevUpd.DryRun.DiffItems[0].Action != "update" || len(prevUpd.DryRun.DiffItems[0].FieldChanges) != 2 {
		t.Fatalf("expected 2 field diffs (email, phone), got %+v", prevUpd.DryRun.DiffItems)
	}
	if prevUpd.DryRun.DiffItems[0].FieldChanges[0].Field != "email" ||
		prevUpd.DryRun.DiffItems[0].FieldChanges[0].Old != "giulia.old@example.test" ||
		prevUpd.DryRun.DiffItems[0].FieldChanges[0].New != "giulia.new@example.test" {
		t.Fatalf("unexpected email diff: %+v", prevUpd.DryRun.DiffItems[0].FieldChanges)
	}
}
