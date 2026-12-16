package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/Rinascimento-Tech/miaasd/internal/bridge"
)

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	listen := flag.String("listen", envOr("RELAY_LISTEN", ":8443"), "HTTP listen address (behind Caddy HTTPS)")
	baseDomain := flag.String("domain", envOr("RELAY_BASE_DOMAIN", "relay.miaasd.org"), "Base domain for <slug>.<domain> routing")
	dataFile := flag.String("data", envOr("RELAY_DATA_FILE", "/var/lib/miaasd-relay/accounts.json"), "Path to accounts.json")
	checkoutBase := flag.String("checkout", envOr("RELAY_CHECKOUT_BASE", "https://miaasd.org/billing/checkout?plan=bridge&slug="), "Checkout URL prefix")
	webhookSecret := flag.String("webhook-secret", os.Getenv("RELAY_WEBHOOK_SECRET"), "HMAC-SHA256 secret for billing webhooks")
	flag.Parse()

	st, err := bridge.NewAccountStore(*dataFile)
	if err != nil {
		log.Fatalf("relay store init failed: %v", err)
	}
	relay := bridge.NewRelayServer(bridge.RelayConfig{
		BaseDomain:    *baseDomain,
		CheckoutBase:  *checkoutBase,
		WebhookSecret: *webhookSecret,
	}, st)

	srv := &http.Server{
		Addr:              *listen,
		Handler:           relay,
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("miaasd-relay listening on %s (domain: *.%s, store: %s)", *listen, *baseDomain, *dataFile)
	log.Fatal(srv.ListenAndServe())
}
