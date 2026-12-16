package notify

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestNormalizePhoneE164(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		cc      string
		want    string
		wantErr bool
	}{
		{"italian mobile plain", "333 123 4567", "39", "+393331234567", false},
		{"italian mobile formatted", "(333) 123-4567", "", "+393331234567", false},
		{"italian 393 mobile 10 digits", "3931234567", "39", "+393931234567", false},
		{"italian already prefixed 12 digits", "393331234567", "39", "+393331234567", false},
		{"italian landline keeps leading zero", "02 12345678", "39", "+390212345678", false},
		{"explicit plus prefix", "+41 79 123 45 67", "39", "+41791234567", false},
		{"explicit 00 prefix", "0039 347 9876543", "39", "+393479876543", false},
		{"uk trunk zero stripped", "07700 900123", "44", "+447700900123", false},
		{"empty phone", "   ", "39", "", true},
		{"non-digit phone", "abc---", "39", "", true},
		{"too short", "+39123", "39", "", true},
		{"too long", "+1234567890123456", "39", "", true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NormalizePhoneE164(tc.raw, tc.cc)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q, got %q", tc.raw, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for %q: %v", tc.raw, err)
			}
			if got != tc.want {
				t.Fatalf("NormalizePhoneE164(%q, %q) = %q, want %q", tc.raw, tc.cc, got, tc.want)
			}
		})
	}
}

func TestRenderTemplateAndWaMeLinks(t *testing.T) {
	defaults := DefaultSettings("org-1")

	medMsg := RenderTemplate(defaults.WhatsAppMedicalBody, map[string]string{
		"athlete_name": "Luca Rossi",
		"club_name":    "ASD Olimpia",
		"expires_at":   "15/06/2026",
	})
	if !strings.Contains(medMsg, "Luca Rossi") || !strings.Contains(medMsg, "ASD Olimpia") || !strings.Contains(medMsg, "15/06/2026") {
		t.Fatalf("unexpected medical message: %q", medMsg)
	}

	feeMsg := RenderTemplate(defaults.WhatsAppFeeBody, map[string]string{
		"athlete_name": "Luca Rossi",
		"club_name":    "ASD Olimpia",
		"order_title":  "2ª Rata",
		"amount":       "€ 150,00",
		"due_date":     "01/02/2026",
	})
	if !strings.Contains(feeMsg, "2ª Rata") || !strings.Contains(feeMsg, "€ 150,00") {
		t.Fatalf("unexpected fee message: %q", feeMsg)
	}

	convMsg := RenderTemplate(defaults.WhatsAppConvocationBody, map[string]string{
		"athlete_name":   "Luca Rossi",
		"club_name":      "ASD Olimpia",
		"event_title":    "Partita U14",
		"event_date":     "2026-05-10 15:00",
		"event_location": "Palestra Nord",
	})
	if !strings.Contains(convMsg, "Partita U14") || !strings.Contains(convMsg, "Palestra Nord") {
		t.Fatalf("unexpected convocation message: %q", convMsg)
	}

	enrollMsg := RenderTemplate(defaults.WhatsAppEnrollmentBody, map[string]string{
		"club_name":  "ASD Olimpia",
		"form_title": "Iscrizione 2026/27",
		"enroll_url": "https://club.miaasd.org/enroll/iscrizione-2026",
	})
	if !strings.Contains(enrollMsg, "https://club.miaasd.org/enroll/iscrizione-2026") {
		t.Fatalf("unexpected enrollment message: %q", enrollMsg)
	}

	link, err := BuildWaMeURL("333 123 4567", "39", medMsg)
	if err != nil {
		t.Fatalf("BuildWaMeURL failed: %v", err)
	}
	if !strings.HasPrefix(link, "https://wa.me/393331234567?text=") {
		t.Fatalf("unexpected wa.me prefix: %s", link)
	}
	parsed, err := url.Parse(link)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	if gotText := parsed.Query().Get("text"); gotText != medMsg {
		t.Fatalf("decoded text = %q, want %q", gotText, medMsg)
	}

	shareLink := BuildWaMeShareURL(enrollMsg)
	if !strings.HasPrefix(shareLink, "https://wa.me/?text=") {
		t.Fatalf("unexpected share link: %s", shareLink)
	}

	if _, err := BuildWaMeURL("invalid", "39", "ciao"); err == nil {
		t.Fatal("expected error for invalid phone in BuildWaMeURL")
	}
}

func TestSendWhatsAppCloudAPI(t *testing.T) {
	t.Run("plain text dispatch", func(t *testing.T) {
		var gotAuth, gotPath string
		var gotPayload map[string]any
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotAuth = r.Header.Get("Authorization")
			gotPath = r.URL.Path
			_ = json.NewDecoder(r.Body).Decode(&gotPayload)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"messaging_product":"whatsapp","messages":[{"id":"wamid.123"}]}`))
		}))
		defer srv.Close()

		cfg := DefaultSettings("org-1")
		cfg.WhatsAppAPIBase = srv.URL
		cfg.WhatsAppPhoneNumberID = "10987654321"
		cfg.WhatsAppAccessToken = "EAAG_secret_token_999"

		if err := SendWhatsApp(context.Background(), cfg, "333 123 4567", "Ciao Luca", "", nil); err != nil {
			t.Fatalf("SendWhatsApp text failed: %v", err)
		}
		if gotPath != "/v21.0/10987654321/messages" {
			t.Fatalf("unexpected path: %s", gotPath)
		}
		if gotAuth != "Bearer EAAG_secret_token_999" {
			t.Fatalf("unexpected auth header: %s", gotAuth)
		}
		if gotPayload["to"] != "393331234567" || gotPayload["type"] != "text" {
			t.Fatalf("unexpected payload: %#v", gotPayload)
		}
	})

	t.Run("template dispatch", func(t *testing.T) {
		var gotPayload map[string]any
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewDecoder(r.Body).Decode(&gotPayload)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"messages":[{"id":"wamid.tpl"}]}`))
		}))
		defer srv.Close()

		cfg := DefaultSettings("org-1")
		cfg.WhatsAppAPIBase = srv.URL
		cfg.WhatsAppPhoneNumberID = "10987654321"
		cfg.WhatsAppAccessToken = "EAAG_secret_token_999"
		cfg.WhatsAppTemplateLang = "it"

		if err := SendWhatsApp(context.Background(), cfg, "+39 347 0001122", "", "promemoria_visita", []string{"Luca Rossi", "2026-06-15"}); err != nil {
			t.Fatalf("SendWhatsApp template failed: %v", err)
		}
		if gotPayload["type"] != "template" {
			t.Fatalf("expected type=template, got %#v", gotPayload)
		}
		tpl, _ := gotPayload["template"].(map[string]any)
		if tpl["name"] != "promemoria_visita" {
			t.Fatalf("unexpected template name: %#v", tpl)
		}
	})

	t.Run("meta api error handling without leaking token", func(t *testing.T) {
		secret := "EAAG_super_secret_token_xyz"
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"message":"Invalid OAuth access token.","type":"OAuthException","code":190,"error_subcode":463}}`))
		}))
		defer srv.Close()

		cfg := DefaultSettings("org-1")
		cfg.WhatsAppAPIBase = srv.URL
		cfg.WhatsAppPhoneNumberID = "10987654321"
		cfg.WhatsAppAccessToken = secret

		err := SendWhatsApp(context.Background(), cfg, "3331234567", "Test", "", nil)
		if err == nil {
			t.Fatal("expected error from Meta API 401")
		}
		if !strings.Contains(err.Error(), "190/463") || !strings.Contains(err.Error(), "Invalid OAuth access token") {
			t.Fatalf("unexpected error message: %v", err)
		}
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("error message leaked access token: %v", err)
		}
	})

	t.Run("missing credentials and invalid phone", func(t *testing.T) {
		cfg := DefaultSettings("org-1")
		if err := SendWhatsApp(context.Background(), cfg, "3331234567", "Test", "", nil); err == nil {
			t.Fatal("expected error when credentials missing")
		}
		cfg.WhatsAppPhoneNumberID = "123"
		cfg.WhatsAppAccessToken = "tok"
		if err := SendWhatsApp(context.Background(), cfg, "12", "Test", "", nil); err == nil {
			t.Fatal("expected error for invalid phone")
		}
	})
}
