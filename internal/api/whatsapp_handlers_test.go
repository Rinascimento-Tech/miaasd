package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/Rinascimento-Tech/miaasd/internal/api"
	"github.com/Rinascimento-Tech/miaasd/internal/db"
)

func TestWhatsAppSettingsTemplatesAndCloudAPIDispatch(t *testing.T) {
	var failNext atomic.Bool
	var waHits atomic.Int32
	var lastPayload map[string]any

	metaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if failNext.Load() {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"Template does not exist","code":132001}}`))
			return
		}
		waHits.Add(1)
		_ = json.NewDecoder(r.Body).Decode(&lastPayload)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"messaging_product":"whatsapp","messages":[{"id":"wamid.ok"}]}`))
	}))
	defer metaSrv.Close()

	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	srv := api.NewServer(conn, ":memory:", nil)
	srv.WhatsAppAPIBase = metaSrv.URL
	h := srv.Routes(nil)

	rec := doJSON(t, h, "POST", "/api/setup", map[string]string{
		"club_name": "ASD Volley Milano", "season_name": "2026/27", "admin_name": "Admin", "email": "admin@volley.it", "password": "password123",
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup = %d: %s", rec.Code, rec.Body.String())
	}
	cookies := rec.Result().Cookies()

	// 1. Save custom WhatsApp templates and Meta Business Cloud API credentials
	rec = doJSON(t, h, "PUT", "/api/notifications/settings", map[string]any{
		"enabled":                        false,
		"whatsapp_enabled":               true,
		"whatsapp_default_country_code":  "39",
		"whatsapp_phone_number_id":       "100200300400",
		"whatsapp_access_token":          "EAAG_live_token_secret_1234",
		"whatsapp_api_version":           "v21.0",
		"whatsapp_template_lang":         "it",
		"whatsapp_medical_template_name": "cert_expiry_it",
		"whatsapp_fee_template_name":     "",
		"whatsapp_medical_body":          "Visita {{athlete_name}} scade {{expires_at}} ({{club_name}})",
		"whatsapp_fee_body":              "Quota {{order_title}} di {{amount}} per {{athlete_name}}",
		"whatsapp_convocation_body":      "Convocazione {{event_title}} per {{athlete_name}}",
		"whatsapp_enrollment_body":       "Iscriviti a {{club_name}}: {{enroll_url}}",
	}, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("save settings = %d: %s", rec.Code, rec.Body.String())
	}
	var saved map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &saved)
	if saved["whatsapp_access_token"] != "" {
		t.Fatalf("expected masked empty whatsapp_access_token in response, got %v", saved["whatsapp_access_token"])
	}
	if saved["has_whatsapp_access_token"] != true {
		t.Fatalf("expected has_whatsapp_access_token=true, got %v", saved["has_whatsapp_access_token"])
	}

	// 2. Partial update with empty access token preserves stored token
	rec = doJSON(t, h, "PUT", "/api/notifications/settings", map[string]any{
		"enabled":                       false,
		"whatsapp_enabled":              true,
		"whatsapp_phone_number_id":      "100200300400",
		"whatsapp_access_token":         "",
		"whatsapp_default_country_code": "39",
	}, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("partial save settings = %d: %s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &saved)
	if saved["has_whatsapp_access_token"] != true {
		t.Fatal("expected stored whatsapp_access_token to be preserved on empty update")
	}

	// 3. Read-only templates endpoint returns club templates without secrets
	rec = doJSON(t, h, "GET", "/api/notifications/whatsapp/templates", nil, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("get whatsapp templates = %d: %s", rec.Code, rec.Body.String())
	}
	var tplResp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &tplResp)
	if tplResp["club_name"] != "ASD Volley Milano" || tplResp["cloud_api_enabled"] != true {
		t.Fatalf("unexpected templates response: %#v", tplResp)
	}
	if _, hasSecret := tplResp["whatsapp_access_token"]; hasSecret {
		t.Fatal("templates endpoint must not expose whatsapp_access_token")
	}

	// 4. Test WhatsApp endpoint (success + error handling)
	rec = doJSON(t, h, "POST", "/api/notifications/whatsapp/test", map[string]string{"to": "333 111 2222"}, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("whatsapp test = %d: %s", rec.Code, rec.Body.String())
	}
	if waHits.Load() != 1 {
		t.Fatalf("expected 1 Meta API hit, got %d", waHits.Load())
	}

	failNext.Store(true)
	rec = doJSON(t, h, "POST", "/api/notifications/whatsapp/test", map[string]string{"to": "333 111 2222"}, cookies)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("expected 502 on Meta API error, got %d: %s", rec.Code, rec.Body.String())
	}
	failNext.Store(false)

	// 5. Create athlete with phone, expired medical cert, overdue order, and event
	rec = doJSON(t, h, "POST", "/api/athletes", map[string]any{
		"first_name":         "Marco",
		"last_name":          "Bianchi",
		"phone":              "347 555 6677",
		"medical_expires_at": "2025-01-01",
	}, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create athlete = %d: %s", rec.Code, rec.Body.String())
	}
	var ath api.Athlete
	_ = json.Unmarshal(rec.Body.Bytes(), &ath)

	rec = doJSON(t, h, "POST", "/api/orders", map[string]any{
		"athlete_id": ath.ID, "title": "Quota Stagione", "amount_cents": 12000, "due_date": "2025-01-10",
	}, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create order = %d: %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, h, "POST", "/api/events", map[string]any{
		"title": "Allenamento", "starts_at": "2027-01-10T18:00",
	}, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create event = %d: %s", rec.Code, rec.Body.String())
	}
	var ev api.Event
	_ = json.Unmarshal(rec.Body.Bytes(), &ev)

	// 6. Verify phone fields in dashboard, orders, and event attendance
	rec = doJSON(t, h, "GET", "/api/dashboard", nil, cookies)
	var dash struct {
		MedicalAlerts []struct {
			Phone string `json:"phone"`
		} `json:"medical_alerts"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &dash)
	if len(dash.MedicalAlerts) == 0 || dash.MedicalAlerts[0].Phone != "347 555 6677" {
		t.Fatalf("expected phone in dashboard medical_alerts, got %#v", dash.MedicalAlerts)
	}

	rec = doJSON(t, h, "GET", "/api/orders", nil, cookies)
	var orders []api.Order
	_ = json.Unmarshal(rec.Body.Bytes(), &orders)
	if len(orders) == 0 || orders[0].AthletePhone != "347 555 6677" {
		t.Fatalf("expected athlete_phone in orders, got %#v", orders)
	}

	rec = doJSON(t, h, "GET", "/api/events/"+ev.ID+"/attendance", nil, cookies)
	var att []api.AttendanceEntry
	_ = json.Unmarshal(rec.Body.Bytes(), &att)
	if len(att) == 0 || att[0].AthletePhone != "347 555 6677" {
		t.Fatalf("expected athlete_phone in attendance, got %#v", att)
	}

	// 7. Scheduled run-now with WhatsApp enabled: dry-run -> real send -> dedup
	beforeHits := waHits.Load()
	rec = doJSON(t, h, "POST", "/api/notifications/run-now", map[string]bool{"dry_run": true}, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("run-now dry_run = %d: %s", rec.Code, rec.Body.String())
	}
	var dryRep map[string]int
	_ = json.Unmarshal(rec.Body.Bytes(), &dryRep)
	if dryRep["whatsapp_dry_run"] != 2 || waHits.Load() != beforeHits {
		t.Fatalf("expected 2 whatsapp dry-run and 0 API calls, got rep=%#v hits=%d", dryRep, waHits.Load()-beforeHits)
	}

	rec = doJSON(t, h, "POST", "/api/notifications/run-now", map[string]bool{"dry_run": false}, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("run-now real = %d: %s", rec.Code, rec.Body.String())
	}
	var realRep map[string]int
	_ = json.Unmarshal(rec.Body.Bytes(), &realRep)
	if realRep["whatsapp_sent"] != 2 || waHits.Load() != beforeHits+2 {
		t.Fatalf("expected 2 whatsapp sent, got rep=%#v hits=%d", realRep, waHits.Load()-beforeHits)
	}

	// Second real run must deduplicate
	rec = doJSON(t, h, "POST", "/api/notifications/run-now", map[string]bool{"dry_run": false}, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("run-now dedup = %d: %s", rec.Code, rec.Body.String())
	}
	if waHits.Load() != beforeHits+2 {
		t.Fatalf("expected dedup to prevent duplicate WhatsApp sends, got %d total hits", waHits.Load()-beforeHits)
	}

	// 8. Notification logs include channel='whatsapp'
	rec = doJSON(t, h, "GET", "/api/notifications/logs", nil, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("list logs = %d: %s", rec.Code, rec.Body.String())
	}
	var logs []struct {
		Channel string `json:"channel"`
		Kind    string `json:"kind"`
		Status  string `json:"status"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &logs)
	hasWA := false
	for _, l := range logs {
		if l.Channel == "whatsapp" && l.Status == "sent" {
			hasWA = true
			break
		}
	}
	if !hasWA {
		t.Fatalf("expected whatsapp sent entry in notification logs, got %#v", logs)
	}
}
