package cloud

import (
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultPaidStorageBytes          int64 = 1024 * 1024 * 1024 // 1 GiB
	DefaultPaidMonthlyEmails         int   = 1000
	DefaultPaidMonthlyRelayRequests  int64 = 50000
	DefaultPaidMonthlyRelayBytes     int64 = 2048 * 1024 * 1024 // 2 GiB
	DefaultTrialStorageBytes         int64 = 250 * 1024 * 1024  // 250 MiB
	DefaultTrialMonthlyEmails        int   = 100
	DefaultTrialMonthlyRelayRequests int64 = 10000
	DefaultTrialMonthlyRelayBytes    int64 = 512 * 1024 * 1024 // 512 MiB
)

// QuotaLimits defines per-tenant resource caps (0 means inherit plan default).
type QuotaLimits struct {
	StorageBytes         int64 `json:"storage_bytes,omitempty"`
	MonthlyEmails        int   `json:"monthly_emails,omitempty"`
	MonthlyRelayRequests int64 `json:"monthly_relay_requests,omitempty"`
	MonthlyRelayBytes    int64 `json:"monthly_relay_bytes,omitempty"`
}

// QuotaConfig holds default Cloud quotas for paid vs trial plans.
type QuotaConfig struct {
	Paid  QuotaLimits
	Trial QuotaLimits
}

func envPositiveInt64(key string, fallback int64) int64 {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v <= 0 {
		return fallback
	}
	return v
}

func QuotaConfigFromEnv() QuotaConfig {
	return QuotaConfig{
		Paid: QuotaLimits{
			StorageBytes:         envPositiveInt64("CLOUD_QUOTA_STORAGE_MB", DefaultPaidStorageBytes/(1024*1024)) * 1024 * 1024,
			MonthlyEmails:        envPositiveInt("CLOUD_QUOTA_MONTHLY_EMAILS", DefaultPaidMonthlyEmails),
			MonthlyRelayRequests: envPositiveInt64("CLOUD_QUOTA_MONTHLY_RELAY_REQUESTS", DefaultPaidMonthlyRelayRequests),
			MonthlyRelayBytes:    envPositiveInt64("CLOUD_QUOTA_MONTHLY_RELAY_MB", DefaultPaidMonthlyRelayBytes/(1024*1024)) * 1024 * 1024,
		},
		Trial: QuotaLimits{
			StorageBytes:         envPositiveInt64("CLOUD_QUOTA_TRIAL_STORAGE_MB", DefaultTrialStorageBytes/(1024*1024)) * 1024 * 1024,
			MonthlyEmails:        envPositiveInt("CLOUD_QUOTA_TRIAL_MONTHLY_EMAILS", DefaultTrialMonthlyEmails),
			MonthlyRelayRequests: envPositiveInt64("CLOUD_QUOTA_TRIAL_MONTHLY_RELAY_REQUESTS", DefaultTrialMonthlyRelayRequests),
			MonthlyRelayBytes:    envPositiveInt64("CLOUD_QUOTA_TRIAL_MONTHLY_RELAY_MB", DefaultTrialMonthlyRelayBytes/(1024*1024)) * 1024 * 1024,
		},
	}
}

// EffectiveQuotas resolves the active limits for a tenant record (plan defaults + per-tenant overrides).
func (tm *TenantManager) EffectiveQuotas(rec TenantRecord, now time.Time) QuotaLimits {
	base := tm.Quotas.Trial
	if rec.EffectiveStatus(now) == "active" {
		base = tm.Quotas.Paid
	}
	if rec.Quotas.StorageBytes > 0 {
		base.StorageBytes = rec.Quotas.StorageBytes
	}
	if rec.Quotas.MonthlyEmails > 0 {
		base.MonthlyEmails = rec.Quotas.MonthlyEmails
	}
	if rec.Quotas.MonthlyRelayRequests > 0 {
		base.MonthlyRelayRequests = rec.Quotas.MonthlyRelayRequests
	}
	if rec.Quotas.MonthlyRelayBytes > 0 {
		base.MonthlyRelayBytes = rec.Quotas.MonthlyRelayBytes
	}
	return base
}

func (tm *TenantManager) checkTenantRelayQuota(slug string, now time.Time) (bool, QuotaLimits, int64, int64) {
	month := now.UTC().Format("2006-01")
	tm.mu.Lock()
	defer tm.mu.Unlock()
	rec, ok := tm.records[slug]
	if !ok {
		return true, QuotaLimits{}, 0, 0
	}
	if rec.UsageMonth != month {
		rec.UsageMonth = month
		rec.MonthlyRelayRequests = 0
		rec.MonthlyRelayBytes = 0
		tm.records[slug] = rec
	}
	lim := tm.EffectiveQuotas(rec, now)
	if lim.MonthlyRelayRequests > 0 && rec.MonthlyRelayRequests >= lim.MonthlyRelayRequests {
		return false, lim, rec.MonthlyRelayRequests, rec.MonthlyRelayBytes
	}
	if lim.MonthlyRelayBytes > 0 && rec.MonthlyRelayBytes >= lim.MonthlyRelayBytes {
		return false, lim, rec.MonthlyRelayRequests, rec.MonthlyRelayBytes
	}
	return true, lim, rec.MonthlyRelayRequests, rec.MonthlyRelayBytes
}

func (tm *TenantManager) recordTenantRelayUsage(slug string, addReqs, addBytes int64, now time.Time) {
	month := now.UTC().Format("2006-01")
	tm.mu.Lock()
	defer tm.mu.Unlock()
	rec, ok := tm.records[slug]
	if !ok {
		return
	}
	if rec.UsageMonth != month {
		rec.UsageMonth = month
		rec.MonthlyRelayRequests = 0
		rec.MonthlyRelayBytes = 0
	}
	rec.MonthlyRelayRequests += addReqs
	rec.MonthlyRelayBytes += addBytes
	tm.records[slug] = rec
	// Persist every 25 requests so tenants.json stays reasonably fresh without disk thrashing.
	if rec.MonthlyRelayRequests%25 == 0 {
		_ = tm.saveRecordsLocked()
	}
}

type countingResponseWriter struct {
	http.ResponseWriter
	bytes int64
}

func (w *countingResponseWriter) Write(p []byte) (int, error) {
	n, err := w.ResponseWriter.Write(p)
	w.bytes += int64(n)
	return n, err
}

func (w *countingResponseWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}
