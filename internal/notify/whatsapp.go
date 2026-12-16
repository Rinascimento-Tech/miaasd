package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"
)

const (
	DefaultWhatsAppAPIBase     = "https://graph.facebook.com"
	DefaultWhatsAppAPIVersion  = "v21.0"
	DefaultWhatsAppCountryCode = "39"
	DefaultWhatsAppLang        = "it"
)

// RenderTemplate substitutes {{key}} placeholders in tpl with values from vars.
func RenderTemplate(tpl string, vars map[string]string) string {
	out := tpl
	for k, v := range vars {
		out = strings.ReplaceAll(out, "{{"+k+"}}", v)
	}
	return out
}

// NormalizePhoneE164 normalizes a raw phone number into E.164 format (e.g. "+393331234567").
// If the number does not include an international prefix ("+" or "00"), defaultCountryCode
// (defaults to "39" for Italy) is prepended.
func NormalizePhoneE164(raw, defaultCountryCode string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New("numero di telefono mancante")
	}

	cc := digitsOnly(defaultCountryCode)
	if cc == "" {
		cc = DefaultWhatsAppCountryCode
	}

	hasPlus := strings.HasPrefix(s, "+")
	digits := digitsOnly(s)
	if digits == "" {
		return "", errors.New("numero di telefono non valido")
	}

	switch {
	case hasPlus:
		// Already has explicit international prefix.
	case strings.HasPrefix(digits, "00") && len(digits) > 4:
		digits = digits[2:]
	case len(digits) >= 11 && strings.HasPrefix(digits, cc):
		// Already includes the country code without "+" (e.g. 393331234567).
		// Note: Italian 10-digit mobile numbers starting with 393 (len 10) are NOT stripped here.
	default:
		// National number: strip a single trunk leading zero for non-Italian country codes.
		// Italian landlines retain their leading 0 in E.164 (e.g. +390212345678).
		if cc != "39" && strings.HasPrefix(digits, "0") {
			digits = strings.TrimPrefix(digits, "0")
		}
		digits = cc + digits
	}

	if len(digits) < 7 || len(digits) > 15 {
		return "", fmt.Errorf("numero di telefono non valido (%d cifre)", len(digits))
	}
	return "+" + digits, nil
}

func digitsOnly(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// BuildWaMeURL constructs a 1-tap https://wa.me/<e164_digits>?text=<encoded> deep link.
func BuildWaMeURL(phone, defaultCountryCode, message string) (string, error) {
	e164, err := NormalizePhoneE164(phone, defaultCountryCode)
	if err != nil {
		return "", err
	}
	digits := strings.TrimPrefix(e164, "+")
	if strings.TrimSpace(message) == "" {
		return "https://wa.me/" + digits, nil
	}
	return "https://wa.me/" + digits + "?text=" + url.QueryEscape(message), nil
}

// BuildWaMeShareURL constructs a phone-less WhatsApp share link (opens contact picker with prefilled text).
func BuildWaMeShareURL(message string) string {
	if strings.TrimSpace(message) == "" {
		return "https://wa.me/"
	}
	return "https://wa.me/?text=" + url.QueryEscape(message)
}

// MaskSecretHint returns a non-sensitive hint for a stored secret (e.g. "EAAG…9f2a").
func MaskSecretHint(secret string) string {
	s := strings.TrimSpace(secret)
	if s == "" {
		return ""
	}
	if len(s) <= 8 {
		return "••••"
	}
	return s[:4] + "…" + s[len(s)-4:]
}

// SendWhatsApp dispatches a WhatsApp message via the club's Meta WhatsApp Business Cloud API credentials.
// If templateName is non-empty, a Meta pre-approved template message is sent with templateParams as body parameters;
// otherwise a plain text message with bodyText is sent.
func SendWhatsApp(ctx context.Context, cfg Settings, toPhone, bodyText, templateName string, templateParams []string) error {
	phoneNumberID := strings.TrimSpace(cfg.WhatsAppPhoneNumberID)
	accessToken := strings.TrimSpace(cfg.WhatsAppAccessToken)
	if phoneNumberID == "" || accessToken == "" {
		return errors.New("credenziali Meta WhatsApp Business Cloud API non configurate")
	}

	e164, err := NormalizePhoneE164(toPhone, cfg.WhatsAppDefaultCountryCode)
	if err != nil {
		return err
	}
	recipient := strings.TrimPrefix(e164, "+")

	apiBase := strings.TrimRight(strings.TrimSpace(cfg.WhatsAppAPIBase), "/")
	if apiBase == "" {
		apiBase = DefaultWhatsAppAPIBase
	}
	apiVersion := strings.TrimSpace(cfg.WhatsAppAPIVersion)
	if apiVersion == "" {
		apiVersion = DefaultWhatsAppAPIVersion
	}
	lang := strings.TrimSpace(cfg.WhatsAppTemplateLang)
	if lang == "" {
		lang = DefaultWhatsAppLang
	}

	var payload map[string]any
	tplName := strings.TrimSpace(templateName)
	if tplName != "" {
		params := make([]map[string]string, 0, len(templateParams))
		for _, p := range templateParams {
			params = append(params, map[string]string{
				"type": "text",
				"text": p,
			})
		}
		tplObj := map[string]any{
			"name": tplName,
			"language": map[string]string{
				"code": lang,
			},
		}
		if len(params) > 0 {
			tplObj["components"] = []map[string]any{
				{
					"type":       "body",
					"parameters": params,
				},
			}
		}
		payload = map[string]any{
			"messaging_product": "whatsapp",
			"recipient_type":    "individual",
			"to":                recipient,
			"type":              "template",
			"template":          tplObj,
		}
	} else {
		if strings.TrimSpace(bodyText) == "" {
			return errors.New("testo messaggio WhatsApp vuoto")
		}
		payload = map[string]any{
			"messaging_product": "whatsapp",
			"recipient_type":    "individual",
			"to":                recipient,
			"type":              "text",
			"text": map[string]any{
				"preview_url": true,
				"body":        bodyText,
			},
		}
	}

	rawBody, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	endpoint := fmt.Sprintf("%s/%s/%s/messages", apiBase, url.PathEscape(apiVersion), url.PathEscape(phoneNumberID))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(rawBody))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+accessToken)

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("errore rete WhatsApp Cloud API: %w", err)
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var metaErr struct {
			Error struct {
				Message      string `json:"message"`
				Type         string `json:"type"`
				Code         int    `json:"code"`
				ErrorSubcode int    `json:"error_subcode"`
			} `json:"error"`
		}
		if json.Unmarshal(respBytes, &metaErr) == nil && metaErr.Error.Message != "" {
			if metaErr.Error.ErrorSubcode != 0 {
				return fmt.Errorf("WhatsApp Cloud API HTTP %d (code %d/%d): %s", resp.StatusCode, metaErr.Error.Code, metaErr.Error.ErrorSubcode, metaErr.Error.Message)
			}
			return fmt.Errorf("WhatsApp Cloud API HTTP %d (code %d): %s", resp.StatusCode, metaErr.Error.Code, metaErr.Error.Message)
		}
		msg := strings.TrimSpace(string(respBytes))
		if msg == "" {
			msg = http.StatusText(resp.StatusCode)
		}
		return fmt.Errorf("WhatsApp Cloud API HTTP %d: %s", resp.StatusCode, msg)
	}
	return nil
}
