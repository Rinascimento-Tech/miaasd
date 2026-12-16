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

	"github.com/Rinascimento-Tech/miaasd/internal/api"
	"github.com/Rinascimento-Tech/miaasd/internal/db"
	"github.com/Rinascimento-Tech/miaasd/internal/storage"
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

	// 5. Public submission (no auth cookies) — verify missing required consent is rejected
	rec = doJSON(t, h, "POST", "/api/public/enroll/"+form.Slug, map[string]any{
		"first_name":         "Giulia",
		"last_name":          "Bianchi",
		"guardian_name":      "Luca Bianchi",
		"medical_expires_at": "2025-01-01",
		"privacy_accepted":   true,
	}, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when required club_regulation consent missing, got %d", rec.Code)
	}

	rec = doJSON(t, h, "POST", "/api/public/enroll/"+form.Slug, map[string]any{
		"first_name":         "Giulia",
		"last_name":          "Bianchi",
		"guardian_name":      "Luca Bianchi",
		"medical_expires_at": "2025-01-01",
		"consents_accepted": map[string]bool{
			"gdpr_privacy":    true,
			"club_regulation": true,
		},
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

func TestImportExportAndStaffRBAC(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	srv := api.NewServer(conn, ":memory:", nil)
	srv.AllowLocalRelay = true
	h := srv.Routes(nil)

	rec := doJSON(t, h, "POST", "/api/setup", map[string]string{
		"club_name":   "ASD Test RBAC",
		"season_name": "2026/27",
		"admin_name":  "Admin Boss",
		"email":       "admin@rbac.it",
		"password":    "password123",
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup = %d: %s", rec.Code, rec.Body.String())
	}
	adminCookies := rec.Result().Cookies()

	// 1. Bulk CSV import preview + commit (#5)
	csvBody := "Nome;Cognome;Codice Fiscale;Data Nascita;Scadenza Visita;Gruppo\n" +
		"Sara;Galli;GLLSRA12A41F205A;01/01/2012;30/06/2027;Under 16\n" +
		"Luca;Moretti;MRTLCA11B02F205B;02/02/2011;15/05/2027;Under 18\n"

	uploadCSV := func(path string, extra map[string]string) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		for k, v := range extra {
			_ = mw.WriteField(k, v)
		}
		fw, _ := mw.CreateFormFile("file", "roster.csv")
		_, _ = fw.Write([]byte(csvBody))
		_ = mw.Close()
		req := httptest.NewRequest(http.MethodPost, path, &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		for _, c := range adminCookies {
			req.AddCookie(c)
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		return rr
	}

	prevRec := uploadCSV("/api/athletes/import/preview", nil)
	if prevRec.Code != http.StatusOK {
		t.Fatalf("preview = %d: %s", prevRec.Code, prevRec.Body.String())
	}
	commitRec := uploadCSV("/api/athletes/import/commit", map[string]string{"duplicate_mode": "skip"})
	if commitRec.Code != http.StatusOK {
		t.Fatalf("commit = %d: %s", commitRec.Code, commitRec.Body.String())
	}
	var impRes struct {
		Created int `json:"created"`
		Skipped int `json:"skipped"`
	}
	_ = json.Unmarshal(commitRec.Body.Bytes(), &impRes)
	if impRes.Created != 2 {
		t.Fatalf("expected 2 created athletes, got %+v", impRes)
	}
	// Re-importing same CSV with skip should skip both duplicates
	commitRec2 := uploadCSV("/api/athletes/import/commit", map[string]string{"duplicate_mode": "skip"})
	_ = json.Unmarshal(commitRec2.Body.Bytes(), &impRes)
	if impRes.Created != 0 || impRes.Skipped != 2 {
		t.Fatalf("expected 0 created, 2 skipped on re-import, got %+v", impRes)
	}

	// Export XLSX must return valid zip/xlsx
	expReq := httptest.NewRequest(http.MethodGet, "/api/athletes/export?format=xlsx&scope=athletes", nil)
	for _, c := range adminCookies {
		expReq.AddCookie(c)
	}
	expRec := httptest.NewRecorder()
	h.ServeHTTP(expRec, expReq)
	if expRec.Code != http.StatusOK || !strings.Contains(expRec.Header().Get("Content-Type"), "spreadsheetml") {
		t.Fatalf("export xlsx failed: code=%d ct=%s", expRec.Code, expRec.Header().Get("Content-Type"))
	}

	// 2. Staff & RBAC (#6): assign coach to Under 16 only
	rec = doJSON(t, h, "GET", "/api/groups", nil, adminCookies)
	var groups []api.Group
	_ = json.Unmarshal(rec.Body.Bytes(), &groups)
	var u16ID, u18ID string
	for _, g := range groups {
		if g.Name == "Under 16" {
			u16ID = g.ID
		} else if g.Name == "Under 18" {
			u18ID = g.ID
		}
	}
	if u16ID == "" || u18ID == "" {
		t.Fatalf("expected auto-created groups Under 16 and Under 18, got %+v", groups)
	}

	rec = doJSON(t, h, "POST", "/api/staff", map[string]any{
		"category":      "technical",
		"first_name":    "Paolo",
		"last_name":     "Coach",
		"email":         "coach@rbac.it",
		"qualification": "FIPAV 1° grado",
		"group_ids":     []string{u16ID},
	}, adminCookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create staff = %d: %s", rec.Code, rec.Body.String())
	}
	var stMember api.StaffMember
	_ = json.Unmarshal(rec.Body.Bytes(), &stMember)

	rec = doJSON(t, h, "POST", "/api/users/invite", map[string]string{
		"name":     "Paolo Coach",
		"email":    "coach@rbac.it",
		"role":     "coach",
		"staff_id": stMember.ID,
	}, adminCookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("invite = %d: %s", rec.Code, rec.Body.String())
	}
	var inv api.UserInvite
	_ = json.Unmarshal(rec.Body.Bytes(), &inv)

	// Coach accepts invite
	rec = doJSON(t, h, "POST", "/api/public/invite/"+inv.Token, map[string]string{
		"name":     "Paolo Coach",
		"password": "coachpassword",
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("accept invite = %d: %s", rec.Code, rec.Body.String())
	}
	coachCookies := rec.Result().Cookies()

	// Coach cannot access finance or update club (403)
	if r := doJSON(t, h, "GET", "/api/orders", nil, coachCookies); r.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for coach on /api/orders, got %d", r.Code)
	}
	if r := doJSON(t, h, "PUT", "/api/club", map[string]string{"name": "Hack"}, coachCookies); r.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for coach on PUT /api/club, got %d", r.Code)
	}

	// Coach only sees Under 16 group and its 1 athlete
	rec = doJSON(t, h, "GET", "/api/groups", nil, coachCookies)
	var coachGroups []api.Group
	_ = json.Unmarshal(rec.Body.Bytes(), &coachGroups)
	if len(coachGroups) != 1 || coachGroups[0].ID != u16ID {
		t.Fatalf("coach should only see Under 16, got %+v", coachGroups)
	}
	rec = doJSON(t, h, "GET", "/api/athletes", nil, coachCookies)
	var coachAthletes []api.Athlete
	_ = json.Unmarshal(rec.Body.Bytes(), &coachAthletes)
	if len(coachAthletes) != 1 || coachAthletes[0].FirstName != "Sara" {
		t.Fatalf("coach should only see Sara (Under 16), got %+v", coachAthletes)
	}

	// Coach can create event for Under 16, forbidden for Under 18
	if r := doJSON(t, h, "POST", "/api/events", map[string]string{
		"group_id": u18ID, "title": "Allenamento U18", "starts_at": "2026-12-20T18:00",
	}, coachCookies); r.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for coach creating U18 event, got %d", r.Code)
	}
	if r := doJSON(t, h, "POST", "/api/events", map[string]string{
		"group_id": u16ID, "title": "Allenamento U16", "starts_at": "2026-12-20T18:00",
	}, coachCookies); r.Code != http.StatusCreated {
		t.Fatalf("expected 201 for coach creating U16 event, got %d: %s", r.Code, r.Body.String())
	}
}

func TestAdvancedEnrollmentConsentsApprovalAndRenewal(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	srv := api.NewServer(conn, ":memory:", nil)
	srv.AllowLocalRelay = true
	h := srv.Routes(nil)

	rec := doJSON(t, h, "POST", "/api/setup", map[string]string{
		"club_name":   "ASD Enroll Test",
		"season_name": "2026/27",
		"admin_name":  "Admin",
		"email":       "admin@enroll.it",
		"password":    "password123",
	}, nil)
	cookies := rec.Result().Cookies()

	// Create form with approval queue + signature required
	rec = doJSON(t, h, "POST", "/api/enroll-forms", map[string]any{
		"title":             "Campus Estivo 2027",
		"preset":            "summer_camp",
		"default_fee_cents": 12000,
		"require_approval":  true,
		"allow_renewal":     true,
		"require_signature": true,
	}, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create form = %d: %s", rec.Code, rec.Body.String())
	}
	var form api.EnrollForm
	_ = json.Unmarshal(rec.Body.Bytes(), &form)

	// Missing signature must fail
	rec = doJSON(t, h, "POST", "/api/public/enroll/"+form.Slug, map[string]any{
		"first_name": "Anna",
		"last_name":  "Riva",
		"tax_code":   "RVANNA14C50F205K",
		"consents_accepted": map[string]bool{
			"gdpr_privacy":    true,
			"club_regulation": true,
		},
	}, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when signature missing, got %d", rec.Code)
	}

	// Valid submission goes to pending queue
	rec = doJSON(t, h, "POST", "/api/public/enroll/"+form.Slug, map[string]any{
		"first_name": "Anna",
		"last_name":  "Riva",
		"tax_code":   "RVANNA14C50F205K",
		"kit_size":   "S",
		"consents_accepted": map[string]bool{
			"gdpr_privacy":    true,
			"club_regulation": true,
			"photo_video":     true,
		},
		"signature_data": "data:image/png;base64,iVBORw0KGgo=",
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("submit enroll = %d: %s", rec.Code, rec.Body.String())
	}
	var subResp struct {
		Status       string `json:"status"`
		SubmissionID string `json:"submission_id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &subResp)
	if subResp.Status != "pending" {
		t.Fatalf("expected pending status, got %s", subResp.Status)
	}

	// Approve submission -> creates athlete + order
	rec = doJSON(t, h, "POST", "/api/enroll-submissions/"+subResp.SubmissionID+"/approve", nil, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("approve = %d: %s", rec.Code, rec.Body.String())
	}

	// Re-submit with same tax code -> renewal updates existing athlete instead of duplicating
	rec = doJSON(t, h, "POST", "/api/public/enroll/"+form.Slug, map[string]any{
		"first_name": "Anna",
		"last_name":  "Riva",
		"tax_code":   "RVANNA14C50F205K",
		"email":      "anna@example.it",
		"consents_accepted": map[string]bool{
			"gdpr_privacy":    true,
			"club_regulation": true,
		},
		"signature_data": "data:image/png;base64,iVBORw0KGgo=",
	}, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &subResp)
	rec = doJSON(t, h, "POST", "/api/enroll-submissions/"+subResp.SubmissionID+"/approve", nil, cookies)
	var appResp struct {
		Renewed bool `json:"renewed"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &appResp)
	if !appResp.Renewed {
		t.Fatalf("expected renewed=true on matching tax code")
	}

	rec = doJSON(t, h, "GET", "/api/athletes", nil, cookies)
	var athletes []api.Athlete
	_ = json.Unmarshal(rec.Body.Bytes(), &athletes)
	if len(athletes) != 1 || athletes[0].Email != "anna@example.it" {
		t.Fatalf("expected 1 renewed athlete with updated email, got %+v", athletes)
	}
}

func TestFinanceInstallmentsAccounting730AndReports(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	srv := api.NewServer(conn, ":memory:", nil)
	srv.AllowLocalRelay = true
	h := srv.Routes(nil)

	rec := doJSON(t, h, "POST", "/api/setup", map[string]string{
		"club_name": "ASD Finanza", "season_name": "2026/27", "admin_name": "Admin", "email": "admin@fin.it", "password": "password123",
	}, nil)
	cookies := rec.Result().Cookies()

	// Receipt numbering settings (#11)
	rec = doJSON(t, h, "PUT", "/api/finance/receipt-settings", map[string]any{
		"receipt_prefix": "RIC-", "receipt_start_number": 50, "receipt_yearly_reset": true,
	}, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("receipt settings = %d", rec.Code)
	}

	// Wallets (#10)
	rec = doJSON(t, h, "POST", "/api/wallets", map[string]any{"name": "Banca", "kind": "bank", "initial_balance_cents": 100000}, cookies)
	var bank api.Wallet
	_ = json.Unmarshal(rec.Body.Bytes(), &bank)
	rec = doJSON(t, h, "POST", "/api/wallets", map[string]any{"name": "Cassa", "kind": "cash"}, cookies)
	var cash api.Wallet
	_ = json.Unmarshal(rec.Body.Bytes(), &cash)

	// Group + Athlete + Fee Template with 2 installments + Discount (#9)
	rec = doJSON(t, h, "POST", "/api/groups", map[string]string{"name": "U14"}, cookies)
	var grp api.Group
	_ = json.Unmarshal(rec.Body.Bytes(), &grp)
	rec = doJSON(t, h, "POST", "/api/athletes", map[string]any{"first_name": "Leo", "last_name": "Rossi", "group_ids": []string{grp.ID}}, cookies)
	var ath api.Athlete
	_ = json.Unmarshal(rec.Body.Bytes(), &ath)
	rec = doJSON(t, h, "POST", "/api/discounts", map[string]any{"name": "Fratelli", "kind": "percent", "value": 10}, cookies)
	var disc api.Discount
	_ = json.Unmarshal(rec.Body.Bytes(), &disc)

	rec = doJSON(t, h, "POST", "/api/fee-templates", map[string]any{
		"name": "Quota U14", "group_id": grp.ID,
		"installments": []map[string]any{
			{"label": "Rata 1", "amount_cents": 10000, "due_date": "2026-09-15"},
			{"label": "Rata 2", "amount_cents": 10000, "due_date": "2027-01-15"},
		},
	}, cookies)
	var tpl api.FeeTemplate
	_ = json.Unmarshal(rec.Body.Bytes(), &tpl)

	rec = doJSON(t, h, "POST", "/api/fee-templates/"+tpl.ID+"/assign", map[string]string{"group_id": grp.ID, "discount_id": disc.ID}, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("assign tpl = %d: %s", rec.Code, rec.Body.String())
	}

	// Pay first order (90 EUR after 10% discount) -> receipt RIC-2026/0050
	rec = doJSON(t, h, "GET", "/api/orders", nil, cookies)
	var orders []api.Order
	_ = json.Unmarshal(rec.Body.Bytes(), &orders)
	if len(orders) != 2 || orders[0].AmountCents != 9000 {
		t.Fatalf("expected 2 discounted orders of 9000 cents, got %+v", orders)
	}
	rec = doJSON(t, h, "POST", "/api/orders/"+orders[0].ID+"/payments", map[string]any{
		"amount_cents": 9000, "method": "bonifico", "paid_at": "2026-10-05", "wallet_id": bank.ID,
	}, cookies)
	var tx api.Transaction
	_ = json.Unmarshal(rec.Body.Bytes(), &tx)
	if tx.ReceiptNumber != "RIC-2026/0050" {
		t.Fatalf("expected RIC-2026/0050, got %s", tx.ReceiptNumber)
	}

	// Expense with 22% VAT + Transfer from Bank to Cash
	rec = doJSON(t, h, "POST", "/api/ledger", map[string]any{
		"wallet_id": bank.ID, "entry_type": "expense", "category": "B.01", "description": "Affitto palestra",
		"amount_cents": 12200, "vat_rate": 22, "entry_date": "2026-10-10", "issue_receipt": true,
	}, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expense = %d: %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h, "POST", "/api/ledger", map[string]any{
		"wallet_id": bank.ID, "transfer_wallet_id": cash.ID, "entry_type": "transfer",
		"description": "Prelievo cassa", "amount_cents": 5000, "entry_date": "2026-10-11",
	}, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("transfer = %d: %s", rec.Code, rec.Body.String())
	}

	// Verify 730 certificate & all 4 fiscal reports
	rec = doJSON(t, h, "GET", "/api/finance/730/"+ath.ID+"?year=2026", nil, cookies)
	var cert api.Tax730Certificate
	_ = json.Unmarshal(rec.Body.Bytes(), &cert)
	if cert.TotalCents != 9000 || len(cert.Payments) != 1 {
		t.Fatalf("unexpected 730 cert: %+v", cert)
	}
	for _, rtype := range []string{"prima_nota", "estratto_conto", "rendiconto", "iva"} {
		r := doJSON(t, h, "GET", "/api/finance/reports?type="+rtype+"&year=2026&wallet_id="+bank.ID, nil, cookies)
		if r.Code != http.StatusOK {
			t.Fatalf("report %s = %d", rtype, r.Code)
		}
	}
}

func TestEmailNotificationsSchedulerAndRelay(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	var relayHits int
	relaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok-123" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		relayHits++
		w.WriteHeader(http.StatusOK)
	}))
	defer relaySrv.Close()

	srv := api.NewServer(conn, ":memory:", nil)
	srv.AllowLocalRelay = true
	h := srv.Routes(nil)

	rec := doJSON(t, h, "POST", "/api/setup", map[string]string{
		"club_name": "ASD Mail", "season_name": "2026/27", "admin_name": "Admin", "email": "admin@mail.it", "password": "password123",
	}, nil)
	cookies := rec.Result().Cookies()

	rec = doJSON(t, h, "PUT", "/api/notifications/settings", map[string]any{
		"enabled":           true,
		"provider":          "relay",
		"relay_url":         relaySrv.URL,
		"relay_token":       "tok-123",
		"from_email":        "noreply@miaasd.org",
		"medical_lead_days": "30,15,7,0",
		"fee_overdue_days":  "1,7",
		"medical_subject":   "Visita {{athlete_name}}",
		"medical_body":      "Scade il {{expires_at}}",
		"fee_subject":       "Quota {{order_title}}",
		"fee_body":          "Importo {{amount}}",
	}, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("save notif settings = %d: %s", rec.Code, rec.Body.String())
	}

	// Athlete with expired medical cert & overdue order
	rec = doJSON(t, h, "POST", "/api/athletes", map[string]any{
		"first_name": "Giulia", "last_name": "Test", "email": "giulia@test.it", "medical_expires_at": "2025-01-01",
	}, cookies)
	var ath api.Athlete
	_ = json.Unmarshal(rec.Body.Bytes(), &ath)

	_ = doJSON(t, h, "POST", "/api/orders", map[string]any{
		"athlete_id": ath.ID, "title": "Rata 1", "amount_cents": 10000, "due_date": "2025-01-10",
	}, cookies)

	// Dry-run must NOT block subsequent real send
	rec = doJSON(t, h, "POST", "/api/notifications/run-now", map[string]bool{"dry_run": true}, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("run-now dry_run = %d: %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, h, "POST", "/api/notifications/run-now", map[string]bool{"dry_run": false}, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("run-now = %d: %s", rec.Code, rec.Body.String())
	}
	if relayHits != 2 {
		t.Fatalf("expected 2 emails sent via relay (1 medical + 1 overdue fee), got %d", relayHits)
	}

	// Second run must deduplicate (0 new emails)
	_ = doJSON(t, h, "POST", "/api/notifications/run-now", map[string]bool{"dry_run": false}, cookies)
	if relayHits != 2 {
		t.Fatalf("expected dedup to prevent duplicate emails, got %d", relayHits)
	}
}

func TestDocsCustomFieldsRenewalAndTesseramenti(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	srv := api.NewServer(conn, ":memory:", nil)
	srv.AllowLocalRelay = true
	h := srv.Routes(nil)

	rec := doJSON(t, h, "POST", "/api/setup", map[string]string{
		"club_name": "ASD Judo Roma", "season_name": "2026/27", "admin_name": "Admin", "email": "admin@judo.it", "password": "password123",
	}, nil)
	cookies := rec.Result().Cookies()

	rec = doJSON(t, h, "POST", "/api/groups", map[string]string{"name": "Esordienti"}, cookies)
	var grp api.Group
	_ = json.Unmarshal(rec.Body.Bytes(), &grp)
	rec = doJSON(t, h, "POST", "/api/athletes", map[string]any{
		"first_name": "Matteo", "last_name": "Bianchi", "birth_date": "2013-04-12", "group_ids": []string{grp.ID},
	}, cookies)
	var ath api.Athlete
	_ = json.Unmarshal(rec.Body.Bytes(), &ath)

	// #12 Render built-in Dote Sport document template
	rec = doJSON(t, h, "POST", "/api/doc-templates/render", map[string]string{
		"template_id": "builtin:dote_sport", "athlete_id": ath.ID,
	}, cookies)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Matteo Bianchi") {
		t.Fatalf("render doc failed: %d %s", rec.Code, rec.Body.String())
	}

	// #19 Custom field + athlete sports profile + birth_year filter + season renewal
	rec = doJSON(t, h, "POST", "/api/custom-fields", map[string]any{"label": "Cintura", "field_type": "text", "show_in_table": true}, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create custom field = %d", rec.Code)
	}
	rec = doJSON(t, h, "PUT", "/api/athletes/"+ath.ID+"/profile", map[string]any{
		"custom_fields": map[string]string{"cintura": "Arancione"}, "sports_notes": "Ottimo equilibrio",
	}, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("update profile = %d", rec.Code)
	}
	rec = doJSON(t, h, "GET", "/api/athletes?birth_year=2013", nil, cookies)
	var filtered []api.Athlete
	_ = json.Unmarshal(rec.Body.Bytes(), &filtered)
	if len(filtered) != 1 || filtered[0].CustomFields["cintura"] != "Arancione" {
		t.Fatalf("expected custom field on filtered athlete, got %+v", filtered)
	}

	// #20 Membership card + export
	rec = doJSON(t, h, "POST", "/api/membership-cards", map[string]string{
		"athlete_id": ath.ID, "federation": "FIJLKAM", "card_number": "FJK-98765", "expires_at": "2027-12-31",
	}, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create card = %d: %s", rec.Code, rec.Body.String())
	}
	expReq := httptest.NewRequest(http.MethodGet, "/api/membership-cards/export?format=xlsx", nil)
	for _, c := range cookies {
		expReq.AddCookie(c)
	}
	expRec := httptest.NewRecorder()
	h.ServeHTTP(expRec, expReq)
	if expRec.Code != http.StatusOK {
		t.Fatalf("export cards = %d", expRec.Code)
	}

	// #19 Season renewal copies group & athlete
	rec = doJSON(t, h, "POST", "/api/seasons/renew", map[string]any{
		"new_season_name": "2027/28", "group_ids": []string{grp.ID}, "activate": true,
	}, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("renew season = %d: %s", rec.Code, rec.Body.String())
	}
	var ren struct {
		GroupsCopied  int `json:"groups_copied"`
		MembersCopied int `json:"members_copied"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &ren)
	if ren.GroupsCopied != 1 || ren.MembersCopied != 1 {
		t.Fatalf("unexpected renewal counts: %+v", ren)
	}
}

func TestVenuesRecurringEventsAnalyticsAndQRCheckin(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	srv := api.NewServer(conn, ":memory:", nil)
	srv.AllowLocalRelay = true
	h := srv.Routes(nil)

	rec := doJSON(t, h, "POST", "/api/setup", map[string]string{
		"club_name": "ASD Palestra", "season_name": "2026/27", "admin_name": "Admin", "email": "admin@gym.it", "password": "password123",
	}, nil)
	cookies := rec.Result().Cookies()

	// Create venue & overlapping event conflict test (#13)
	rec = doJSON(t, h, "POST", "/api/venues", map[string]any{"name": "Palestra Comunale", "space_name": "Campo A"}, cookies)
	var venue api.Venue
	_ = json.Unmarshal(rec.Body.Bytes(), &venue)

	rec = doJSON(t, h, "POST", "/api/events", map[string]any{
		"title": "Allenamento", "venue_id": venue.ID, "starts_at": "2026-12-14T18:00", "ends_at": "2026-12-14T19:30",
		"repeat_weekdays": []int{1, 3}, "repeat_until": "2026-12-21",
	}, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create recurring event = %d: %s", rec.Code, rec.Body.String())
	}
	var ev api.Event
	_ = json.Unmarshal(rec.Body.Bytes(), &ev)

	// Overlapping event on same venue must return 409 Conflict
	confRec := doJSON(t, h, "POST", "/api/events", map[string]any{
		"title": "Partita", "venue_id": venue.ID, "starts_at": "2026-12-14T18:30", "ends_at": "2026-12-14T20:00",
	}, cookies)
	if confRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 conflict on venue overlap, got %d", confRec.Code)
	}

	// Athlete with valid medical cert -> QR token -> Check-in scan (#14)
	rec = doJSON(t, h, "POST", "/api/athletes", map[string]any{
		"first_name": "Chiara", "last_name": "Gallo", "medical_expires_at": "2027-06-30",
	}, cookies)
	var ath api.Athlete
	_ = json.Unmarshal(rec.Body.Bytes(), &ath)

	rec = doJSON(t, h, "GET", "/api/athletes/"+ath.ID+"/qr", nil, cookies)
	var qr struct{ QRToken string `json:"qr_token"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &qr)
	if !strings.HasPrefix(qr.QRToken, "miaasd:v1:") {
		t.Fatalf("unexpected qr token: %q", qr.QRToken)
	}

	rec = doJSON(t, h, "POST", "/api/checkin/scan", map[string]string{"token": qr.QRToken, "event_id": ev.ID}, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("qr scan = %d: %s", rec.Code, rec.Body.String())
	}
	var scanRes struct {
		Status             string `json:"status"`
		AttendanceRecorded bool   `json:"attendance_recorded"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &scanRes)
	if scanRes.Status != "green" || !scanRes.AttendanceRecorded {
		t.Fatalf("expected green + attendance_recorded=true, got %+v", scanRes)
	}

	// Attendance analytics for 2026-12 must report 1 present, 1.5 hours, 100%
	rec = doJSON(t, h, "GET", "/api/attendance/analytics?month=2026-12", nil, cookies)
	var rows []api.AttendanceAnalyticsRow
	_ = json.Unmarshal(rec.Body.Bytes(), &rows)
	if len(rows) != 1 || rows[0].Present != 1 || rows[0].TotalHours != 1.5 {
		t.Fatalf("unexpected analytics: %+v", rows)
	}
}

func TestPortalGovernanceAndCompensations(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	srv := api.NewServer(conn, ":memory:", nil)
	srv.AllowLocalRelay = true
	h := srv.Routes(nil)

	rec := doJSON(t, h, "POST", "/api/setup", map[string]string{
		"club_name": "ASD Gov", "season_name": "2026/27", "admin_name": "Admin", "email": "admin@gov.it", "password": "password123",
	}, nil)
	cookies := rec.Result().Cookies()

	// #15 Announcement + Member Magic Link + RSVP
	rec = doJSON(t, h, "POST", "/api/athletes", map[string]any{"first_name": "Sofia", "last_name": "Conti"}, cookies)
	var ath api.Athlete
	_ = json.Unmarshal(rec.Body.Bytes(), &ath)
	rec = doJSON(t, h, "POST", "/api/events", map[string]any{"title": "Gara", "starts_at": "2027-01-10T10:00"}, cookies)
	var ev api.Event
	_ = json.Unmarshal(rec.Body.Bytes(), &ev)
	_ = doJSON(t, h, "POST", "/api/announcements", map[string]string{"title": "Avviso", "body": "Benvenuti"}, cookies)

	rec = doJSON(t, h, "POST", "/api/portal/magic-link", map[string]string{"athlete_id": ath.ID}, cookies)
	var ml struct{ Token string `json:"token"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &ml)

	rec = doJSON(t, h, "GET", "/api/public/portal/"+ml.Token, nil, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Sofia Conti") {
		t.Fatalf("portal overview = %d: %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h, "POST", "/api/public/portal/"+ml.Token+"/rsvp", map[string]string{"event_id": ev.ID, "status": "present"}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("portal rsvp = %d", rec.Code)
	}

	// #16 Libro Soci, Volunteers, Assemblies
	rec = doJSON(t, h, "POST", "/api/governance/libro-soci", map[string]any{"full_name": "Sofia Conti", "member_type": "ordinario", "fee_paid": true}, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("libro soci = %d", rec.Code)
	}
	rec = doJSON(t, h, "POST", "/api/governance/volunteers", map[string]any{"full_name": "Mario Volontario", "role_desc": "Autista"}, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("volunteer = %d", rec.Code)
	}
	rec = doJSON(t, h, "POST", "/api/governance/assemblies", map[string]any{"title": "Assemblea Bilancio", "held_at": "2026-12-11", "attendees_count": 25, "quorum_met": true}, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("assembly = %d", rec.Code)
	}

	// #17 Staff compensations with 5,000 EUR statutory threshold alert
	rec = doJSON(t, h, "POST", "/api/staff", map[string]any{"category": "technical", "first_name": "Marco", "last_name": "Coach"}, cookies)
	var sm api.StaffMember
	_ = json.Unmarshal(rec.Body.Bytes(), &sm)

	rec = doJSON(t, h, "POST", "/api/compensations", map[string]any{
		"staff_id": sm.ID, "kind": "cococo", "period_label": "Anno 2026", "amount_cents": 550000, "paid_at": "2026-12-01",
	}, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("compensation = %d", rec.Code)
	}
	rec = doJSON(t, h, "GET", "/api/compensations?year=2026", nil, cookies)
	var comps []api.StaffCompensation
	_ = json.Unmarshal(rec.Body.Bytes(), &comps)
	if len(comps) != 1 || !comps[0].Threshold5kAlert || comps[0].Threshold15kAlert {
		t.Fatalf("expected 5k alert only, got %+v", comps)
	}
}
