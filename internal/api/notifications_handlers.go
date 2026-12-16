package api

import (
	"fmt"
	"net/http"

	"github.com/Rinascimento-Tech/miaasd/internal/notify"
)

func (s *Server) checkEmailQuota(orgID string) error {
	if s.QuotaProvider == nil {
		return nil
	}
	q := s.QuotaProvider()
	if q.MonthlyEmails <= 0 {
		return nil
	}
	monthPrefix := s.now().UTC().Format("2006-01") + "%"
	var sent int
	_ = s.DB.QueryRow(`
		SELECT COUNT(*)
		FROM notification_logs
		WHERE org_id = ? AND channel = 'email' AND status = 'sent' AND sent_at LIKE ?
	`, orgID, monthPrefix).Scan(&sent)
	if sent >= q.MonthlyEmails {
		return fmt.Errorf("Quota mensile email raggiunta (%d/%d). Attendi il mese successivo o richiedi un aumento di quota.", sent, q.MonthlyEmails)
	}
	return nil
}

func (s *Server) handleGetNotificationSettings(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	cfg := notify.LoadSettings(s.DB, p.OrgID)
	cfg.SMTPPassword = ""
	cfg.RelayToken = ""
	cfg.WhatsAppAccessToken = ""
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
	if cleanStr(cfg.WhatsAppAccessToken) == "" {
		cfg.WhatsAppAccessToken = existing.WhatsAppAccessToken
	} else {
		cfg.WhatsAppAccessToken = cleanStr(cfg.WhatsAppAccessToken)
	}
	if cleanStr(cfg.MedicalLeadDays) == "" {
		cfg.MedicalLeadDays = existing.MedicalLeadDays
	}
	if cleanStr(cfg.FeeOverdueDays) == "" {
		cfg.FeeOverdueDays = existing.FeeOverdueDays
	}
	if cleanStr(cfg.MedicalSubject) == "" {
		cfg.MedicalSubject = existing.MedicalSubject
	}
	if cleanStr(cfg.MedicalBody) == "" {
		cfg.MedicalBody = existing.MedicalBody
	}
	if cleanStr(cfg.FeeSubject) == "" {
		cfg.FeeSubject = existing.FeeSubject
	}
	if cleanStr(cfg.FeeBody) == "" {
		cfg.FeeBody = existing.FeeBody
	}
	if cleanStr(cfg.WhatsAppDefaultCountryCode) == "" {
		cfg.WhatsAppDefaultCountryCode = existing.WhatsAppDefaultCountryCode
	}
	if cleanStr(cfg.WhatsAppAPIVersion) == "" {
		cfg.WhatsAppAPIVersion = existing.WhatsAppAPIVersion
	}
	if cleanStr(cfg.WhatsAppTemplateLang) == "" {
		cfg.WhatsAppTemplateLang = existing.WhatsAppTemplateLang
	}
	if cleanStr(cfg.WhatsAppMedicalBody) == "" {
		cfg.WhatsAppMedicalBody = existing.WhatsAppMedicalBody
	}
	if cleanStr(cfg.WhatsAppFeeBody) == "" {
		cfg.WhatsAppFeeBody = existing.WhatsAppFeeBody
	}
	if cleanStr(cfg.WhatsAppConvocationBody) == "" {
		cfg.WhatsAppConvocationBody = existing.WhatsAppConvocationBody
	}
	if cleanStr(cfg.WhatsAppEnrollmentBody) == "" {
		cfg.WhatsAppEnrollmentBody = existing.WhatsAppEnrollmentBody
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
	waEn := 0
	if cfg.WhatsAppEnabled {
		waEn = 1
	}
	_, err := s.DB.Exec(`
		INSERT INTO notification_settings (
			org_id, enabled, provider, smtp_host, smtp_port, smtp_user, smtp_password,
			from_name, from_email, relay_url, relay_token,
			medical_lead_days, fee_overdue_days, medical_subject, medical_body, fee_subject, fee_body,
			whatsapp_enabled, whatsapp_default_country_code, whatsapp_phone_number_id, whatsapp_access_token,
			whatsapp_api_version, whatsapp_template_lang, whatsapp_medical_template_name, whatsapp_fee_template_name,
			whatsapp_medical_body, whatsapp_fee_body, whatsapp_convocation_body, whatsapp_enrollment_body,
			updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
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
			whatsapp_enabled = excluded.whatsapp_enabled,
			whatsapp_default_country_code = excluded.whatsapp_default_country_code,
			whatsapp_phone_number_id = excluded.whatsapp_phone_number_id,
			whatsapp_access_token = excluded.whatsapp_access_token,
			whatsapp_api_version = excluded.whatsapp_api_version,
			whatsapp_template_lang = excluded.whatsapp_template_lang,
			whatsapp_medical_template_name = excluded.whatsapp_medical_template_name,
			whatsapp_fee_template_name = excluded.whatsapp_fee_template_name,
			whatsapp_medical_body = excluded.whatsapp_medical_body,
			whatsapp_fee_body = excluded.whatsapp_fee_body,
			whatsapp_convocation_body = excluded.whatsapp_convocation_body,
			whatsapp_enrollment_body = excluded.whatsapp_enrollment_body,
			updated_at = excluded.updated_at
	`, p.OrgID, en, cfg.Provider, cleanStr(cfg.SMTPHost), cfg.SMTPPort, cleanStr(cfg.SMTPUser), cfg.SMTPPassword,
		cleanStr(cfg.FromName), cleanStr(cfg.FromEmail), cleanStr(cfg.RelayURL), cleanStr(cfg.RelayToken),
		cleanStr(cfg.MedicalLeadDays), cleanStr(cfg.FeeOverdueDays), cfg.MedicalSubject, cfg.MedicalBody,
		cfg.FeeSubject, cfg.FeeBody,
		waEn, cleanStr(cfg.WhatsAppDefaultCountryCode), cleanStr(cfg.WhatsAppPhoneNumberID), cfg.WhatsAppAccessToken,
		cleanStr(cfg.WhatsAppAPIVersion), cleanStr(cfg.WhatsAppTemplateLang), cleanStr(cfg.WhatsAppMedicalTemplate), cleanStr(cfg.WhatsAppFeeTemplate),
		cfg.WhatsAppMedicalBody, cfg.WhatsAppFeeBody, cfg.WhatsAppConvocationBody, cfg.WhatsAppEnrollmentBody,
		nowISO())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore salvataggio impostazioni notifiche")
		return
	}
	cfg.OrgID = p.OrgID
	cfg.HasWhatsAppAccessToken = cfg.WhatsAppAccessToken != ""
	cfg.WhatsAppAccessTokenHint = notify.MaskSecretHint(cfg.WhatsAppAccessToken)
	cfg.SMTPPassword = ""
	cfg.RelayToken = ""
	cfg.WhatsAppAccessToken = ""
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) handleGetWhatsAppTemplates(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	cfg := notify.LoadSettings(s.DB, p.OrgID)
	var clubName string
	_ = s.DB.QueryRow(`SELECT name FROM organizations WHERE id = ?`, p.OrgID).Scan(&clubName)
	writeJSON(w, http.StatusOK, map[string]any{
		"club_name":            clubName,
		"default_country_code": cfg.WhatsAppDefaultCountryCode,
		"medical_body":         cfg.WhatsAppMedicalBody,
		"fee_body":             cfg.WhatsAppFeeBody,
		"convocation_body":     cfg.WhatsAppConvocationBody,
		"enrollment_body":      cfg.WhatsAppEnrollmentBody,
		"cloud_api_enabled":    cfg.WhatsAppEnabled && cfg.WhatsAppPhoneNumberID != "" && cfg.HasWhatsAppAccessToken,
	})
}

func (s *Server) handleListNotificationLogs(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	rows, err := s.DB.Query(`
		SELECT id, channel, kind, target_id, recipient_email, subject, status, error_msg, sent_at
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
		Channel        string `json:"channel"`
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
		if err := rows.Scan(&l.ID, &l.Channel, &l.Kind, &l.TargetID, &l.RecipientEmail, &l.Subject, &l.Status, &l.ErrorMsg, &l.SentAt); err == nil {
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
	if err := s.checkEmailQuota(p.OrgID); err != nil {
		writeError(w, http.StatusTooManyRequests, err.Error())
		return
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
		INSERT INTO notification_logs (id, org_id, channel, kind, target_id, dedup_key, recipient_email, subject, status, error_msg, sent_at)
		VALUES (?, ?, 'email', 'test', '', '', ?, 'Test configurazione email MiaASD', ?, ?, ?)
	`, newID(), p.OrgID, to, status, errMsg, nowISO())
	if err != nil {
		writeError(w, http.StatusBadGateway, "Invio fallito: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "sent", "to": to})
}

func (s *Server) handleTestWhatsAppNotification(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var req struct {
		To           string `json:"to"`
		TemplateName string `json:"template_name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	to := cleanStr(req.To)
	if to == "" {
		writeError(w, http.StatusBadRequest, "Inserisci un numero di telefono destinatario")
		return
	}
	cfg := notify.LoadSettings(s.DB, p.OrgID)
	cfg.WhatsAppAPIBase = s.WhatsAppAPIBase

	e164, normErr := notify.NormalizePhoneE164(to, cfg.WhatsAppDefaultCountryCode)
	if normErr != nil {
		writeError(w, http.StatusBadRequest, normErr.Error())
		return
	}

	err := notify.SendWhatsApp(
		r.Context(),
		cfg,
		e164,
		"Questo è un messaggio WhatsApp di prova inviato da MiaASD.",
		cleanStr(req.TemplateName),
		nil,
	)
	status := "sent"
	errMsg := ""
	if err != nil {
		status = "failed"
		errMsg = err.Error()
	}
	_, _ = s.DB.Exec(`
		INSERT INTO notification_logs (id, org_id, channel, kind, target_id, dedup_key, recipient_email, subject, status, error_msg, sent_at)
		VALUES (?, ?, 'whatsapp', 'whatsapp_test', '', '', ?, 'Test configurazione WhatsApp MiaASD', ?, ?, ?)
	`, newID(), p.OrgID, e164, status, errMsg, nowISO())
	if err != nil {
		writeError(w, http.StatusBadGateway, "Invio WhatsApp fallito: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "sent", "to": e164})
}

func (s *Server) handleRunNotificationsNow(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var req struct {
		DryRun bool `json:"dry_run"`
	}
	_ = decodeJSON(r, &req)
	rep, err := notify.RunDailyCheckWithOptions(r.Context(), s.DB, p.OrgID, notify.RunOptions{
		DryRun:          req.DryRun,
		WhatsAppAPIBase: s.WhatsAppAPIBase,
		BeforeSendEmail: func() error {
			return s.checkEmailQuota(p.OrgID)
		},
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rep)
}
