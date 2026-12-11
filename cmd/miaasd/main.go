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
	"syscall"
	"time"

	"github.com/baldarn/miaasd/internal/api"
	"github.com/baldarn/miaasd/internal/db"
	"github.com/baldarn/miaasd/internal/notify"
	"github.com/baldarn/miaasd/internal/storage"
	"github.com/baldarn/miaasd/internal/web"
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
	addr := flag.String("addr", envOr("MIAASD_ADDR", "127.0.0.1:8080"), "HTTP listen address")
	dbPath := flag.String("db", defaultDBPath(), "Path to SQLite database file")
	openFlag := flag.Bool("open", os.Getenv("MIAASD_OPEN_BROWSER") != "false", "Open browser automatically on startup")
	flag.Parse()

	conn, err := db.Open(*dbPath)
	if err != nil {
		log.Fatalf("database init failed: %v", err)
	}
	defer conn.Close()

	defaultUploadsDir := filepath.Join(filepath.Dir(*dbPath), "uploads")
	storeCfg := storage.ConfigFromEnv(defaultUploadsDir)
	store, err := storage.New(storeCfg)
	if err != nil {
		log.Fatalf("storage init failed: %v", err)
	}

	srv := api.NewServer(conn, *dbPath, store)
	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           srv.Routes(web.Handler()),
		ReadHeaderTimeout: 10 * time.Second,
	}

	displayURL := fmt.Sprintf("http://%s", *addr)
	if (*addr)[0] == ':' {
		displayURL = "http://127.0.0.1" + *addr
	}

	log.Printf("MiaASD avviato su %s (database: %s, storage: %s)", displayURL, *dbPath, store.DriverName())
	if *openFlag {
		go func() {
			time.Sleep(400 * time.Millisecond)
			openBrowser(displayURL)
		}()
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	notify.StartScheduler(ctx, conn)

	go func() {
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("http server error: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("Arresto MiaASD in corso...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutdownCtx)
}
