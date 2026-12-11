package storage

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Store abstracts binary attachment storage across local filesystem and S3-compatible object stores.
type Store interface {
	Put(ctx context.Context, key string, r io.Reader, contentType string) (int64, error)
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
	List(ctx context.Context, prefix string) ([]string, error)
	DriverName() string
}

// Config configures which storage driver is instantiated.
type Config struct {
	Driver      string // "local" (default) or "s3"
	LocalDir    string
	S3Endpoint  string
	S3Bucket    string
	S3Region    string
	S3AccessKey string
	S3SecretKey string
	S3Prefix    string
	S3PathStyle bool
}

// New constructs a Store from Config.
func New(cfg Config) (Store, error) {
	driver := strings.ToLower(strings.TrimSpace(cfg.Driver))
	if driver == "" || driver == "local" {
		if cfg.LocalDir == "" {
			cfg.LocalDir = filepath.Join("data", "uploads")
		}
		return NewLocalFS(cfg.LocalDir)
	}
	if driver == "s3" {
		return NewS3(S3Config{
			Endpoint:  cfg.S3Endpoint,
			Bucket:    cfg.S3Bucket,
			Region:    cfg.S3Region,
			AccessKey: cfg.S3AccessKey,
			SecretKey: cfg.S3SecretKey,
			Prefix:    cfg.S3Prefix,
			PathStyle: cfg.S3PathStyle,
		})
	}
	return nil, fmt.Errorf("unsupported storage driver: %q", cfg.Driver)
}

// ConfigFromEnv builds a Config using environment variables and a default uploads directory.
func ConfigFromEnv(defaultLocalDir string) Config {
	driver := os.Getenv("MIAASD_STORAGE_DRIVER")
	if driver == "" {
		driver = "local"
	}
	localDir := os.Getenv("MIAASD_UPLOADS_DIR")
	if localDir == "" {
		localDir = defaultLocalDir
	}
	region := os.Getenv("MIAASD_S3_REGION")
	if region == "" {
		region = "auto"
	}
	pathStyle := true
	if v := strings.ToLower(strings.TrimSpace(os.Getenv("MIAASD_S3_PATH_STYLE"))); v == "false" || v == "0" {
		pathStyle = false
	}
	return Config{
		Driver:      driver,
		LocalDir:    localDir,
		S3Endpoint:  os.Getenv("MIAASD_S3_ENDPOINT"),
		S3Bucket:    os.Getenv("MIAASD_S3_BUCKET"),
		S3Region:    region,
		S3AccessKey: os.Getenv("MIAASD_S3_ACCESS_KEY"),
		S3SecretKey: os.Getenv("MIAASD_S3_SECRET_KEY"),
		S3Prefix:    os.Getenv("MIAASD_S3_PREFIX"),
		S3PathStyle: pathStyle,
	}
}

func cleanKey(key string) (string, error) {
	key = strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(key), "\\", "/"), "/")
	if key == "" {
		return "", fmt.Errorf("empty storage key")
	}
	for _, seg := range strings.Split(key, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", fmt.Errorf("invalid storage key %q", key)
		}
	}
	return key, nil
}
