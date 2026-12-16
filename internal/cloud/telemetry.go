package cloud

import (
	"database/sql"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Rinascimento-Tech/miaasd/internal/db"
)

// UnitCostConfig defines infrastructure unit costs used to estimate monthly cost-per-club and gross margin.
type UnitCostConfig struct {
	BaseInfraMonthlyCents  int     `json:"base_infra_monthly_cents"`   // e.g. 600 (€6.00/mo VPS amortized across clubs)
	StorageCentsPerGBMonth float64 `json:"storage_cents_per_gb_month"` // e.g. 1.5 (€0.015/GB/mo R2/S3)
	BackupCentsPerGBMonth  float64 `json:"backup_cents_per_gb_month"`  // e.g. 1.5 (€0.015/GB/mo R2/S3)
	EmailCentsPer1000      float64 `json:"email_cents_per_1000"`       // e.g. 10.0 (€0.10 per 1,000 emails)
	RelayCentsPerGB        float64 `json:"relay_cents_per_gb"`         // e.g. 1.0 (€0.01/GB egress/relay)
	StripeFeePercent       float64 `json:"stripe_fee_percent"`         // e.g. 1.5 (%)
	StripeFeeFixedCents    int     `json:"stripe_fee_fixed_cents"`     // e.g. 25 (€0.25)
}

func envPositiveFloat(key string, fallback float64) float64 {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || v < 0 {
		return fallback
	}
	return v
}

func UnitCostConfigFromEnv() UnitCostConfig {
	return UnitCostConfig{
		BaseInfraMonthlyCents:  envPositiveInt("CLOUD_COST_BASE_INFRA_CENTS", 600),
		StorageCentsPerGBMonth: envPositiveFloat("CLOUD_COST_STORAGE_CENTS_PER_GB", 1.5),
		BackupCentsPerGBMonth:  envPositiveFloat("CLOUD_COST_BACKUP_CENTS_PER_GB", 1.5),
		EmailCentsPer1000:      envPositiveFloat("CLOUD_COST_EMAIL_CENTS_PER_1000", 10.0),
		RelayCentsPerGB:        envPositiveFloat("CLOUD_COST_RELAY_CENTS_PER_GB", 1.0),
		StripeFeePercent:       envPositiveFloat("CLOUD_COST_STRIPE_FEE_PERCENT", 1.5),
		StripeFeeFixedCents:    envPositiveInt("CLOUD_COST_STRIPE_FEE_FIXED_CENTS", 25),
	}
}

// TenantUsageSnapshot captures live storage, email, and athlete counts for one tenant.
type TenantUsageSnapshot struct {
	AthletesCount      int   `json:"athletes_count"`
	DBSizeBytes        int64 `json:"db_size_bytes"`
	UploadsSizeBytes   int64 `json:"uploads_size_bytes"`
	TotalStorageBytes  int64 `json:"total_storage_bytes"`
	MonthlyEmailsSent  int   `json:"monthly_emails_sent"`
}

// TenantTelemetry combines resource usage, quota utilization, backups, and unit economics for one club.
type TenantTelemetry struct {
	Slug                   string      `json:"slug"`
	ClubName               string      `json:"club_name"`
	EffectiveStatus        string      `json:"effective_status"`
	Plan                   string      `json:"plan"`
	AthletesCount          int         `json:"athletes_count"`
	DBSizeBytes            int64       `json:"db_size_bytes"`
	UploadsSizeBytes       int64       `json:"uploads_size_bytes"`
	TotalStorageBytes      int64       `json:"total_storage_bytes"`
	StorageQuotaBytes      int64       `json:"storage_quota_bytes"`
	StoragePct             int         `json:"storage_pct"`
	MonthlyEmailsSent      int         `json:"monthly_emails_sent"`
	MonthlyEmailQuota      int         `json:"monthly_email_quota"`
	EmailPct               int         `json:"email_pct"`
	MonthlyRelayRequests   int64       `json:"monthly_relay_requests"`
	MonthlyRelayQuotaReqs  int64       `json:"monthly_relay_quota_requests"`
	MonthlyRelayBytes      int64       `json:"monthly_relay_bytes"`
	MonthlyRelayQuotaBytes int64       `json:"monthly_relay_quota_bytes"`
	RelayPct               int         `json:"relay_pct"`
	BackupCount            int         `json:"backup_count"`
	LastBackupAt           string      `json:"last_backup_at,omitempty"`
	LastBackupSizeBytes    int64       `json:"last_backup_size_bytes"`
	LastBackupError        string      `json:"last_backup_error,omitempty"`
	MonthlyRevenueCents    int         `json:"monthly_revenue_cents"`
	EstimatedCostCents     int         `json:"estimated_cost_cents"`
	GrossMarginCents       int         `json:"gross_margin_cents"`
	GrossMarginPct         int         `json:"gross_margin_pct"`
	QuotaWarning           bool        `json:"quota_warning"`
	CustomQuotas           QuotaLimits `json:"custom_quotas"`
}

// TelemetrySummary aggregates Cloud-wide unit economics and backup health.
type TelemetrySummary struct {
	TotalClubs              int    `json:"total_clubs"`
	PaidClubs               int    `json:"paid_clubs"`
	TrialClubs              int    `json:"trial_clubs"`
	AtRiskClubs             int    `json:"at_risk_clubs"`
	MRRCents                int    `json:"mrr_cents"`
	TotalEstimatedCostCents int    `json:"total_estimated_cost_cents"`
	TotalGrossMarginCents   int    `json:"total_gross_margin_cents"`
	GrossMarginPct          int    `json:"gross_margin_pct"`
	AvgCostPerClubCents     int    `json:"avg_cost_per_club_cents"`
	TotalStorageBytes       int64  `json:"total_storage_bytes"`
	TotalMonthlyEmails      int    `json:"total_monthly_emails"`
	TotalMonthlyRelayBytes  int64  `json:"total_monthly_relay_bytes"`
	TotalBackupBytes        int64  `json:"total_backup_bytes"`
	BackupConfigured        bool   `json:"backup_configured"`
	BackupDriver            string `json:"backup_driver,omitempty"`
	BackupRetention         int    `json:"backup_retention"`
	BackupIntervalHours     int    `json:"backup_interval_hours"`
	LastGlobalBackupAt      string `json:"last_global_backup_at,omitempty"`
}

// TelemetryReport is returned by GET /api/cloud/admin/telemetry.
type TelemetryReport struct {
	GeneratedAt string            `json:"generated_at"`
	Month       string            `json:"month"`
	Costs       UnitCostConfig    `json:"costs"`
	Summary     TelemetrySummary  `json:"summary"`
	Tenants     []TenantTelemetry `json:"tenants"`
}

func (tm *TenantManager) collectTenantUsage(slug string, now time.Time) TenantUsageSnapshot {
	var snap TenantUsageSnapshot
	dir := tm.tenantDir(slug)
	dbPath := filepath.Join(dir, "miaasd.db")

	for _, suffix := range []string{"", "-wal", "-shm"} {
		if st, err := os.Stat(dbPath + suffix); err == nil {
			snap.DBSizeBytes += st.Size()
		}
	}

	// Measure local uploads directory if present
	uploadsDir := filepath.Join(dir, "uploads")
	_ = filepath.Walk(uploadsDir, func(_ string, info os.FileInfo, err error) error {
		if err == nil && info != nil && !info.IsDir() {
			snap.UploadsSizeBytes += info.Size()
		}
		return nil
	})

	// Query DB for attachment bytes (covers S3-backed uploads), active athletes, and monthly emails
	var conn *sql.DB
	var release func()
	tm.mu.Lock()
	if th, ok := tm.tenants[slug]; ok {
		th.inFlight++
		conn = th.conn
		release = func() {
			tm.mu.Lock()
			th.inFlight--
			tm.mu.Unlock()
		}
	}
	tm.mu.Unlock()

	if conn != nil {
		defer release()
	} else if _, err := os.Stat(dbPath); err == nil {
		if c, err := db.Open(dbPath); err == nil {
			conn = c
			defer c.Close()
		}
	}

	if conn != nil {
		var dbAttachmentsBytes int64
		_ = conn.QueryRow(`SELECT COALESCE(SUM(size_bytes), 0) FROM attachments`).Scan(&dbAttachmentsBytes)
		if dbAttachmentsBytes > snap.UploadsSizeBytes {
			snap.UploadsSizeBytes = dbAttachmentsBytes
		}
		_ = conn.QueryRow(`SELECT COUNT(*) FROM athletes WHERE status = 'active'`).Scan(&snap.AthletesCount)
		monthPrefix := now.UTC().Format("2006-01") + "%"
		_ = conn.QueryRow(`
			SELECT COUNT(*) FROM notification_logs
			WHERE channel = 'email' AND status = 'sent' AND sent_at LIKE ?
		`, monthPrefix).Scan(&snap.MonthlyEmailsSent)
	}

	snap.TotalStorageBytes = snap.DBSizeBytes + snap.UploadsSizeBytes
	return snap
}

func pctOf(used, limit int64) int {
	if limit <= 0 {
		return 0
	}
	p := int(math.Round(float64(used) * 100.0 / float64(limit)))
	if p < 0 {
		return 0
	}
	return p
}

// BuildTelemetryReport computes per-club resource usage, quota saturation, backup status, and unit economics.
func (tm *TenantManager) BuildTelemetryReport(now time.Time) TelemetryReport {
	month := now.UTC().Format("2006-01")
	pricing := tm.Stripe.PricingInfo()

	tm.mu.RLock()
	approved := make([]TenantRecord, 0, len(tm.records))
	for _, rec := range tm.records {
		if rec.IsApproved() {
			approved = append(approved, rec)
		}
	}
	costs := tm.UnitCosts
	backupConfigured := tm.BackupStore != nil
	backupDriver := tm.Backup.Driver
	backupRetention := tm.Backup.Retention
	backupIntervalHours := int(tm.Backup.Interval / time.Hour)
	lastGlobalBackup := tm.lastGlobalBackupAt
	tm.mu.RUnlock()

	activeShareCount := 0
	for _, rec := range approved {
		st := rec.EffectiveStatus(now)
		if st == "active" || st == "trial" {
			activeShareCount++
		}
	}
	if activeShareCount == 0 {
		activeShareCount = 1
	}
	baseInfraPerClub := float64(costs.BaseInfraMonthlyCents) / float64(activeShareCount)

	const bytesPerGB = 1024.0 * 1024.0 * 1024.0
	tenantsOut := make([]TenantTelemetry, 0, len(approved))
	summary := TelemetrySummary{
		TotalClubs:          len(approved),
		BackupConfigured:    backupConfigured,
		BackupDriver:        backupDriver,
		BackupRetention:     backupRetention,
		BackupIntervalHours: backupIntervalHours,
	}
	if !lastGlobalBackup.IsZero() {
		summary.LastGlobalBackupAt = lastGlobalBackup.Format(time.RFC3339)
	}

	for _, rec := range approved {
		st := rec.EffectiveStatus(now)
		lim := tm.EffectiveQuotas(rec, now)
		usage := tm.collectTenantUsage(rec.Slug, now)

		relayReqs := rec.MonthlyRelayRequests
		relayBytes := rec.MonthlyRelayBytes
		if rec.UsageMonth != month {
			relayReqs = 0
			relayBytes = 0
		}

		revCents := 0
		if st == "active" {
			summary.PaidClubs++
			if strings.Contains(rec.Plan, "year") {
				revCents = pricing.YearlyMonthlyCents
			} else {
				revCents = pricing.MonthlyCents
			}
		} else if st == "trial" {
			summary.TrialClubs++
		}

		// Variable cost components (in cents/month)
		storageGB := float64(usage.TotalStorageBytes) / bytesPerGB
		backupTotalBytes := rec.LastBackupSizeBytes * int64(rec.BackupCount)
		if backupTotalBytes == 0 && rec.LastBackupSizeBytes > 0 {
			backupTotalBytes = rec.LastBackupSizeBytes
		}
		backupGB := float64(backupTotalBytes) / bytesPerGB
		relayGB := float64(relayBytes) / bytesPerGB

		estCost := 0.0
		if st == "active" || st == "trial" {
			estCost += baseInfraPerClub
		}
		estCost += storageGB * costs.StorageCentsPerGBMonth
		estCost += backupGB * costs.BackupCentsPerGBMonth
		estCost += (float64(usage.MonthlyEmailsSent) / 1000.0) * costs.EmailCentsPer1000
		estCost += relayGB * costs.RelayCentsPerGB
		if revCents > 0 {
			stripeFee := (float64(revCents) * costs.StripeFeePercent / 100.0) + float64(costs.StripeFeeFixedCents)
			if strings.Contains(rec.Plan, "year") {
				// Yearly plan pays the fixed Stripe fee once every 12 months
				stripeFee = (float64(revCents) * costs.StripeFeePercent / 100.0) + (float64(costs.StripeFeeFixedCents) / 12.0)
			}
			estCost += stripeFee
		}
		estCostCents := int(math.Round(estCost))
		marginCents := revCents - estCostCents
		marginPct := 0
		if revCents > 0 {
			marginPct = int(math.Round(float64(marginCents) * 100.0 / float64(revCents)))
		}

		storagePct := pctOf(usage.TotalStorageBytes, lim.StorageBytes)
		emailPct := pctOf(int64(usage.MonthlyEmailsSent), int64(lim.MonthlyEmails))
		relayReqPct := pctOf(relayReqs, lim.MonthlyRelayRequests)
		relayBytePct := pctOf(relayBytes, lim.MonthlyRelayBytes)
		relayPct := relayReqPct
		if relayBytePct > relayPct {
			relayPct = relayBytePct
		}

		warn := storagePct >= 80 || emailPct >= 80 || relayPct >= 80 || (st == "active" && marginCents < 0) || rec.LastBackupError != ""
		if warn {
			summary.AtRiskClubs++
		}

		lastBackupStr := ""
		if !rec.LastBackupAt.IsZero() {
			lastBackupStr = rec.LastBackupAt.Format(time.RFC3339)
		}

		tenantsOut = append(tenantsOut, TenantTelemetry{
			Slug:                   rec.Slug,
			ClubName:               rec.ClubName,
			EffectiveStatus:        st,
			Plan:                   rec.Plan,
			AthletesCount:          usage.AthletesCount,
			DBSizeBytes:            usage.DBSizeBytes,
			UploadsSizeBytes:       usage.UploadsSizeBytes,
			TotalStorageBytes:      usage.TotalStorageBytes,
			StorageQuotaBytes:      lim.StorageBytes,
			StoragePct:             storagePct,
			MonthlyEmailsSent:      usage.MonthlyEmailsSent,
			MonthlyEmailQuota:      lim.MonthlyEmails,
			EmailPct:               emailPct,
			MonthlyRelayRequests:   relayReqs,
			MonthlyRelayQuotaReqs:  lim.MonthlyRelayRequests,
			MonthlyRelayBytes:      relayBytes,
			MonthlyRelayQuotaBytes: lim.MonthlyRelayBytes,
			RelayPct:               relayPct,
			BackupCount:            rec.BackupCount,
			LastBackupAt:           lastBackupStr,
			LastBackupSizeBytes:    rec.LastBackupSizeBytes,
			LastBackupError:        rec.LastBackupError,
			MonthlyRevenueCents:    revCents,
			EstimatedCostCents:     estCostCents,
			GrossMarginCents:       marginCents,
			GrossMarginPct:         marginPct,
			QuotaWarning:           warn,
			CustomQuotas:           rec.Quotas,
		})

		summary.MRRCents += revCents
		summary.TotalEstimatedCostCents += estCostCents
		summary.TotalStorageBytes += usage.TotalStorageBytes
		summary.TotalMonthlyEmails += usage.MonthlyEmailsSent
		summary.TotalMonthlyRelayBytes += relayBytes
		summary.TotalBackupBytes += backupTotalBytes
	}

	summary.TotalGrossMarginCents = summary.MRRCents - summary.TotalEstimatedCostCents
	if summary.MRRCents > 0 {
		summary.GrossMarginPct = int(math.Round(float64(summary.TotalGrossMarginCents) * 100.0 / float64(summary.MRRCents)))
	}
	if summary.TotalClubs > 0 {
		summary.AvgCostPerClubCents = int(math.Round(float64(summary.TotalEstimatedCostCents) / float64(summary.TotalClubs)))
	}

	sort.Slice(tenantsOut, func(i, j int) bool {
		if tenantsOut[i].QuotaWarning != tenantsOut[j].QuotaWarning {
			return tenantsOut[i].QuotaWarning
		}
		if tenantsOut[i].EstimatedCostCents != tenantsOut[j].EstimatedCostCents {
			return tenantsOut[i].EstimatedCostCents > tenantsOut[j].EstimatedCostCents
		}
		return tenantsOut[i].Slug < tenantsOut[j].Slug
	})

	return TelemetryReport{
		GeneratedAt: now.UTC().Format(time.RFC3339),
		Month:       month,
		Costs:       costs,
		Summary:     summary,
		Tenants:     tenantsOut,
	}
}
