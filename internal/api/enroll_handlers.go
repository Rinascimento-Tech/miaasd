package api

import (
	"database/sql"
	"net/http"
	"regexp"
	"strings"
)

type EnrollForm struct {
	ID              string `json:"id"`
	SeasonID        string `json:"season_id"`
	GroupID         string `json:"group_id"`
	GroupName       string `json:"group_name"`
	Slug            string `json:"slug"`
	Title           string `json:"title"`
	Description     string `json:"description"`
	DefaultFeeCents int64  `json:"default_fee_cents"`
	PrivacyText     string `json:"privacy_text"`
	IsActive        bool   `json:"is_active"`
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

func (s *Server) handleListEnrollForms(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	seasonID, err := s.activeSeasonID(p.OrgID)
	if err != nil {
		writeJSON(w, http.StatusOK, []EnrollForm{})
		return
	}
	rows, err := s.DB.Query(`
		SELECT f.id, f.season_id, COALESCE(f.group_id, ''), COALESCE(g.name, ''),
		       f.slug, f.title, f.description, f.default_fee_cents, f.privacy_text, f.is_active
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
		var active int
		if err := rows.Scan(&f.ID, &f.SeasonID, &f.GroupID, &f.GroupName, &f.Slug, &f.Title, &f.Description, &f.DefaultFeeCents, &f.PrivacyText, &active); err == nil {
			f.IsActive = active == 1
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
	f.ID = newID()
	f.SeasonID = seasonID
	f.Slug = slugify(f.Title) + "-" + f.ID[:6]
	f.IsActive = true
	if cleanStr(f.PrivacyText) == "" {
		f.PrivacyText = "Acconsento al trattamento dei dati personali ai sensi del GDPR (Reg. UE 2016/679) per finalità associative e sportive."
	}

	var groupID any
	if cleanStr(f.GroupID) != "" {
		groupID = cleanStr(f.GroupID)
	}

	_, err = s.DB.Exec(`
		INSERT INTO enrollment_forms (id, org_id, season_id, group_id, slug, title, description, default_fee_cents, privacy_text, is_active, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?)
	`, f.ID, p.OrgID, seasonID, groupID, f.Slug, f.Title, cleanStr(f.Description), f.DefaultFeeCents, f.PrivacyText, nowISO())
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
		Slug            string `json:"slug"`
		Title           string `json:"title"`
		Description     string `json:"description"`
		DefaultFeeCents int64  `json:"default_fee_cents"`
		PrivacyText     string `json:"privacy_text"`
		ClubName        string `json:"club_name"`
		SeasonName      string `json:"season_name"`
	}
	err := s.DB.QueryRow(`
		SELECT f.slug, f.title, f.description, f.default_fee_cents, f.privacy_text, o.name, s.name
		FROM enrollment_forms f
		JOIN organizations o ON o.id = f.org_id
		JOIN seasons s ON s.id = f.season_id
		WHERE f.slug = ? AND f.is_active = 1
	`, slug).Scan(&out.Slug, &out.Title, &out.Description, &out.DefaultFeeCents, &out.PrivacyText, &out.ClubName, &out.SeasonName)
	if err != nil {
		writeError(w, http.StatusNotFound, "Modulo di iscrizione non trovato o chiuso")
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handlePublicSubmitEnrollForm(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	var formID, orgID, seasonID, title string
	var groupID sql.NullString
	var defaultFee int64
	err := s.DB.QueryRow(`
		SELECT id, org_id, season_id, group_id, title, default_fee_cents
		FROM enrollment_forms WHERE slug = ? AND is_active = 1
	`, slug).Scan(&formID, &orgID, &seasonID, &groupID, &title, &defaultFee)
	if err != nil {
		writeError(w, http.StatusNotFound, "Modulo di iscrizione non trovato o chiuso")
		return
	}

	var req struct {
		FirstName        string `json:"first_name"`
		LastName         string `json:"last_name"`
		TaxCode          string `json:"tax_code"`
		BirthDate        string `json:"birth_date"`
		Email            string `json:"email"`
		Phone            string `json:"phone"`
		Address          string `json:"address"`
		GuardianName     string `json:"guardian_name"`
		GuardianTaxCode  string `json:"guardian_tax_code"`
		GuardianEmail    string `json:"guardian_email"`
		GuardianPhone    string `json:"guardian_phone"`
		MedicalExpiresAt string `json:"medical_expires_at"`
		MedicalType      string `json:"medical_type"`
		PrivacyAccepted  bool   `json:"privacy_accepted"`
	}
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
	if !req.PrivacyAccepted {
		writeError(w, http.StatusBadRequest, "È necessario accettare l'informativa privacy")
		return
	}

	athleteID := newID()
	now := nowISO()

	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore salvataggio iscrizione")
		return
	}
	defer tx.Rollback()

	_, err = tx.Exec(`
		INSERT INTO athletes (
			id, org_id, first_name, last_name, tax_code, birth_date, email, phone, address,
			guardian_name, guardian_tax_code, guardian_email, guardian_phone, status, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'active', ?)
	`, athleteID, orgID, req.FirstName, req.LastName, strings.ToUpper(cleanStr(req.TaxCode)), cleanStr(req.BirthDate),
		cleanStr(req.Email), cleanStr(req.Phone), cleanStr(req.Address),
		cleanStr(req.GuardianName), strings.ToUpper(cleanStr(req.GuardianTaxCode)),
		cleanStr(req.GuardianEmail), cleanStr(req.GuardianPhone), now)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore registrazione atleta")
		return
	}

	if groupID.Valid && groupID.String != "" {
		_, _ = tx.Exec(`INSERT OR IGNORE INTO group_members (group_id, athlete_id, joined_at) VALUES (?, ?, ?)`, groupID.String, athleteID, now)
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
		`, newID(), orgID, seasonID, athleteID, title, defaultFee, now)
	}

	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Errore conferma iscrizione")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"status":     "ok",
		"athlete_id": athleteID,
		"message":    "Iscrizione inviata con successo!",
	})
}
