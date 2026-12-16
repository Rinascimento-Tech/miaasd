package api

import (
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Rinascimento-Tech/miaasd/internal/auth"
)

// --- MIAASD-32: iCal / Google Calendar Feeds, RSVP Open Windows, and Automated Carnet/Credits ---

func romeLocation() *time.Location {
	if loc, err := time.LoadLocation("Europe/Rome"); err == nil {
		return loc
	}
	return time.Local
}

func parseEventTimeInLoc(s string, loc *time.Location) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.In(loc), true
	}
	for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04:05", "2006-01-02 15:04"} {
		if t, err := time.ParseInLocation(layout, s, loc); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// --- 1. iCal / Google Calendar Feeds (RFC 5545) ---

func (s *Server) orgICalToken(orgID string) (string, error) {
	var tok string
	_ = s.DB.QueryRow(`SELECT ical_token FROM organizations WHERE id = ?`, orgID).Scan(&tok)
	if tok != "" {
		return tok, nil
	}
	tok, err := auth.NewToken()
	if err != nil {
		return "", err
	}
	if _, err := s.DB.Exec(`UPDATE organizations SET ical_token = ? WHERE id = ?`, tok, orgID); err != nil {
		return "", err
	}
	return tok, nil
}

type ICalGroupLink struct {
	GroupID   string `json:"group_id"`
	GroupName string `json:"group_name"`
	FeedURL   string `json:"feed_url"`
}

func (s *Server) buildICalLinksPayload(p *auth.Principal, tok string) map[string]any {
	seasonID, _ := s.activeSeasonID(p.OrgID)
	var coachAllowed map[string]bool
	if p.Role == "coach" {
		coachAllowed = s.coachAssignedGroupIDs(p)
	}
	groupLinks := []ICalGroupLink{}
	if seasonID != "" {
		rows, err := s.DB.Query(`SELECT id, name FROM groups WHERE org_id = ? AND season_id = ? ORDER BY name ASC`, p.OrgID, seasonID)
		if err == nil {
			for rows.Next() {
				var gid, gname string
				if err := rows.Scan(&gid, &gname); err == nil {
					if coachAllowed != nil && !coachAllowed[gid] {
						continue
					}
					groupLinks = append(groupLinks, ICalGroupLink{
						GroupID:   gid,
						GroupName: gname,
						FeedURL:   fmt.Sprintf("/api/public/ical/org/%s.ics?group_id=%s", tok, gid),
					})
				}
			}
			rows.Close()
		}
	}
	return map[string]any{
		"ical_token":  tok,
		"org_feed":    fmt.Sprintf("/api/public/ical/org/%s.ics", tok),
		"group_feeds": groupLinks,
	}
}

func (s *Server) handleGetICalLinks(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	tok, err := s.orgICalToken(p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore generazione link iCal")
		return
	}
	writeJSON(w, http.StatusOK, s.buildICalLinksPayload(p, tok))
}

func (s *Server) handleRotateICalToken(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	tok, err := auth.NewToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore rigenerazione token iCal")
		return
	}
	if _, err := s.DB.Exec(`UPDATE organizations SET ical_token = ? WHERE id = ?`, tok, p.OrgID); err != nil {
		writeError(w, http.StatusInternalServerError, "Errore salvataggio token iCal")
		return
	}
	writeJSON(w, http.StatusOK, s.buildICalLinksPayload(p, tok))
}

type icalEventItem struct {
	ID         string
	Title      string
	Location   string
	GroupName  string
	StartsAt   string
	EndsAt     string
	Notes      string
	CreditCost int
}

func (s *Server) handlePublicOrgICal(w http.ResponseWriter, r *http.Request) {
	rawTok := strings.TrimSuffix(cleanStr(r.PathValue("token")), ".ics")
	if rawTok == "" {
		writeError(w, http.StatusNotFound, "Feed calendario non trovato")
		return
	}
	var orgID, clubName string
	if err := s.DB.QueryRow(`SELECT id, name FROM organizations WHERE ical_token = ?`, rawTok).Scan(&orgID, &clubName); err != nil {
		writeError(w, http.StatusNotFound, "Feed calendario non valido")
		return
	}
	groupFilter := cleanStr(r.URL.Query().Get("group_id"))
	calName := clubName
	if groupFilter != "" {
		var gName string
		if err := s.DB.QueryRow(`SELECT name FROM groups WHERE id = ? AND org_id = ?`, groupFilter, orgID).Scan(&gName); err == nil && gName != "" {
			calName = clubName + " — " + gName
		}
	}

	var rows *sql.Rows
	var err error
	if groupFilter != "" {
		rows, err = s.DB.Query(`
			SELECT e.id, e.title,
			       CASE WHEN v.name IS NOT NULL AND v.name != ''
			            THEN v.name || CASE WHEN v.space_name != '' THEN ' — ' || v.space_name ELSE '' END
			            ELSE e.location END,
			       COALESCE(g.name, ''), e.starts_at, e.ends_at, e.notes, e.credit_cost
			FROM events e
			LEFT JOIN groups g ON g.id = e.group_id
			LEFT JOIN venues v ON v.id = e.venue_id
			WHERE e.org_id = ? AND (e.group_id = ? OR e.group_id IS NULL OR e.group_id = '')
			ORDER BY e.starts_at ASC
		`, orgID, groupFilter)
	} else {
		rows, err = s.DB.Query(`
			SELECT e.id, e.title,
			       CASE WHEN v.name IS NOT NULL AND v.name != ''
			            THEN v.name || CASE WHEN v.space_name != '' THEN ' — ' || v.space_name ELSE '' END
			            ELSE e.location END,
			       COALESCE(g.name, ''), e.starts_at, e.ends_at, e.notes, e.credit_cost
			FROM events e
			LEFT JOIN groups g ON g.id = e.group_id
			LEFT JOIN venues v ON v.id = e.venue_id
			WHERE e.org_id = ?
			ORDER BY e.starts_at ASC
		`, orgID)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore generazione calendario iCal")
		return
	}
	defer rows.Close()

	items := []icalEventItem{}
	for rows.Next() {
		var it icalEventItem
		if err := rows.Scan(&it.ID, &it.Title, &it.Location, &it.GroupName, &it.StartsAt, &it.EndsAt, &it.Notes, &it.CreditCost); err == nil {
			items = append(items, it)
		}
	}
	writeICalResponse(w, "miaasd-calendario.ics", renderICalFeed(calName, items, s.now().UTC()))
}

func (s *Server) handlePublicPortalICal(w http.ResponseWriter, r *http.Request) {
	rawTok := strings.TrimSuffix(cleanStr(r.PathValue("token")), ".ics")
	orgID, athleteID, err := s.lookupPortalToken(rawTok)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "Link calendario portale non valido o scaduto")
		return
	}
	var clubName, athleteName string
	_ = s.DB.QueryRow(`SELECT name FROM organizations WHERE id = ?`, orgID).Scan(&clubName)
	_ = s.DB.QueryRow(`SELECT first_name || ' ' || last_name FROM athletes WHERE id = ? AND org_id = ?`, athleteID, orgID).Scan(&athleteName)

	groupSet := map[string]bool{}
	gRows, err := s.DB.Query(`SELECT group_id FROM group_members WHERE athlete_id = ?`, athleteID)
	if err == nil {
		for gRows.Next() {
			var gid string
			if err := gRows.Scan(&gid); err == nil {
				groupSet[gid] = true
			}
		}
		gRows.Close()
	}

	rows, err := s.DB.Query(`
		SELECT e.id, COALESCE(e.group_id, ''), e.title,
		       CASE WHEN v.name IS NOT NULL AND v.name != ''
		            THEN v.name || CASE WHEN v.space_name != '' THEN ' — ' || v.space_name ELSE '' END
		            ELSE e.location END,
		       COALESCE(g.name, ''), e.starts_at, e.ends_at, e.notes, e.credit_cost
		FROM events e
		LEFT JOIN groups g ON g.id = e.group_id
		LEFT JOIN venues v ON v.id = e.venue_id
		WHERE e.org_id = ?
		ORDER BY e.starts_at ASC
	`, orgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore generazione calendario iCal")
		return
	}
	defer rows.Close()

	items := []icalEventItem{}
	for rows.Next() {
		var it icalEventItem
		var gid string
		if err := rows.Scan(&it.ID, &gid, &it.Title, &it.Location, &it.GroupName, &it.StartsAt, &it.EndsAt, &it.Notes, &it.CreditCost); err == nil {
			if gid == "" || groupSet[gid] {
				items = append(items, it)
			}
		}
	}

	calName := strings.TrimSpace(clubName)
	if athleteName != "" {
		calName = calName + " — " + strings.TrimSpace(athleteName)
	}
	writeICalResponse(w, "miaasd-atleta.ics", renderICalFeed(calName, items, s.now().UTC()))
}

func writeICalResponse(w http.ResponseWriter, filename, body string) {
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, filename))
	w.Header().Set("Cache-Control", "no-cache, max-age=300")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body))
}

func escapeICalText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `;`, `\;`)
	s = strings.ReplaceAll(s, `,`, `\,`)
	s = strings.ReplaceAll(s, "\n", `\n`)
	return s
}

func foldICalLine(line string) string {
	const maxOctets = 75
	if len(line) <= maxOctets {
		return line
	}
	var b strings.Builder
	cur := 0
	for i, r := range line {
		rLen := len(string(r))
		limit := maxOctets
		if b.Len() > 0 {
			limit = maxOctets - 1 // account for leading space
		}
		if cur+rLen > limit && i > 0 {
			b.WriteString("\r\n ")
			cur = 0
		}
		b.WriteRune(r)
		cur += rLen
	}
	return b.String()
}

func renderICalFeed(calName string, items []icalEventItem, dtStampUTC time.Time) string {
	loc := romeLocation()
	stamp := dtStampUTC.UTC().Format("20060102T150405Z")

	lines := []string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//MiaASD//Calendario//IT",
		"CALSCALE:GREGORIAN",
		"METHOD:PUBLISH",
		"X-WR-CALNAME:" + escapeICalText(calName),
		"X-WR-TIMEZONE:Europe/Rome",
		"BEGIN:VTIMEZONE",
		"TZID:Europe/Rome",
		"BEGIN:DAYLIGHT",
		"TZOFFSETFROM:+0100",
		"TZOFFSETTO:+0200",
		"TZNAME:CEST",
		"DTSTART:19700329T020000",
		"RRULE:FREQ=YEARLY;BYMONTH=3;BYDAY=-1SU",
		"END:DAYLIGHT",
		"BEGIN:STANDARD",
		"TZOFFSETFROM:+0200",
		"TZOFFSETTO:+0100",
		"TZNAME:CET",
		"DTSTART:19701025T030000",
		"RRULE:FREQ=YEARLY;BYMONTH=10;BYDAY=-1SU",
		"END:STANDARD",
		"END:VTIMEZONE",
	}

	for _, it := range items {
		st, ok := parseEventTimeInLoc(it.StartsAt, loc)
		if !ok {
			continue
		}
		en, ok2 := parseEventTimeInLoc(it.EndsAt, loc)
		if !ok2 || !en.After(st) {
			en = st.Add(time.Hour)
		}
		descParts := []string{}
		if it.GroupName != "" {
			descParts = append(descParts, "Gruppo: "+it.GroupName)
		}
		if it.CreditCost > 0 {
			descParts = append(descParts, fmt.Sprintf("Costo carnet: %d crediti", it.CreditCost))
		}
		if strings.TrimSpace(it.Notes) != "" {
			descParts = append(descParts, strings.TrimSpace(it.Notes))
		}

		lines = append(lines,
			"BEGIN:VEVENT",
			"UID:"+it.ID+"@miaasd",
			"DTSTAMP:"+stamp,
			"DTSTART;TZID=Europe/Rome:"+st.Format("20060102T150405"),
			"DTEND;TZID=Europe/Rome:"+en.Format("20060102T150405"),
			"SUMMARY:"+escapeICalText(it.Title),
		)
		if strings.TrimSpace(it.Location) != "" {
			lines = append(lines, "LOCATION:"+escapeICalText(strings.TrimSpace(it.Location)))
		}
		if len(descParts) > 0 {
			lines = append(lines, "DESCRIPTION:"+escapeICalText(strings.Join(descParts, "\n")))
		}
		lines = append(lines, "END:VEVENT")
	}

	lines = append(lines, "END:VCALENDAR")

	var out strings.Builder
	for _, ln := range lines {
		out.WriteString(foldICalLine(ln))
		out.WriteString("\r\n")
	}
	return out.String()
}

// --- 2. Configurable RSVP Open-Window Rules ---

type rsvpWindowEvaluation struct {
	Allowed  bool
	OpensAt  string
	ClosesAt string
	Message  string
}

func evaluateRSVPWindow(startsAt string, openDaysBefore, closeHoursBefore int, now time.Time) rsvpWindowEvaluation {
	if openDaysBefore <= 0 && closeHoursBefore <= 0 {
		return rsvpWindowEvaluation{Allowed: true}
	}
	loc := romeLocation()
	nowLoc := now.In(loc)
	st, ok := parseEventTimeInLoc(startsAt, loc)
	if !ok {
		return rsvpWindowEvaluation{Allowed: true}
	}

	var opensAt time.Time
	hasOpen := openDaysBefore > 0
	if hasOpen {
		opensAt = st.AddDate(0, 0, -openDaysBefore)
	}
	closesAt := st
	if closeHoursBefore > 0 {
		closesAt = st.Add(-time.Duration(closeHoursBefore) * time.Hour)
	}

	eval := rsvpWindowEvaluation{
		Allowed:  true,
		ClosesAt: closesAt.Format(time.RFC3339),
	}
	if hasOpen {
		eval.OpensAt = opensAt.Format(time.RFC3339)
		if nowLoc.Before(opensAt) {
			eval.Allowed = false
			eval.Message = fmt.Sprintf("Le conferme RSVP aprono il %s (%d giorni prima)", opensAt.Format("02/01/2006 15:04"), openDaysBefore)
			return eval
		}
	}
	if !nowLoc.Before(closesAt) {
		eval.Allowed = false
		if closeHoursBefore > 0 {
			eval.Message = fmt.Sprintf("Finestra RSVP chiusa dal %s (%d ore prima)", closesAt.Format("02/01/2006 15:04"), closeHoursBefore)
		} else {
			eval.Message = "Finestra RSVP chiusa (evento già iniziato)"
		}
		return eval
	}
	return eval
}

// --- 3. Automated Carnet / Credits Deduction & Refund ---

type CreditSyncResult struct {
	CreditCost   int
	Delta        int // negative = deducted, positive = refunded, 0 = unchanged
	Remaining    int
	Insufficient bool
}

type CreditLedgerEntry struct {
	ID               string `json:"id"`
	AthletePackageID string `json:"athlete_package_id"`
	AthleteID        string `json:"athlete_id"`
	EventID          string `json:"event_id"`
	EventTitle       string `json:"event_title"`
	Delta            int    `json:"delta"`
	Reason           string `json:"reason"`
	CreatedAt        string `json:"created_at"`
}

func athleteAvailableCreditsQ(q sqlQueryer, orgID, athleteID, today string) int {
	var total int
	_ = q.QueryRow(`
		SELECT COALESCE(SUM(ap.remaining_entries), 0)
		FROM athlete_packages ap
		JOIN packages pk ON pk.id = ap.package_id
		WHERE ap.org_id = ? AND ap.athlete_id = ?
		  AND pk.kind = 'entries'
		  AND ap.status = 'active'
		  AND ap.remaining_entries > 0
		  AND (ap.expires_at = '' OR ap.expires_at >= ?)
	`, orgID, athleteID, today).Scan(&total)
	return total
}

func syncEventAttendanceCreditsTx(tx *sql.Tx, orgID, eventID, athleteID, newStatus string, now time.Time) (CreditSyncResult, error) {
	var creditCost int
	if err := tx.QueryRow(`SELECT credit_cost FROM events WHERE id = ? AND org_id = ?`, eventID, orgID).Scan(&creditCost); err != nil {
		return CreditSyncResult{}, err
	}
	today := now.In(romeLocation()).Format("2006-01-02")
	if creditCost <= 0 {
		return CreditSyncResult{
			CreditCost: 0,
			Remaining:  athleteAvailableCreditsQ(tx, orgID, athleteID, today),
		}, nil
	}

	var netCharged int
	_ = tx.QueryRow(`
		SELECT COALESCE(-SUM(delta), 0)
		FROM package_credit_ledger
		WHERE org_id = ? AND event_id = ? AND athlete_id = ?
	`, orgID, eventID, athleteID).Scan(&netCharged)

	nowStr := now.UTC().Format(time.RFC3339)

	if newStatus == "present" {
		if netCharged >= creditCost {
			return CreditSyncResult{
				CreditCost: creditCost,
				Delta:      0,
				Remaining:  athleteAvailableCreditsQ(tx, orgID, athleteID, today),
			}, nil
		}
		needed := creditCost - netCharged

		type activePkg struct {
			id  string
			rem int
		}
		rows, err := tx.Query(`
			SELECT ap.id, ap.remaining_entries
			FROM athlete_packages ap
			JOIN packages pk ON pk.id = ap.package_id
			WHERE ap.org_id = ? AND ap.athlete_id = ?
			  AND pk.kind = 'entries'
			  AND ap.status = 'active'
			  AND ap.remaining_entries > 0
			  AND (ap.expires_at = '' OR ap.expires_at >= ?)
			ORDER BY CASE WHEN ap.expires_at = '' THEN 1 ELSE 0 END ASC, ap.expires_at ASC, ap.created_at ASC
		`, orgID, athleteID, today)
		if err != nil {
			return CreditSyncResult{}, err
		}
		var pkgs []activePkg
		totalAvail := 0
		for rows.Next() {
			var ap activePkg
			if err := rows.Scan(&ap.id, &ap.rem); err == nil {
				pkgs = append(pkgs, ap)
				totalAvail += ap.rem
			}
		}
		rows.Close()

		if totalAvail < needed {
			return CreditSyncResult{
				CreditCost:   creditCost,
				Delta:        0,
				Remaining:    totalAvail,
				Insufficient: true,
			}, nil
		}

		left := needed
		for _, ap := range pkgs {
			if left <= 0 {
				break
			}
			take := ap.rem
			if take > left {
				take = left
			}
			newRem := ap.rem - take
			newPkgStatus := "active"
			if newRem <= 0 {
				newPkgStatus = "exhausted"
			}
			if _, err := tx.Exec(`
				UPDATE athlete_packages
				SET remaining_entries = ?, status = ?
				WHERE id = ? AND org_id = ?
			`, newRem, newPkgStatus, ap.id, orgID); err != nil {
				return CreditSyncResult{}, err
			}
			if _, err := tx.Exec(`
				INSERT INTO package_credit_ledger (id, org_id, athlete_package_id, athlete_id, event_id, delta, reason, created_at)
				VALUES (?, ?, ?, ?, ?, ?, 'event_attendance', ?)
			`, newID(), orgID, ap.id, athleteID, eventID, -take, nowStr); err != nil {
				return CreditSyncResult{}, err
			}
			left -= take
		}

		return CreditSyncResult{
			CreditCost: creditCost,
			Delta:      -needed,
			Remaining:  totalAvail - needed,
		}, nil
	}

	// Non-present status (absent / excused / cleared): refund any credits previously deducted for this event
	if netCharged > 0 {
		type pkgCharge struct {
			pkgID   string
			charged int
		}
		rows, err := tx.Query(`
			SELECT athlete_package_id, -SUM(delta) AS charged
			FROM package_credit_ledger
			WHERE org_id = ? AND event_id = ? AND athlete_id = ?
			GROUP BY athlete_package_id
			HAVING -SUM(delta) > 0
		`, orgID, eventID, athleteID)
		if err != nil {
			return CreditSyncResult{}, err
		}
		var charges []pkgCharge
		for rows.Next() {
			var pc pkgCharge
			if err := rows.Scan(&pc.pkgID, &pc.charged); err == nil {
				charges = append(charges, pc)
			}
		}
		rows.Close()

		refunded := 0
		for _, pc := range charges {
			if _, err := tx.Exec(`
				UPDATE athlete_packages
				SET remaining_entries = remaining_entries + ?, status = 'active'
				WHERE id = ? AND org_id = ?
			`, pc.charged, pc.pkgID, orgID); err != nil {
				return CreditSyncResult{}, err
			}
			if _, err := tx.Exec(`
				INSERT INTO package_credit_ledger (id, org_id, athlete_package_id, athlete_id, event_id, delta, reason, created_at)
				VALUES (?, ?, ?, ?, ?, ?, 'event_refund', ?)
			`, newID(), orgID, pc.pkgID, athleteID, eventID, pc.charged, nowStr); err != nil {
				return CreditSyncResult{}, err
			}
			refunded += pc.charged
		}
		return CreditSyncResult{
			CreditCost: creditCost,
			Delta:      refunded,
			Remaining:  athleteAvailableCreditsQ(tx, orgID, athleteID, today),
		}, nil
	}

	return CreditSyncResult{
		CreditCost: creditCost,
		Delta:      0,
		Remaining:  athleteAvailableCreditsQ(tx, orgID, athleteID, today),
	}, nil
}

func (s *Server) handleListPackageCreditLedger(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	pkgID := r.PathValue("id")
	var athleteID string
	if err := s.DB.QueryRow(`SELECT athlete_id FROM athlete_packages WHERE id = ? AND org_id = ?`, pkgID, p.OrgID).Scan(&athleteID); err != nil {
		writeError(w, http.StatusNotFound, "Abbonamento non trovato")
		return
	}
	if p.Role == "coach" && !s.coachCanAccessAthlete(p, athleteID) {
		writeError(w, http.StatusForbidden, "Permessi insufficienti per questo atleta")
		return
	}
	rows, err := s.DB.Query(`
		SELECT l.id, l.athlete_package_id, l.athlete_id, l.event_id, COALESCE(e.title, ''), l.delta, l.reason, l.created_at
		FROM package_credit_ledger l
		LEFT JOIN events e ON e.id = l.event_id
		WHERE l.org_id = ? AND l.athlete_package_id = ?
		ORDER BY l.created_at DESC
		LIMIT 100
	`, p.OrgID, pkgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore caricamento movimenti crediti")
		return
	}
	defer rows.Close()
	out := []CreditLedgerEntry{}
	for rows.Next() {
		var entry CreditLedgerEntry
		if err := rows.Scan(&entry.ID, &entry.AthletePackageID, &entry.AthleteID, &entry.EventID, &entry.EventTitle, &entry.Delta, &entry.Reason, &entry.CreatedAt); err == nil {
			out = append(out, entry)
		}
	}
	writeJSON(w, http.StatusOK, out)
}
