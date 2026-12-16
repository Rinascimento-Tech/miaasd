package bridge

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func TestBridgeUpgradeTrialAndWebhook(t *testing.T) {
	st, err := NewAccountStore(filepath.Join(t.TempDir(), "accounts.json"))
	if err != nil {
		t.Fatalf("NewAccountStore: %v", err)
	}
	relay := NewRelayServer(RelayConfig{
		BaseDomain:    "relay.miaasd.org",
		WebhookSecret: "whsec-test",
	}, st)
	ts := httptest.NewServer(relay)
	defer ts.Close()

	// 1. Self-service 30-day trial creation (no credit card)
	resp, err := http.Post(ts.URL+"/api/v1/trials", "application/json", bytes.NewBufferString(`{"slug":"volley-mi"}`))
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("create trial failed: err=%v status=%v", err, resp)
	}
	var tr struct {
		Slug      string `json:"slug"`
		Token     string `json:"token"`
		PublicURL string `json:"public_url"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&tr)
	resp.Body.Close()
	if tr.Slug != "volley-mi" || tr.Token == "" || tr.PublicURL != "https://volley-mi.relay.miaasd.org" {
		t.Fatalf("unexpected trial: %+v", tr)
	}

	// 2. Connect embedded bridge client over HTTP/1.1 Upgrade (same port as HTTPS 443)
	localApp := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Local", "yes")
		_, _ = w.Write([]byte("hello-club:" + r.URL.Path))
	})
	client := NewClient(localApp)
	client.Configure(true, ts.URL, tr.Slug, tr.Token, "relay.miaasd.org")
	defer client.Stop()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if client.Status().State == "connected" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if client.Status().State != "connected" {
		t.Fatalf("bridge failed to connect: %+v", client.Status())
	}

	// 3. Proxy request through <slug>.relay.miaasd.org
	req := httptest.NewRequest(http.MethodGet, "http://volley-mi.relay.miaasd.org/api/health", nil)
	req.Host = "volley-mi.relay.miaasd.org"
	rec := httptest.NewRecorder()
	relay.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "hello-club:/api/health" {
		t.Fatalf("proxy failed: code=%d body=%q", rec.Code, rec.Body.String())
	}

	// 3b. Proxy request with encoded space must NOT panic client
	reqSpace := httptest.NewRequest(http.MethodGet, "http://volley-mi.relay.miaasd.org/api/foo%20bar", nil)
	reqSpace.Host = "volley-mi.relay.miaasd.org"
	recSpace := httptest.NewRecorder()
	relay.ServeHTTP(recSpace, reqSpace)
	if recSpace.Code != http.StatusOK || recSpace.Body.String() != "hello-club:/api/foo bar" {
		t.Fatalf("proxy encoded space failed: code=%d body=%q", recSpace.Code, recSpace.Body.String())
	}

	// 4. HMAC-signed billing webhook activates paid period
	whBody := []byte(`{"slug":"volley-mi","action":"activate","days":365}`)
	mac := hmac.New(sha256.New, []byte("whsec-test"))
	mac.Write(whBody)
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	whReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/webhooks/billing", bytes.NewReader(whBody))
	whReq.Header.Set("X-Relay-Signature", sig)
	whResp, err := http.DefaultClient.Do(whReq)
	if err != nil || whResp.StatusCode != http.StatusOK {
		t.Fatalf("billing webhook failed: err=%v status=%v", err, whResp)
	}
	whResp.Body.Close()

	// Verify /api/v1/status reports active + connected
	stReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/status", nil)
	stReq.Header.Set("Authorization", "Bearer "+tr.Token)
	stResp, _ := http.DefaultClient.Do(stReq)
	var stBody struct {
		Status    string `json:"status"`
		Connected bool   `json:"connected"`
	}
	_ = json.NewDecoder(stResp.Body).Decode(&stBody)
	stResp.Body.Close()
	if stBody.Status != "active" || !stBody.Connected {
		t.Fatalf("expected active+connected, got %+v", stBody)
	}
}

func TestBridgeRelayMonthlyQuotas(t *testing.T) {
	st, err := NewAccountStore(filepath.Join(t.TempDir(), "accounts.json"))
	if err != nil {
		t.Fatalf("NewAccountStore: %v", err)
	}
	curTime := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	st.nowFunc = func() time.Time { return curTime }

	relay := NewRelayServer(RelayConfig{
		BaseDomain:             "relay.miaasd.org",
		DefaultMonthlyRequests: 2,
		DefaultMonthlyBytes:    1024 * 1024,
	}, st)
	ts := httptest.NewServer(relay)
	defer ts.Close()

	acc, tok, err := st.CreateTrial("quota-relay")
	if err != nil {
		t.Fatalf("CreateTrial: %v", err)
	}

	localApp := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	client := NewClient(localApp)
	client.Configure(true, ts.URL, acc.Slug, tok, "relay.miaasd.org")
	defer client.Stop()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if client.Status().State == "connected" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if client.Status().State != "connected" {
		t.Fatalf("bridge failed to connect")
	}

	doProxy := func() int {
		req := httptest.NewRequest(http.MethodGet, "http://quota-relay.relay.miaasd.org/ping", nil)
		req.Host = "quota-relay.relay.miaasd.org"
		rec := httptest.NewRecorder()
		relay.ServeHTTP(rec, req)
		return rec.Code
	}

	if code := doProxy(); code != http.StatusOK {
		t.Fatalf("req 1 expected 200, got %d", code)
	}
	if code := doProxy(); code != http.StatusOK {
		t.Fatalf("req 2 expected 200, got %d", code)
	}
	if code := doProxy(); code != http.StatusTooManyRequests {
		t.Fatalf("req 3 over quota expected 429, got %d", code)
	}

	// Next month rollover (within 30-day trial) resets usage counters
	curTime = time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	if code := doProxy(); code != http.StatusOK {
		t.Fatalf("req after month rollover expected 200, got %d", code)
	}
}
