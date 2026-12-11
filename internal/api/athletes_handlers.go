package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

type Athlete struct {
	ID               string   `json:"id"`
	FirstName        string   `json:"first_name"`
	LastName         string   `json:"last_name"`
	TaxCode          string   `json:"tax_code"`
	BirthDate        string   `json:"birth_date"`
	Email            string   `json:"email"`
	Phone            string   `json:"phone"`
	Address          string   `json:"address"`
	GuardianName     string   `json:"guardian_name"`
	GuardianTaxCode  string   `json:"guardian_tax_code"`
	GuardianEmail    string   `json:"guardian_email"`
	GuardianPhone    string   `json:"guardian_phone"`
	Notes                string   `json:"notes"`
	Status               string   `json:"status"`
	MedicalCertID        string   `json:"medical_cert_id"`
	MedicalExpiresAt     string   `json:"medical_expires_at"`
	MedicalType          string   `json:"medical_type"`
	MedicalStatus        string   `json:"medical_status"`
	MedicalAttachmentID  string            `json:"medical_attachment_id"`
	MedicalAttachmentURL string            `json:"medical_attachment_url"`
	CustomFields         map[string]string `json:"custom_fields"`
	SportsNotes          string            `json:"sports_notes"`
	SportsEvaluations    string            `json:"sports_evaluations"`
	GroupIDs             []string          `json:"group_ids"`
}

func (s *Server) handleListAthletes(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	q := strings.ToLower(cleanStr(r.URL.Query().Get("q")))
	birthYear := cleanStr(r.URL.Query().Get("birth_year"))
	now := time.Now().UTC()

	rows, err := s.DB.Query(`
		SELECT a.id, a.first_name, a.last_name, a.tax_code, a.birth_date, a.email, a.phone, a.address,
		       a.guardian_name, a.guardian_tax_code, a.guardian_email, a.guardian_phone, a.notes, a.status,
		       a.custom_fields_json, a.sports_notes, a.sports_evaluations,
		       COALESCE((SELECT m.id FROM medical_certificates m WHERE m.athlete_id = a.id ORDER BY m.expires_at DESC, m.created_at DESC LIMIT 1), ''),
		       COALESCE((SELECT m.expires_at FROM medical_certificates m WHERE m.athlete_id = a.id ORDER BY m.expires_at DESC, m.created_at DESC LIMIT 1), ''),
		       COALESCE((SELECT m.cert_type FROM medical_certificates m WHERE m.athlete_id = a.id ORDER BY m.expires_at DESC, m.created_at DESC LIMIT 1), ''),
		       COALESCE((SELECT m.attachment_id FROM medical_certificates m WHERE m.athlete_id = a.id ORDER BY m.expires_at DESC, m.created_at DESC LIMIT 1), '')
		FROM athletes a
		WHERE a.org_id = ? AND a.status = 'active'
		ORDER BY a.last_name ASC, a.first_name ASC
	`, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore caricamento atleti")
		return
	}

	out := []Athlete{}
	for rows.Next() {
		var a Athlete
		var cfJSON string
		if err := rows.Scan(
			&a.ID, &a.FirstName, &a.LastName, &a.TaxCode, &a.BirthDate, &a.Email, &a.Phone, &a.Address,
			&a.GuardianName, &a.GuardianTaxCode, &a.GuardianEmail, &a.GuardianPhone, &a.Notes, &a.Status,
			&cfJSON, &a.SportsNotes, &a.SportsEvaluations,
			&a.MedicalCertID, &a.MedicalExpiresAt, &a.MedicalType, &a.MedicalAttachmentID,
		); err != nil {
			continue
		}
		if birthYear != "" && !strings.HasPrefix(a.BirthDate, birthYear) {
			continue
		}
		if q != "" {
			hay := strings.ToLower(a.FirstName + " " + a.LastName + " " + a.TaxCode + " " + a.Email + " " + a.GuardianName)
			if !strings.Contains(hay, q) {
				continue
			}
		}
		a.CustomFields = map[string]string{}
		if strings.TrimSpace(cfJSON) != "" {
			_ = json.Unmarshal([]byte(cfJSON), &a.CustomFields)
		}
		a.MedicalStatus = computeMedicalStatus(a.MedicalExpiresAt, now)
		a.MedicalAttachmentURL = attachmentURL(a.MedicalAttachmentID)
		a.GroupIDs = []string{}
		out = append(out, a)
	}
	rows.Close()

	// Load group memberships for active season after closing first rows
	seasonID, _ := s.activeSeasonID(p.OrgID)
	groupMap := map[string][]string{}
	gmRows, err := s.DB.Query(`
		SELECT gm.athlete_id, gm.group_id
		FROM group_members gm
		JOIN groups g ON g.id = gm.group_id
		WHERE g.org_id = ? AND g.season_id = ?
	`, p.OrgID, seasonID)
	if err == nil {
		for gmRows.Next() {
			var aid, gid string
			if err := gmRows.Scan(&aid, &gid); err == nil {
				groupMap[aid] = append(groupMap[aid], gid)
			}
		}
		gmRows.Close()
	}

	for i := range out {
		if gids := groupMap[out[i].ID]; len(gids) > 0 {
			out[i].GroupIDs = gids
		}
	}

	// Coaches only see athletes in their assigned groups
	if p.Role == "coach" {
		allowedGroups := s.coachAssignedGroupIDs(p)
		filtered := []Athlete{}
		for _, a := range out {
			for _, gid := range a.GroupIDs {
				if allowedGroups[gid] {
					filtered = append(filtered, a)
					break
				}
			}
		}
		out = filtered
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateAthlete(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var a Athlete
	if err := decodeJSON(r, &a); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	a.FirstName = cleanStr(a.FirstName)
	a.LastName = cleanStr(a.LastName)
	if a.FirstName == "" || a.LastName == "" {
		writeError(w, http.StatusBadRequest, "Nome e cognome sono obbligatori")
		return
	}
	a.ID = newID()
	a.Status = "active"
	now := nowISO()

	_, err := s.DB.Exec(`
		INSERT INTO athletes (
			id, org_id, first_name, last_name, tax_code, birth_date, email, phone, address,
			guardian_name, guardian_tax_code, guardian_email, guardian_phone, notes, status, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'active', ?)
	`, a.ID, p.OrgID, a.FirstName, a.LastName, strings.ToUpper(cleanStr(a.TaxCode)), cleanStr(a.BirthDate),
		cleanStr(a.Email), cleanStr(a.Phone), cleanStr(a.Address),
		cleanStr(a.GuardianName), strings.ToUpper(cleanStr(a.GuardianTaxCode)),
		cleanStr(a.GuardianEmail), cleanStr(a.GuardianPhone), cleanStr(a.Notes), now)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore creazione atleta")
		return
	}

	if a.MedicalExpiresAt != "" {
		ct := cleanStr(a.MedicalType)
		if ct == "" {
			ct = "non_agonistico"
		}
		_, _ = s.DB.Exec(`
			INSERT INTO medical_certificates (id, org_id, athlete_id, cert_type, expires_at, created_at)
			VALUES (?, ?, ?, ?, ?, ?)
		`, newID(), p.OrgID, a.ID, ct, cleanStr(a.MedicalExpiresAt), now)
	}

	for _, gid := range a.GroupIDs {
		_, _ = s.DB.Exec(`INSERT OR IGNORE INTO group_members (group_id, athlete_id, joined_at) VALUES (?, ?, ?)`, gid, a.ID, now)
	}

	a.MedicalStatus = computeMedicalStatus(a.MedicalExpiresAt, time.Now().UTC())
	if a.GroupIDs == nil {
		a.GroupIDs = []string{}
	}
	writeJSON(w, http.StatusCreated, a)
}

func (s *Server) handleUpdateAthlete(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	id := r.PathValue("id")
	var a Athlete
	if err := decodeJSON(r, &a); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	a.FirstName = cleanStr(a.FirstName)
	a.LastName = cleanStr(a.LastName)
	if a.FirstName == "" || a.LastName == "" {
		writeError(w, http.StatusBadRequest, "Nome e cognome sono obbligatori")
		return
	}
	res, err := s.DB.Exec(`
		UPDATE athletes
		SET first_name = ?, last_name = ?, tax_code = ?, birth_date = ?, email = ?, phone = ?, address = ?,
		    guardian_name = ?, guardian_tax_code = ?, guardian_email = ?, guardian_phone = ?, notes = ?
		WHERE id = ? AND org_id = ?
	`, a.FirstName, a.LastName, strings.ToUpper(cleanStr(a.TaxCode)), cleanStr(a.BirthDate),
		cleanStr(a.Email), cleanStr(a.Phone), cleanStr(a.Address),
		cleanStr(a.GuardianName), strings.ToUpper(cleanStr(a.GuardianTaxCode)),
		cleanStr(a.GuardianEmail), cleanStr(a.GuardianPhone), cleanStr(a.Notes), id, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore aggiornamento atleta")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Atleta non trovato")
		return
	}
	a.ID = id
	writeJSON(w, http.StatusOK, a)
}

func (s *Server) handleDeleteAthlete(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	id := r.PathValue("id")
	res, err := s.DB.Exec(`UPDATE athletes SET status = 'archived' WHERE id = ? AND org_id = ?`, id, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore archiviazione atleta")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Atleta non trovato")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type medicalCertRequest struct {
	CertType  string `json:"cert_type"`
	IssuedAt  string `json:"issued_at"`
	ExpiresAt string `json:"expires_at"`
	Notes     string `json:"notes"`
}

func (s *Server) handleAddMedicalCert(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	athleteID := r.PathValue("id")
	var req medicalCertRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	req.ExpiresAt = cleanStr(req.ExpiresAt)
	if req.ExpiresAt == "" {
		writeError(w, http.StatusBadRequest, "Data di scadenza obbligatoria (AAAA-MM-GG)")
		return
	}
	if req.CertType != "agonistico" && req.CertType != "non_agonistico" {
		req.CertType = "non_agonistico"
	}

	var exists int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM athletes WHERE id = ? AND org_id = ?`, athleteID, p.OrgID).Scan(&exists); err != nil || exists == 0 {
		writeError(w, http.StatusNotFound, "Atleta non trovato")
		return
	}

	id := newID()
	_, err := s.DB.Exec(`
		INSERT INTO medical_certificates (id, org_id, athlete_id, cert_type, issued_at, expires_at, notes, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, id, p.OrgID, athleteID, req.CertType, cleanStr(req.IssuedAt), req.ExpiresAt, cleanStr(req.Notes), nowISO())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore salvataggio certificato")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":         id,
		"cert_type":  req.CertType,
		"expires_at": req.ExpiresAt,
		"status":     computeMedicalStatus(req.ExpiresAt, time.Now().UTC()),
	})
}

type Group struct {
	ID           string `json:"id"`
	SeasonID     string `json:"season_id"`
	Name         string `json:"name"`
	Sport        string `json:"sport"`
	CoachName    string `json:"coach_name"`
	ScheduleNote string `json:"schedule_note"`
	MembersCount int    `json:"members_count"`
}

func (s *Server) handleListGroups(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	seasonID, err := s.activeSeasonID(p.OrgID)
	if err != nil {
		writeJSON(w, http.StatusOK, []Group{})
		return
	}
	var coachAllowed map[string]bool
	if p.Role == "coach" {
		coachAllowed = s.coachAssignedGroupIDs(p)
	}
	rows, err := s.DB.Query(`
		SELECT g.id, g.season_id, g.name, g.sport, g.coach_name, g.schedule_note,
		       (SELECT COUNT(*) FROM group_members gm JOIN athletes a ON a.id = gm.athlete_id WHERE gm.group_id = g.id AND a.status = 'active')
		FROM groups g
		WHERE g.org_id = ? AND g.season_id = ?
		ORDER BY g.name ASC
	`, p.OrgID, seasonID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore caricamento gruppi")
		return
	}
	defer rows.Close()

	out := []Group{}
	for rows.Next() {
		var g Group
		if err := rows.Scan(&g.ID, &g.SeasonID, &g.Name, &g.Sport, &g.CoachName, &g.ScheduleNote, &g.MembersCount); err == nil {
			if coachAllowed != nil && !coachAllowed[g.ID] {
				continue
			}
			out = append(out, g)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateGroup(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	seasonID, err := s.activeSeasonID(p.OrgID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Nessuna stagione attiva")
		return
	}
	var g Group
	if err := decodeJSON(r, &g); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	g.Name = cleanStr(g.Name)
	if g.Name == "" {
		writeError(w, http.StatusBadRequest, "Nome gruppo obbligatorio")
		return
	}
	g.ID = newID()
	g.SeasonID = seasonID
	_, err = s.DB.Exec(`
		INSERT INTO groups (id, org_id, season_id, name, sport, coach_name, schedule_note, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, g.ID, p.OrgID, seasonID, g.Name, cleanStr(g.Sport), cleanStr(g.CoachName), cleanStr(g.ScheduleNote), nowISO())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore creazione gruppo")
		return
	}
	writeJSON(w, http.StatusCreated, g)
}

func (s *Server) handleDeleteGroup(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	id := r.PathValue("id")
	res, err := s.DB.Exec(`DELETE FROM groups WHERE id = ? AND org_id = ?`, id, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore eliminazione gruppo")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Gruppo non trovato")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleSetGroupMembers(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	groupID := r.PathValue("id")
	var req struct {
		AthleteIDs []string `json:"athlete_ids"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var exists int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM groups WHERE id = ? AND org_id = ?`, groupID, p.OrgID).Scan(&exists); err != nil || exists == 0 {
		writeError(w, http.StatusNotFound, "Gruppo non trovato")
		return
	}
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore transazione")
		return
	}
	defer tx.Rollback()

	_, _ = tx.Exec(`DELETE FROM group_members WHERE group_id = ?`, groupID)
	now := nowISO()
	for _, aid := range req.AthleteIDs {
		_, _ = tx.Exec(`INSERT OR IGNORE INTO group_members (group_id, athlete_id, joined_at) VALUES (?, ?, ?)`, groupID, aid, now)
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Errore salvataggio membri")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
