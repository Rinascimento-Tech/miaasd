package api_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/baldarn/miaasd/internal/api"
	"github.com/baldarn/miaasd/internal/db"
	"github.com/baldarn/miaasd/internal/storage"
)

func doJSON(t *testing.T, handler http.Handler, method, path string, body any, cookies []*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode json: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestEndToEndFlow(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	srv := api.NewServer(conn, ":memory:")
	h := srv.Routes(nil)

	// 1. Needs setup initially
	rec := doJSON(t, h, "GET", "/api/status", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status code = %d", rec.Code)
	}
	var st struct {
		NeedsSetup bool `json:"needs_setup"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if !st.NeedsSetup {
		t.Fatalf("expected needs_setup=true")
	}

	// 2. Complete setup
	rec = doJSON(t, h, "POST", "/api/setup", map[string]string{
		"club_name":   "ASD Test Volley",
		"season_name": "2026/27",
		"admin_name":  "Mario Rossi",
		"email":       "admin@asdtest.it",
		"password":    "segreto123",
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup code = %d, body = %s", rec.Code, rec.Body.String())
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatalf("expected session cookie")
	}

	// 3. Create group
	rec = doJSON(t, h, "POST", "/api/groups", map[string]string{
		"name":  "Under 14",
		"sport": "Pallavolo",
	}, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create group = %d, %s", rec.Code, rec.Body.String())
	}
	var grp struct{ ID string `json:"id"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &grp)

	// 4. Create enrollment form with fee
	rec = doJSON(t, h, "POST", "/api/enroll-forms", map[string]any{
		"title":             "Iscrizione Under 14",
		"group_id":          grp.ID,
		"default_fee_cents": 25000,
	}, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create enroll form = %d, %s", rec.Code, rec.Body.String())
	}
	var form struct{ Slug string `json:"slug"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &form)

	// 5. Public submission (no auth cookies)
	rec = doJSON(t, h, "POST", "/api/public/enroll/"+form.Slug, map[string]any{
		"first_name":         "Giulia",
		"last_name":          "Bianchi",
		"guardian_name":      "Luca Bianchi",
		"medical_expires_at": "2025-01-01",
		"privacy_accepted":   true,
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("public enroll = %d, %s", rec.Code, rec.Body.String())
	}

	// 6. Verify orders & record payment
	rec = doJSON(t, h, "GET", "/api/orders", nil, cookies)
	var orders []struct {
		ID          string `json:"id"`
		AmountCents int64  `json:"amount_cents"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &orders)
	if len(orders) != 1 || orders[0].AmountCents != 25000 {
		t.Fatalf("unexpected orders: %+v", orders)
	}

	rec = doJSON(t, h, "POST", "/api/orders/"+orders[0].ID+"/payments", map[string]any{
		"amount_cents": 15000,
		"method":       "bonifico",
		"paid_at":      "2026-12-11",
	}, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("payment = %d, %s", rec.Code, rec.Body.String())
	}
	var tx struct {
		ID            string `json:"id"`
		ReceiptNumber string `json:"receipt_number"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &tx)
	if tx.ReceiptNumber != "2026/0001" {
		t.Fatalf("expected receipt 2026/0001, got %s", tx.ReceiptNumber)
	}

	// 7. Verify dashboard KPIs
	rec = doJSON(t, h, "GET", "/api/dashboard", nil, cookies)
	var dash struct {
		AthletesCount    int            `json:"athletes_count"`
		GroupsCount      int            `json:"groups_count"`
		CollectedCents   int64          `json:"collected_cents"`
		OutstandingCents int64          `json:"outstanding_cents"`
		Medical          map[string]int `json:"medical"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &dash)
	if dash.AthletesCount != 1 || dash.GroupsCount != 1 {
		t.Fatalf("unexpected counts: %+v", dash)
	}
	if dash.CollectedCents != 15000 || dash.OutstandingCents != 10000 {
		t.Fatalf("unexpected cashflow: %+v", dash)
	}
	if dash.Medical["expired"] != 1 {
		t.Fatalf("expected 1 expired medical cert, got %+v", dash.Medical)
	}
}

func doUpload(t *testing.T, handler http.Handler, entityType, entityID, label, filename string, content []byte, cookies []*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("entity_type", entityType)
	_ = mw.WriteField("entity_id", entityID)
	if label != "" {
		_ = mw.WriteField("label", label)
	}
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	if _, err := fw.Write(content); err != nil {
		t.Fatalf("write file: %v", err)
	}
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/attachments", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestAttachmentsClubProfileAndZipBackup(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	st, err := storage.NewLocalFS(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocalFS: %v", err)
	}
	srv := api.NewServer(conn, ":memory:", st)
	h := srv.Routes(nil)

	// Setup
	rec := doJSON(t, h, "POST", "/api/setup", map[string]string{
		"club_name":   "ASD Pallavolo Milano",
		"season_name": "2026/27",
		"admin_name":  "Elena Verdi",
		"email":       "admin@volley.it",
		"password":    "password123",
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup = %d: %s", rec.Code, rec.Body.String())
	}
	cookies := rec.Result().Cookies()

	// 1. Update complete Italian ASD fiscal profile (#4)
	rec = doJSON(t, h, "PUT", "/api/club", map[string]any{
		"name":               "ASD Pallavolo Milano",
		"legal_form":         "ASD",
		"foundation_year":    2011,
		"tax_code":           "97000000151",
		"vat_number":         "01234567890",
		"email":              "info@volley.it",
		"pec":                "asdvolley@pec.it",
		"phone":              "02 123456",
		"address":            "Via Roma 10",
		"city":               "20100 Milano (MI)",
		"accounting_regime":  "cassa",
		"fiscal_regime":      "l398_1991",
		"ateco_code":         "93.12.00",
		"sdi_code":           "0000000",
		"president_name":     "Elena Verdi",
		"president_tax_code": "VRDLNE80A41F205Z",
		"bank_name":          "Banca Etica",
		"iban":               "IT60X0542811101000000123456",
		"sports":             []string{"Pallavolo", "Beach Volley"},
		"affiliations": []map[string]string{
			{"entity": "FIPAV", "code": "030150123"},
			{"entity": "CSI", "code": "MI-999"},
		},
		"brand_color": "#1D4ED8",
	}, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("update club = %d: %s", rec.Code, rec.Body.String())
	}
	var club api.Club
	_ = json.Unmarshal(rec.Body.Bytes(), &club)
	if club.LegalForm != "ASD" || club.FoundationYear != 2011 || club.PEC != "asdvolley@pec.it" || club.BrandColor != "#1d4ed8" {
		t.Fatalf("unexpected club profile: %+v", club)
	}
	if len(club.Sports) != 2 || len(club.Affiliations) != 2 || !strings.Contains(club.Federation, "FIPAV") {
		t.Fatalf("unexpected sports/affiliations: %+v", club)
	}

	// 2. Upload logo & president signature (#3 + #4)
	minimalPNG := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D}
	// Reject invalid content type for logo
	badRec := doUpload(t, h, "club_logo", club.ID, "", "bad.txt", []byte("not an image"), cookies)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for text logo, got %d", badRec.Code)
	}

	logoRec := doUpload(t, h, "club_logo", club.ID, "", "logo.png", minimalPNG, cookies)
	if logoRec.Code != http.StatusCreated {
		t.Fatalf("upload logo = %d: %s", logoRec.Code, logoRec.Body.String())
	}
	sigRec := doUpload(t, h, "club_signature", club.ID, "", "firma.png", minimalPNG, cookies)
	if sigRec.Code != http.StatusCreated {
		t.Fatalf("upload signature = %d: %s", sigRec.Code, sigRec.Body.String())
	}

	// Verify club returns logo_url and signature_url and they are downloadable
	rec = doJSON(t, h, "GET", "/api/club", nil, cookies)
	_ = json.Unmarshal(rec.Body.Bytes(), &club)
	if club.LogoURL == "" || club.SignatureURL == "" {
		t.Fatalf("expected logo_url and signature_url, got %+v", club)
	}
	dlReq := httptest.NewRequest(http.MethodGet, club.LogoURL, nil)
	for _, c := range cookies {
		dlReq.AddCookie(c)
	}
	dlRec := httptest.NewRecorder()
	h.ServeHTTP(dlRec, dlReq)
	if dlRec.Code != http.StatusOK || dlRec.Header().Get("Content-Type") != "image/png" || !bytes.Equal(dlRec.Body.Bytes(), minimalPNG) {
		t.Fatalf("download logo failed: code=%d ct=%s", dlRec.Code, dlRec.Header().Get("Content-Type"))
	}

	// 3. Create athlete, medical cert with PDF attachment, and athlete document
	rec = doJSON(t, h, "POST", "/api/athletes", map[string]any{
		"first_name": "Marco",
		"last_name":  "Neri",
	}, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create athlete = %d: %s", rec.Code, rec.Body.String())
	}
	var ath struct{ ID string `json:"id"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &ath)

	rec = doJSON(t, h, "POST", "/api/athletes/"+ath.ID+"/medical", map[string]string{
		"cert_type":  "agonistico",
		"expires_at": "2027-06-30",
	}, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("add medical = %d: %s", rec.Code, rec.Body.String())
	}
	var med struct{ ID string `json:"id"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &med)

	minimalPDF := []byte("%PDF-1.4\n%test\n")
	rec = doUpload(t, h, "medical_certificate", med.ID, "Certificato agonistico", "visita.pdf", minimalPDF, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload med pdf = %d: %s", rec.Code, rec.Body.String())
	}
	rec = doUpload(t, h, "athlete_document", ath.ID, "Carta d'identità", "ci.pdf", minimalPDF, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload athlete doc = %d: %s", rec.Code, rec.Body.String())
	}

	// Verify athlete list exposes medical_attachment_url
	rec = doJSON(t, h, "GET", "/api/athletes", nil, cookies)
	var athletes []api.Athlete
	_ = json.Unmarshal(rec.Body.Bytes(), &athletes)
	if len(athletes) != 1 || athletes[0].MedicalAttachmentURL == "" {
		t.Fatalf("expected medical_attachment_url on athlete, got %+v", athletes)
	}

	// 4. Create order & payment and verify receipt includes logo_url, signature_url, brand_color
	rec = doJSON(t, h, "POST", "/api/orders", map[string]any{
		"athlete_id":   ath.ID,
		"title":        "Quota annuale",
		"amount_cents": 20000,
	}, cookies)
	var ord struct{ ID string `json:"id"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &ord)

	rec = doJSON(t, h, "POST", "/api/orders/"+ord.ID+"/payments", map[string]any{
		"amount_cents": 20000,
		"method":       "bonifico",
		"paid_at":      "2026-12-11",
	}, cookies)
	var pay struct{ ID string `json:"id"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &pay)

	rec = doJSON(t, h, "GET", "/api/receipts/"+pay.ID, nil, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("get receipt = %d: %s", rec.Code, rec.Body.String())
	}
	var receipt struct {
		Club api.Club `json:"club"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &receipt)
	if receipt.Club.LogoURL == "" || receipt.Club.SignatureURL == "" || receipt.Club.BrandColor != "#1d4ed8" || receipt.Club.PEC != "asdvolley@pec.it" {
		t.Fatalf("receipt missing club branding/fiscal info: %+v", receipt.Club)
	}

	// 5. Full ZIP backup must include miaasd.db + 4 uploaded files
	bReq := httptest.NewRequest(http.MethodGet, "/api/club/backup", nil)
	for _, c := range cookies {
		bReq.AddCookie(c)
	}
	bRec := httptest.NewRecorder()
	h.ServeHTTP(bRec, bReq)
	if bRec.Code != http.StatusOK || bRec.Header().Get("Content-Type") != "application/zip" {
		t.Fatalf("zip backup failed: code=%d ct=%s", bRec.Code, bRec.Header().Get("Content-Type"))
	}
	zr, err := zip.NewReader(bytes.NewReader(bRec.Body.Bytes()), int64(bRec.Body.Len()))
	if err != nil {
		t.Fatalf("invalid zip archive: %v", err)
	}
	hasDB := false
	uploadsCount := 0
	for _, f := range zr.File {
		if f.Name == "miaasd.db" {
			hasDB = true
		}
		if strings.HasPrefix(f.Name, "uploads/") {
			uploadsCount++
		}
	}
	if !hasDB || uploadsCount != 4 {
		t.Fatalf("unexpected zip contents: hasDB=%v uploadsCount=%d", hasDB, uploadsCount)
	}
}
