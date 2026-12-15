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
	OrgID           string `json:"org_id"`
	Enabled         bool   `json:"enabled"`
	Provider        string `json:"provider"` // smtp | relay
	SMTPHost        string `json:"smtp_host"`
	SMTPPort        int    `json:"smtp_port"`
	SMTPUser        string `json:"smtp_user"`
	SMTPPassword    string `json:"smtp_password"`
	FromName        string `json:"from_name"`
	FromEmail       string `json:"from_email"`
	RelayURL        string `json:"relay_url"`
	RelayToken      string `json:"relay_token"`
	MedicalLeadDays string `json:"medical_lead_days"`
	FeeOverdueDays  string `json:"fee_overdue_days"`
	MedicalSubject  string `json:"medical_subject"`
	MedicalBody     string `json:"medical_body"`
	FeeSubject      string `json:"fee_subject"`
	FeeBody         string `json:"fee_body"`
}

func DefaultSettings(orgID string) Settings {
	return Settings{
		OrgID:           orgID,
		Enabled:         false,
		Provider:        "smtp",
		SMTPPort:        587,
		MedicalLeadDays: "30,15,7,0",
		FeeOverdueDays:  "1,7,15",
		MedicalSubject:  "Promemoria scadenza certificato medico — {{club_name}}",
		MedicalBody:     "Gentile {{athlete_name}}, ti ricordiamo che il certificato medico sportivo scade il {{expires_at}}. Ti preghiamo di consegnare il rinnovo in segreteria.",
		FeeSubject:      "Promemoria quota in scadenza — {{club_name}}",
		FeeBody:         "Gentile {{athlete_name}}, risulta ancora aperta la quota \"{{order_title}}\" di {{amount}} (scadenza {{due_date}}).",
	}
}

func LoadSettings(db *sql.DB, orgID string) Settings {
	s := DefaultSettings(orgID)
	var en int
	err := db.QueryRow(`
		SELECT enabled, provider, smtp_host, smtp_port, smtp_user, smtp_password,
		       from_name, from_email, relay_url, relay_token,
		       medical_lead_days, fee_overdue_days, medical_subject, medical_body, fee_subject, fee_body
		FROM notification_settings WHERE org_id = ?
	`, orgID).Scan(
		&en, &s.Provider, &s.SMTPHost, &s.SMTPPort, &s.SMTPUser, &s.SMTPPassword,
		&s.FromName, &s.FromEmail, &s.RelayURL, &s.RelayToken,
		&s.MedicalLeadDays, &s.FeeOverdueDays, &s.MedicalSubject, &s.MedicalBody, &s.FeeSubject, &s.FeeBody,
	)
	if err == nil {
		s.Enabled = en == 1
	}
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
	out := tpl
	for k, v := range vars {
		out = strings.ReplaceAll(out, "{{"+k+"}}", v)
	}
	return out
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
}

// RunDailyCheck evaluates expiring medical certificates and overdue fee orders for one organization.
func RunDailyCheck(ctx context.Context, db *sql.DB, orgID string, dryRun bool) (RunReport, error) {
	var rep RunReport
	cfg := LoadSettings(db, orgID)
	var clubName string
	_ = db.QueryRow(`SELECT name FROM organizations WHERE id = ?`, orgID).Scan(&clubName)

	today := time.Now().UTC().Truncate(24 * time.Hour)
	nowStr := time.Now().UTC().Format(time.RFC3339)

	// 1. Medical certificates check
	leadDays := parseIntCSV(cfg.MedicalLeadDays)
	type medCandidate struct {
		certID, athleteID, name, email, expiresAt string
	}
	var meds []medCandidate
	mRows, err := db.Query(`
		SELECT m.id, a.id, a.first_name || ' ' || a.last_name,
		       CASE WHEN a.guardian_email != '' THEN a.guardian_email ELSE a.email END,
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
			if err := mRows.Scan(&mc.certID, &mc.athleteID, &mc.name, &mc.email, &mc.expiresAt); err == nil {
				meds = append(meds, mc)
			}
		}
		mRows.Close()
	}

	for _, mc := range meds {
		rep.MedicalChecked++
		if strings.TrimSpace(mc.email) == "" {
			continue
		}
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
		dedupKey := fmt.Sprintf("med:%s:%d", mc.certID, matchedThreshold)
		var already int
		_ = db.QueryRow(`SELECT COUNT(*) FROM notification_logs WHERE org_id = ? AND dedup_key = ? AND status = 'sent'`, orgID, dedupKey).Scan(&already)
		if already > 0 {
			continue
		}
		vars := map[string]string{
			"club_name":    clubName,
			"athlete_name": mc.name,
			"expires_at":   mc.expiresAt,
		}
		subj := renderTemplate(cfg.MedicalSubject, vars)
		body := renderTemplate(cfg.MedicalBody, vars)
		status := "dry_run"
		errMsg := ""
		if !dryRun {
			if err := Send(ctx, cfg, mc.email, subj, body); err != nil {
				status = "failed"
				errMsg = err.Error()
				rep.Failed++
			} else {
				status = "sent"
				rep.Sent++
			}
		} else {
			rep.DryRun++
		}
		_, _ = db.Exec(`
			INSERT INTO notification_logs (id, org_id, kind, target_id, dedup_key, recipient_email, subject, status, error_msg, sent_at)
			VALUES (?, ?, 'medical_reminder', ?, ?, ?, ?, ?, ?, ?)
		`, uuid.NewString(), orgID, mc.athleteID, dedupKey, mc.email, subj, status, errMsg, nowStr)
	}

	// 2. Overdue fee installments check
	overdueDays := parseIntCSV(cfg.FeeOverdueDays)
	type feeCandidate struct {
		orderID, athleteName, email, title, dueDate string
		remainingCents                              int64
	}
	var fees []feeCandidate
	fRows, err := db.Query(`
		SELECT o.id, a.first_name || ' ' || a.last_name,
		       CASE WHEN a.guardian_email != '' THEN a.guardian_email ELSE a.email END,
		       o.title, o.due_date,
		       o.amount_cents - COALESCE((SELECT SUM(t.amount_cents) FROM transactions t WHERE t.order_id = o.id), 0)
		FROM orders o
		JOIN athletes a ON a.id = o.athlete_id
		WHERE o.org_id = ? AND o.due_date != '' AND a.status = 'active'
	`, orgID)
	if err == nil {
		for fRows.Next() {
			var fc feeCandidate
			if err := fRows.Scan(&fc.orderID, &fc.athleteName, &fc.email, &fc.title, &fc.dueDate, &fc.remainingCents); err == nil {
				if fc.remainingCents > 0 {
					fees = append(fees, fc)
				}
			}
		}
		fRows.Close()
	}

	for _, fc := range fees {
		rep.FeeChecked++
		if strings.TrimSpace(fc.email) == "" {
			continue
		}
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
		dedupKey := fmt.Sprintf("fee:%s:%d", fc.orderID, matched)
		var already int
		_ = db.QueryRow(`SELECT COUNT(*) FROM notification_logs WHERE org_id = ? AND dedup_key = ? AND status = 'sent'`, orgID, dedupKey).Scan(&already)
		if already > 0 {
			continue
		}
		vars := map[string]string{
			"club_name":    clubName,
			"athlete_name": fc.athleteName,
			"order_title":  fc.title,
			"due_date":     fc.dueDate,
			"amount":       fmt.Sprintf("€ %.2f", float64(fc.remainingCents)/100.0),
		}
		subj := renderTemplate(cfg.FeeSubject, vars)
		body := renderTemplate(cfg.FeeBody, vars)
		status := "dry_run"
		errMsg := ""
		if !dryRun {
			if err := Send(ctx, cfg, fc.email, subj, body); err != nil {
				status = "failed"
				errMsg = err.Error()
				rep.Failed++
			} else {
				status = "sent"
				rep.Sent++
			}
		} else {
			rep.DryRun++
		}
		_, _ = db.Exec(`
			INSERT INTO notification_logs (id, org_id, kind, target_id, dedup_key, recipient_email, subject, status, error_msg, sent_at)
			VALUES (?, ?, 'fee_reminder', ?, ?, ?, ?, ?, ?, ?)
		`, uuid.NewString(), orgID, fc.orderID, dedupKey, fc.email, subj, status, errMsg, nowStr)
	}

	return rep, nil
}

// StartScheduler runs daily notification checks in the background for all organizations with reminders enabled.
func StartScheduler(ctx context.Context, db *sql.DB) {
	go func() {
		runAll := func() {
			rows, err := db.Query(`SELECT org_id FROM notification_settings WHERE enabled = 1`)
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
