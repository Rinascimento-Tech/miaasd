package api_test

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/Rinascimento-Tech/miaasd/internal/api"
	"github.com/Rinascimento-Tech/miaasd/internal/db"
)

func signStripePayload(payload []byte, secret string, ts time.Time) string {
	tsStr := strconv.FormatInt(ts.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(tsStr))
	mac.Write([]byte("."))
	mac.Write(payload)
	return fmt.Sprintf("t=%s,v1=%s", tsStr, hex.EncodeToString(mac.Sum(nil)))
}

func TestCalculateStripeFee(t *testing.T) {
	// Club absorbs: member pays exact base amount
	fee, total := api.CalculateStripeFee(10000, api.FeeModeClubAbsorbs, 150, 25)
	if fee != 0 || total != 10000 {
		t.Fatalf("club_absorbs: got fee=%d total=%d, want 0, 10000", fee, total)
	}

	// Member pays: 1.50% + €0.25 on €100.00 -> ceil((10000 + 25) / 0.985) = ceil(10177.66...) = 10178 -> fee 178
	fee, total = api.CalculateStripeFee(10000, api.FeeModeMemberPays, 150, 25)
	if total != 10178 || fee != 178 {
		t.Fatalf("member_pays: got fee=%d total=%d, want 178, 10178", fee, total)
	}
	// Verify club nets at least baseCents after Stripe takes 1.5% + 25c
	stripeCut := (total*150)/10000 + 25
	if total-stripeCut < 10000 {
		t.Fatalf("club net %d < base 10000", total-stripeCut)
	}

	// Zero fee config
	fee, total = api.CalculateStripeFee(5000, api.FeeModeMemberPays, 0, 0)
	if fee != 0 || total != 5000 {
		t.Fatalf("zero fee: got fee=%d total=%d, want 0, 5000", fee, total)
	}

	// Non-positive base
	fee, total = api.CalculateStripeFee(0, api.FeeModeMemberPays, 150, 25)
	if fee != 0 || total != 0 {
		t.Fatalf("zero base: got fee=%d total=%d, want 0, 0", fee, total)
	}
}

func TestVerifyStripeWebhookSignature(t *testing.T) {
	secret := "whsec_test_secret_123"
	payload := []byte(`{"id":"evt_test","type":"checkout.session.completed"}`)
	now := time.Now().UTC()

	sig := signStripePayload(payload, secret, now)
	if err := api.VerifyStripeWebhookSignature(payload, sig, secret, now); err != nil {
		t.Fatalf("valid signature rejected: %v", err)
	}
	if err := api.VerifyStripeWebhookSignature([]byte(`{"tampered":true}`), sig, secret, now); err == nil {
		t.Fatalf("tampered payload should be rejected")
	}
	if err := api.VerifyStripeWebhookSignature(payload, sig, "whsec_wrong", now); err == nil {
		t.Fatalf("wrong secret should be rejected")
	}
	oldSig := signStripePayload(payload, secret, now.Add(-10*time.Minute))
	if err := api.VerifyStripeWebhookSignature(payload, oldSig, secret, now); err == nil {
		t.Fatalf("expired timestamp should be rejected")
	}
}

func TestStripeSettingsAndConnectionTest(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	mockStripe := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/account" && r.Method == http.MethodGet {
			if r.Header.Get("Authorization") != "Bearer sk_test_club_9999" {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":{"message":"Invalid API Key provided"}}`))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":              "acct_123456",
				"email":           "tesoriere@asdtest.it",
				"charges_enabled": true,
				"business_profile": map[string]string{
					"name": "ASD Test Volley",
				},
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer mockStripe.Close()

	srv := api.NewServer(conn, ":memory:")
	srv.StripeAPIBase = mockStripe.URL
	h := srv.Routes(nil)

	rec := doJSON(t, h, "POST", "/api/setup", map[string]string{
		"club_name":   "ASD Test Volley",
		"season_name": "2026/27",
		"admin_name":  "Mario Rossi",
		"email":       "admin@asdtest.it",
		"password":    "segreto123",
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup = %d: %s", rec.Code, rec.Body.String())
	}
	cookies := rec.Result().Cookies()

	// Save Stripe settings
	rec = doJSON(t, h, "PUT", "/api/payments/stripe/settings", map[string]any{
		"enabled":         true,
		"publishable_key": "pk_test_club_1234",
		"secret_key":      "sk_test_club_9999",
		"webhook_secret":  "whsec_club_5678",
		"fee_mode":        "member_pays",
		"fee_percent_bps": 150,
		"fee_fixed_cents": 25,
	}, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("save stripe settings = %d: %s", rec.Code, rec.Body.String())
	}
	var cfg api.StripePaymentSettings
	_ = json.Unmarshal(rec.Body.Bytes(), &cfg)
	if !cfg.Enabled || !cfg.HasSecretKey || !cfg.HasWebhookSecret {
		t.Fatalf("unexpected settings flags: %+v", cfg)
	}
	if cfg.SecretKey != "" || cfg.WebhookSecret != "" {
		t.Fatalf("raw secrets must never be returned: %+v", cfg)
	}
	if cfg.SecretKeyHint != "••••9999" || cfg.WebhookHint != "••••5678" {
		t.Fatalf("unexpected secret hints: %q / %q", cfg.SecretKeyHint, cfg.WebhookHint)
	}

	// Update fee_mode without re-sending secrets -> secrets preserved
	rec = doJSON(t, h, "PUT", "/api/payments/stripe/settings", map[string]any{
		"enabled":         true,
		"publishable_key": "pk_test_club_1234",
		"fee_mode":        "club_absorbs",
	}, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("update stripe settings = %d: %s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &cfg)
	if !cfg.HasSecretKey || !cfg.HasWebhookSecret || cfg.FeeMode != api.FeeModeClubAbsorbs {
		t.Fatalf("secrets were not preserved or fee_mode not updated: %+v", cfg)
	}

	// Connection test with saved key succeeds
	rec = doJSON(t, h, "POST", "/api/payments/stripe/test", map[string]any{}, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("stripe test = %d: %s", rec.Code, rec.Body.String())
	}
	var testRes struct {
		OK             bool   `json:"ok"`
		AccountID      string `json:"account_id"`
		BusinessName   string `json:"business_name"`
		ChargesEnabled bool   `json:"charges_enabled"`
		LiveMode       bool   `json:"live_mode"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &testRes)
	if !testRes.OK || testRes.AccountID != "acct_123456" || !testRes.ChargesEnabled || testRes.LiveMode {
		t.Fatalf("unexpected stripe test response: %+v", testRes)
	}

	// Connection test with invalid key fails cleanly
	rec = doJSON(t, h, "POST", "/api/payments/stripe/test", map[string]any{"secret_key": "sk_test_bad"}, cookies)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("expected 502 for bad stripe key, got %d", rec.Code)
	}
}

func TestStripeCheckoutAndWebhookReconciliation(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	var capturedForms []url.Values
	mockStripe := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/checkout/sessions" && r.Method == http.MethodPost {
			if err := r.ParseForm(); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			capturedForms = append(capturedForms, r.PostForm)
			idx := len(capturedForms)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":  fmt.Sprintf("cs_test_%d", idx),
				"url": fmt.Sprintf("https://checkout.stripe.com/pay/cs_test_%d", idx),
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer mockStripe.Close()

	srv := api.NewServer(conn, ":memory:")
	srv.StripeAPIBase = mockStripe.URL
	h := srv.Routes(nil)

	// Setup club, athlete, and €100 installment order
	rec := doJSON(t, h, "POST", "/api/setup", map[string]string{
		"club_name":   "ASD Aurora Basket",
		"season_name": "2026/27",
		"admin_name":  "Giulia Bianchi",
		"email":       "admin@aurora.it",
		"password":    "password123",
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup = %d", rec.Code)
	}
	cookies := rec.Result().Cookies()

	rec = doJSON(t, h, "GET", "/api/club", nil, cookies)
	var club struct{ ID string `json:"id"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &club)

	const webhookSecret = "whsec_aurora_secret"
	rec = doJSON(t, h, "PUT", "/api/payments/stripe/settings", map[string]any{
		"enabled":         true,
		"publishable_key": "pk_test_aurora",
		"secret_key":      "sk_test_aurora",
		"webhook_secret":  webhookSecret,
		"fee_mode":        "club_absorbs",
		"fee_percent_bps": 150,
		"fee_fixed_cents": 25,
	}, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("save stripe = %d: %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, h, "POST", "/api/athletes", map[string]string{
		"first_name":     "Luca",
		"last_name":      "Verdi",
		"guardian_email": "genitore@verdi.it",
	}, cookies)
	var ath struct{ ID string `json:"id"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &ath)

	rec = doJSON(t, h, "POST", "/api/orders", map[string]any{
		"athlete_id":   ath.ID,
		"title":        "Rata 1 — Stagione 2026/27",
		"amount_cents": 10000,
		"due_date":     "2026-10-15",
	}, cookies)
	var ord struct{ ID string `json:"id"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &ord)

	// 1. Create direct payment link & fetch public view
	rec = doJSON(t, h, "POST", "/api/orders/"+ord.ID+"/payment-link", nil, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create payment link = %d: %s", rec.Code, rec.Body.String())
	}
	var linkRes struct {
		Token  string `json:"token"`
		PayURL string `json:"pay_url"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &linkRes)
	if linkRes.Token == "" || linkRes.PayURL != "/pay/"+linkRes.Token {
		t.Fatalf("unexpected payment link response: %+v", linkRes)
	}

	rec = doJSON(t, h, "GET", "/api/public/pay/"+linkRes.Token, nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("public get pay link = %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Start partial Stripe Checkout (€40.00 under club_absorbs)
	rec = doJSON(t, h, "POST", "/api/public/pay/"+linkRes.Token+"/checkout", map[string]any{
		"amount_cents": 4000,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("public pay checkout = %d: %s", rec.Code, rec.Body.String())
	}
	var chk1 struct {
		CheckoutURL     string `json:"checkout_url"`
		SessionID       string `json:"session_id"`
		BaseAmountCents int64  `json:"base_amount_cents"`
		FeeCents        int64  `json:"fee_cents"`
		TotalCents      int64  `json:"total_cents"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &chk1)
	if chk1.BaseAmountCents != 4000 || chk1.FeeCents != 0 || chk1.TotalCents != 4000 {
		t.Fatalf("unexpected checkout1 breakdown: %+v", chk1)
	}
	if len(capturedForms) != 1 || capturedForms[0].Get("line_items[1][price_data][unit_amount]") != "" {
		t.Fatalf("club_absorbs should not add fee line item")
	}

	// Helper to post signed Stripe webhook
	postWebhook := func(evt map[string]any, sigOverride string) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(evt)
		sig := sigOverride
		if sig == "" {
			sig = signStripePayload(raw, webhookSecret, time.Now().UTC())
		}
		req := httptest.NewRequest(http.MethodPost, "/api/webhooks/stripe/"+club.ID, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Stripe-Signature", sig)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}

	// 3. Invalid webhook signature rejected with 401
	rec = postWebhook(map[string]any{"id": "evt_bad", "type": "checkout.session.completed"}, "t=123,v1=deadbeef")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for invalid webhook sig, got %d", rec.Code)
	}

	// 4. Unpaid checkout.session.completed is ignored until async_payment_succeeded
	rec = postWebhook(map[string]any{
		"id":   "evt_unpaid_1",
		"type": "checkout.session.completed",
		"data": map[string]any{
			"object": map[string]any{
				"id":             "cs_async_1",
				"payment_intent": "pi_async_1",
				"payment_status": "unpaid",
				"amount_total":   4000,
				"metadata": map[string]string{
					"org_id":            club.ID,
					"order_id":          ord.ID,
					"base_amount_cents": "4000",
					"fee_cents":         "0",
					"fee_mode":          "club_absorbs",
				},
			},
		},
	}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("unpaid webhook = %d: %s", rec.Code, rec.Body.String())
	}

	// 5. Partial payment webhook reconciles €40 -> status=partial + receipt #1
	partEvt := map[string]any{
		"id":      "evt_part_1",
		"type":    "checkout.session.completed",
		"created": time.Now().UTC().Unix(),
		"data": map[string]any{
			"object": map[string]any{
				"id":             "cs_test_1",
				"payment_intent": "pi_part_1",
				"payment_status": "paid",
				"amount_total":   4000,
				"metadata": map[string]string{
					"org_id":            club.ID,
					"order_id":          ord.ID,
					"base_amount_cents": "4000",
					"fee_cents":         "0",
					"fee_mode":          "club_absorbs",
				},
			},
		},
	}
	rec = postWebhook(partEvt, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("partial webhook = %d: %s", rec.Code, rec.Body.String())
	}
	var wh1 struct {
		OK            bool   `json:"ok"`
		Idempotent    bool   `json:"idempotent"`
		TransactionID string `json:"transaction_id"`
		ReceiptNumber string `json:"receipt_number"`
		OrderStatus   string `json:"order_status"`
		PaidCents     int64  `json:"paid_cents"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &wh1)
	if !wh1.OK || wh1.Idempotent || wh1.OrderStatus != "partial" || wh1.PaidCents != 4000 || wh1.ReceiptNumber == "" {
		t.Fatalf("unexpected partial webhook result: %+v", wh1)
	}

	// 6. Webhook idempotency: exact event replay returns idempotent=true, no duplicate tx
	rec = postWebhook(partEvt, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("replay webhook = %d: %s", rec.Code, rec.Body.String())
	}
	var whReplay struct {
		Idempotent    bool   `json:"idempotent"`
		TransactionID string `json:"transaction_id"`
		ReceiptNumber string `json:"receipt_number"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &whReplay)
	if !whReplay.Idempotent || whReplay.TransactionID != wh1.TransactionID || whReplay.ReceiptNumber != wh1.ReceiptNumber {
		t.Fatalf("expected idempotent replay returning same tx/receipt, got %+v", whReplay)
	}

	// 7. Webhook idempotency: different event ID with same payment_intent also deduplicates
	partEvt["id"] = "evt_part_1_retry"
	rec = postWebhook(partEvt, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("dup payment_intent webhook = %d: %s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &whReplay)
	if !whReplay.Idempotent || whReplay.TransactionID != wh1.TransactionID {
		t.Fatalf("expected idempotent dedup by payment_intent, got %+v", whReplay)
	}

	// 8. Switch club to member_pays and pay remaining €60 via Member Portal
	rec = doJSON(t, h, "PUT", "/api/payments/stripe/settings", map[string]any{
		"enabled":         true,
		"publishable_key": "pk_test_aurora",
		"fee_mode":        "member_pays",
		"fee_percent_bps": 150,
		"fee_fixed_cents": 25,
	}, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("switch to member_pays = %d", rec.Code)
	}

	rec = doJSON(t, h, "POST", "/api/portal/magic-link", map[string]string{"athlete_id": ath.ID}, cookies)
	var portalLink struct{ Token string `json:"token"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &portalLink)

	rec = doJSON(t, h, "POST", "/api/public/portal/"+portalLink.Token+"/checkout", map[string]any{
		"order_id": ord.ID,
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("portal checkout = %d: %s", rec.Code, rec.Body.String())
	}
	var chk2 struct {
		BaseAmountCents int64  `json:"base_amount_cents"`
		FeeCents        int64  `json:"fee_cents"`
		TotalCents      int64  `json:"total_cents"`
		FeeMode         string `json:"fee_mode"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &chk2)
	expectedFee, expectedTotal := api.CalculateStripeFee(6000, api.FeeModeMemberPays, 150, 25)
	if chk2.BaseAmountCents != 6000 || chk2.FeeCents != expectedFee || chk2.TotalCents != expectedTotal || chk2.FeeMode != api.FeeModeMemberPays {
		t.Fatalf("unexpected portal checkout2 breakdown: %+v (want fee=%d total=%d)", chk2, expectedFee, expectedTotal)
	}
	if len(capturedForms) != 2 || capturedForms[1].Get("line_items[1][price_data][unit_amount]") != strconv.FormatInt(expectedFee, 10) {
		t.Fatalf("member_pays should include Stripe fee line item of %d, got %q", expectedFee, capturedForms[1].Get("line_items[1][price_data][unit_amount]"))
	}

	// 9. Complete remaining €60 via async_payment_succeeded webhook -> order becomes paid, paid_cents=10000
	rec = postWebhook(map[string]any{
		"id":      "evt_final_2",
		"type":    "checkout.session.async_payment_succeeded",
		"created": time.Now().UTC().Unix(),
		"data": map[string]any{
			"object": map[string]any{
				"id":             "cs_test_2",
				"payment_intent": "pi_final_2",
				"payment_status": "paid",
				"amount_total":   expectedTotal,
				"metadata": map[string]string{
					"org_id":            club.ID,
					"order_id":          ord.ID,
					"base_amount_cents": "6000",
					"fee_cents":         strconv.FormatInt(expectedFee, 10),
					"fee_mode":          "member_pays",
				},
			},
		},
	}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("final webhook = %d: %s", rec.Code, rec.Body.String())
	}
	var wh2 struct {
		OrderStatus   string `json:"order_status"`
		PaidCents     int64  `json:"paid_cents"`
		ReceiptNumber string `json:"receipt_number"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &wh2)
	if wh2.OrderStatus != "paid" || wh2.PaidCents != 10000 || wh2.ReceiptNumber == "" || wh2.ReceiptNumber == wh1.ReceiptNumber {
		t.Fatalf("unexpected final webhook result: %+v", wh2)
	}

	// 10. Verify orders list shows paid status, 2 transactions with external_ref and fee_cents, and ledger has 2 income rows
	rec = doJSON(t, h, "GET", "/api/orders", nil, cookies)
	var orders []api.Order
	_ = json.Unmarshal(rec.Body.Bytes(), &orders)
	if len(orders) != 1 || orders[0].Status != "paid" || orders[0].PaidCents != 10000 || len(orders[0].Transactions) != 2 {
		t.Fatalf("unexpected orders state: %+v", orders)
	}
	var ledgerCount int
	_ = conn.QueryRow(`SELECT COUNT(*) FROM ledger_entries WHERE org_id = ? AND method = 'stripe'`, club.ID).Scan(&ledgerCount)
	if ledgerCount != 2 {
		t.Fatalf("expected 2 stripe ledger_entries, got %d", ledgerCount)
	}

	// 11. Checkout on already-paid order is rejected with 409 Conflict
	rec = doJSON(t, h, "POST", "/api/public/pay/"+linkRes.Token+"/checkout", map[string]any{}, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict for already-paid order, got %d: %s", rec.Code, rec.Body.String())
	}
}
