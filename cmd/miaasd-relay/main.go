package main

import (
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/baldarn/miaasd/internal/bridge"
)

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	httpAddr := flag.String("http", envOr("MIAASD_RELAY_HTTP", ":8080"), "Public HTTP/HTTPS listen address")
	tunnelAddr := flag.String("tunnel", envOr("MIAASD_RELAY_TUNNEL", ":9443"), "TCP listen address for club bridge clients")
	baseDomain := flag.String("domain", envOr("MIAASD_RELAY_DOMAIN", "miaasd.it"), "Base domain for <club>.<domain> routing")
	sharedToken := flag.String("token", os.Getenv("MIAASD_RELAY_TOKEN"), "Optional shared pairing token (empty = accept any non-empty token)")
	tlsCert := flag.String("tls-cert", os.Getenv("MIAASD_RELAY_TLS_CERT"), "Optional TLS certificate PEM path")
	tlsKey := flag.String("tls-key", os.Getenv("MIAASD_RELAY_TLS_KEY"), "Optional TLS private key PEM path")
	flag.Parse()

	relay := bridge.NewRelayServer(*baseDomain, func(slug, tok string) bool {
		if strings.TrimSpace(slug) == "" || strings.TrimSpace(tok) == "" {
			return false
		}
		if *sharedToken != "" {
			return tok == *sharedToken
		}
		return true
	})

	tln, err := net.Listen("tcp", *tunnelAddr)
	if err != nil {
		log.Fatalf("tunnel listen failed: %v", err)
	}
	go func() {
		log.Printf("miaasd-relay tunnel listener ready on %s", *tunnelAddr)
		for {
			conn, err := tln.Accept()
			if err != nil {
				continue
			}
			go relay.HandleTunnelConn(conn)
		}
	}()

	srv := &http.Server{
		Addr:              *httpAddr,
		Handler:           relay,
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("miaasd-relay HTTP router ready on %s (domain: *.%s)", *httpAddr, *baseDomain)
	if *tlsCert != "" && *tlsKey != "" {
		log.Fatal(srv.ListenAndServeTLS(*tlsCert, *tlsKey))
	}
	log.Fatal(srv.ListenAndServe())
}
