package cloud

import (
	"compress/gzip"
	"context"
	"database/sql"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Rinascimento-Tech/miaasd/internal/db"
	"github.com/Rinascimento-Tech/miaasd/internal/storage"
)

const (
	DefaultBackupIntervalHours = 24
	DefaultBackupRetention     = 14
)

// BackupConfig controls automated off-site SQLite backups for Cloud tenants.
type BackupConfig struct {
	Enabled   bool
	Interval  time.Duration
	Retention int
	Driver    string // "s3", "local", or ""
}

// BackupResult reports the outcome of a single tenant backup run.
type BackupResult struct {
	Slug      string    `json:"slug"`
	Key       string    `json:"key,omitempty"`
	SizeBytes int64     `json:"size_bytes"`
	Timestamp time.Time `json:"timestamp"`
	Pruned    int       `json:"pruned"`
	Error     string    `json:"error,omitempty"`
}

func firstNonEmptyEnv(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

// BackupStoreFromEnv initializes the off-site backup store (S3-compatible or dedicated backup dir).
// Returns (cfg, nil, nil) when no backup destination is configured.
func BackupStoreFromEnv() (BackupConfig, storage.Store, error) {
	intervalHours := envPositiveInt("CLOUD_BACKUP_INTERVAL_HOURS", DefaultBackupIntervalHours)
	retention := envPositiveInt("CLOUD_BACKUP_RETENTION", DefaultBackupRetention)
	cfg := BackupConfig{
		Interval:  time.Duration(intervalHours) * time.Hour,
		Retention: retention,
	}

	if strings.EqualFold(strings.TrimSpace(os.Getenv("CLOUD_BACKUP_ENABLED")), "false") ||
		strings.TrimSpace(os.Getenv("CLOUD_BACKUP_ENABLED")) == "0" {
		return cfg, nil, nil
	}

	// 1. Preferred: dedicated S3-compatible off-site bucket (Cloudflare R2, Backblaze B2, Hetzner Object Storage, etc.)
	if bucket := firstNonEmptyEnv("CLOUD_BACKUP_S3_BUCKET", "MIAASD_BACKUP_S3_BUCKET"); bucket != "" {
		region := firstNonEmptyEnv("CLOUD_BACKUP_S3_REGION", "MIAASD_S3_REGION")
		if region == "" {
			region = "auto"
		}
		prefix := firstNonEmptyEnv("CLOUD_BACKUP_S3_PREFIX")
		if prefix == "" {
			prefix = "backups"
		}
		pathStyle := true
		if v := strings.ToLower(firstNonEmptyEnv("CLOUD_BACKUP_S3_PATH_STYLE", "MIAASD_S3_PATH_STYLE")); v == "false" || v == "0" {
			pathStyle = false
		}
		st, err := storage.NewS3(storage.S3Config{
			Endpoint:  firstNonEmptyEnv("CLOUD_BACKUP_S3_ENDPOINT", "MIAASD_S3_ENDPOINT"),
			Bucket:    bucket,
			Region:    region,
			AccessKey: firstNonEmptyEnv("CLOUD_BACKUP_S3_ACCESS_KEY", "MIAASD_S3_ACCESS_KEY"),
			SecretKey: firstNonEmptyEnv("CLOUD_BACKUP_S3_SECRET_KEY", "MIAASD_S3_SECRET_KEY"),
			Prefix:    prefix,
			PathStyle: pathStyle,
		})
		if err != nil {
			return cfg, nil, err
		}
		cfg.Enabled = true
		cfg.Driver = "s3"
		return cfg, st, nil
	}

	// 2. Fallback: local/mounted off-site backup directory (e.g. Hetzner Storage Box / NFS / Restic staging)
	if dir := firstNonEmptyEnv("CLOUD_BACKUP_DIR", "MIAASD_BACKUP_DIR"); dir != "" {
		st, err := storage.NewLocalFS(dir)
		if err != nil {
			return cfg, nil, err
		}
		cfg.Enabled = true
		cfg.Driver = "local"
		return cfg, st, nil
	}

	return cfg, nil, nil
}

// ConfigureBackup sets a custom backup store and config (useful for tests or programmatic wiring).
func (tm *TenantManager) ConfigureBackup(cfg BackupConfig, st storage.Store) {
	if cfg.Interval <= 0 {
		cfg.Interval = time.Duration(DefaultBackupIntervalHours) * time.Hour
	}
	if cfg.Retention <= 0 {
		cfg.Retention = DefaultBackupRetention
	}
	if st != nil && cfg.Driver == "" {
		cfg.Driver = st.DriverName()
	}
	tm.mu.Lock()
	tm.Backup = cfg
	tm.BackupStore = st
	tm.mu.Unlock()
}

// StartBackupScheduler runs periodic off-site SQLite backups for all approved tenants until stopCh is closed.
func (tm *TenantManager) StartBackupScheduler(stopCh <-chan struct{}) {
	tm.mu.RLock()
	enabled := tm.Backup.Enabled && tm.BackupStore != nil
	interval := tm.Backup.Interval
	tm.mu.RUnlock()
	if !enabled || interval <= 0 {
		return
	}
	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-stopCh:
				return
			case <-t.C:
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
				results := tm.BackupAllTenants(ctx)
				cancel()
				okCount, errCount := 0, 0
				for _, r := range results {
					if r.Error != "" {
						errCount++
					} else {
						okCount++
					}
				}
				log.Printf("cloud backup run completed: %d ok, %d errors", okCount, errCount)
			}
		}
	}()
}

// BackupTenant creates a consistent gzipped SQLite snapshot via VACUUM INTO, uploads it to BackupStore,
// and prunes snapshots older than Backup.Retention.
func (tm *TenantManager) BackupTenant(ctx context.Context, slug string) BackupResult {
	now := time.Now().UTC()
	res := BackupResult{Slug: slug, Timestamp: now}

	tm.mu.RLock()
	store := tm.BackupStore
	retention := tm.Backup.Retention
	tm.mu.RUnlock()

	if store == nil {
		res.Error = "backup store non configurato (imposta CLOUD_BACKUP_S3_BUCKET o CLOUD_BACKUP_DIR)"
		return res
	}
	if retention <= 0 {
		retention = DefaultBackupRetention
	}

	dbPath := filepath.Join(tm.tenantDir(slug), "miaasd.db")
	if _, err := os.Stat(dbPath); err != nil {
		res.Error = "database tenant non trovato"
		tm.recordBackupOutcome(slug, res, 0)
		return res
	}

	tmpDir, err := os.MkdirTemp("", "miaasd-cloud-backup-*")
	if err != nil {
		res.Error = fmt.Sprintf("errore temp dir: %v", err)
		tm.recordBackupOutcome(slug, res, 0)
		return res
	}
	defer os.RemoveAll(tmpDir)

	snapPath := filepath.Join(tmpDir, "miaasd.db")
	if err := tm.snapshotTenantDB(slug, dbPath, snapPath); err != nil {
		res.Error = fmt.Sprintf("errore snapshot SQLite: %v", err)
		tm.recordBackupOutcome(slug, res, 0)
		return res
	}

	gzPath := filepath.Join(tmpDir, "miaasd.db.gz")
	if err := gzipFile(snapPath, gzPath); err != nil {
		res.Error = fmt.Sprintf("errore compressione backup: %v", err)
		tm.recordBackupOutcome(slug, res, 0)
		return res
	}

	gzFile, err := os.Open(gzPath)
	if err != nil {
		res.Error = fmt.Sprintf("errore lettura archivio compresso: %v", err)
		tm.recordBackupOutcome(slug, res, 0)
		return res
	}
	defer gzFile.Close()

	key := fmt.Sprintf("%s/%s.db.gz", slug, now.Format("20060102-150405.000Z"))
	written, err := store.Put(ctx, key, gzFile, "application/gzip")
	if err != nil {
		res.Error = fmt.Sprintf("errore upload backup: %v", err)
		tm.recordBackupOutcome(slug, res, 0)
		return res
	}
	res.Key = key
	res.SizeBytes = written

	// Retention pruning: keep the newest `retention` snapshots for this tenant.
	keys, listErr := store.List(ctx, slug+"/")
	backupCount := 1
	if listErr == nil {
		sort.Strings(keys)
		backupCount = len(keys)
		if len(keys) > retention {
			toDelete := keys[:len(keys)-retention]
			for _, oldKey := range toDelete {
				if err := store.Delete(ctx, oldKey); err == nil {
					res.Pruned++
					backupCount--
				}
			}
		}
	}

	tm.recordBackupOutcome(slug, res, backupCount)
	return res
}

func (tm *TenantManager) snapshotTenantDB(slug, dbPath, snapPath string) error {
	// Reuse the live tenant connection if currently open; otherwise open temporarily without keeping it resident.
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
	} else {
		var err error
		conn, err = db.Open(dbPath)
		if err != nil {
			return err
		}
		defer conn.Close()
	}

	escaped := strings.ReplaceAll(snapPath, "'", "''")
	_, err := conn.Exec(fmt.Sprintf("VACUUM INTO '%s'", escaped))
	return err
}

func gzipFile(srcPath, dstPath string) error {
	src, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer src.Close()

	dst, err := os.Create(dstPath)
	if err != nil {
		return err
	}
	gw := gzip.NewWriter(dst)
	if _, err := io.Copy(gw, src); err != nil {
		_ = gw.Close()
		_ = dst.Close()
		return err
	}
	if err := gw.Close(); err != nil {
		_ = dst.Close()
		return err
	}
	return dst.Close()
}

func (tm *TenantManager) recordBackupOutcome(slug string, res BackupResult, backupCount int) {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	rec, ok := tm.records[slug]
	if !ok {
		return
	}
	if res.Error != "" {
		rec.LastBackupError = res.Error
	} else {
		rec.LastBackupAt = res.Timestamp
		rec.LastBackupSizeBytes = res.SizeBytes
		rec.LastBackupKey = res.Key
		rec.LastBackupError = ""
		if backupCount > 0 {
			rec.BackupCount = backupCount
		}
		tm.lastGlobalBackupAt = res.Timestamp
	}
	tm.records[slug] = rec
	_ = tm.saveRecordsLocked()
}

// BackupAllTenants runs off-site backups for every approved tenant that has a SQLite DB on disk.
func (tm *TenantManager) BackupAllTenants(ctx context.Context) []BackupResult {
	tm.mu.RLock()
	slugs := make([]string, 0, len(tm.records))
	for slug, rec := range tm.records {
		if !rec.IsApproved() {
			continue
		}
		if _, err := os.Stat(filepath.Join(tm.tenantDir(slug), "miaasd.db")); err == nil {
			slugs = append(slugs, slug)
		}
	}
	tm.mu.RUnlock()

	sort.Strings(slugs)
	results := make([]BackupResult, 0, len(slugs))
	for _, slug := range slugs {
		if ctx.Err() != nil {
			break
		}
		results = append(results, tm.BackupTenant(ctx, slug))
	}
	return results
}

// ListTenantBackups lists the stored off-site snapshot keys for a tenant (newest first).
func (tm *TenantManager) ListTenantBackups(ctx context.Context, slug string) ([]string, error) {
	tm.mu.RLock()
	store := tm.BackupStore
	tm.mu.RUnlock()
	if store == nil {
		return []string{}, nil
	}
	keys, err := store.List(ctx, slug+"/")
	if err != nil {
		return nil, err
	}
	sort.Sort(sort.Reverse(sort.StringSlice(keys)))
	return keys, nil
}
