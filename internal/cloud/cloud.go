package cloud

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/baldarn/miaasd/internal/api"
	"github.com/baldarn/miaasd/internal/db"
	"github.com/baldarn/miaasd/internal/storage"
)

var validSlugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,38}[a-z0-9]$`)

// TenantManager routes <slug>.<baseDomain> requests to isolated per-club SQLite databases (MIAASD_MODE=cloud).
type TenantManager struct {
	BaseDir    string
	BaseDomain string
	SPAHandler http.Handler
	AdminToken string

	mu      sync.RWMutex
	tenants map[string]*tenantHandle
}

type tenantHandle struct {
	conn    *sql.DB
	handler http.Handler
}

func NewTenantManager(baseDir, baseDomain, adminToken string, spaHandler http.Handler) (*TenantManager, error) {
	if err := os.MkdirAll(filepath.Join(baseDir, "tenants"), 0o755); err != nil {
		return nil, err
	}
	return &TenantManager{
		BaseDir:    baseDir,
		BaseDomain: strings.ToLower(strings.TrimSpace(baseDomain)),
		SPAHandler: spaHandler,
		AdminToken: adminToken,
		tenants:    map[string]*tenantHandle{},
	}, nil
}

func (tm *TenantManager) tenantDir(slug string) string {
	return filepath.Join(tm.BaseDir, "tenants", slug)
}

func (tm *TenantManager) getOrOpen(slug string) (*tenantHandle, error) {
	if !validSlugRe.MatchString(slug) {
		return nil, fmt.Errorf("invalid tenant slug %q", slug)
	}
	tm.mu.RLock()
	if h, ok := tm.tenants[slug]; ok {
		tm.mu.RUnlock()
		return h, nil
	}
	tm.mu.RUnlock()

	tm.mu.Lock()
	defer tm.mu.Unlock()
	if h, ok := tm.tenants[slug]; ok {
		return h, nil
	}

	dir := tm.tenantDir(slug)
	dbPath := filepath.Join(dir, "miaasd.db")
	conn, err := db.Open(dbPath)
	if err != nil {
		return nil, err
	}
	cfg := storage.ConfigFromEnv(filepath.Join(dir, "uploads"))
	if cfg.Driver == "s3" {
		cfg.S3Prefix = strings.Trim(cfg.S3Prefix+"/"+slug, "/")
	}
	st, err := storage.New(cfg)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	srv := api.NewServer(conn, dbPath, st)
	th := &tenantHandle{
		conn:    conn,
		handler: srv.Routes(tm.SPAHandler),
	}
	tm.tenants[slug] = th
	return th, nil
}

// ImportBackup replaces a tenant's SQLite database (and optional uploads/) from a local .db or .zip backup.
func (tm *TenantManager) ImportBackup(slug string, filename string, data []byte) error {
	if !validSlugRe.MatchString(slug) {
		return fmt.Errorf("slug non valido")
	}
	dir := tm.tenantDir(slug)
	if err := os.MkdirAll(filepath.Join(dir, "uploads"), 0o755); err != nil {
		return err
	}

	// Close existing handle if loaded
	tm.mu.Lock()
	if old, ok := tm.tenants[slug]; ok {
		_ = old.conn.Close()
		delete(tm.tenants, slug)
	}
	tm.mu.Unlock()

	dbPath := filepath.Join(dir, "miaasd.db")
	sqliteMagic := []byte("SQLite format 3\x00")

	if strings.HasSuffix(strings.ToLower(filename), ".zip") || (len(data) >= 4 && data[0] == 'P' && data[1] == 'K') {
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return fmt.Errorf("archivio ZIP non valido: %w", err)
		}
		foundDB := false
		for _, f := range zr.File {
			if f.FileInfo().IsDir() {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				continue
			}
			b, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				continue
			}
			if f.Name == "miaasd.db" || strings.HasSuffix(f.Name, ".db") {
				if !bytes.HasPrefix(b, sqliteMagic) {
					return fmt.Errorf("file DB nello ZIP non è un database SQLite valido")
				}
				if err := os.WriteFile(dbPath, b, 0o644); err != nil {
					return err
				}
				foundDB = true
			} else if strings.HasPrefix(f.Name, "uploads/") {
				rel := strings.TrimPrefix(f.Name, "uploads/")
				clean := filepath.Clean(rel)
				if strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
					continue
				}
				dst := filepath.Join(dir, "uploads", clean)
				_ = os.MkdirAll(filepath.Dir(dst), 0o755)
				_ = os.WriteFile(dst, b, 0o644)
			}
		}
		if !foundDB {
			return fmt.Errorf("nessun file miaasd.db trovato nello ZIP")
		}
	} else {
		if !bytes.HasPrefix(data, sqliteMagic) {
			return fmt.Errorf("il file caricato non è un database SQLite valido")
		}
		if err := os.WriteFile(dbPath, data, 0o644); err != nil {
			return err
		}
	}

	// Re-open to apply any schema migrations
	_, err := tm.getOrOpen(slug)
	return err
}

func (tm *TenantManager) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Control plane endpoints for multi-tenant provisioning & 1-click Local -> Cloud migration
	if strings.HasPrefix(r.URL.Path, "/api/cloud/") {
		tm.handleControlPlane(w, r)
		return
	}

	host := strings.ToLower(r.Host)
	if idx := strings.Index(host, ":"); idx != -1 {
		host = host[:idx]
	}
	slug := ""
	if tm.BaseDomain != "" && strings.HasSuffix(host, "."+tm.BaseDomain) {
		slug = strings.TrimSuffix(host, "."+tm.BaseDomain)
	} else if s := r.Header.Get("X-MiaASD-Tenant"); s != "" {
		slug = strings.ToLower(strings.TrimSpace(s))
	}

	if slug == "" {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"mode":   "cloud",
			"status": "ok",
			"domain": tm.BaseDomain,
		})
		return
	}

	th, err := tm.getOrOpen(slug)
	if err != nil {
		http.Error(w, "Tenant non valido o non disponibile", http.StatusNotFound)
		return
	}
	th.handler.ServeHTTP(w, r)
}

func (tm *TenantManager) handleControlPlane(w http.ResponseWriter, r *http.Request) {
	if tm.AdminToken != "" && r.Header.Get("Authorization") != "Bearer "+tm.AdminToken {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")

	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/api/cloud/tenants":
		var req struct {
			Slug string `json:"slug"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"error":"invalid json"}`, http.StatusBadRequest)
			return
		}
		slug := strings.ToLower(strings.TrimSpace(req.Slug))
		if _, err := tm.getOrOpen(slug); err != nil {
			http.Error(w, fmt.Sprintf(`{"error":%q}`, err.Error()), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"slug": slug,
			"url":  fmt.Sprintf("https://%s.%s", slug, tm.BaseDomain),
		})

	case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/cloud/tenants/") && strings.HasSuffix(r.URL.Path, "/import-backup"):
		slug := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/cloud/tenants/"), "/import-backup")
		if err := r.ParseMultipartForm(64 << 20); err != nil {
			http.Error(w, `{"error":"invalid multipart upload"}`, http.StatusBadRequest)
			return
		}
		f, hdr, err := r.FormFile("file")
		if err != nil {
			http.Error(w, `{"error":"file field required"}`, http.StatusBadRequest)
			return
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, 64<<20))
		if err != nil {
			http.Error(w, `{"error":"read failed"}`, http.StatusBadRequest)
			return
		}
		if err := tm.ImportBackup(slug, hdr.Filename, data); err != nil {
			http.Error(w, fmt.Sprintf(`{"error":%q}`, err.Error()), http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{
			"status": "migrated",
			"slug":   slug,
			"url":    fmt.Sprintf("https://%s.%s", slug, tm.BaseDomain),
		})

	case r.Method == http.MethodPost && r.URL.Path == "/api/cloud/billing/checkout":
		var req struct {
			Slug string `json:"slug"`
			Plan string `json:"plan"` // bridge | cloud
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"slug":           req.Slug,
			"plan":           req.Plan,
			"stripe_enabled": os.Getenv("STRIPE_SECRET_KEY") != "",
			"checkout_url":   fmt.Sprintf("https://%s/billing/checkout?slug=%s&plan=%s", tm.BaseDomain, req.Slug, req.Plan),
		})

	case r.Method == http.MethodPost && r.URL.Path == "/api/cloud/billing/webhook":
		_ = json.NewEncoder(w).Encode(map[string]string{"received": "true"})

	default:
		http.NotFound(w, r)
	}
}
