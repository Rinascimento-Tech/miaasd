package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/Rinascimento-Tech/miaasd/internal/api"
	"github.com/Rinascimento-Tech/miaasd/internal/bridge"
	"github.com/Rinascimento-Tech/miaasd/internal/cloud"
	"github.com/Rinascimento-Tech/miaasd/internal/db"
	"github.com/Rinascimento-Tech/miaasd/internal/desktop"
	"github.com/Rinascimento-Tech/miaasd/internal/notify"
	"github.com/Rinascimento-Tech/miaasd/internal/storage"
	"github.com/Rinascimento-Tech/miaasd/internal/web"
)

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func defaultDBPath() string {
	if v := os.Getenv("MIAASD_DB"); v != "" {
		return v
	}
	exe, err := os.Executable()
	if err == nil {
		dir := filepath.Dir(exe)
		return filepath.Join(dir, "data", "miaasd.db")
	}
	return filepath.Join("data", "miaasd.db")
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

func main() {
	mode := flag.String("mode", envOr("MIAASD_MODE", "local"), "Run mode: local (single club) or cloud (multi-tenant)")
	addr := flag.String("addr", envOr("MIAASD_ADDR", "127.0.0.1:8080"), "HTTP listen address")
	dbPath := flag.String("db", defaultDBPath(), "Path to SQLite database file (or base data dir in cloud mode)")
	cloudDomain := flag.String("cloud-domain", envOr("MIAASD_CLOUD_DOMAIN", "miaasd.org"), "Base domain for cloud multi-tenant mode")
	cloudToken := flag.String("cloud-token", os.Getenv("MIAASD_CLOUD_ADMIN_TOKEN"), "Admin bearer token for cloud provisioning API")
	openFlag := flag.Bool("open", os.Getenv("MIAASD_OPEN_BROWSER") != "false", "Open browser automatically on startup")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Managed Cloud multi-tenant mode (#18)
	if strings.ToLower(*mode) == "cloud" {
		baseDir := filepath.Dir(*dbPath)
		tm, err := cloud.NewTenantManager(baseDir, *cloudDomain, *cloudToken, web.Handler())
		if err != nil {
			log.Fatalf("cloud manager init failed: %v", err)
		}
		defer tm.Close()
		tm.StartEvictor(ctx.Done(), 5*time.Minute, 30*time.Minute)
		tm.StartBackupScheduler(ctx.Done())
		httpServer := &http.Server{
			Addr:              *addr,
			Handler:           tm,
			ReadHeaderTimeout: 10 * time.Second,
		}
		log.Printf("MiaASD Cloud multi-tenant avviato su %s (domain: *.%s, dir: %s)", *addr, *cloudDomain, baseDir)
		go func() {
			if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				log.Fatalf("http server error: %v", err)
			}
		}()
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutdownCtx)
		return
	}

	// Self-hosted local mode with single-instance lock & port fallback (#1)
	dataDir := filepath.Dir(*dbPath)
	if existingURL, running := desktop.CheckExistingInstance(dataDir); running {
		log.Printf("MiaASD è già in esecuzione su %s — apertura browser...", existingURL)
		if *openFlag {
			openBrowser(existingURL)
		}
		return
	}

	conn, err := db.Open(*dbPath)
	if err != nil {
		log.Fatalf("database init failed: %v", err)
	}
	defer conn.Close()

	defaultUploadsDir := filepath.Join(dataDir, "uploads")
	storeCfg := storage.ConfigFromEnv(defaultUploadsDir)
	store, err := storage.New(storeCfg)
	if err != nil {
		log.Fatalf("storage init failed: %v", err)
	}

	srv := api.NewServer(conn, *dbPath, store)
	handler := srv.Routes(web.Handler())

	// Built-in HTTPS reverse tunnel bridge client (#2)
	bridgeClient := bridge.NewClient(handler)
	srv.Bridge = bridgeClient
	var bEn int
	var bRelay, bSlug, bTok, bDom string
	if err := conn.QueryRow(`SELECT bridge_enabled, bridge_relay_addr, bridge_slug, bridge_token, bridge_domain FROM organizations LIMIT 1`).
		Scan(&bEn, &bRelay, &bSlug, &bTok, &bDom); err == nil && bEn == 1 {
		bridgeClient.Configure(true, bRelay, bSlug, bTok, bDom)
	}
	defer bridgeClient.Stop()

	ln, actualAddr, err := desktop.ListenWithFallback(*addr)
	if err != nil {
		log.Fatalf("listen failed: %v", err)
	}
	displayURL := fmt.Sprintf("http://%s", actualAddr)
	if strings.HasPrefix(actualAddr, ":") {
		displayURL = "http://127.0.0.1" + actualAddr
	}

	lock, _ := desktop.AcquireInstanceLock(dataDir, displayURL)
	defer lock.Release()

	httpServer := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	log.Printf("MiaASD avviato su %s (database: %s, storage: %s)", displayURL, *dbPath, store.DriverName())
	if *openFlag {
		go func() {
			time.Sleep(400 * time.Millisecond)
			openBrowser(displayURL)
		}()
	}

	notify.StartScheduler(ctx, conn)

	go func() {
		if err := httpServer.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Fatalf("http server error: %v", err)
		}
	}()

	// On Windows this runs the native Win32 system tray; on Linux/macOS it waits for ctx.Done()
	desktop.RunTray(ctx, desktop.TrayConfig{
		AppURL:  displayURL,
		DataDir: dataDir,
		BridgeState: func() string {
			return bridgeClient.Status().State
		},
		OnOpen: func() { openBrowser(displayURL) },
		OnQuit: stop,
	})

	log.Println("Arresto MiaASD in corso...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutdownCtx)
}
