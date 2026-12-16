package api

import (
	"database/sql"
	"net/http"
	"time"
)

type Event struct {
	ID                   string `json:"id"`
	SeasonID             string `json:"season_id"`
	GroupID              string `json:"group_id"`
	GroupName            string `json:"group_name"`
	VenueID              string `json:"venue_id"`
	VenueName            string `json:"venue_name"`
	RecurrenceID         string `json:"recurrence_id"`
	Title                string `json:"title"`
	Location             string `json:"location"`
	StartsAt             string `json:"starts_at"`
	EndsAt               string `json:"ends_at"`
	Notes                string `json:"notes"`
	RSVPOpenDaysBefore   int    `json:"rsvp_open_days_before"`
	RSVPCloseHoursBefore int    `json:"rsvp_close_hours_before"`
	CreditCost           int    `json:"credit_cost"`
	PresentCount         int    `json:"present_count"`
	RepeatWeekdays       []int  `json:"repeat_weekdays,omitempty"`
	RepeatUntil          string `json:"repeat_until,omitempty"`
	IgnoreConflicts      bool   `json:"ignore_conflicts,omitempty"`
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
		       e.venue_id, COALESCE(v.name || CASE WHEN v.space_name != '' THEN ' — ' || v.space_name ELSE '' END, ''),
		       e.recurrence_id, e.title, e.location, e.starts_at, e.ends_at, e.notes,
		       e.rsvp_open_days_before, e.rsvp_close_hours_before, e.credit_cost,
		       (SELECT COUNT(*) FROM attendances att WHERE att.event_id = e.id AND att.status = 'present')
		FROM events e
		LEFT JOIN groups g ON g.id = e.group_id
		LEFT JOIN venues v ON v.id = e.venue_id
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
		if err := rows.Scan(&e.ID, &e.SeasonID, &e.GroupID, &e.GroupName, &e.VenueID, &e.VenueName, &e.RecurrenceID, &e.Title, &e.Location, &e.StartsAt, &e.EndsAt, &e.Notes, &e.RSVPOpenDaysBefore, &e.RSVPCloseHoursBefore, &e.CreditCost, &e.PresentCount); err == nil {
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
	venueID := cleanStr(e.VenueID)
	type occ struct{ start, end string }
	occurrences := []occ{{start: e.StartsAt, end: cleanStr(e.EndsAt)}}
	recID := ""

	if len(e.RepeatWeekdays) > 0 && cleanStr(e.RepeatUntil) != "" {
		if st, ok := parseEventTime(e.StartsAt); ok {
			if until, err := time.Parse("2006-01-02", cleanStr(e.RepeatUntil)); err == nil {
				dur := time.Hour
				if en, ok2 := parseEventTime(e.EndsAt); ok2 && en.After(st) {
					dur = en.Sub(st)
				}
				wdSet := map[time.Weekday]bool{}
				for _, d := range e.RepeatWeekdays {
					if d >= 0 && d <= 6 {
						wdSet[time.Weekday(d)] = true
					}
				}
				recID = newID()
				occurrences = nil
				cur := st
				for !cur.After(until.Add(23*time.Hour+59*time.Minute)) && len(occurrences) < 120 {
					if wdSet[cur.Weekday()] {
						occurrences = append(occurrences, occ{
							start: cur.Format("2006-01-02T15:04"),
							end:   cur.Add(dur).Format("2006-01-02T15:04"),
						})
					}
					cur = cur.AddDate(0, 0, 1)
				}
			}
		}
	}

	if venueID != "" && !e.IgnoreConflicts {
		for _, o := range occurrences {
			if conflict, has := s.checkVenueConflict(p.OrgID, venueID, o.start, o.end); has {
				writeError(w, http.StatusConflict, "Conflitto sede/spazio con evento: "+conflict)
				return
			}
		}
	}

	if e.RSVPOpenDaysBefore < 0 {
		e.RSVPOpenDaysBefore = 0
	}
	if e.RSVPCloseHoursBefore < 0 {
		e.RSVPCloseHoursBefore = 0
	}
	if e.CreditCost < 0 {
		e.CreditCost = 0
	}

	now := nowISO()
	firstID := ""
	for _, o := range occurrences {
		oid := newID()
		if firstID == "" {
			firstID = oid
		}
		_, err = s.DB.Exec(`
			INSERT INTO events (id, org_id, season_id, group_id, venue_id, recurrence_id, title, location, starts_at, ends_at, notes, rsvp_open_days_before, rsvp_close_hours_before, credit_cost, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, oid, p.OrgID, seasonID, groupID, venueID, recID, e.Title, cleanStr(e.Location), o.start, o.end, cleanStr(e.Notes), e.RSVPOpenDaysBefore, e.RSVPCloseHoursBefore, e.CreditCost, now)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Errore creazione evento")
			return
		}
	}
	e.ID = firstID
	e.RecurrenceID = recID
	writeJSON(w, http.StatusCreated, e)
}

func (s *Server) handleUpdateEvent(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	id := r.PathValue("id")

	var existingGroupID sql.NullString
	if err := s.DB.QueryRow(`SELECT group_id FROM events WHERE id = ? AND org_id = ?`, id, p.OrgID).Scan(&existingGroupID); err != nil {
		writeError(w, http.StatusNotFound, "Evento non trovato")
		return
	}
	if p.Role == "coach" && (!existingGroupID.Valid || !s.coachAssignedGroupIDs(p)[existingGroupID.String]) {
		writeError(w, http.StatusForbidden, "Non sei assegnato al gruppo di questo evento")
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
	var groupID any
	if cleanStr(e.GroupID) != "" {
		gid := cleanStr(e.GroupID)
		if p.Role == "coach" && !s.coachAssignedGroupIDs(p)[gid] {
			writeError(w, http.StatusForbidden, "Non sei assegnato a questo gruppo")
			return
		}
		groupID = gid
	} else if p.Role == "coach" {
		writeError(w, http.StatusForbidden, "Gli allenatori possono modificare eventi solo sui propri gruppi")
		return
	}
	if e.RSVPOpenDaysBefore < 0 {
		e.RSVPOpenDaysBefore = 0
	}
	if e.RSVPCloseHoursBefore < 0 {
		e.RSVPCloseHoursBefore = 0
	}
	if e.CreditCost < 0 {
		e.CreditCost = 0
	}

	_, err := s.DB.Exec(`
		UPDATE events
		SET group_id = ?, venue_id = ?, title = ?, location = ?, starts_at = ?, ends_at = ?, notes = ?,
		    rsvp_open_days_before = ?, rsvp_close_hours_before = ?, credit_cost = ?
		WHERE id = ? AND org_id = ?
	`, groupID, cleanStr(e.VenueID), e.Title, cleanStr(e.Location), e.StartsAt, cleanStr(e.EndsAt), cleanStr(e.Notes),
		e.RSVPOpenDaysBefore, e.RSVPCloseHoursBefore, e.CreditCost, id, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore aggiornamento evento")
		return
	}
	e.ID = id
	writeJSON(w, http.StatusOK, e)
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
	AthleteID        string `json:"athlete_id"`
	AthleteName      string `json:"athlete_name"`
	AthletePhone     string `json:"athlete_phone"`
	Status           string `json:"status"` // present | absent | excused | ""
	CreditsRemaining int    `json:"credits_remaining"`
	CreditsCharged   int    `json:"credits_charged"`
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
			SELECT a.id, a.first_name || ' ' || a.last_name,
			       CASE WHEN a.guardian_phone != '' THEN a.guardian_phone ELSE a.phone END,
			       COALESCE(att.status, '')
			FROM group_members gm
			JOIN athletes a ON a.id = gm.athlete_id
			LEFT JOIN attendances att ON att.event_id = ? AND att.athlete_id = a.id
			WHERE gm.group_id = ? AND a.status = 'active'
			ORDER BY a.last_name, a.first_name
		`, eventID, groupID.String)
	} else {
		rows, err = s.DB.Query(`
			SELECT a.id, a.first_name || ' ' || a.last_name,
			       CASE WHEN a.guardian_phone != '' THEN a.guardian_phone ELSE a.phone END,
			       COALESCE(att.status, '')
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
		if err := rows.Scan(&e.AthleteID, &e.AthleteName, &e.AthletePhone, &e.Status); err == nil {
			out = append(out, e)
		}
	}
	rows.Close()

	today := s.now().In(romeLocation()).Format("2006-01-02")
	for i := range out {
		out[i].CreditsRemaining = athleteAvailableCreditsQ(s.DB, p.OrgID, out[i].AthleteID, today)
		_ = s.DB.QueryRow(`
			SELECT COALESCE(-SUM(delta), 0)
			FROM package_credit_ledger
			WHERE org_id = ? AND event_id = ? AND athlete_id = ?
		`, p.OrgID, eventID, out[i].AthleteID).Scan(&out[i].CreditsCharged)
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

	nowT := s.now()
	now := nowT.UTC().Format(time.RFC3339)
	creditsDeducted := 0
	creditsRefunded := 0
	insufficientAthletes := []string{}

	for _, e := range req.Entries {
		if e.Status == "" {
			_, _ = tx.Exec(`DELETE FROM attendances WHERE event_id = ? AND athlete_id = ?`, eventID, e.AthleteID)
		} else {
			_, _ = tx.Exec(`
				INSERT INTO attendances (event_id, athlete_id, status, updated_at)
				VALUES (?, ?, ?, ?)
				ON CONFLICT(event_id, athlete_id) DO UPDATE SET status = excluded.status, updated_at = excluded.updated_at
			`, eventID, e.AthleteID, e.Status, now)
		}
		if res, err := syncEventAttendanceCreditsTx(tx, p.OrgID, eventID, e.AthleteID, e.Status, nowT); err == nil {
			if res.Delta < 0 {
				creditsDeducted += -res.Delta
			} else if res.Delta > 0 {
				creditsRefunded += res.Delta
			}
			if res.Insufficient {
				label := e.AthleteName
				if label == "" {
					label = e.AthleteID
				}
				insufficientAthletes = append(insufficientAthletes, label)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Errore salvataggio presenze")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":               "ok",
		"credits_deducted":     creditsDeducted,
		"credits_refunded":     creditsRefunded,
		"insufficient_credits": insufficientAthletes,
	})
}
