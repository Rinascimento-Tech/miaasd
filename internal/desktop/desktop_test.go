package desktop

import (
	"net"
	"testing"
)

func TestListenWithFallback(t *testing.T) {
	// Occupy a port first
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer busy.Close()

	ln, addr, err := ListenWithFallback(busy.Addr().String())
	if err != nil {
		t.Fatalf("ListenWithFallback: %v", err)
	}
	defer ln.Close()
	if addr == busy.Addr().String() {
		t.Fatalf("expected fallback to a different port, got %s", addr)
	}
}
