package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/baldarn/miaasd/internal/api"
	"github.com/baldarn/miaasd/internal/db"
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
