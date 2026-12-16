package notify

import (
	"bytes"
	"context"
	"crypto/tls"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

type Settings struct {
	OrgID                      string `json:"org_id"`
	Enabled                    bool   `json:"enabled"`
	Provider                   string `json:"provider"` // smtp | relay
	SMTPHost                   string `json:"smtp_host"`
	SMTPPort                   int    `json:"smtp_port"`
	SMTPUser                   string `json:"smtp_user"`
	SMTPPassword               string `json:"smtp_password"`
	FromName                   string `json:"from_name"`
	FromEmail                  string `json:"from_email"`
	RelayURL                   string `json:"relay_url"`
	RelayToken                 string `json:"relay_token"`
	MedicalLeadDays            string `json:"medical_lead_days"`
	FeeOverdueDays             string `json:"fee_overdue_days"`
	MedicalSubject             string `json:"medical_subject"`
	MedicalBody                string `json:"medical_body"`
	FeeSubject                 string `json:"fee_subject"`
	FeeBody                    string `json:"fee_body"`
	WhatsAppEnabled            bool   `json:"whatsapp_enabled"`
	WhatsAppDefaultCountryCode string `json:"whatsapp_default_country_code"`
	WhatsAppPhoneNumberID      string `json:"whatsapp_phone_number_id"`
	WhatsAppAccessToken        string `json:"whatsapp_access_token"`
	HasWhatsAppAccessToken     bool   `json:"has_whatsapp_access_token"`
	WhatsAppAccessTokenHint    string `json:"whatsapp_access_token_hint"`
	WhatsAppAPIVersion         string `json:"whatsapp_api_version"`
	WhatsAppTemplateLang       string `json:"whatsapp_template_lang"`
	WhatsAppMedicalTemplate    string `json:"whatsapp_medical_template_name"`
	WhatsAppFeeTemplate        string `json:"whatsapp_fee_template_name"`
	WhatsAppMedicalBody        string `json:"whatsapp_medical_body"`
	WhatsAppFeeBody            string `json:"whatsapp_fee_body"`
	WhatsAppConvocationBody    string `json:"whatsapp_convocation_body"`
	WhatsAppEnrollmentBody     string `json:"whatsapp_enrollment_body"`
	WhatsAppAPIBase            string `json:"-"`
}

func DefaultSettings(orgID string) Settings {
	return Settings{
		OrgID:                      orgID,
		Enabled:                    false,
		Provider:                   "smtp",
		SMTPPort:                   587,
		MedicalLeadDays:            "30,15,7,0",
		FeeOverdueDays:             "1,7,15",
		MedicalSubject:             "Promemoria scadenza certificato medico — {{club_name}}",
		MedicalBody:                "Gentile {{athlete_name}}, ti ricordiamo che il certificato medico sportivo scade il {{expires_at}}. Ti preghiamo di consegnare il rinnovo in segreteria.",
		FeeSubject:                 "Promemoria quota in scadenza — {{club_name}}",
		FeeBody:                    "Gentile {{athlete_name}}, risulta ancora aperta la quota \"{{order_title}}\" di {{amount}} (scadenza {{due_date}}).",
		WhatsAppEnabled:            false,
		WhatsAppDefaultCountryCode: DefaultWhatsAppCountryCode,
		WhatsAppAPIVersion:         DefaultWhatsAppAPIVersion,
		WhatsAppTemplateLang:       DefaultWhatsAppLang,
		WhatsAppMedicalBody:        "Ciao {{athlete_name}}, ti ricordiamo da {{club_name}} che il certificato medico sportivo scade il {{expires_at}}. Ti preghiamo di consegnare il rinnovo in segreteria.",
		WhatsAppFeeBody:            "Ciao {{athlete_name}}, da {{club_name}} ti ricordiamo la quota \"{{order_title}}\" di {{amount}} (scadenza {{due_date}}). Per informazioni scrivici pure qui!",
		WhatsAppConvocationBody:    "Ciao {{athlete_name}}, sei convocato per \"{{event_title}}\" il {{event_date}} presso {{event_location}} ({{club_name}}). Conferma la tua presenza!",
		WhatsAppEnrollmentBody:     "Ciao! Ecco il link per completare l'iscrizione a {{club_name}} ({{form_title}}): {{enroll_url}}",
	}
}

func LoadSettings(db *sql.DB, orgID string) Settings {
	defaults := DefaultSettings(orgID)
	s := defaults
	var en, waEn int
	err := db.QueryRow(`
		SELECT enabled, provider, smtp_host, smtp_port, smtp_user, smtp_password,
		       from_name, from_email, relay_url, relay_token,
		       medical_lead_days, fee_overdue_days, medical_subject, medical_body, fee_subject, fee_body,
		       whatsapp_enabled, whatsapp_default_country_code, whatsapp_phone_number_id, whatsapp_access_token,
		       whatsapp_api_version, whatsapp_template_lang, whatsapp_medical_template_name, whatsapp_fee_template_name,
		       whatsapp_medical_body, whatsapp_fee_body, whatsapp_convocation_body, whatsapp_enrollment_body
		FROM notification_settings WHERE org_id = ?
	`, orgID).Scan(
		&en, &s.Provider, &s.SMTPHost, &s.SMTPPort, &s.SMTPUser, &s.SMTPPassword,
		&s.FromName, &s.FromEmail, &s.RelayURL, &s.RelayToken,
		&s.MedicalLeadDays, &s.FeeOverdueDays, &s.MedicalSubject, &s.MedicalBody, &s.FeeSubject, &s.FeeBody,
		&waEn, &s.WhatsAppDefaultCountryCode, &s.WhatsAppPhoneNumberID, &s.WhatsAppAccessToken,
		&s.WhatsAppAPIVersion, &s.WhatsAppTemplateLang, &s.WhatsAppMedicalTemplate, &s.WhatsAppFeeTemplate,
		&s.WhatsAppMedicalBody, &s.WhatsAppFeeBody, &s.WhatsAppConvocationBody, &s.WhatsAppEnrollmentBody,
	)
	if err == nil {
		s.Enabled = en == 1
		s.WhatsAppEnabled = waEn == 1
	}
	if strings.TrimSpace(s.WhatsAppDefaultCountryCode) == "" {
		s.WhatsAppDefaultCountryCode = defaults.WhatsAppDefaultCountryCode
	}
	if strings.TrimSpace(s.WhatsAppAPIVersion) == "" {
		s.WhatsAppAPIVersion = defaults.WhatsAppAPIVersion
	}
	if strings.TrimSpace(s.WhatsAppTemplateLang) == "" {
		s.WhatsAppTemplateLang = defaults.WhatsAppTemplateLang
	}
	if strings.TrimSpace(s.WhatsAppMedicalBody) == "" {
		s.WhatsAppMedicalBody = defaults.WhatsAppMedicalBody
	}
	if strings.TrimSpace(s.WhatsAppFeeBody) == "" {
		s.WhatsAppFeeBody = defaults.WhatsAppFeeBody
	}
	if strings.TrimSpace(s.WhatsAppConvocationBody) == "" {
		s.WhatsAppConvocationBody = defaults.WhatsAppConvocationBody
	}
	if strings.TrimSpace(s.WhatsAppEnrollmentBody) == "" {
		s.WhatsAppEnrollmentBody = defaults.WhatsAppEnrollmentBody
	}
	s.HasWhatsAppAccessToken = strings.TrimSpace(s.WhatsAppAccessToken) != ""
	s.WhatsAppAccessTokenHint = MaskSecretHint(s.WhatsAppAccessToken)
	return s
}

// Send delivers an email via club SMTP or managed HTTP relay.
func Send(ctx context.Context, cfg Settings, to, subject, body string) error {
	to = strings.TrimSpace(to)
	if to == "" {
		return fmt.Errorf("destinatario vuoto")
	}
	if cfg.Provider == "relay" {
		if strings.TrimSpace(cfg.RelayURL) == "" {
			return fmt.Errorf("URL bridge relay email non configurato")
		}
		payload, _ := json.Marshal(map[string]string{
			"from_name":  cfg.FromName,
			"from_email": cfg.FromEmail,
			"to":         to,
			"subject":    subject,
			"body":       body,
		})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(cfg.RelayURL, "/")+"/api/mail/send", bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		if cfg.RelayToken != "" {
			req.Header.Set("Authorization", "Bearer "+cfg.RelayToken)
		}
		client := &http.Client{Timeout: 15 * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
			return fmt.Errorf("relay HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
		}
		return nil
	}

	if strings.TrimSpace(cfg.SMTPHost) == "" {
		return fmt.Errorf("server SMTP non configurato")
	}
	port := cfg.SMTPPort
	if port <= 0 {
		port = 587
	}
	sanitizeHeader := func(s string) string {
		s = strings.ReplaceAll(s, "\r", " ")
		s = strings.ReplaceAll(s, "\n", " ")
		return strings.TrimSpace(s)
	}
	from := sanitizeHeader(cfg.FromEmail)
	if from == "" {
		from = sanitizeHeader(cfg.SMTPUser)
	}
	to = sanitizeHeader(to)
	subject = sanitizeHeader(subject)
	fromHeader := from
	if cleanName := sanitizeHeader(cfg.FromName); cleanName != "" {
		fromHeader = fmt.Sprintf("%s <%s>", cleanName, from)
	}
	msg := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s\r\n",
		fromHeader, to, subject, body)

	addr := net.JoinHostPort(cfg.SMTPHost, strconv.Itoa(port))
	var auth smtp.Auth
	if cfg.SMTPUser != "" {
		auth = smtp.PlainAuth("", cfg.SMTPUser, cfg.SMTPPassword, cfg.SMTPHost)
	}

	if port == 465 {
		conn, err := tls.Dial("tcp", addr, &tls.Config{ServerName: cfg.SMTPHost, MinVersion: tls.VersionTLS12})
		if err != nil {
			return err
		}
		c, err := smtp.NewClient(conn, cfg.SMTPHost)
		if err != nil {
			_ = conn.Close()
			return err
		}
		defer c.Close()
		if auth != nil {
			if err := c.Auth(auth); err != nil {
				return err
			}
		}
		if err := c.Mail(from); err != nil {
			return err
		}
		if err := c.Rcpt(to); err != nil {
			return err
		}
		w, err := c.Data()
		if err != nil {
			return err
		}
		if _, err := w.Write([]byte(msg)); err != nil {
			return err
		}
		return w.Close()
	}

	return smtp.SendMail(addr, auth, from, []string{to}, []byte(msg))
}

func renderTemplate(tpl string, vars map[string]string) string {
	return RenderTemplate(tpl, vars)
}

func parseIntCSV(s string) []int {
	var out []int
	for _, p := range strings.Split(s, ",") {
		if v, err := strconv.Atoi(strings.TrimSpace(p)); err == nil {
			out = append(out, v)
		}
	}
	return out
}

type RunReport struct {
	MedicalChecked int `json:"medical_checked"`
	FeeChecked     int `json:"fee_checked"`
	Sent           int `json:"sent"`
	Failed         int `json:"failed"`
	DryRun         int `json:"dry_run"`
	QuotaBlocked   int `json:"quota_blocked"`
	WhatsAppSent   int `json:"whatsapp_sent"`
	WhatsAppFailed int `json:"whatsapp_failed"`
	WhatsAppDryRun int `json:"whatsapp_dry_run"`
}

type RunOptions struct {
	DryRun          bool
	WhatsAppAPIBase string
	BeforeSendEmail func() error
}

// RunDailyCheck evaluates expiring medical certificates and overdue fee orders for one organization.
func RunDailyCheck(ctx context.Context, db *sql.DB, orgID string, dryRun bool) (RunReport, error) {
	return RunDailyCheckWithOptions(ctx, db, orgID, RunOptions{DryRun: dryRun})
}

// RunDailyCheckWithOptions evaluates expiring medical certificates and overdue fee orders with optional overrides.
func RunDailyCheckWithOptions(ctx context.Context, db *sql.DB, orgID string, opts RunOptions) (RunReport, error) {
	var rep RunReport
	cfg := LoadSettings(db, orgID)
	if opts.WhatsAppAPIBase != "" {
		cfg.WhatsAppAPIBase = opts.WhatsAppAPIBase
	}
	var clubName string
	_ = db.QueryRow(`SELECT name FROM organizations WHERE id = ?`, orgID).Scan(&clubName)

	runEmail := cfg.Enabled || !cfg.WhatsAppEnabled
	runWhatsApp := cfg.WhatsAppEnabled

	today := time.Now().UTC().Truncate(24 * time.Hour)
	nowStr := time.Now().UTC().Format(time.RFC3339)

	// 1. Medical certificates check
	leadDays := parseIntCSV(cfg.MedicalLeadDays)
	type medCandidate struct {
		certID, athleteID, name, email, phone, expiresAt string
	}
	var meds []medCandidate
	mRows, err := db.Query(`
		SELECT m.id, a.id, a.first_name || ' ' || a.last_name,
		       CASE WHEN a.guardian_email != '' THEN a.guardian_email ELSE a.email END,
		       CASE WHEN a.guardian_phone != '' THEN a.guardian_phone ELSE a.phone END,
		       m.expires_at
		FROM athletes a
		JOIN medical_certificates m ON m.id = (
			SELECT m2.id FROM medical_certificates m2 WHERE m2.athlete_id = a.id ORDER BY m2.expires_at DESC, m2.created_at DESC LIMIT 1
		)
		WHERE a.org_id = ? AND a.status = 'active'
	`, orgID)
	if err == nil {
		for mRows.Next() {
			var mc medCandidate
			if err := mRows.Scan(&mc.certID, &mc.athleteID, &mc.name, &mc.email, &mc.phone, &mc.expiresAt); err == nil {
				meds = append(meds, mc)
			}
		}
		mRows.Close()
	}

	for _, mc := range meds {
		rep.MedicalChecked++
		expDate, err := time.Parse("2006-01-02", mc.expiresAt)
		if err != nil {
			continue
		}
		daysLeft := int(expDate.Sub(today).Hours() / 24)
		matchedThreshold := -9999
		for _, ld := range leadDays {
			if daysLeft <= ld && (matchedThreshold == -9999 || ld < matchedThreshold) {
				matchedThreshold = ld
			}
		}
		if matchedThreshold == -9999 {
			continue
		}
		vars := map[string]string{
			"club_name":    clubName,
			"athlete_name": mc.name,
			"expires_at":   mc.expiresAt,
		}

		// Email medical reminder
		if runEmail && strings.TrimSpace(mc.email) != "" {
			dedupKey := fmt.Sprintf("med:%s:%d", mc.certID, matchedThreshold)
			var already int
			_ = db.QueryRow(`SELECT COUNT(*) FROM notification_logs WHERE org_id = ? AND dedup_key = ? AND status = 'sent'`, orgID, dedupKey).Scan(&already)
			if already == 0 {
				subj := renderTemplate(cfg.MedicalSubject, vars)
				body := renderTemplate(cfg.MedicalBody, vars)
				status := "dry_run"
				errMsg := ""
				if !opts.DryRun {
					if opts.BeforeSendEmail != nil {
						if qErr := opts.BeforeSendEmail(); qErr != nil {
							status = "quota_exceeded"
							errMsg = qErr.Error()
							rep.QuotaBlocked++
						}
					}
					if status != "quota_exceeded" {
						if err := Send(ctx, cfg, mc.email, subj, body); err != nil {
							status = "failed"
							errMsg = err.Error()
							rep.Failed++
						} else {
							status = "sent"
							rep.Sent++
						}
					}
				} else {
					rep.DryRun++
				}
				_, _ = db.Exec(`
					INSERT INTO notification_logs (id, org_id, channel, kind, target_id, dedup_key, recipient_email, subject, status, error_msg, sent_at)
					VALUES (?, ?, 'email', 'medical_reminder', ?, ?, ?, ?, ?, ?, ?)
				`, uuid.NewString(), orgID, mc.athleteID, dedupKey, mc.email, subj, status, errMsg, nowStr)
			}
		}

		// WhatsApp Business Cloud API medical reminder
		if runWhatsApp && strings.TrimSpace(mc.phone) != "" {
			dedupKey := fmt.Sprintf("wa:med:%s:%d", mc.certID, matchedThreshold)
			var already int
			_ = db.QueryRow(`SELECT COUNT(*) FROM notification_logs WHERE org_id = ? AND dedup_key = ? AND status = 'sent'`, orgID, dedupKey).Scan(&already)
			if already == 0 {
				body := renderTemplate(cfg.WhatsAppMedicalBody, vars)
				status := "dry_run"
				errMsg := ""
				recipientLog := mc.phone
				if e164, normErr := NormalizePhoneE164(mc.phone, cfg.WhatsAppDefaultCountryCode); normErr == nil {
					recipientLog = e164
				}
				if !opts.DryRun {
					if err := SendWhatsApp(ctx, cfg, mc.phone, body, cfg.WhatsAppMedicalTemplate, []string{mc.name, mc.expiresAt, clubName}); err != nil {
						status = "failed"
						errMsg = err.Error()
						rep.Failed++
						rep.WhatsAppFailed++
					} else {
						status = "sent"
						rep.Sent++
						rep.WhatsAppSent++
					}
				} else {
					rep.DryRun++
					rep.WhatsAppDryRun++
				}
				_, _ = db.Exec(`
					INSERT INTO notification_logs (id, org_id, channel, kind, target_id, dedup_key, recipient_email, subject, status, error_msg, sent_at)
					VALUES (?, ?, 'whatsapp', 'medical_reminder', ?, ?, ?, ?, ?, ?, ?)
				`, uuid.NewString(), orgID, mc.athleteID, dedupKey, recipientLog, "WhatsApp · Visita medica", status, errMsg, nowStr)
			}
		}
	}

	// 2. Overdue fee installments check
	overdueDays := parseIntCSV(cfg.FeeOverdueDays)
	type feeCandidate struct {
		orderID, athleteName, email, phone, title, dueDate string
		remainingCents                                     int64
	}
	var fees []feeCandidate
	fRows, err := db.Query(`
		SELECT o.id, a.first_name || ' ' || a.last_name,
		       CASE WHEN a.guardian_email != '' THEN a.guardian_email ELSE a.email END,
		       CASE WHEN a.guardian_phone != '' THEN a.guardian_phone ELSE a.phone END,
		       o.title, o.due_date,
		       o.amount_cents - COALESCE((SELECT SUM(t.amount_cents) FROM transactions t WHERE t.order_id = o.id), 0)
		FROM orders o
		JOIN athletes a ON a.id = o.athlete_id
		WHERE o.org_id = ? AND o.due_date != '' AND a.status = 'active'
	`, orgID)
	if err == nil {
		for fRows.Next() {
			var fc feeCandidate
			if err := fRows.Scan(&fc.orderID, &fc.athleteName, &fc.email, &fc.phone, &fc.title, &fc.dueDate, &fc.remainingCents); err == nil {
				if fc.remainingCents > 0 {
					fees = append(fees, fc)
				}
			}
		}
		fRows.Close()
	}

	for _, fc := range fees {
		rep.FeeChecked++
		due, err := time.Parse("2006-01-02", fc.dueDate)
		if err != nil {
			continue
		}
		daysPast := int(today.Sub(due).Hours() / 24)
		if daysPast < 1 {
			continue
		}
		matched := -1
		for _, od := range overdueDays {
			if daysPast >= od && od > matched {
				matched = od
			}
		}
		if matched < 0 {
			continue
		}
		amountStr := fmt.Sprintf("€ %.2f", float64(fc.remainingCents)/100.0)
		vars := map[string]string{
			"club_name":    clubName,
			"athlete_name": fc.athleteName,
			"order_title":  fc.title,
			"due_date":     fc.dueDate,
			"amount":       amountStr,
		}

		// Email fee reminder
		if runEmail && strings.TrimSpace(fc.email) != "" {
			dedupKey := fmt.Sprintf("fee:%s:%d", fc.orderID, matched)
			var already int
			_ = db.QueryRow(`SELECT COUNT(*) FROM notification_logs WHERE org_id = ? AND dedup_key = ? AND status = 'sent'`, orgID, dedupKey).Scan(&already)
			if already == 0 {
				subj := renderTemplate(cfg.FeeSubject, vars)
				body := renderTemplate(cfg.FeeBody, vars)
				status := "dry_run"
				errMsg := ""
				if !opts.DryRun {
					if opts.BeforeSendEmail != nil {
						if qErr := opts.BeforeSendEmail(); qErr != nil {
							status = "quota_exceeded"
							errMsg = qErr.Error()
							rep.QuotaBlocked++
						}
					}
					if status != "quota_exceeded" {
						if err := Send(ctx, cfg, fc.email, subj, body); err != nil {
							status = "failed"
							errMsg = err.Error()
							rep.Failed++
						} else {
							status = "sent"
							rep.Sent++
						}
					}
				} else {
					rep.DryRun++
				}
				_, _ = db.Exec(`
					INSERT INTO notification_logs (id, org_id, channel, kind, target_id, dedup_key, recipient_email, subject, status, error_msg, sent_at)
					VALUES (?, ?, 'email', 'fee_reminder', ?, ?, ?, ?, ?, ?, ?)
				`, uuid.NewString(), orgID, fc.orderID, dedupKey, fc.email, subj, status, errMsg, nowStr)
			}
		}

		// WhatsApp Business Cloud API fee reminder
		if runWhatsApp && strings.TrimSpace(fc.phone) != "" {
			dedupKey := fmt.Sprintf("wa:fee:%s:%d", fc.orderID, matched)
			var already int
			_ = db.QueryRow(`SELECT COUNT(*) FROM notification_logs WHERE org_id = ? AND dedup_key = ? AND status = 'sent'`, orgID, dedupKey).Scan(&already)
			if already == 0 {
				body := renderTemplate(cfg.WhatsAppFeeBody, vars)
				status := "dry_run"
				errMsg := ""
				recipientLog := fc.phone
				if e164, normErr := NormalizePhoneE164(fc.phone, cfg.WhatsAppDefaultCountryCode); normErr == nil {
					recipientLog = e164
				}
				if !opts.DryRun {
					if err := SendWhatsApp(ctx, cfg, fc.phone, body, cfg.WhatsAppFeeTemplate, []string{fc.athleteName, fc.title, amountStr, fc.dueDate}); err != nil {
						status = "failed"
						errMsg = err.Error()
						rep.Failed++
						rep.WhatsAppFailed++
					} else {
						status = "sent"
						rep.Sent++
						rep.WhatsAppSent++
					}
				} else {
					rep.DryRun++
					rep.WhatsAppDryRun++
				}
				_, _ = db.Exec(`
					INSERT INTO notification_logs (id, org_id, channel, kind, target_id, dedup_key, recipient_email, subject, status, error_msg, sent_at)
					VALUES (?, ?, 'whatsapp', 'fee_reminder', ?, ?, ?, ?, ?, ?, ?)
				`, uuid.NewString(), orgID, fc.orderID, dedupKey, recipientLog, "WhatsApp · "+fc.title, status, errMsg, nowStr)
			}
		}
	}

	return rep, nil
}

// StartScheduler runs daily notification checks in the background for all organizations with reminders enabled.
func StartScheduler(ctx context.Context, db *sql.DB) {
	go func() {
		runAll := func() {
			rows, err := db.Query(`SELECT org_id FROM notification_settings WHERE enabled = 1 OR whatsapp_enabled = 1`)
			if err != nil {
				return
			}
			var orgIDs []string
			for rows.Next() {
				var id string
				if err := rows.Scan(&id); err == nil {
					orgIDs = append(orgIDs, id)
				}
			}
			rows.Close()
			for _, id := range orgIDs {
				rep, err := RunDailyCheck(ctx, db, id, false)
				if err != nil {
					log.Printf("[notify] org %s error: %v", id, err)
				} else if rep.Sent > 0 || rep.Failed > 0 {
					log.Printf("[notify] org %s sent=%d failed=%d", id, rep.Sent, rep.Failed)
				}
			}
		}

		ticker := time.NewTicker(6 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				runAll()
			}
		}
	}()
}
