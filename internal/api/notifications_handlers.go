package api

import (
	"net/http"

	"github.com/Rinascimento-Tech/miaasd/internal/notify"
)

func (s *Server) handleGetNotificationSettings(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	cfg := notify.LoadSettings(s.DB, p.OrgID)
	cfg.SMTPPassword = ""
	cfg.RelayToken = ""
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) handleUpdateNotificationSettings(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var cfg notify.Settings
	if err := decodeJSON(r, &cfg); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	existing := notify.LoadSettings(s.DB, p.OrgID)
	if cfg.SMTPPassword == "" {
		cfg.SMTPPassword = existing.SMTPPassword
	}
	if cleanStr(cfg.RelayToken) == "" {
		cfg.RelayToken = existing.RelayToken
	}
	if cfg.Provider == "relay" && cleanStr(cfg.RelayURL) != "" && !s.AllowLocalRelay {
		if err := validatePublicRelayURL(cleanStr(cfg.RelayURL)); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if cfg.Provider != "relay" {
		cfg.Provider = "smtp"
	}
	if cfg.SMTPPort <= 0 {
		cfg.SMTPPort = 587
	}
	en := 0
	if cfg.Enabled {
		en = 1
	}
	_, err := s.DB.Exec(`
		INSERT INTO notification_settings (
			org_id, enabled, provider, smtp_host, smtp_port, smtp_user, smtp_password,
			from_name, from_email, relay_url, relay_token,
			medical_lead_days, fee_overdue_days, medical_subject, medical_body, fee_subject, fee_body, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(org_id) DO UPDATE SET
			enabled = excluded.enabled,
			provider = excluded.provider,
			smtp_host = excluded.smtp_host,
			smtp_port = excluded.smtp_port,
			smtp_user = excluded.smtp_user,
			smtp_password = excluded.smtp_password,
			from_name = excluded.from_name,
			from_email = excluded.from_email,
			relay_url = excluded.relay_url,
			relay_token = excluded.relay_token,
			medical_lead_days = excluded.medical_lead_days,
			fee_overdue_days = excluded.fee_overdue_days,
			medical_subject = excluded.medical_subject,
			medical_body = excluded.medical_body,
			fee_subject = excluded.fee_subject,
			fee_body = excluded.fee_body,
			updated_at = excluded.updated_at
	`, p.OrgID, en, cfg.Provider, cleanStr(cfg.SMTPHost), cfg.SMTPPort, cleanStr(cfg.SMTPUser), cfg.SMTPPassword,
		cleanStr(cfg.FromName), cleanStr(cfg.FromEmail), cleanStr(cfg.RelayURL), cleanStr(cfg.RelayToken),
		cleanStr(cfg.MedicalLeadDays), cleanStr(cfg.FeeOverdueDays), cfg.MedicalSubject, cfg.MedicalBody,
		cfg.FeeSubject, cfg.FeeBody, nowISO())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore salvataggio impostazioni notifiche")
		return
	}
	cfg.OrgID = p.OrgID
	cfg.SMTPPassword = ""
	cfg.RelayToken = ""
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) handleListNotificationLogs(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	rows, err := s.DB.Query(`
		SELECT id, kind, target_id, recipient_email, subject, status, error_msg, sent_at
		FROM notification_logs
		WHERE org_id = ?
		ORDER BY sent_at DESC LIMIT 100
	`, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore caricamento log notifiche")
		return
	}
	defer rows.Close()

	type logEntry struct {
		ID             string `json:"id"`
		Kind           string `json:"kind"`
		TargetID       string `json:"target_id"`
		RecipientEmail string `json:"recipient_email"`
		Subject        string `json:"subject"`
		Status         string `json:"status"`
		ErrorMsg       string `json:"error_msg"`
		SentAt         string `json:"sent_at"`
	}
	out := []logEntry{}
	for rows.Next() {
		var l logEntry
		if err := rows.Scan(&l.ID, &l.Kind, &l.TargetID, &l.RecipientEmail, &l.Subject, &l.Status, &l.ErrorMsg, &l.SentAt); err == nil {
			out = append(out, l)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleTestNotification(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var req struct {
		To string `json:"to"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	to := cleanStr(req.To)
	if to == "" {
		to = p.Email
	}
	cfg := notify.LoadSettings(s.DB, p.OrgID)
	err := notify.Send(r.Context(), cfg, to, "Test configurazione email MiaASD", "Questa è una email di prova inviata da MiaASD.")
	status := "sent"
	errMsg := ""
	if err != nil {
		status = "failed"
		errMsg = err.Error()
	}
	_, _ = s.DB.Exec(`
		INSERT INTO notification_logs (id, org_id, kind, target_id, dedup_key, recipient_email, subject, status, error_msg, sent_at)
		VALUES (?, ?, 'test', '', '', ?, 'Test configurazione email MiaASD', ?, ?, ?)
	`, newID(), p.OrgID, to, status, errMsg, nowISO())
	if err != nil {
		writeError(w, http.StatusBadGateway, "Invio fallito: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "sent", "to": to})
}

func (s *Server) handleRunNotificationsNow(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var req struct {
		DryRun bool `json:"dry_run"`
	}
	_ = decodeJSON(r, &req)
	rep, err := notify.RunDailyCheck(r.Context(), s.DB, p.OrgID, req.DryRun)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rep)
}
