package api

import (
	"database/sql"
	"net/http"
)

type Event struct {
	ID           string `json:"id"`
	SeasonID     string `json:"season_id"`
	GroupID      string `json:"group_id"`
	GroupName    string `json:"group_name"`
	Title        string `json:"title"`
	Location     string `json:"location"`
	StartsAt     string `json:"starts_at"`
	EndsAt       string `json:"ends_at"`
	Notes        string `json:"notes"`
	PresentCount int    `json:"present_count"`
}

func (s *Server) handleListEvents(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	seasonID, err := s.activeSeasonID(p.OrgID)
	if err != nil {
		writeJSON(w, http.StatusOK, []Event{})
		return
	}
	var coachAllowed map[string]bool
	if p.Role == "coach" {
		coachAllowed = s.coachAssignedGroupIDs(p)
	}
	rows, err := s.DB.Query(`
		SELECT e.id, e.season_id, COALESCE(e.group_id, ''), COALESCE(g.name, ''),
		       e.title, e.location, e.starts_at, e.ends_at, e.notes,
		       (SELECT COUNT(*) FROM attendances att WHERE att.event_id = e.id AND att.status = 'present')
		FROM events e
		LEFT JOIN groups g ON g.id = e.group_id
		WHERE e.org_id = ? AND e.season_id = ?
		ORDER BY e.starts_at DESC
	`, p.OrgID, seasonID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore caricamento calendario")
		return
	}
	defer rows.Close()

	out := []Event{}
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.ID, &e.SeasonID, &e.GroupID, &e.GroupName, &e.Title, &e.Location, &e.StartsAt, &e.EndsAt, &e.Notes, &e.PresentCount); err == nil {
			if coachAllowed != nil && e.GroupID != "" && !coachAllowed[e.GroupID] {
				continue
			}
			out = append(out, e)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateEvent(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	seasonID, err := s.activeSeasonID(p.OrgID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Nessuna stagione attiva")
		return
	}
	var e Event
	if err := decodeJSON(r, &e); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	e.Title = cleanStr(e.Title)
	e.StartsAt = cleanStr(e.StartsAt)
	if e.Title == "" || e.StartsAt == "" {
		writeError(w, http.StatusBadRequest, "Titolo e data/ora inizio sono obbligatori")
		return
	}
	e.ID = newID()
	e.SeasonID = seasonID
	var groupID any
	if cleanStr(e.GroupID) != "" {
		gid := cleanStr(e.GroupID)
		if p.Role == "coach" && !s.coachAssignedGroupIDs(p)[gid] {
			writeError(w, http.StatusForbidden, "Non sei assegnato a questo gruppo")
			return
		}
		groupID = gid
	} else if p.Role == "coach" {
		writeError(w, http.StatusForbidden, "Gli allenatori possono creare eventi solo per i propri gruppi")
		return
	}
	_, err = s.DB.Exec(`
		INSERT INTO events (id, org_id, season_id, group_id, title, location, starts_at, ends_at, notes, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, e.ID, p.OrgID, seasonID, groupID, e.Title, cleanStr(e.Location), e.StartsAt, cleanStr(e.EndsAt), cleanStr(e.Notes), nowISO())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore creazione evento")
		return
	}
	writeJSON(w, http.StatusCreated, e)
}

func (s *Server) handleDeleteEvent(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	id := r.PathValue("id")
	if p.Role == "coach" {
		var groupID sql.NullString
		if err := s.DB.QueryRow(`SELECT group_id FROM events WHERE id = ? AND org_id = ?`, id, p.OrgID).Scan(&groupID); err != nil {
			writeError(w, http.StatusNotFound, "Evento non trovato")
			return
		}
		if !groupID.Valid || !s.coachAssignedGroupIDs(p)[groupID.String] {
			writeError(w, http.StatusForbidden, "Non sei assegnato al gruppo di questo evento")
			return
		}
	}
	res, err := s.DB.Exec(`DELETE FROM events WHERE id = ? AND org_id = ?`, id, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore eliminazione evento")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Evento non trovato")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type AttendanceEntry struct {
	AthleteID   string `json:"athlete_id"`
	AthleteName string `json:"athlete_name"`
	Status      string `json:"status"` // present | absent | excused | ""
}

func (s *Server) handleGetAttendance(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	eventID := r.PathValue("id")

	var groupID sql.NullString
	if err := s.DB.QueryRow(`SELECT group_id FROM events WHERE id = ? AND org_id = ?`, eventID, p.OrgID).Scan(&groupID); err != nil {
		writeError(w, http.StatusNotFound, "Evento non trovato")
		return
	}
	if p.Role == "coach" && (!groupID.Valid || !s.coachAssignedGroupIDs(p)[groupID.String]) {
		writeError(w, http.StatusForbidden, "Non sei assegnato al gruppo di questo evento")
		return
	}

	var rows *sql.Rows
	var err error
	if groupID.Valid && groupID.String != "" {
		rows, err = s.DB.Query(`
			SELECT a.id, a.first_name || ' ' || a.last_name, COALESCE(att.status, '')
			FROM group_members gm
			JOIN athletes a ON a.id = gm.athlete_id
			LEFT JOIN attendances att ON att.event_id = ? AND att.athlete_id = a.id
			WHERE gm.group_id = ? AND a.status = 'active'
			ORDER BY a.last_name, a.first_name
		`, eventID, groupID.String)
	} else {
		rows, err = s.DB.Query(`
			SELECT a.id, a.first_name || ' ' || a.last_name, COALESCE(att.status, '')
			FROM athletes a
			LEFT JOIN attendances att ON att.event_id = ? AND att.athlete_id = a.id
			WHERE a.org_id = ? AND a.status = 'active'
			ORDER BY a.last_name, a.first_name
		`, eventID, p.OrgID)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore caricamento presenze")
		return
	}
	defer rows.Close()

	out := []AttendanceEntry{}
	for rows.Next() {
		var e AttendanceEntry
		if err := rows.Scan(&e.AthleteID, &e.AthleteName, &e.Status); err == nil {
			out = append(out, e)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleSaveAttendance(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	eventID := r.PathValue("id")

	var groupID sql.NullString
	if err := s.DB.QueryRow(`SELECT group_id FROM events WHERE id = ? AND org_id = ?`, eventID, p.OrgID).Scan(&groupID); err != nil {
		writeError(w, http.StatusNotFound, "Evento non trovato")
		return
	}
	if p.Role == "coach" && (!groupID.Valid || !s.coachAssignedGroupIDs(p)[groupID.String]) {
		writeError(w, http.StatusForbidden, "Non sei assegnato al gruppo di questo evento")
		return
	}

	var req struct {
		Entries []AttendanceEntry `json:"entries"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore transazione")
		return
	}
	defer tx.Rollback()

	now := nowISO()
	for _, e := range req.Entries {
		if e.Status == "" {
			_, _ = tx.Exec(`DELETE FROM attendances WHERE event_id = ? AND athlete_id = ?`, eventID, e.AthleteID)
			continue
		}
		_, _ = tx.Exec(`
			INSERT INTO attendances (event_id, athlete_id, status, updated_at)
			VALUES (?, ?, ?, ?)
			ON CONFLICT(event_id, athlete_id) DO UPDATE SET status = excluded.status, updated_at = excluded.updated_at
		`, eventID, e.AthleteID, e.Status, now)
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Errore salvataggio presenze")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
