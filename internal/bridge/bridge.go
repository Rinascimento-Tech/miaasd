package bridge

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"
)

// TunnelFrame is a newline-delimited JSON frame exchanged between miaasd-relay and a MiaASD bridge client.
type TunnelFrame struct {
	Type    string              `json:"type"` // auth | auth_ok | auth_err | req | res | ping | pong
	ID      string              `json:"id,omitempty"`
	Slug    string              `json:"slug,omitempty"`
	Token   string              `json:"token,omitempty"`
	Error   string              `json:"error,omitempty"`
	Method  string              `json:"method,omitempty"`
	Path    string              `json:"path,omitempty"`
	Headers map[string][]string `json:"headers,omitempty"`
	Status  int                 `json:"status,omitempty"`
	BodyB64 string              `json:"body_b64,omitempty"`
}

// ClientStatus reports live bridge connection state to the UI and Windows system tray.
type ClientStatus struct {
	Enabled   bool   `json:"enabled"`
	State     string `json:"state"` // disconnected | connecting | connected | error
	PublicURL string `json:"public_url"`
	RelayAddr string `json:"relay_addr"`
	Slug      string `json:"slug"`
	LastError string `json:"last_error"`
}

// Client maintains a persistent outbound reverse tunnel from a self-hosted MiaASD instance to miaasd-relay.
type Client struct {
	mu      sync.RWMutex
	status  ClientStatus
	cancel  context.CancelFunc
	handler http.Handler
}

func NewClient(handler http.Handler) *Client {
	return &Client{
		handler: handler,
		status:  ClientStatus{State: "disconnected"},
	}
}

func (c *Client) SetHandler(h http.Handler) {
	c.mu.Lock()
	c.handler = h
	c.mu.Unlock()
}

func (c *Client) Status() ClientStatus {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.status
}

func (c *Client) Configure(enabled bool, relayAddr, slug, token, publicDomain string) {
	c.mu.Lock()
	if c.cancel != nil {
		c.cancel()
		c.cancel = nil
	}
	relayAddr = strings.TrimSpace(relayAddr)
	slug = strings.ToLower(strings.TrimSpace(slug))
	if publicDomain == "" {
		publicDomain = "miaasd.it"
	}
	pubURL := ""
	if slug != "" {
		pubURL = fmt.Sprintf("https://%s.%s", slug, publicDomain)
	}
	c.status = ClientStatus{
		Enabled:   enabled,
		State:     "disconnected",
		PublicURL: pubURL,
		RelayAddr: relayAddr,
		Slug:      slug,
	}
	if !enabled || relayAddr == "" || slug == "" || token == "" {
		c.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	c.status.State = "connecting"
	c.mu.Unlock()

	go c.loop(ctx, relayAddr, slug, token)
}

func (c *Client) Stop() {
	c.mu.Lock()
	if c.cancel != nil {
		c.cancel()
		c.cancel = nil
	}
	c.status.State = "disconnected"
	c.mu.Unlock()
}

func (c *Client) loop(ctx context.Context, relayAddr, slug, token string) {
	backoff := time.Second
	for {
		if ctx.Err() != nil {
			return
		}
		err := c.connectOnce(ctx, relayAddr, slug, token)
		if ctx.Err() != nil {
			return
		}
		c.mu.Lock()
		c.status.State = "error"
		if err != nil {
			c.status.LastError = err.Error()
		}
		c.mu.Unlock()

		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		if backoff < 30*time.Second {
			backoff *= 2
		}
	}
}

func (c *Client) connectOnce(ctx context.Context, relayAddr, slug, token string) error {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", relayAddr)
	if err != nil {
		return err
	}
	defer conn.Close()

	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()

	enc := json.NewEncoder(conn)
	if err := enc.Encode(TunnelFrame{Type: "auth", Slug: slug, Token: token}); err != nil {
		return err
	}

	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 64*1024), 16*1024*1024)
	if !sc.Scan() {
		return fmt.Errorf("relay closed before auth reply")
	}
	var authReply TunnelFrame
	if err := json.Unmarshal(sc.Bytes(), &authReply); err != nil {
		return err
	}
	if authReply.Type != "auth_ok" {
		return fmt.Errorf("relay auth rejected: %s", authReply.Error)
	}

	c.mu.Lock()
	c.status.State = "connected"
	c.status.LastError = ""
	c.mu.Unlock()

	var writeMu sync.Mutex
	for sc.Scan() {
		var frame TunnelFrame
		if err := json.Unmarshal(sc.Bytes(), &frame); err != nil {
			continue
		}
		if frame.Type == "ping" {
			writeMu.Lock()
			_ = enc.Encode(TunnelFrame{Type: "pong"})
			writeMu.Unlock()
			continue
		}
		if frame.Type != "req" {
			continue
		}

		c.mu.RLock()
		h := c.handler
		c.mu.RUnlock()
		if h == nil {
			continue
		}

		bodyBytes, _ := base64.StdEncoding.DecodeString(frame.BodyB64)
		req := httptest.NewRequest(frame.Method, frame.Path, bytes.NewReader(bodyBytes))
		for k, vals := range frame.Headers {
			for _, v := range vals {
				req.Header.Add(k, v)
			}
		}
		req.Header.Set("X-Forwarded-Proto", "https")

		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		resp := rec.Result()
		respBody, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		writeMu.Lock()
		err := enc.Encode(TunnelFrame{
			Type:    "res",
			ID:      frame.ID,
			Status:  resp.StatusCode,
			Headers: resp.Header,
			BodyB64: base64.StdEncoding.EncodeToString(respBody),
		})
		writeMu.Unlock()
		if err != nil {
			return err
		}
	}
	return sc.Err()
}

// RelayServer routes incoming HTTPS/HTTP requests for <slug>.<domain> over registered client tunnels.
type RelayServer struct {
	BaseDomain string
	AuthCheck  func(slug, token string) bool

	mu      sync.RWMutex
	tunnels map[string]*relayPeer
}

type relayPeer struct {
	conn    net.Conn
	enc     *json.Encoder
	writeMu sync.Mutex
	pending map[string]chan TunnelFrame
	pendMu  sync.Mutex
}

func NewRelayServer(baseDomain string, authCheck func(slug, token string) bool) *RelayServer {
	return &RelayServer{
		BaseDomain: strings.ToLower(strings.TrimSpace(baseDomain)),
		AuthCheck:  authCheck,
		tunnels:    map[string]*relayPeer{},
	}
}

// HandleTunnelConn serves one persistent outbound connection from a MiaASD client.
func (r *RelayServer) HandleTunnelConn(conn net.Conn) {
	defer conn.Close()
	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 64*1024), 16*1024*1024)
	enc := json.NewEncoder(conn)

	if !sc.Scan() {
		return
	}
	var authFrame TunnelFrame
	if err := json.Unmarshal(sc.Bytes(), &authFrame); err != nil || authFrame.Type != "auth" {
		_ = enc.Encode(TunnelFrame{Type: "auth_err", Error: "invalid auth frame"})
		return
	}
	slug := strings.ToLower(strings.TrimSpace(authFrame.Slug))
	if slug == "" || (r.AuthCheck != nil && !r.AuthCheck(slug, authFrame.Token)) {
		_ = enc.Encode(TunnelFrame{Type: "auth_err", Error: "unauthorized"})
		return
	}
	_ = enc.Encode(TunnelFrame{Type: "auth_ok"})

	peer := &relayPeer{
		conn:    conn,
		enc:     enc,
		pending: map[string]chan TunnelFrame{},
	}
	r.mu.Lock()
	r.tunnels[slug] = peer
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		if r.tunnels[slug] == peer {
			delete(r.tunnels, slug)
		}
		r.mu.Unlock()
	}()

	for sc.Scan() {
		var frame TunnelFrame
		if err := json.Unmarshal(sc.Bytes(), &frame); err != nil {
			continue
		}
		if frame.Type == "res" && frame.ID != "" {
			peer.pendMu.Lock()
			ch, ok := peer.pending[frame.ID]
			if ok {
				delete(peer.pending, frame.ID)
			}
			peer.pendMu.Unlock()
			if ok {
				ch <- frame
			}
		}
	}
}

func (r *RelayServer) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	host := strings.ToLower(req.Host)
	if idx := strings.Index(host, ":"); idx != -1 {
		host = host[:idx]
	}
	slug := ""
	if r.BaseDomain != "" && strings.HasSuffix(host, "."+r.BaseDomain) {
		slug = strings.TrimSuffix(host, "."+r.BaseDomain)
	} else if s := req.Header.Get("X-MiaASD-Slug"); s != "" {
		slug = strings.ToLower(strings.TrimSpace(s))
	}
	if slug == "" {
		http.Error(w, "MiaASD Relay online — specify a club subdomain", http.StatusOK)
		return
	}

	r.mu.RLock()
	peer, ok := r.tunnels[slug]
	r.mu.RUnlock()
	if !ok {
		http.Error(w, "Club bridge offline", http.StatusBadGateway)
		return
	}

	body, _ := io.ReadAll(io.LimitReader(req.Body, 12<<20))
	reqID := fmt.Sprintf("%d", time.Now().UnixNano())
	ch := make(chan TunnelFrame, 1)

	peer.pendMu.Lock()
	peer.pending[reqID] = ch
	peer.pendMu.Unlock()

	peer.writeMu.Lock()
	err := peer.enc.Encode(TunnelFrame{
		Type:    "req",
		ID:      reqID,
		Method:  req.Method,
		Path:    req.URL.RequestURI(),
		Headers: req.Header,
		BodyB64: base64.StdEncoding.EncodeToString(body),
	})
	peer.writeMu.Unlock()
	if err != nil {
		http.Error(w, "Tunnel write error", http.StatusBadGateway)
		return
	}

	select {
	case res := <-ch:
		for k, vals := range res.Headers {
			for _, v := range vals {
				w.Header().Add(k, v)
			}
		}
		if res.Status == 0 {
			res.Status = http.StatusOK
		}
		w.WriteHeader(res.Status)
		respBody, _ := base64.StdEncoding.DecodeString(res.BodyB64)
		_, _ = w.Write(respBody)
	case <-time.After(25 * time.Second):
		peer.pendMu.Lock()
		delete(peer.pending, reqID)
		peer.pendMu.Unlock()
		http.Error(w, "Tunnel timeout", http.StatusGatewayTimeout)
	}
}
