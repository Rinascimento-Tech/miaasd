package bridge

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestBridgeEndToEndTunnel(t *testing.T) {
	relay := NewRelayServer("miaasd.it", func(slug, token string) bool {
		return slug == "volley" && token == "secret-pair"
	})

	tln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer tln.Close()
	go func() {
		for {
			c, err := tln.Accept()
			if err != nil {
				return
			}
			go relay.HandleTunnelConn(c)
		}
	}()

	localApp := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Local", "yes")
		_, _ = w.Write([]byte("hello-from-club:" + r.URL.Path))
	})
	client := NewClient(localApp)
	client.Configure(true, tln.Addr().String(), "volley", "secret-pair", "miaasd.it")
	defer client.Stop()

	// Wait until connected
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if client.Status().State == "connected" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if st := client.Status(); st.State != "connected" || st.PublicURL != "https://volley.miaasd.it" {
		t.Fatalf("bridge not connected: %+v", st)
	}

	req := httptest.NewRequest(http.MethodGet, "http://volley.miaasd.it/api/health", nil)
	req.Host = "volley.miaasd.it"
	rec := httptest.NewRecorder()
	relay.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "hello-from-club:/api/health" || rec.Header().Get("X-Local") != "yes" {
		t.Fatalf("unexpected tunnel response: code=%d body=%q", rec.Code, rec.Body.String())
	}
}
