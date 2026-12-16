package cloud

import (
	"crypto/hmac"
	"crypto/sha256"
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
)

const (
	DefaultMonthlyPriceCents = 700  // €7/month
	DefaultYearlyPriceCents  = 6900 // €69/year (€5.75/month, ~18% savings)
)

// PricingInfo exposes transparent near-cost Cloud SaaS pricing metadata to the landing page and SPA.
type PricingInfo struct {
	Currency             string `json:"currency"`
	MonthlyCents         int    `json:"monthly_cents"`
	YearlyCents          int    `json:"yearly_cents"`
	YearlyMonthlyCents   int    `json:"yearly_monthly_cents"`
	YearlySavingsPercent int    `json:"yearly_savings_percent"`
	TrialDays            int    `json:"trial_days"`
	MonthlyEnabled       bool   `json:"monthly_enabled"`
	YearlyEnabled        bool   `json:"yearly_enabled"`
	StripeEnabled        bool   `json:"stripe_enabled"`
}

// StripeConfig holds Stripe SaaS billing settings loaded from environment variables.
type StripeConfig struct {
	SecretKey         string
	WebhookSecret     string
	PriceMonthly      string
	PriceYearly       string
	MonthlyPriceCents int
	YearlyPriceCents  int
	Currency          string
	APIBase           string
}

func envPositiveInt(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v <= 0 {
		return fallback
	}
	return v
}

func StripeConfigFromEnv() StripeConfig {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("STRIPE_API_BASE")), "/")
	if base == "" {
		base = "https://api.stripe.com"
	}
	cur := strings.ToUpper(strings.TrimSpace(os.Getenv("CLOUD_PRICE_CURRENCY")))
	if cur == "" {
		cur = "EUR"
	}
	return StripeConfig{
		SecretKey:         strings.TrimSpace(os.Getenv("STRIPE_SECRET_KEY")),
		WebhookSecret:     strings.TrimSpace(os.Getenv("STRIPE_WEBHOOK_SECRET")),
		PriceMonthly:      strings.TrimSpace(os.Getenv("STRIPE_PRICE_MONTHLY")),
		PriceYearly:       strings.TrimSpace(os.Getenv("STRIPE_PRICE_YEARLY")),
		MonthlyPriceCents: envPositiveInt("CLOUD_PRICE_MONTHLY_CENTS", DefaultMonthlyPriceCents),
		YearlyPriceCents:  envPositiveInt("CLOUD_PRICE_YEARLY_CENTS", DefaultYearlyPriceCents),
		Currency:          cur,
		APIBase:           base,
	}
}

func (c StripeConfig) PricingInfo() PricingInfo {
	monthly := c.MonthlyPriceCents
	if monthly <= 0 {
		monthly = DefaultMonthlyPriceCents
	}
	yearly := c.YearlyPriceCents
	if yearly <= 0 {
		yearly = DefaultYearlyPriceCents
	}
	cur := c.Currency
	if cur == "" {
		cur = "EUR"
	}
	yearlyMonthly := (yearly + 6) / 12
	savingsPct := 0
	if annualFromMonthly := monthly * 12; annualFromMonthly > yearly && annualFromMonthly > 0 {
		savingsPct = ((annualFromMonthly-yearly)*100 + annualFromMonthly/2) / annualFromMonthly
	}
	return PricingInfo{
		Currency:             cur,
		MonthlyCents:         monthly,
		YearlyCents:          yearly,
		YearlyMonthlyCents:   yearlyMonthly,
		YearlySavingsPercent: savingsPct,
		TrialDays:            DefaultSaaSTrialDays,
		MonthlyEnabled:       c.SecretKey != "" && c.PriceMonthly != "",
		YearlyEnabled:        c.SecretKey != "" && c.PriceYearly != "",
		StripeEnabled:        c.Enabled(),
	}
}

func formatEuroCompactIT(cents int) string {
	euros := cents / 100
	rem := cents % 100
	if rem == 0 {
		return strconv.Itoa(euros)
	}
	return fmt.Sprintf("%d,%02d", euros, rem)
}

func (c StripeConfig) PlanForPriceID(priceID string) string {
	priceID = strings.TrimSpace(priceID)
	if priceID == "" {
		return ""
	}
	if c.PriceYearly != "" && priceID == c.PriceYearly {
		return "saas_yearly"
	}
	if c.PriceMonthly != "" && priceID == c.PriceMonthly {
		return "saas_monthly"
	}
	return ""
}

func (c StripeConfig) Enabled() bool {
	return c.SecretKey != "" && (c.PriceMonthly != "" || c.PriceYearly != "")
}

func (c StripeConfig) PriceForPlan(plan string) (string, string, error) {
	switch strings.ToLower(strings.TrimSpace(plan)) {
	case "", "monthly", "saas_monthly":
		if c.PriceMonthly == "" {
			return "", "", errors.New("STRIPE_PRICE_MONTHLY non configurato")
		}
		return c.PriceMonthly, "saas_monthly", nil
	case "yearly", "annual", "saas_yearly":
		if c.PriceYearly == "" {
			return "", "", errors.New("STRIPE_PRICE_YEARLY non configurato")
		}
		return c.PriceYearly, "saas_yearly", nil
	default:
		return "", "", fmt.Errorf("piano non valido: %s", plan)
	}
}

// VerifyStripeSignature validates Stripe's "Stripe-Signature: t=...,v1=..." header with +/-5m replay window.
func VerifyStripeSignature(payload []byte, sigHeader, secret string, now time.Time) error {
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

func (tm *TenantManager) createStripeCheckoutSession(rec TenantRecord, plan string) (string, string, error) {
	if tm.Stripe.SecretKey == "" {
		return "", "", errors.New("Stripe non configurato sul server")
	}
	priceID, normPlan, err := tm.Stripe.PriceForPlan(plan)
	if err != nil {
		return "", "", err
	}

	baseURL := fmt.Sprintf("https://%s.%s", rec.Slug, tm.BaseDomain)
	form := url.Values{}
	form.Set("mode", "subscription")
	form.Set("line_items[0][price]", priceID)
	form.Set("line_items[0][quantity]", "1")
	form.Set("client_reference_id", rec.Slug)
	form.Set("metadata[slug]", rec.Slug)
	form.Set("metadata[plan]", normPlan)
	form.Set("subscription_data[metadata][slug]", rec.Slug)
	form.Set("subscription_data[metadata][plan]", normPlan)
	form.Set("allow_promotion_codes", "true")
	form.Set("success_url", baseURL+"/?billing=success")
	form.Set("cancel_url", baseURL+"/?billing=cancel")
	if rec.StripeCustomerID != "" {
		form.Set("customer", rec.StripeCustomerID)
	} else if rec.OwnerEmail != "" {
		form.Set("customer_email", rec.OwnerEmail)
	}

	req, err := http.NewRequest(http.MethodPost, tm.Stripe.APIBase+"/v1/checkout/sessions", strings.NewReader(form.Encode()))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Authorization", "Bearer "+tm.Stripe.SecretKey)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("errore chiamata Stripe: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("Stripe Checkout rifiutato (%d)", resp.StatusCode)
	}
	var out struct {
		ID  string `json:"id"`
		URL string `json:"url"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.URL == "" {
		return "", "", errors.New("risposta Stripe Checkout non valida")
	}
	return out.URL, out.ID, nil
}

func (tm *TenantManager) createStripePortalSession(rec TenantRecord) (string, error) {
	if tm.Stripe.SecretKey == "" {
		return "", errors.New("Stripe non configurato sul server")
	}
	if rec.StripeCustomerID == "" {
		return "", errors.New("nessun abbonamento Stripe collegato a questa società")
	}
	form := url.Values{}
	form.Set("customer", rec.StripeCustomerID)
	form.Set("return_url", fmt.Sprintf("https://%s.%s/", rec.Slug, tm.BaseDomain))

	req, err := http.NewRequest(http.MethodPost, tm.Stripe.APIBase+"/v1/billing_portal/sessions", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+tm.Stripe.SecretKey)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("errore chiamata Stripe Portal: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("Stripe Portal rifiutato (%d)", resp.StatusCode)
	}
	var out struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.URL == "" {
		return "", errors.New("risposta Stripe Portal non valida")
	}
	return out.URL, nil
}

func (tm *TenantManager) handleStripeWebhook(w http.ResponseWriter, r *http.Request) {
	if strings.TrimSpace(tm.Stripe.WebhookSecret) == "" {
		http.Error(w, `{"error":"stripe webhook secret not configured"}`, http.StatusServiceUnavailable)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if err != nil {
		http.Error(w, `{"error":"read failed"}`, http.StatusBadRequest)
		return
	}
	if err := VerifyStripeSignature(body, r.Header.Get("Stripe-Signature"), tm.Stripe.WebhookSecret, time.Now().UTC()); err != nil {
		http.Error(w, `{"error":"invalid stripe signature"}`, http.StatusUnauthorized)
		return
	}

	var evt struct {
		ID   string `json:"id"`
		Type string `json:"type"`
		Data struct {
			Object struct {
				ID                  string            `json:"id"`
				ClientReferenceID   string            `json:"client_reference_id"`
				Customer            string            `json:"customer"`
				Subscription        string            `json:"subscription"`
				Status              string            `json:"status"`
				CancelAtPeriodEnd   bool              `json:"cancel_at_period_end"`
				Metadata            map[string]string `json:"metadata"`
				CurrentPeriodEnd    int64             `json:"current_period_end"`
				SubscriptionDetails struct {
					Metadata map[string]string `json:"metadata"`
				} `json:"subscription_details"`
				Items struct {
					Data []struct {
						Price struct {
							ID string `json:"id"`
						} `json:"price"`
					} `json:"data"`
				} `json:"items"`
				Lines struct {
					Data []struct {
						Period struct {
							End int64 `json:"end"`
						} `json:"period"`
						Price struct {
							ID string `json:"id"`
						} `json:"price"`
					} `json:"data"`
				} `json:"lines"`
			} `json:"object"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &evt); err != nil {
		http.Error(w, `{"error":"invalid json"}`, http.StatusBadRequest)
		return
	}

	obj := evt.Data.Object
	slug := strings.ToLower(strings.TrimSpace(obj.ClientReferenceID))
	if slug == "" {
		slug = strings.ToLower(strings.TrimSpace(obj.Metadata["slug"]))
	}
	if slug == "" {
		slug = strings.ToLower(strings.TrimSpace(obj.SubscriptionDetails.Metadata["slug"]))
	}

	tm.mu.Lock()
	defer tm.mu.Unlock()

	now := time.Now().UTC()
	if evt.ID != "" {
		if _, seen := tm.processedStripeEvents[evt.ID]; seen {
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "duplicate": true})
			return
		}
	}

	if slug == "" && (obj.Customer != "" || obj.Subscription != "" || obj.ID != "") {
		for k, rec := range tm.records {
			if (obj.Customer != "" && rec.StripeCustomerID == obj.Customer) ||
				(obj.Subscription != "" && rec.StripeSubscriptionID == obj.Subscription) ||
				((evt.Type == "customer.subscription.deleted" || evt.Type == "customer.subscription.updated") && rec.StripeSubscriptionID == obj.ID) {
				slug = k
				break
			}
		}
	}
	rec, ok := tm.records[slug]
	if !ok {
		// Acknowledge unknown/unrelated Stripe events gracefully
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "ignored": true})
		return
	}
	if evt.ID != "" && rec.LastStripeEventID == evt.ID {
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "duplicate": true, "slug": slug})
		return
	}

	var notifyPaymentFailed bool
	switch evt.Type {
	case "checkout.session.completed":
		if obj.Customer != "" {
			rec.StripeCustomerID = obj.Customer
		}
		if obj.Subscription != "" {
			rec.StripeSubscriptionID = obj.Subscription
		}
		plan := obj.Metadata["plan"]
		if plan == "" {
			plan = "saas_monthly"
		}
		rec.Plan = plan
		days := 35
		if strings.Contains(plan, "year") {
			days = 370
		}
		base := now
		if rec.PaidUntil.After(base) {
			base = rec.PaidUntil
		}
		rec.PaidUntil = base.AddDate(0, 0, days)
		rec.Suspended = false
		rec.BillingStatus = "active"
		rec.CancelAtPeriodEnd = false

	case "invoice.paid":
		if obj.Customer != "" {
			rec.StripeCustomerID = obj.Customer
		}
		if obj.Subscription != "" {
			rec.StripeSubscriptionID = obj.Subscription
		}
		var periodEnd int64
		for _, l := range obj.Lines.Data {
			if l.Period.End > periodEnd {
				periodEnd = l.Period.End
			}
			if detected := tm.Stripe.PlanForPriceID(l.Price.ID); detected != "" {
				rec.Plan = detected
			}
		}
		if periodEnd > 0 {
			// Add 3-day grace window after period_end
			rec.PaidUntil = time.Unix(periodEnd, 0).UTC().AddDate(0, 0, 3)
		} else {
			rec.PaidUntil = now.AddDate(0, 0, 35)
		}
		rec.Suspended = false
		rec.BillingStatus = "active"

	case "invoice.payment_failed":
		if obj.Customer != "" {
			rec.StripeCustomerID = obj.Customer
		}
		if obj.Subscription != "" {
			rec.StripeSubscriptionID = obj.Subscription
		}
		rec.BillingStatus = "past_due"
		notifyPaymentFailed = true

	case "customer.subscription.updated":
		if obj.Customer != "" {
			rec.StripeCustomerID = obj.Customer
		}
		if obj.ID != "" {
			rec.StripeSubscriptionID = obj.ID
		}
		for _, item := range obj.Items.Data {
			if detected := tm.Stripe.PlanForPriceID(item.Price.ID); detected != "" {
				rec.Plan = detected
				break
			}
		}
		rec.CancelAtPeriodEnd = obj.CancelAtPeriodEnd
		if st := strings.ToLower(strings.TrimSpace(obj.Status)); st != "" {
			rec.BillingStatus = st
			switch st {
			case "active", "trialing":
				rec.Suspended = false
				if obj.CurrentPeriodEnd > 0 {
					rec.PaidUntil = time.Unix(obj.CurrentPeriodEnd, 0).UTC().AddDate(0, 0, 3)
				}
			case "canceled", "unpaid":
				rec.Suspended = true
			}
		}

	case "customer.subscription.deleted":
		if rec.StripeSubscriptionID == "" || rec.StripeSubscriptionID == obj.ID {
			rec.Suspended = true
			rec.BillingStatus = "canceled"
			rec.CancelAtPeriodEnd = false
		}
	}

	if evt.ID != "" {
		if len(tm.processedStripeEvents) > 5000 {
			cutoff := now.Add(-48 * time.Hour)
			for k, ts := range tm.processedStripeEvents {
				if ts.Before(cutoff) {
					delete(tm.processedStripeEvents, k)
				}
			}
		}
		tm.processedStripeEvents[evt.ID] = now
		rec.LastStripeEventID = evt.ID
	}

	tm.records[slug] = rec
	_ = tm.saveRecordsLocked()
	if notifyPaymentFailed {
		tm.Mailer.NotifyPaymentFailed(rec, tm.BaseDomain)
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "slug": slug, "status": rec.EffectiveStatus(now)})
}
