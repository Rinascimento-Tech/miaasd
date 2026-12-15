package api

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
)

type ConsentItem struct {
	Key      string `json:"key"`
	Version  string `json:"version"`
	Title    string `json:"title"`
	Text     string `json:"text"`
	Required bool   `json:"required"`
}

type EnrollFieldsConfig struct {
	AskKitSize      bool     `json:"ask_kit_size"`
	AskMedical      bool     `json:"ask_medical"`
	AskGuardian     bool     `json:"ask_guardian"`
	CustomQuestions []string `json:"custom_questions"`
}

type EnrollForm struct {
	ID               string             `json:"id"`
	SeasonID         string             `json:"season_id"`
	GroupID          string             `json:"group_id"`
	GroupName        string             `json:"group_name"`
	Slug             string             `json:"slug"`
	Title            string             `json:"title"`
	Description      string             `json:"description"`
	Preset           string             `json:"preset"` // annual | summer_camp | trial
	DefaultFeeCents  int64              `json:"default_fee_cents"`
	PrivacyText      string             `json:"privacy_text"`
	RequireApproval  bool               `json:"require_approval"`
	AllowRenewal     bool               `json:"allow_renewal"`
	RequireSignature bool               `json:"require_signature"`
	FieldsConfig     EnrollFieldsConfig `json:"fields_config"`
	ConsentsConfig   []ConsentItem      `json:"consents_config"`
	IsActive         bool               `json:"is_active"`
	PendingCount     int                `json:"pending_count"`
}

var nonSlugRe = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = nonSlugRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		s = "iscrizione"
	}
	return s
}

func defaultConsentsForPreset(preset, privacyText string) []ConsentItem {
	if cleanStr(privacyText) == "" {
		privacyText = "Acconsento al trattamento dei dati personali ai sensi del GDPR (Reg. UE 2016/679) per finalità associative, assicurative e sportive."
	}
	base := []ConsentItem{
		{Key: "gdpr_privacy", Version: "1.0", Title: "Informativa Privacy (GDPR)", Text: privacyText, Required: true},
		{Key: "photo_video", Version: "1.0", Title: "Liberatoria Foto e Video", Text: "Autorizzo la pubblicazione di foto e video delle attività sportive sui canali istituzionali dell'associazione.", Required: false},
	}
	if preset == "trial" {
		return base[:1]
	}
	base = append(base, ConsentItem{
		Key: "club_regulation", Version: "1.0", Title: "Regolamento Associativo", Text: "Dichiaro di aver letto e di accettare lo Statuto e il Regolamento interno dell'associazione.", Required: true,
	})
	if preset == "summer_camp" {
		base = append(base, ConsentItem{
			Key: "minor_exit", Version: "1.0", Title: "Uscita autonoma minore", Text: "Autorizzo l'uscita autonoma del minore al termine delle attività del campus.", Required: false,
		})
	}
	return base
}

func defaultFieldsForPreset(preset string) EnrollFieldsConfig {
	switch preset {
	case "trial":
		return EnrollFieldsConfig{AskKitSize: false, AskMedical: false, AskGuardian: true, CustomQuestions: []string{}}
	case "summer_camp":
		return EnrollFieldsConfig{AskKitSize: true, AskMedical: true, AskGuardian: true, CustomQuestions: []string{"Allergie o intolleranze alimentari", "Settimane di partecipazione"}}
	default:
		return EnrollFieldsConfig{AskKitSize: true, AskMedical: true, AskGuardian: true, CustomQuestions: []string{}}
	}
}

func (s *Server) handleListEnrollForms(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	seasonID, err := s.activeSeasonID(p.OrgID)
	if err != nil {
		writeJSON(w, http.StatusOK, []EnrollForm{})
		return
	}
	rows, err := s.DB.Query(`
		SELECT f.id, f.season_id, COALESCE(f.group_id, ''), COALESCE(g.name, ''),
		       f.slug, f.title, f.description, f.preset, f.default_fee_cents, f.privacy_text,
		       f.require_approval, f.allow_renewal, f.require_signature, f.fields_config, f.consents_config, f.is_active,
		       (SELECT COUNT(*) FROM enrollment_submissions es WHERE es.form_id = f.id AND es.status = 'pending')
		FROM enrollment_forms f
		LEFT JOIN groups g ON g.id = f.group_id
		WHERE f.org_id = ? AND f.season_id = ?
		ORDER BY f.created_at DESC
	`, p.OrgID, seasonID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore caricamento moduli")
		return
	}
	defer rows.Close()

	out := []EnrollForm{}
	for rows.Next() {
		var f EnrollForm
		var reqApp, allowRen, reqSig, active int
		var fieldsJSON, consentsJSON string
		if err := rows.Scan(
			&f.ID, &f.SeasonID, &f.GroupID, &f.GroupName, &f.Slug, &f.Title, &f.Description,
			&f.Preset, &f.DefaultFeeCents, &f.PrivacyText, &reqApp, &allowRen, &reqSig,
			&fieldsJSON, &consentsJSON, &active, &f.PendingCount,
		); err == nil {
			f.RequireApproval = reqApp == 1
			f.AllowRenewal = allowRen == 1
			f.RequireSignature = reqSig == 1
			f.IsActive = active == 1
			_ = json.Unmarshal([]byte(fieldsJSON), &f.FieldsConfig)
			if f.FieldsConfig.CustomQuestions == nil {
				f.FieldsConfig.CustomQuestions = []string{}
			}
			_ = json.Unmarshal([]byte(consentsJSON), &f.ConsentsConfig)
			if len(f.ConsentsConfig) == 0 {
				f.ConsentsConfig = defaultConsentsForPreset(f.Preset, f.PrivacyText)
			}
			out = append(out, f)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateEnrollForm(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	seasonID, err := s.activeSeasonID(p.OrgID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Nessuna stagione attiva")
		return
	}
	var f EnrollForm
	if err := decodeJSON(r, &f); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	f.Title = cleanStr(f.Title)
	if f.Title == "" {
		writeError(w, http.StatusBadRequest, "Titolo modulo obbligatorio")
		return
	}
	if f.Preset != "summer_camp" && f.Preset != "trial" {
		f.Preset = "annual"
	}
	if f.Preset == "trial" {
		f.DefaultFeeCents = 0
	}
	f.ID = newID()
	f.SeasonID = seasonID
	f.Slug = slugify(f.Title) + "-" + f.ID[:6]
	f.IsActive = true
	if cleanStr(f.PrivacyText) == "" {
		f.PrivacyText = "Acconsento al trattamento dei dati personali ai sensi del GDPR (Reg. UE 2016/679) per finalità associative e sportive."
	}
	if len(f.ConsentsConfig) == 0 {
		f.ConsentsConfig = defaultConsentsForPreset(f.Preset, f.PrivacyText)
	}
	if !f.FieldsConfig.AskGuardian && !f.FieldsConfig.AskMedical && !f.FieldsConfig.AskKitSize && len(f.FieldsConfig.CustomQuestions) == 0 {
		f.FieldsConfig = defaultFieldsForPreset(f.Preset)
	}
	if f.FieldsConfig.CustomQuestions == nil {
		f.FieldsConfig.CustomQuestions = []string{}
	}

	fieldsBytes, _ := json.Marshal(f.FieldsConfig)
	consentsBytes, _ := json.Marshal(f.ConsentsConfig)

	var groupID any
	if cleanStr(f.GroupID) != "" {
		groupID = cleanStr(f.GroupID)
	}
	boolInt := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}

	_, err = s.DB.Exec(`
		INSERT INTO enrollment_forms (
			id, org_id, season_id, group_id, slug, title, description, preset,
			default_fee_cents, privacy_text, require_approval, allow_renewal,
			require_signature, fields_config, consents_config, is_active, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?)
	`, f.ID, p.OrgID, seasonID, groupID, f.Slug, f.Title, cleanStr(f.Description), f.Preset,
		f.DefaultFeeCents, f.PrivacyText, boolInt(f.RequireApproval), boolInt(f.AllowRenewal),
		boolInt(f.RequireSignature), string(fieldsBytes), string(consentsBytes), nowISO())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore creazione modulo")
		return
	}
	writeJSON(w, http.StatusCreated, f)
}

func (s *Server) handleDeleteEnrollForm(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	id := r.PathValue("id")
	res, err := s.DB.Exec(`DELETE FROM enrollment_forms WHERE id = ? AND org_id = ?`, id, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore eliminazione modulo")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Modulo non trovato")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handlePublicGetEnrollForm(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	var out struct {
		Slug             string             `json:"slug"`
		Title            string             `json:"title"`
		Description      string             `json:"description"`
		Preset           string             `json:"preset"`
		DefaultFeeCents  int64              `json:"default_fee_cents"`
		PrivacyText      string             `json:"privacy_text"`
		RequireApproval  bool               `json:"require_approval"`
		RequireSignature bool               `json:"require_signature"`
		FieldsConfig     EnrollFieldsConfig `json:"fields_config"`
		ConsentsConfig   []ConsentItem      `json:"consents_config"`
		ClubName         string             `json:"club_name"`
		SeasonName       string             `json:"season_name"`
	}
	var reqApp, reqSig int
	var fieldsJSON, consentsJSON string
	err := s.DB.QueryRow(`
		SELECT f.slug, f.title, f.description, f.preset, f.default_fee_cents, f.privacy_text,
		       f.require_approval, f.require_signature, f.fields_config, f.consents_config, o.name, s.name
		FROM enrollment_forms f
		JOIN organizations o ON o.id = f.org_id
		JOIN seasons s ON s.id = f.season_id
		WHERE f.slug = ? AND f.is_active = 1
	`, slug).Scan(
		&out.Slug, &out.Title, &out.Description, &out.Preset, &out.DefaultFeeCents, &out.PrivacyText,
		&reqApp, &reqSig, &fieldsJSON, &consentsJSON, &out.ClubName, &out.SeasonName,
	)
	if err != nil {
		writeError(w, http.StatusNotFound, "Modulo di iscrizione non trovato o chiuso")
		return
	}
	out.RequireApproval = reqApp == 1
	out.RequireSignature = reqSig == 1
	_ = json.Unmarshal([]byte(fieldsJSON), &out.FieldsConfig)
	if !out.FieldsConfig.AskGuardian && !out.FieldsConfig.AskMedical && !out.FieldsConfig.AskKitSize && len(out.FieldsConfig.CustomQuestions) == 0 {
		out.FieldsConfig = defaultFieldsForPreset(out.Preset)
	}
	_ = json.Unmarshal([]byte(consentsJSON), &out.ConsentsConfig)
	if len(out.ConsentsConfig) == 0 {
		out.ConsentsConfig = defaultConsentsForPreset(out.Preset, out.PrivacyText)
	}
	writeJSON(w, http.StatusOK, out)
}

type enrollSubmissionPayload struct {
	FirstName        string            `json:"first_name"`
	LastName         string            `json:"last_name"`
	TaxCode          string            `json:"tax_code"`
	BirthDate        string            `json:"birth_date"`
	Email            string            `json:"email"`
	Phone            string            `json:"phone"`
	Address          string            `json:"address"`
	GuardianName     string            `json:"guardian_name"`
	GuardianTaxCode  string            `json:"guardian_tax_code"`
	GuardianEmail    string            `json:"guardian_email"`
	GuardianPhone    string            `json:"guardian_phone"`
	MedicalExpiresAt string            `json:"medical_expires_at"`
	MedicalType      string            `json:"medical_type"`
	KitSize          string            `json:"kit_size"`
	CustomAnswers    map[string]string `json:"custom_answers"`
	PrivacyAccepted  bool              `json:"privacy_accepted"`
	ConsentsAccepted map[string]bool   `json:"consents_accepted"`
	SignatureData    string            `json:"signature_data"`
}

type acceptedConsentRecord struct {
	Key        string `json:"key"`
	Version    string `json:"version"`
	Accepted   bool   `json:"accepted"`
	AcceptedAt string `json:"accepted_at"`
}

func (s *Server) convertSubmissionToAthlete(
	tx *sql.Tx, orgID, seasonID, groupID, formTitle string,
	defaultFee int64, allowRenewal bool, subID string,
	req enrollSubmissionPayload, consents []acceptedConsentRecord, ip, now string,
) (string, bool, error) {
	taxCode := strings.ToUpper(cleanStr(req.TaxCode))
	var athleteID string
	renewed := false

	// Support season renewal by matching existing athlete tax_code
	if allowRenewal && taxCode != "" {
		var existingID string
		if err := tx.QueryRow(`SELECT id FROM athletes WHERE org_id = ? AND tax_code = ? AND status = 'active' LIMIT 1`, orgID, taxCode).Scan(&existingID); err == nil && existingID != "" {
			athleteID = existingID
			renewed = true
			_, err = tx.Exec(`
				UPDATE athletes
				SET first_name = ?, last_name = ?,
				    birth_date = CASE WHEN ? != '' THEN ? ELSE birth_date END,
				    email = CASE WHEN ? != '' THEN ? ELSE email END,
				    phone = CASE WHEN ? != '' THEN ? ELSE phone END,
				    address = CASE WHEN ? != '' THEN ? ELSE address END,
				    guardian_name = CASE WHEN ? != '' THEN ? ELSE guardian_name END,
				    guardian_tax_code = CASE WHEN ? != '' THEN ? ELSE guardian_tax_code END,
				    guardian_email = CASE WHEN ? != '' THEN ? ELSE guardian_email END,
				    guardian_phone = CASE WHEN ? != '' THEN ? ELSE guardian_phone END
				WHERE id = ? AND org_id = ?
			`, req.FirstName, req.LastName,
				cleanStr(req.BirthDate), cleanStr(req.BirthDate),
				cleanStr(req.Email), cleanStr(req.Email),
				cleanStr(req.Phone), cleanStr(req.Phone),
				cleanStr(req.Address), cleanStr(req.Address),
				cleanStr(req.GuardianName), cleanStr(req.GuardianName),
				strings.ToUpper(cleanStr(req.GuardianTaxCode)), strings.ToUpper(cleanStr(req.GuardianTaxCode)),
				cleanStr(req.GuardianEmail), cleanStr(req.GuardianEmail),
				cleanStr(req.GuardianPhone), cleanStr(req.GuardianPhone),
				athleteID, orgID)
			if err != nil {
				return "", false, err
			}
		}
	}

	if athleteID == "" {
		athleteID = newID()
		var notesParts []string
		if cleanStr(req.KitSize) != "" {
			notesParts = append(notesParts, "Taglia kit: "+cleanStr(req.KitSize))
		}
		for k, v := range req.CustomAnswers {
			if cleanStr(v) != "" {
				notesParts = append(notesParts, k+": "+cleanStr(v))
			}
		}
		_, err := tx.Exec(`
			INSERT INTO athletes (
				id, org_id, first_name, last_name, tax_code, birth_date, email, phone, address,
				guardian_name, guardian_tax_code, guardian_email, guardian_phone, notes, status, created_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'active', ?)
		`, athleteID, orgID, req.FirstName, req.LastName, taxCode, cleanStr(req.BirthDate),
			cleanStr(req.Email), cleanStr(req.Phone), cleanStr(req.Address),
			cleanStr(req.GuardianName), strings.ToUpper(cleanStr(req.GuardianTaxCode)),
			cleanStr(req.GuardianEmail), cleanStr(req.GuardianPhone), strings.Join(notesParts, " | "), now)
		if err != nil {
			return "", false, err
		}
	}

	if groupID != "" {
		_, _ = tx.Exec(`INSERT OR IGNORE INTO group_members (group_id, athlete_id, joined_at) VALUES (?, ?, ?)`, groupID, athleteID, now)
	}

	if cleanStr(req.MedicalExpiresAt) != "" {
		mt := cleanStr(req.MedicalType)
		if mt != "agonistico" && mt != "non_agonistico" {
			mt = "non_agonistico"
		}
		_, _ = tx.Exec(`
			INSERT INTO medical_certificates (id, org_id, athlete_id, cert_type, expires_at, created_at)
			VALUES (?, ?, ?, ?, ?, ?)
		`, newID(), orgID, athleteID, mt, cleanStr(req.MedicalExpiresAt), now)
	}

	if defaultFee > 0 {
		_, _ = tx.Exec(`
			INSERT INTO orders (id, org_id, season_id, athlete_id, title, amount_cents, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)
		`, newID(), orgID, seasonID, athleteID, formTitle, defaultFee, now)
	}

	for _, c := range consents {
		acc := 0
		if c.Accepted {
			acc = 1
		}
		_, _ = tx.Exec(`
			INSERT INTO consent_logs (id, org_id, athlete_id, submission_id, consent_key, consent_version, accepted, accepted_at, ip_address)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, newID(), orgID, athleteID, subID, c.Key, c.Version, acc, c.AcceptedAt, ip)
	}

	return athleteID, renewed, nil
}

func (s *Server) handlePublicSubmitEnrollForm(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	var formID, orgID, seasonID, title, preset, privacyText, consentsJSON string
	var groupID sql.NullString
	var defaultFee int64
	var reqApp, allowRen, reqSig int
	err := s.DB.QueryRow(`
		SELECT id, org_id, season_id, group_id, title, preset, default_fee_cents, privacy_text,
		       require_approval, allow_renewal, require_signature, consents_config
		FROM enrollment_forms WHERE slug = ? AND is_active = 1
	`, slug).Scan(&formID, &orgID, &seasonID, &groupID, &title, &preset, &defaultFee, &privacyText, &reqApp, &allowRen, &reqSig, &consentsJSON)
	if err != nil {
		writeError(w, http.StatusNotFound, "Modulo di iscrizione non trovato o chiuso")
		return
	}

	var req enrollSubmissionPayload
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	req.FirstName = cleanStr(req.FirstName)
	req.LastName = cleanStr(req.LastName)
	if req.FirstName == "" || req.LastName == "" {
		writeError(w, http.StatusBadRequest, "Nome e cognome dell'atleta sono obbligatori")
		return
	}

	var formConsents []ConsentItem
	_ = json.Unmarshal([]byte(consentsJSON), &formConsents)
	if len(formConsents) == 0 {
		formConsents = defaultConsentsForPreset(preset, privacyText)
	}

	now := nowISO()
	acceptedLogs := []acceptedConsentRecord{}
	acceptedMap := map[string]bool{}
	for k, v := range req.ConsentsAccepted {
		acceptedMap[k] = v
	}
	if len(acceptedMap) == 0 && req.PrivacyAccepted {
		acceptedMap["gdpr_privacy"] = true
	}
	for _, ci := range formConsents {
		acc := acceptedMap[ci.Key]
		if ci.Required && !acc {
			writeError(w, http.StatusBadRequest, "Consenso obbligatorio mancante: "+ci.Title)
			return
		}
		acceptedLogs = append(acceptedLogs, acceptedConsentRecord{
			Key: ci.Key, Version: ci.Version, Accepted: acc, AcceptedAt: now,
		})
	}

	if reqSig == 1 && cleanStr(req.SignatureData) == "" {
		writeError(w, http.StatusBadRequest, "La firma digitale è obbligatoria per questo modulo")
		return
	}

	subID := newID()
	payloadBytes, _ := json.Marshal(req)
	consentsBytes, _ := json.Marshal(acceptedLogs)
	ip := r.RemoteAddr
	if xf := r.Header.Get("X-Forwarded-For"); xf != "" {
		ip = strings.TrimSpace(strings.Split(xf, ",")[0])
	}

	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore salvataggio iscrizione")
		return
	}
	defer tx.Rollback()

	status := "approved"
	athleteID := ""
	reviewedAt := now
	forcePendingForExisting := false
	if reqApp == 0 && allowRen == 1 {
		if tc := strings.ToUpper(cleanStr(req.TaxCode)); tc != "" {
			var existingID string
			if err := tx.QueryRow(`SELECT id FROM athletes WHERE org_id = ? AND tax_code = ? AND status = 'active' LIMIT 1`, orgID, tc).Scan(&existingID); err == nil && existingID != "" {
				// Never overwrite an existing athlete's personal data from an unauthenticated submission:
				// route renewals matching an existing tax code through secretary approval.
				forcePendingForExisting = true
			}
		}
	}
	if reqApp == 1 || forcePendingForExisting {
		status = "pending"
		reviewedAt = ""
	} else {
		aid, _, err := s.convertSubmissionToAthlete(
			tx, orgID, seasonID, groupID.String, title, defaultFee, false, subID, req, acceptedLogs, ip, now,
		)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Errore registrazione atleta")
			return
		}
		athleteID = aid
	}

	_, err = tx.Exec(`
		INSERT INTO enrollment_submissions (
			id, org_id, form_id, season_id, group_id, status, athlete_id,
			payload_json, consents_json, signature_data, ip_address, reviewed_at, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, subID, orgID, formID, seasonID, groupID.String, status, athleteID,
		string(payloadBytes), string(consentsBytes), req.SignatureData, ip, reviewedAt, now)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore registrazione domanda di iscrizione")
		return
	}

	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Errore conferma iscrizione")
		return
	}

	msg := "Iscrizione inviata con successo!"
	if status == "pending" {
		msg = "Domanda inviata! La segreteria la verificherà a breve."
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"status":        status,
		"submission_id": subID,
		"message":       msg,
	})
}

type EnrollSubmission struct {
	ID            string                  `json:"id"`
	FormID        string                  `json:"form_id"`
	FormTitle     string                  `json:"form_title"`
	Status        string                  `json:"status"`
	AthleteID     string                  `json:"athlete_id"`
	Payload       enrollSubmissionPayload `json:"payload"`
	Consents      []acceptedConsentRecord `json:"consents"`
	SignatureData string                  `json:"signature_data"`
	Notes         string                  `json:"notes"`
	ReviewedAt    string                  `json:"reviewed_at"`
	CreatedAt     string                  `json:"created_at"`
}

func (s *Server) handleListEnrollSubmissions(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	statusFilter := cleanStr(r.URL.Query().Get("status"))

	query := `
		SELECT es.id, es.form_id, f.title, es.status, es.athlete_id,
		       es.payload_json, es.consents_json, es.signature_data, es.notes, es.reviewed_at, es.created_at
		FROM enrollment_submissions es
		JOIN enrollment_forms f ON f.id = es.form_id
		WHERE es.org_id = ?`
	args := []any{p.OrgID}
	if statusFilter != "" {
		query += ` AND es.status = ?`
		args = append(args, statusFilter)
	}
	query += ` ORDER BY es.created_at DESC LIMIT 200`

	rows, err := s.DB.Query(query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore caricamento domande")
		return
	}
	defer rows.Close()

	out := []EnrollSubmission{}
	for rows.Next() {
		var item EnrollSubmission
		var payloadJSON, consentsJSON string
		if err := rows.Scan(
			&item.ID, &item.FormID, &item.FormTitle, &item.Status, &item.AthleteID,
			&payloadJSON, &consentsJSON, &item.SignatureData, &item.Notes, &item.ReviewedAt, &item.CreatedAt,
		); err == nil {
			_ = json.Unmarshal([]byte(payloadJSON), &item.Payload)
			_ = json.Unmarshal([]byte(consentsJSON), &item.Consents)
			out = append(out, item)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleApproveEnrollSubmission(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	id := r.PathValue("id")

	var formID, seasonID, groupID, status, payloadJSON, consentsJSON, ip, formTitle string
	var defaultFee int64
	var allowRen int
	err := s.DB.QueryRow(`
		SELECT es.form_id, es.season_id, es.group_id, es.status, es.payload_json, es.consents_json, es.ip_address,
		       f.title, f.default_fee_cents, f.allow_renewal
		FROM enrollment_submissions es
		JOIN enrollment_forms f ON f.id = es.form_id
		WHERE es.id = ? AND es.org_id = ?
	`, id, p.OrgID).Scan(&formID, &seasonID, &groupID, &status, &payloadJSON, &consentsJSON, &ip, &formTitle, &defaultFee, &allowRen)
	if err != nil {
		writeError(w, http.StatusNotFound, "Domanda di iscrizione non trovata")
		return
	}
	if status != "pending" {
		writeError(w, http.StatusConflict, "Questa domanda è già stata gestita")
		return
	}

	var payload enrollSubmissionPayload
	var consents []acceptedConsentRecord
	_ = json.Unmarshal([]byte(payloadJSON), &payload)
	_ = json.Unmarshal([]byte(consentsJSON), &consents)

	now := nowISO()
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore transazione")
		return
	}
	defer tx.Rollback()

	res, err := tx.Exec(`
		UPDATE enrollment_submissions
		SET status = 'approved', reviewed_at = ?
		WHERE id = ? AND org_id = ? AND status = 'pending'
	`, now, id, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore aggiornamento domanda")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusConflict, "Questa domanda è già stata gestita")
		return
	}

	athleteID, renewed, err := s.convertSubmissionToAthlete(
		tx, p.OrgID, seasonID, groupID, formTitle, defaultFee, allowRen == 1, id, payload, consents, ip, now,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore approvazione domanda")
		return
	}

	if _, err := tx.Exec(`UPDATE enrollment_submissions SET athlete_id = ? WHERE id = ? AND org_id = ?`, athleteID, id, p.OrgID); err != nil {
		writeError(w, http.StatusInternalServerError, "Errore aggiornamento domanda")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Errore salvataggio")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":     "approved",
		"athlete_id": athleteID,
		"renewed":    renewed,
	})
}

func (s *Server) handleRejectEnrollSubmission(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	id := r.PathValue("id")
	var req struct {
		Notes string `json:"notes"`
	}
	_ = decodeJSON(r, &req)
	res, err := s.DB.Exec(`
		UPDATE enrollment_submissions SET status = 'rejected', notes = ?, reviewed_at = ?
		WHERE id = ? AND org_id = ? AND status = 'pending'
	`, cleanStr(req.Notes), nowISO(), id, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore rifiuto domanda")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Domanda pendente non trovata")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "rejected"})
}
