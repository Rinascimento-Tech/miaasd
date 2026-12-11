package desktop

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ListenWithFallback binds preferredAddr, falling back to sequential ports (8081..8099) or an OS-assigned port if busy.
func ListenWithFallback(preferredAddr string) (net.Listener, string, error) {
	if ln, err := net.Listen("tcp", preferredAddr); err == nil {
		return ln, ln.Addr().String(), nil
	}
	host, portStr, err := net.SplitHostPort(preferredAddr)
	if err != nil {
		host = "127.0.0.1"
		portStr = "8080"
	}
	basePort, err := strconv.Atoi(portStr)
	if err != nil {
		basePort = 8080
	}
	for p := basePort + 1; p <= basePort+20; p++ {
		addr := net.JoinHostPort(host, strconv.Itoa(p))
		if ln, err := net.Listen("tcp", addr); err == nil {
			return ln, ln.Addr().String(), nil
		}
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(host, "0"))
	if err != nil {
		return nil, "", err
	}
	return ln, ln.Addr().String(), nil
}

// InstanceLock prevents duplicate local MiaASD processes on the same data directory.
type InstanceLock struct {
	lockPath string
}

// CheckExistingInstance returns the running URL if another MiaASD instance is already serving this data dir.
func CheckExistingInstance(dataDir string) (string, bool) {
	lockPath := filepath.Join(dataDir, ".miaasd.url")
	b, err := os.ReadFile(lockPath)
	if err != nil {
		return "", false
	}
	u := strings.TrimSpace(string(b))
	if u == "" {
		return "", false
	}
	client := &http.Client{Timeout: 600 * time.Millisecond}
	resp, err := client.Get(strings.TrimRight(u, "/") + "/api/health")
	if err != nil {
		return "", false
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		return u, true
	}
	return "", false
}

// AcquireInstanceLock writes the active local URL so subsequent launches open the browser instead of failing.
func AcquireInstanceLock(dataDir, activeURL string) (*InstanceLock, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	lockPath := filepath.Join(dataDir, ".miaasd.url")
	if err := os.WriteFile(lockPath, []byte(activeURL+"\n"), 0o644); err != nil {
		return nil, fmt.Errorf("write instance lock: %w", err)
	}
	return &InstanceLock{lockPath: lockPath}, nil
}

func (l *InstanceLock) Release() {
	if l != nil && l.lockPath != "" {
		_ = os.Remove(l.lockPath)
	}
}
