package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Rinascimento-Tech/miaasd/internal/auth"
)

const (
	FeeModeClubAbsorbs = "club_absorbs"
	FeeModeMemberPays  = "member_pays"
)

type StripePaymentSettings struct {
	Enabled          bool   `json:"enabled"`
	PublishableKey   string `json:"publishable_key"`
	SecretKey        string `json:"secret_key,omitempty"`
	WebhookSecret    string `json:"webhook_secret,omitempty"`
	HasSecretKey     bool   `json:"has_secret_key"`
	HasWebhookSecret bool   `json:"has_webhook_secret"`
	SecretKeyHint    string `json:"secret_key_hint"`
	WebhookHint      string `json:"webhook_secret_hint"`
	FeeMode          string `json:"fee_mode"`
	FeePercentBps    int64  `json:"fee_percent_bps"`
	FeeFixedCents    int64  `json:"fee_fixed_cents"`
	DefaultWalletID  string `json:"default_wallet_id"`
	WebhookPath      string `json:"webhook_path"`
	UpdatedAt        string `json:"updated_at"`
}

func (c StripePaymentSettings) sanitized() StripePaymentSettings {
	c.HasSecretKey = strings.TrimSpace(c.SecretKey) != ""
	c.HasWebhookSecret = strings.TrimSpace(c.WebhookSecret) != ""
	c.SecretKeyHint = maskSecretHint(c.SecretKey)
	c.WebhookHint = maskSecretHint(c.WebhookSecret)
	c.SecretKey = ""
	c.WebhookSecret = ""
	return c
}

func maskSecretHint(secret string) string {
	s := strings.TrimSpace(secret)
	if s == "" {
		return ""
	}
	if len(s) <= 4 {
		return "••••"
	}
	return "••••" + s[len(s)-4:]
}

func (s *Server) stripeAPIBase() string {
	if base := strings.TrimRight(strings.TrimSpace(s.StripeAPIBase), "/"); base != "" {
		return base
	}
	if base := strings.TrimRight(strings.TrimSpace(os.Getenv("STRIPE_API_BASE")), "/"); base != "" {
		return base
	}
	return "https://api.stripe.com"
}

func (s *Server) loadStripePaymentSettings(orgID string) StripePaymentSettings {
	cfg := StripePaymentSettings{
		FeeMode:       FeeModeClubAbsorbs,
		FeePercentBps: 150,
		FeeFixedCents: 25,
		WebhookPath:   "/api/webhooks/stripe/" + orgID,
	}
	var enabled int
	err := s.DB.QueryRow(`
		SELECT enabled, publishable_key, secret_key, webhook_secret,
		       fee_mode, fee_percent_bps, fee_fixed_cents, default_wallet_id, updated_at
		FROM club_payment_settings
		WHERE org_id = ?
	`, orgID).Scan(
		&enabled, &cfg.PublishableKey, &cfg.SecretKey, &cfg.WebhookSecret,
		&cfg.FeeMode, &cfg.FeePercentBps, &cfg.FeeFixedCents, &cfg.DefaultWalletID, &cfg.UpdatedAt,
	)
	if err == nil {
		cfg.Enabled = enabled == 1
	}
	if cfg.FeeMode != FeeModeMemberPays {
		cfg.FeeMode = FeeModeClubAbsorbs
	}
	return cfg
}

// CalculateStripeFee returns the Stripe fee surcharge (if member_pays) and total charge in cents.
// Under club_absorbs, feeCents is 0 and totalCents == baseCents.
// Under member_pays, totalCents is grossed up via ceil((base + fixed) / (1 - pct)) so the club nets baseCents.
func CalculateStripeFee(baseCents int64, feeMode string, feePercentBps, feeFixedCents int64) (feeCents int64, totalCents int64) {
	if baseCents <= 0 {
		return 0, 0
	}
	if feeMode != FeeModeMemberPays {
		return 0, baseCents
	}
	if feePercentBps < 0 {
		feePercentBps = 0
	}
	if feePercentBps > 1500 {
		feePercentBps = 1500
	}
	if feeFixedCents < 0 {
		feeFixedCents = 0
	}
	if feeFixedCents > 500 {
		feeFixedCents = 500
	}
	if feePercentBps == 0 && feeFixedCents == 0 {
		return 0, baseCents
	}
	den := int64(10000) - feePercentBps
	num := (baseCents + feeFixedCents) * 10000
	total := (num + den - 1) / den
	return total - baseCents, total
}

// VerifyStripeWebhookSignature validates Stripe's "Stripe-Signature: t=...,v1=..." header with +/-5m replay window.
func VerifyStripeWebhookSignature(payload []byte, sigHeader, secret string, now time.Time) error {
	if strings.TrimSpace(secret) == "" {
		return errors.New("stripe webhook secret not configured")
	}
	var tsStr string
	var v1Sigs []string
	for _, part := range strings.Split(sigHeader, ",") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch kv[0] {
		case "t":
			tsStr = kv[1]
		case "v1":
			v1Sigs = append(v1Sigs, kv[1])
		}
	}
	if tsStr == "" || len(v1Sigs) == 0 {
		return errors.New("missing stripe signature fields")
	}
	ts, err := strconv.ParseInt(tsStr, 10, 64)
	if err != nil {
		return errors.New("invalid stripe signature timestamp")
	}
	diff := now.Unix() - ts
	if diff < -300 || diff > 300 {
		return errors.New("stripe signature timestamp outside tolerance")
	}

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(tsStr))
	mac.Write([]byte("."))
	mac.Write(payload)
	expected := hex.EncodeToString(mac.Sum(nil))

	for _, sig := range v1Sigs {
		if hmac.Equal([]byte(expected), []byte(sig)) {
			return nil
		}
	}
	return errors.New("invalid stripe signature")
}

func (s *Server) handleGetStripeSettings(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	cfg := s.loadStripePaymentSettings(p.OrgID)
	writeJSON(w, http.StatusOK, cfg.sanitized())
}

func (s *Server) handleUpdateStripeSettings(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var req struct {
		Enabled         bool   `json:"enabled"`
		PublishableKey  string `json:"publishable_key"`
		SecretKey       string `json:"secret_key"`
		WebhookSecret   string `json:"webhook_secret"`
		FeeMode         string `json:"fee_mode"`
		FeePercentBps   *int64 `json:"fee_percent_bps"`
		FeeFixedCents   *int64 `json:"fee_fixed_cents"`
		DefaultWalletID string `json:"default_wallet_id"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	existing := s.loadStripePaymentSettings(p.OrgID)
	secretKey := cleanStr(req.SecretKey)
	if secretKey == "" {
		secretKey = existing.SecretKey
	}
	webhookSecret := cleanStr(req.WebhookSecret)
	if webhookSecret == "" {
		webhookSecret = existing.WebhookSecret
	}

	feeMode := cleanStr(req.FeeMode)
	if feeMode == "" {
		feeMode = existing.FeeMode
	}
	if feeMode != FeeModeClubAbsorbs && feeMode != FeeModeMemberPays {
		writeError(w, http.StatusBadRequest, "Modalità commissioni non valida (usa club_absorbs o member_pays)")
		return
	}

	feePercentBps := existing.FeePercentBps
	if req.FeePercentBps != nil {
		feePercentBps = *req.FeePercentBps
	}
	if feePercentBps < 0 || feePercentBps > 1500 {
		writeError(w, http.StatusBadRequest, "Percentuale commissioni non valida (0–15%)")
		return
	}

	feeFixedCents := existing.FeeFixedCents
	if req.FeeFixedCents != nil {
		feeFixedCents = *req.FeeFixedCents
	}
	if feeFixedCents < 0 || feeFixedCents > 500 {
		writeError(w, http.StatusBadRequest, "Commissione fissa non valida (0–5,00 €)")
		return
	}

	walletID := cleanStr(req.DefaultWalletID)
	if walletID != "" {
		var cnt int
		if err := s.DB.QueryRow(`SELECT COUNT(*) FROM wallets WHERE id = ? AND org_id = ?`, walletID, p.OrgID).Scan(&cnt); err != nil || cnt == 0 {
			writeError(w, http.StatusBadRequest, "Conto di accredito non trovato")
			return
		}
	}

	if req.Enabled && secretKey == "" {
		writeError(w, http.StatusBadRequest, "Inserisci la Stripe Secret Key per abilitare i pagamenti online")
		return
	}

	en := 0
	if req.Enabled {
		en = 1
	}
	now := nowISO()
	_, err := s.DB.Exec(`
		INSERT INTO club_payment_settings (
			org_id, enabled, publishable_key, secret_key, webhook_secret,
			fee_mode, fee_percent_bps, fee_fixed_cents, default_wallet_id, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(org_id) DO UPDATE SET
			enabled = excluded.enabled,
			publishable_key = excluded.publishable_key,
			secret_key = excluded.secret_key,
			webhook_secret = excluded.webhook_secret,
			fee_mode = excluded.fee_mode,
			fee_percent_bps = excluded.fee_percent_bps,
			fee_fixed_cents = excluded.fee_fixed_cents,
			default_wallet_id = excluded.default_wallet_id,
			updated_at = excluded.updated_at
	`, p.OrgID, en, cleanStr(req.PublishableKey), secretKey, webhookSecret,
		feeMode, feePercentBps, feeFixedCents, walletID, now)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore salvataggio impostazioni Stripe")
		return
	}

	updated := s.loadStripePaymentSettings(p.OrgID)
	writeJSON(w, http.StatusOK, updated.sanitized())
}

func (s *Server) handleTestStripeConnection(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var req struct {
		SecretKey string `json:"secret_key"`
	}
	_ = decodeJSON(r, &req)

	cfg := s.loadStripePaymentSettings(p.OrgID)
	secretKey := cleanStr(req.SecretKey)
	if secretKey == "" {
		secretKey = cfg.SecretKey
	}
	if secretKey == "" {
		writeError(w, http.StatusBadRequest, "Nessuna Stripe Secret Key configurata")
		return
	}

	httpReq, err := http.NewRequestWithContext(r.Context(), http.MethodGet, s.stripeAPIBase()+"/v1/account", nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore preparazione richiesta Stripe")
		return
	}
	httpReq.Header.Set("Authorization", "Bearer "+secretKey)

	client := &http.Client{Timeout: 12 * time.Second}
	resp, err := client.Do(httpReq)
	if err != nil {
		writeError(w, http.StatusBadGateway, "Impossibile contattare Stripe: "+err.Error())
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var stripeErr struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(body, &stripeErr)
		msg := stripeErr.Error.Message
		if msg == "" {
			msg = fmt.Sprintf("Stripe ha risposto con errore HTTP %d", resp.StatusCode)
		}
		writeError(w, http.StatusBadGateway, "Connessione Stripe fallita: "+msg)
		return
	}

	var acct struct {
		ID              string `json:"id"`
		Email           string `json:"email"`
		ChargesEnabled  bool   `json:"charges_enabled"`
		BusinessProfile struct {
			Name string `json:"name"`
		} `json:"business_profile"`
		Settings struct {
			Dashboard struct {
				DisplayName string `json:"display_name"`
			} `json:"dashboard"`
		} `json:"settings"`
	}
	if err := json.Unmarshal(body, &acct); err != nil || acct.ID == "" {
		writeError(w, http.StatusBadGateway, "Risposta account Stripe non valida")
		return
	}
	businessName := acct.BusinessProfile.Name
	if businessName == "" {
		businessName = acct.Settings.Dashboard.DisplayName
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":              true,
		"account_id":      acct.ID,
		"email":           acct.Email,
		"business_name":   businessName,
		"charges_enabled": acct.ChargesEnabled,
		"live_mode":       strings.HasPrefix(secretKey, "sk_live_"),
	})
}

func (s *Server) handleCreateOrderPaymentLink(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	orderID := r.PathValue("id")

	var exists int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM orders WHERE id = ? AND org_id = ?`, orderID, p.OrgID).Scan(&exists); err != nil || exists == 0 {
		writeError(w, http.StatusNotFound, "Quota non trovata")
		return
	}

	tok, err := auth.NewToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore generazione link di pagamento")
		return
	}
	now := time.Now().UTC()
	exp := now.Add(30 * 24 * time.Hour).Format(time.RFC3339)
	_, err = s.DB.Exec(`
		INSERT INTO payment_links (token, org_id, order_id, expires_at, created_at)
		VALUES (?, ?, ?, ?, ?)
	`, tok, p.OrgID, orderID, exp, now.Format(time.RFC3339))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore salvataggio link di pagamento")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{
		"token":      tok,
		"pay_url":    "/pay/" + tok,
		"expires_at": exp,
	})
}

func (s *Server) lookupPaymentLinkToken(tok string) (orgID, orderID string, err error) {
	var expStr string
	err = s.DB.QueryRow(`SELECT org_id, order_id, expires_at FROM payment_links WHERE token = ?`, tok).
		Scan(&orgID, &orderID, &expStr)
	if err != nil {
		return "", "", err
	}
	exp, err := time.Parse(time.RFC3339, expStr)
	if err != nil || time.Now().UTC().After(exp) {
		return "", "", errors.New("expired")
	}
	return orgID, orderID, nil
}

type publicReceiptSummary struct {
	ID            string `json:"id"`
	ReceiptNumber string `json:"receipt_number"`
	AmountCents   int64  `json:"amount_cents"`
	FeeCents      int64  `json:"fee_cents,omitempty"`
	Method        string `json:"method"`
	PaidAt        string `json:"paid_at"`
}

func (s *Server) listOrderReceiptSummaries(orgID, orderID string) []publicReceiptSummary {
	out := []publicReceiptSummary{}
	rows, err := s.DB.Query(`
		SELECT id, receipt_number, amount_cents, fee_cents, method, paid_at
		FROM transactions
		WHERE org_id = ? AND order_id = ?
		ORDER BY paid_at DESC, created_at DESC
	`, orgID, orderID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var r publicReceiptSummary
		if err := rows.Scan(&r.ID, &r.ReceiptNumber, &r.AmountCents, &r.FeeCents, &r.Method, &r.PaidAt); err == nil {
			out = append(out, r)
		}
	}
	return out
}

func (s *Server) handlePublicGetPaymentLink(w http.ResponseWriter, r *http.Request) {
	orgID, orderID, err := s.lookupPaymentLinkToken(r.PathValue("token"))
	if err != nil {
		writeError(w, http.StatusUnauthorized, "Link di pagamento non valido o scaduto")
		return
	}

	var title, dueDate, athleteName string
	var amountCents, paidCents int64
	err = s.DB.QueryRow(`
		SELECT o.title, o.due_date, o.amount_cents,
		       COALESCE((SELECT SUM(t.amount_cents) FROM transactions t WHERE t.order_id = o.id), 0),
		       a.first_name || ' ' || a.last_name
		FROM orders o
		JOIN athletes a ON a.id = o.athlete_id
		WHERE o.id = ? AND o.org_id = ?
	`, orderID, orgID).Scan(&title, &dueDate, &amountCents, &paidCents, &athleteName)
	if err != nil {
		writeError(w, http.StatusNotFound, "Quota non trovata")
		return
	}

	remaining := amountCents - paidCents
	if remaining < 0 {
		remaining = 0
	}
	status := "unpaid"
	if remaining == 0 && amountCents > 0 {
		status = "paid"
	} else if paidCents > 0 {
		status = "partial"
	}

	club, _ := s.loadClub(orgID)
	cfg := s.loadStripePaymentSettings(orgID)
	stripeEnabled := cfg.Enabled && strings.TrimSpace(cfg.SecretKey) != ""
	feeCents, totalCents := CalculateStripeFee(remaining, cfg.FeeMode, cfg.FeePercentBps, cfg.FeeFixedCents)

	writeJSON(w, http.StatusOK, map[string]any{
		"club_name":                 club.Name,
		"brand_color":               club.BrandColor,
		"logo_url":                  club.LogoURL,
		"athlete_name":              athleteName,
		"order_id":                  orderID,
		"title":                     title,
		"due_date":                  dueDate,
		"amount_cents":              amountCents,
		"paid_cents":                paidCents,
		"remaining_cents":           remaining,
		"status":                    status,
		"stripe_enabled":            stripeEnabled,
		"fee_mode":                  cfg.FeeMode,
		"fee_percent_bps":           cfg.FeePercentBps,
		"fee_fixed_cents":           cfg.FeeFixedCents,
		"fee_cents_for_remaining":   feeCents,
		"total_cents_for_remaining": totalCents,
		"receipts":                  s.listOrderReceiptSummaries(orgID, orderID),
	})
}

func publicRequestBaseURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	host := cleanStr(r.Header.Get("X-Forwarded-Host"))
	if host == "" {
		host = r.Host
	}
	if host == "" {
		host = "localhost:8080"
	}
	return scheme + "://" + host
}

type checkoutResult struct {
	CheckoutURL     string `json:"checkout_url"`
	SessionID       string `json:"session_id"`
	BaseAmountCents int64  `json:"base_amount_cents"`
	FeeCents        int64  `json:"fee_cents"`
	TotalCents      int64  `json:"total_cents"`
	FeeMode         string `json:"fee_mode"`
}

func (s *Server) createOrderStripeCheckout(r *http.Request, orgID, orderID string, requestedAmountCents int64, successURL, cancelURL string) (checkoutResult, int, error) {
	cfg := s.loadStripePaymentSettings(orgID)
	if !cfg.Enabled || strings.TrimSpace(cfg.SecretKey) == "" {
		return checkoutResult{}, http.StatusServiceUnavailable, errors.New("Pagamenti online Stripe non abilitati per questa società")
	}

	var athleteID, title, athleteName, customerEmail string
	var amountCents, paidCents int64
	err := s.DB.QueryRow(`
		SELECT o.athlete_id, o.title, o.amount_cents,
		       COALESCE((SELECT SUM(t.amount_cents) FROM transactions t WHERE t.order_id = o.id), 0),
		       a.first_name || ' ' || a.last_name,
		       CASE WHEN a.guardian_email != '' THEN a.guardian_email ELSE a.email END
		FROM orders o
		JOIN athletes a ON a.id = o.athlete_id
		WHERE o.id = ? AND o.org_id = ?
	`, orderID, orgID).Scan(&athleteID, &title, &amountCents, &paidCents, &athleteName, &customerEmail)
	if err != nil {
		return checkoutResult{}, http.StatusNotFound, errors.New("Quota non trovata")
	}

	remaining := amountCents - paidCents
	if remaining <= 0 {
		return checkoutResult{}, http.StatusConflict, errors.New("Questa quota risulta già interamente saldata")
	}

	baseAmount := remaining
	if requestedAmountCents > 0 {
		if requestedAmountCents > remaining {
			return checkoutResult{}, http.StatusBadRequest, errors.New("L'importo richiesto supera il residuo della quota")
		}
		baseAmount = requestedAmountCents
	}

	feeCents, totalCents := CalculateStripeFee(baseAmount, cfg.FeeMode, cfg.FeePercentBps, cfg.FeeFixedCents)

	form := url.Values{}
	form.Set("mode", "payment")
	form.Set("success_url", successURL)
	form.Set("cancel_url", cancelURL)
	form.Set("client_reference_id", orderID)

	form.Set("line_items[0][price_data][currency]", "eur")
	form.Set("line_items[0][price_data][unit_amount]", strconv.FormatInt(baseAmount, 10))
	form.Set("line_items[0][price_data][product_data][name]", title)
	form.Set("line_items[0][price_data][product_data][description]", "Atleta: "+athleteName)
	form.Set("line_items[0][quantity]", "1")

	if feeCents > 0 {
		form.Set("line_items[1][price_data][currency]", "eur")
		form.Set("line_items[1][price_data][unit_amount]", strconv.FormatInt(feeCents, 10))
		form.Set("line_items[1][price_data][product_data][name]", "Commissioni pagamento online (Stripe)")
		form.Set("line_items[1][quantity]", "1")
	}

	form.Set("metadata[org_id]", orgID)
	form.Set("metadata[order_id]", orderID)
	form.Set("metadata[athlete_id]", athleteID)
	form.Set("metadata[base_amount_cents]", strconv.FormatInt(baseAmount, 10))
	form.Set("metadata[fee_cents]", strconv.FormatInt(feeCents, 10))
	form.Set("metadata[fee_mode]", cfg.FeeMode)

	form.Set("payment_intent_data[metadata][org_id]", orgID)
	form.Set("payment_intent_data[metadata][order_id]", orderID)
	form.Set("payment_intent_data[metadata][base_amount_cents]", strconv.FormatInt(baseAmount, 10))
	form.Set("payment_intent_data[metadata][fee_cents]", strconv.FormatInt(feeCents, 10))
	form.Set("payment_intent_data[metadata][fee_mode]", cfg.FeeMode)

	if strings.Contains(customerEmail, "@") {
		form.Set("customer_email", customerEmail)
	}

	httpReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, s.stripeAPIBase()+"/v1/checkout/sessions", strings.NewReader(form.Encode()))
	if err != nil {
		return checkoutResult{}, http.StatusInternalServerError, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+cfg.SecretKey)
	httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(httpReq)
	if err != nil {
		return checkoutResult{}, http.StatusBadGateway, fmt.Errorf("Errore chiamata Stripe Checkout: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var stripeErr struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(body, &stripeErr)
		if stripeErr.Error.Message != "" {
			return checkoutResult{}, http.StatusBadGateway, errors.New("Stripe Checkout rifiutato: " + stripeErr.Error.Message)
		}
		return checkoutResult{}, http.StatusBadGateway, fmt.Errorf("Stripe Checkout rifiutato (%d)", resp.StatusCode)
	}

	var out struct {
		ID  string `json:"id"`
		URL string `json:"url"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.URL == "" {
		return checkoutResult{}, http.StatusBadGateway, errors.New("Risposta Stripe Checkout non valida")
	}

	return checkoutResult{
		CheckoutURL:     out.URL,
		SessionID:       out.ID,
		BaseAmountCents: baseAmount,
		FeeCents:        feeCents,
		TotalCents:      totalCents,
		FeeMode:         cfg.FeeMode,
	}, http.StatusOK, nil
}

func (s *Server) handlePublicPaymentLinkCheckout(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	orgID, orderID, err := s.lookupPaymentLinkToken(token)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "Link di pagamento non valido o scaduto")
		return
	}
	var req struct {
		AmountCents int64 `json:"amount_cents"`
	}
	_ = decodeJSON(r, &req)

	base := publicRequestBaseURL(r)
	res, status, err := s.createOrderStripeCheckout(
		r, orgID, orderID, req.AmountCents,
		base+"/pay/"+token+"?payment=success",
		base+"/pay/"+token+"?payment=cancel",
	)
	if err != nil {
		writeError(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handlePublicPortalCheckout(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	orgID, athleteID, err := s.lookupPortalToken(token)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "Link portale non valido o scaduto")
		return
	}
	var req struct {
		OrderID     string `json:"order_id"`
		AmountCents int64  `json:"amount_cents"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	req.OrderID = cleanStr(req.OrderID)
	if req.OrderID == "" {
		writeError(w, http.StatusBadRequest, "order_id obbligatorio")
		return
	}

	var ownerAthleteID string
	if err := s.DB.QueryRow(`SELECT athlete_id FROM orders WHERE id = ? AND org_id = ?`, req.OrderID, orgID).Scan(&ownerAthleteID); err != nil || ownerAthleteID != athleteID {
		writeError(w, http.StatusNotFound, "Quota non trovata per questo atleta")
		return
	}

	base := publicRequestBaseURL(r)
	res, status, err := s.createOrderStripeCheckout(
		r, orgID, req.OrderID, req.AmountCents,
		base+"/portal/"+token+"?payment=success",
		base+"/portal/"+token+"?payment=cancel",
	)
	if err != nil {
		writeError(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleClubStripeWebhook(w http.ResponseWriter, r *http.Request) {
	orgID := cleanStr(r.PathValue("org_id"))
	if orgID == "" {
		writeError(w, http.StatusBadRequest, "org_id mancante")
		return
	}
	cfg := s.loadStripePaymentSettings(orgID)
	if strings.TrimSpace(cfg.WebhookSecret) == "" {
		writeError(w, http.StatusServiceUnavailable, "Webhook Stripe non configurato per questa società")
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Impossibile leggere il body della richiesta")
		return
	}
	if err := VerifyStripeWebhookSignature(body, r.Header.Get("Stripe-Signature"), cfg.WebhookSecret, time.Now().UTC()); err != nil {
		writeError(w, http.StatusUnauthorized, "Firma Stripe non valida")
		return
	}

	var evt struct {
		ID      string `json:"id"`
		Type    string `json:"type"`
		Created int64  `json:"created"`
		Data    struct {
			Object struct {
				ID                string            `json:"id"`
				PaymentIntent     string            `json:"payment_intent"`
				PaymentStatus     string            `json:"payment_status"`
				AmountTotal       int64             `json:"amount_total"`
				ClientReferenceID string            `json:"client_reference_id"`
				Metadata          map[string]string `json:"metadata"`
			} `json:"object"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &evt); err != nil || evt.ID == "" {
		writeError(w, http.StatusBadRequest, "Payload webhook Stripe non valido")
		return
	}

	switch evt.Type {
	case "checkout.session.completed":
		// For asynchronous payment methods (e.g. SEPA), wait for checkout.session.async_payment_succeeded.
		if evt.Data.Object.PaymentStatus != "" && evt.Data.Object.PaymentStatus != "paid" {
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "ignored": true, "reason": "payment_not_paid_yet"})
			return
		}
	case "checkout.session.async_payment_succeeded":
		// Confirmed asynchronous payment settlement.
	default:
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "ignored": true})
		return
	}

	obj := evt.Data.Object
	if metaOrg := cleanStr(obj.Metadata["org_id"]); metaOrg != "" && metaOrg != orgID {
		writeError(w, http.StatusForbidden, "org_id nel metadata non corrisponde")
		return
	}

	orderID := cleanStr(obj.Metadata["order_id"])
	if orderID == "" {
		orderID = cleanStr(obj.ClientReferenceID)
	}
	if orderID == "" {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "ignored": true, "reason": "missing_order_id"})
		return
	}

	feeCents, _ := strconv.ParseInt(cleanStr(obj.Metadata["fee_cents"]), 10, 64)
	if feeCents < 0 {
		feeCents = 0
	}
	feeMode := cleanStr(obj.Metadata["fee_mode"])
	if feeMode != FeeModeMemberPays && feeMode != FeeModeClubAbsorbs {
		feeMode = cfg.FeeMode
	}

	baseAmountCents, _ := strconv.ParseInt(cleanStr(obj.Metadata["base_amount_cents"]), 10, 64)
	if baseAmountCents <= 0 {
		baseAmountCents = obj.AmountTotal - feeCents
		if baseAmountCents <= 0 {
			baseAmountCents = obj.AmountTotal
		}
	}
	if baseAmountCents <= 0 {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "ignored": true, "reason": "non_positive_amount"})
		return
	}

	externalRef := cleanStr(obj.PaymentIntent)
	if externalRef == "" {
		externalRef = cleanStr(obj.ID)
	}

	paidAt := time.Now().UTC().Format("2006-01-02")
	if evt.Created > 0 {
		paidAt = time.Unix(evt.Created, 0).UTC().Format("2006-01-02")
	}

	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore avvio transazione")
		return
	}
	defer tx.Rollback()

	// 1. Idempotency check by Stripe event ID
	var existingTxID string
	if err := tx.QueryRow(`SELECT transaction_id FROM stripe_webhook_events WHERE org_id = ? AND event_id = ?`, orgID, evt.ID).Scan(&existingTxID); err == nil {
		var receiptNum string
		_ = tx.QueryRow(`SELECT receipt_number FROM transactions WHERE id = ?`, existingTxID).Scan(&receiptNum)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":             true,
			"idempotent":     true,
			"transaction_id": existingTxID,
			"receipt_number": receiptNum,
		})
		return
	}

	// 2. Idempotency check by Stripe payment_intent / checkout_session reference
	if externalRef != "" {
		var dupTxID, dupReceipt string
		err := tx.QueryRow(`
			SELECT id, receipt_number FROM transactions
			WHERE org_id = ? AND external_provider = 'stripe' AND external_ref = ?
			LIMIT 1
		`, orgID, externalRef).Scan(&dupTxID, &dupReceipt)
		if err == nil {
			_, _ = tx.Exec(`
				INSERT OR IGNORE INTO stripe_webhook_events (
					event_id, org_id, event_type, checkout_session_id, payment_intent_id,
					order_id, transaction_id, status, processed_at
				) VALUES (?, ?, ?, ?, ?, ?, ?, 'duplicate', ?)
			`, evt.ID, orgID, evt.Type, obj.ID, obj.PaymentIntent, orderID, dupTxID, nowISO())
			_ = tx.Commit()
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":             true,
				"idempotent":     true,
				"transaction_id": dupTxID,
				"receipt_number": dupReceipt,
			})
			return
		}
	}

	// 3. Load target order
	var orderTitle, athleteName string
	var orderAmountCents int64
	var orderDed int
	err = tx.QueryRow(`
		SELECT o.title, a.first_name || ' ' || a.last_name, o.amount_cents, o.deductible_730
		FROM orders o
		JOIN athletes a ON a.id = o.athlete_id
		WHERE o.id = ? AND o.org_id = ?
	`, orderID, orgID).Scan(&orderTitle, &athleteName, &orderAmountCents, &orderDed)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "ignored": true, "reason": "order_not_found"})
			return
		}
		writeError(w, http.StatusInternalServerError, "Errore caricamento quota")
		return
	}

	// 4. Determine wallet (club Stripe default wallet -> first club wallet)
	walletID := cfg.DefaultWalletID
	if walletID == "" {
		_ = tx.QueryRow(`SELECT id FROM wallets WHERE org_id = ? ORDER BY created_at ASC LIMIT 1`, orgID).Scan(&walletID)
	}

	// 5. Issue receipt & record transaction
	receiptNum := s.nextReceiptNumberQ(tx, orgID, paidAt)
	txID := newID()
	now := nowISO()
	notes := "Pagamento online Stripe (" + externalRef + ")"
	if feeCents > 0 && feeMode == FeeModeMemberPays {
		notes += fmt.Sprintf(" — commissione €%.2f a carico socio", float64(feeCents)/100.0)
	}

	_, err = tx.Exec(`
		INSERT INTO transactions (
			id, org_id, order_id, amount_cents, method, paid_at, receipt_number,
			wallet_id, deductible_730, external_provider, external_ref, fee_cents, fee_mode, notes, created_at
		) VALUES (?, ?, ?, ?, 'stripe', ?, ?, ?, ?, 'stripe', ?, ?, ?, ?, ?)
	`, txID, orgID, orderID, baseAmountCents, paidAt, receiptNum,
		walletID, orderDed, externalRef, feeCents, feeMode, notes, now)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore registrazione pagamento Stripe")
		return
	}

	// 6. Mirror into Prima Nota (ledger_entries)
	_, err = tx.Exec(`
		INSERT INTO ledger_entries (
			id, org_id, wallet_id, transfer_wallet_id, partner_id, transaction_id,
			entry_type, category, description, amount_cents, vat_rate, vat_cents,
			entry_date, method, receipt_number, deductible_730, notes, created_at
		) VALUES (?, ?, ?, '', '', ?, 'income', 'A.01', ?, ?, 0, 0, ?, 'stripe', ?, ?, ?, ?)
	`, newID(), orgID, walletID, txID, orderTitle+" — "+athleteName, baseAmountCents, paidAt, receiptNum, orderDed, notes, now)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore registrazione prima nota Stripe")
		return
	}

	// 7. Record webhook event for idempotency
	_, err = tx.Exec(`
		INSERT INTO stripe_webhook_events (
			event_id, org_id, event_type, checkout_session_id, payment_intent_id,
			order_id, transaction_id, status, processed_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, 'processed', ?)
	`, evt.ID, orgID, evt.Type, obj.ID, obj.PaymentIntent, orderID, txID, now)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore registrazione evento webhook")
		return
	}

	var totalPaidCents int64
	_ = tx.QueryRow(`SELECT COALESCE(SUM(amount_cents), 0) FROM transactions WHERE order_id = ?`, orderID).Scan(&totalPaidCents)

	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Errore conferma pagamento Stripe")
		return
	}

	orderStatus := "partial"
	if totalPaidCents >= orderAmountCents && orderAmountCents > 0 {
		orderStatus = "paid"
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"idempotent":     false,
		"transaction_id": txID,
		"receipt_number": receiptNum,
		"order_id":       orderID,
		"order_status":   orderStatus,
		"paid_cents":     totalPaidCents,
		"amount_cents":   orderAmountCents,
	})
}
