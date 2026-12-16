package api

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Rinascimento-Tech/miaasd/internal/auth"
	"github.com/Rinascimento-Tech/miaasd/internal/tabular"
)

// --- #13: Venues & Spaces Management ---

type Venue struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	SpaceName string `json:"space_name"`
	Address   string `json:"address"`
	Capacity  int    `json:"capacity"`
	Notes     string `json:"notes"`
}

func (s *Server) handleListVenues(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	rows, err := s.DB.Query(`SELECT id, name, space_name, address, capacity, notes FROM venues WHERE org_id = ? ORDER BY name, space_name`, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore caricamento sedi")
		return
	}
	defer rows.Close()
	out := []Venue{}
	for rows.Next() {
		var v Venue
		if err := rows.Scan(&v.ID, &v.Name, &v.SpaceName, &v.Address, &v.Capacity, &v.Notes); err == nil {
			out = append(out, v)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateVenue(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var v Venue
	if err := decodeJSON(r, &v); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	v.Name = cleanStr(v.Name)
	if v.Name == "" {
		writeError(w, http.StatusBadRequest, "Nome impianto/palestra obbligatorio")
		return
	}
	v.ID = newID()
	_, err := s.DB.Exec(`
		INSERT INTO venues (id, org_id, name, space_name, address, capacity, notes, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, v.ID, p.OrgID, v.Name, cleanStr(v.SpaceName), cleanStr(v.Address), v.Capacity, cleanStr(v.Notes), nowISO())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore creazione sede")
		return
	}
	writeJSON(w, http.StatusCreated, v)
}

func (s *Server) handleDeleteVenue(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	id := r.PathValue("id")
	res, err := s.DB.Exec(`DELETE FROM venues WHERE id = ? AND org_id = ?`, id, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore eliminazione sede")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Sede non trovata")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func parseEventTime(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	for _, layout := range []string{"2006-01-02T15:04", time.RFC3339, "2006-01-02 15:04"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func (s *Server) checkVenueConflict(orgID, venueID, startsAt, endsAt string) (string, bool) {
	if venueID == "" {
		return "", false
	}
	st, ok := parseEventTime(startsAt)
	if !ok {
		return "", false
	}
	en, ok2 := parseEventTime(endsAt)
	if !ok2 || !en.After(st) {
		en = st.Add(time.Hour)
	}

	rows, err := s.DB.Query(`SELECT title, starts_at, ends_at FROM events WHERE org_id = ? AND venue_id = ?`, orgID, venueID)
	if err != nil {
		return "", false
	}
	defer rows.Close()
	for rows.Next() {
		var title, es, ee string
		if err := rows.Scan(&title, &es, &ee); err != nil {
			continue
		}
		est, ok := parseEventTime(es)
		if !ok {
			continue
		}
		een, ok2 := parseEventTime(ee)
		if !ok2 || !een.After(est) {
			een = est.Add(time.Hour)
		}
		if st.Before(een) && en.After(est) {
			return title + " (" + es + ")", true
		}
	}
	return "", false
}

// --- #13: Monthly Attendance-by-Person Analytics ---

type AttendanceAnalyticsRow struct {
	AthleteID     string  `json:"athlete_id"`
	AthleteName   string  `json:"athlete_name"`
	EventsCount   int     `json:"events_count"`
	Present       int     `json:"present"`
	Absent        int     `json:"absent"`
	Excused       int     `json:"excused"`
	TotalHours    float64 `json:"total_hours"`
	AttendancePct float64 `json:"attendance_pct"`
}

func (s *Server) handleAttendanceAnalytics(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	month := cleanStr(r.URL.Query().Get("month"))
	if month == "" {
		month = time.Now().Format("2006-01")
	}
	format := strings.ToLower(cleanStr(r.URL.Query().Get("format")))

	rows, err := s.DB.Query(`
		SELECT a.id, a.last_name || ' ' || a.first_name, att.status, e.starts_at, e.ends_at
		FROM attendances att
		JOIN athletes a ON a.id = att.athlete_id
		JOIN events e ON e.id = att.event_id
		WHERE e.org_id = ? AND e.starts_at LIKE ?
		ORDER BY a.last_name ASC, a.first_name ASC
	`, p.OrgID, month+"%")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore calcolo presenze")
		return
	}
	defer rows.Close()

	byAthlete := map[string]*AttendanceAnalyticsRow{}
	var order []string
	for rows.Next() {
		var aid, name, status, stStr, enStr string
		if err := rows.Scan(&aid, &name, &status, &stStr, &enStr); err != nil {
			continue
		}
		row, ok := byAthlete[aid]
		if !ok {
			row = &AttendanceAnalyticsRow{AthleteID: aid, AthleteName: name}
			byAthlete[aid] = row
			order = append(order, aid)
		}
		row.EventsCount++
		switch status {
		case "present":
			row.Present++
			hrs := 1.0
			if st, ok1 := parseEventTime(stStr); ok1 {
				if en, ok2 := parseEventTime(enStr); ok2 && en.After(st) {
					hrs = en.Sub(st).Hours()
				}
			}
			row.TotalHours += hrs
		case "absent":
			row.Absent++
		case "excused":
			row.Excused++
		}
	}

	out := make([]AttendanceAnalyticsRow, 0, len(order))
	var exportRows [][]string
	for _, aid := range order {
		r := byAthlete[aid]
		if r.EventsCount > 0 {
			r.AttendancePct = float64(r.Present*1000/r.EventsCount) / 10.0
		}
		r.TotalHours = float64(int(r.TotalHours*10+0.5)) / 10.0
		out = append(out, *r)
		exportRows = append(exportRows, []string{
			r.AthleteName,
			fmt.Sprintf("%d", r.EventsCount),
			fmt.Sprintf("%d", r.Present),
			fmt.Sprintf("%d", r.Absent),
			fmt.Sprintf("%d", r.Excused),
			fmt.Sprintf("%.1f", r.TotalHours),
			fmt.Sprintf("%.1f%%", r.AttendancePct),
		})
	}

	headers := []string{"Atleta", "Eventi", "Presente", "Assente", "Giustificato", "Ore totali", "% Presenza"}
	if format == "xlsx" {
		var buf bytes.Buffer
		_ = tabular.WriteXLSX(&buf, "Presenze "+month, headers, exportRows)
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="miaasd-presenze-%s.xlsx"`, month))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(buf.Bytes())
		return
	}
	if format == "csv" {
		var buf bytes.Buffer
		_ = tabular.WriteCSV(&buf, headers, exportRows)
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="miaasd-presenze-%s.csv"`, month))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(buf.Bytes())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// --- #14: Smart Signed QR Code Check-in ---

func (s *Server) orgQRSecret(orgID string) (string, error) {
	var sec string
	_ = s.DB.QueryRow(`SELECT qr_secret FROM organizations WHERE id = ?`, orgID).Scan(&sec)
	if sec != "" {
		return sec, nil
	}
	sec, err := auth.NewToken()
	if err != nil {
		return "", err
	}
	_, _ = s.DB.Exec(`UPDATE organizations SET qr_secret = ? WHERE id = ?`, sec, orgID)
	return sec, nil
}

func signQRPayload(secret, orgID, athleteID string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(orgID + ":" + athleteID))
	sig := hex.EncodeToString(mac.Sum(nil))[:24]
	return fmt.Sprintf("miaasd:v1:%s:%s:%s", orgID, athleteID, sig)
}

func (s *Server) handleGetAthleteQR(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	athleteID := r.PathValue("id")
	if p.Role == "coach" && !s.coachCanAccessAthlete(p, athleteID) {
		writeError(w, http.StatusForbidden, "Permessi insufficienti per questo atleta")
		return
	}
	var name string
	if err := s.DB.QueryRow(`SELECT first_name || ' ' || last_name FROM athletes WHERE id = ? AND org_id = ?`, athleteID, p.OrgID).Scan(&name); err != nil {
		writeError(w, http.StatusNotFound, "Atleta non trovato")
		return
	}
	sec, err := s.orgQRSecret(p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore chiave QR")
		return
	}
	token := signQRPayload(sec, p.OrgID, athleteID)
	writeJSON(w, http.StatusOK, map[string]string{
		"athlete_id":   athleteID,
		"athlete_name": name,
		"qr_token":     token,
	})
}

func (s *Server) handleQRCheckinScan(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var req struct {
		Token   string `json:"token"`
		EventID string `json:"event_id"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	parts := strings.Split(cleanStr(req.Token), ":")
	if len(parts) != 5 || parts[0] != "miaasd" || parts[1] != "v1" {
		writeError(w, http.StatusBadRequest, "Formato QR code non valido")
		return
	}
	orgID, athleteID, sig := parts[2], parts[3], parts[4]
	if orgID != p.OrgID {
		writeError(w, http.StatusForbidden, "QR code appartenente a un'altra società")
		return
	}
	sec, err := s.orgQRSecret(p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore verifica QR")
		return
	}
	expected := signQRPayload(sec, orgID, athleteID)
	if !hmac.Equal([]byte(cleanStr(req.Token)), []byte(expected)) || sig == "" {
		writeError(w, http.StatusUnauthorized, "Firma QR code non valida")
		return
	}

	if p.Role == "coach" && !s.coachCanAccessAthlete(p, athleteID) {
		writeError(w, http.StatusForbidden, "Atleta non appartenente ai tuoi gruppi")
		return
	}

	var athleteName, medExp string
	if err := s.DB.QueryRow(`
		SELECT a.first_name || ' ' || a.last_name,
		       COALESCE((SELECT m.expires_at FROM medical_certificates m WHERE m.athlete_id = a.id ORDER BY m.expires_at DESC, m.created_at DESC LIMIT 1), '')
		FROM athletes a WHERE a.id = ? AND a.org_id = ? AND a.status = 'active'
	`, athleteID, p.OrgID).Scan(&athleteName, &medExp); err != nil {
		writeError(w, http.StatusNotFound, "Atleta non attivo o non trovato")
		return
	}

	medStatus := computeMedicalStatus(medExp, time.Now().UTC())
	today := time.Now().Format("2006-01-02")
	var overdueOrders int
	_ = s.DB.QueryRow(`
		SELECT COUNT(*) FROM orders o
		WHERE o.org_id = ? AND o.athlete_id = ? AND o.due_date != '' AND o.due_date < ?
		  AND o.amount_cents > COALESCE((SELECT SUM(t.amount_cents) FROM transactions t WHERE t.order_id = o.id), 0)
	`, p.OrgID, athleteID, today).Scan(&overdueOrders)

	light := "green"
	reasons := []string{}
	if medStatus == "expired" || medStatus == "missing" {
		light = "red"
		reasons = append(reasons, "Certificato medico "+medStatus)
	} else if medStatus == "expiring" {
		light = "yellow"
		reasons = append(reasons, "Certificato medico in scadenza ("+medExp+")")
	}
	if overdueOrders > 0 {
		if light == "green" {
			light = "yellow"
		}
		reasons = append(reasons, fmt.Sprintf("%d quota/e scadute", overdueOrders))
	}

	attendanceRecorded := false
	creditCost := 0
	creditsDeducted := 0
	creditsRemaining := athleteAvailableCreditsQ(s.DB, p.OrgID, athleteID, today)
	creditsInsufficient := false
	eventID := cleanStr(req.EventID)
	if eventID != "" {
		var evGroupID string
		if err := s.DB.QueryRow(`SELECT COALESCE(group_id, '') FROM events WHERE id = ? AND org_id = ?`, eventID, p.OrgID).Scan(&evGroupID); err != nil {
			writeError(w, http.StatusNotFound, "Evento non trovato")
			return
		}
		if p.Role == "coach" && (evGroupID == "" || !s.coachAssignedGroupIDs(p)[evGroupID]) {
			writeError(w, http.StatusForbidden, "Evento non appartenente ai tuoi gruppi")
			return
		}
		tx, err := s.DB.Begin()
		if err == nil {
			nowT := s.now()
			_, err = tx.Exec(`
				INSERT INTO attendances (event_id, athlete_id, status, updated_at)
				VALUES (?, ?, 'present', ?)
				ON CONFLICT(event_id, athlete_id) DO UPDATE SET status = 'present', updated_at = excluded.updated_at
			`, eventID, athleteID, nowT.UTC().Format(time.RFC3339))
			if err == nil {
				if cres, cerr := syncEventAttendanceCreditsTx(tx, p.OrgID, eventID, athleteID, "present", nowT); cerr == nil {
					creditCost = cres.CreditCost
					if cres.Delta < 0 {
						creditsDeducted = -cres.Delta
					}
					creditsRemaining = cres.Remaining
					creditsInsufficient = cres.Insufficient
				}
				if err := tx.Commit(); err == nil {
					attendanceRecorded = true
				}
			} else {
				_ = tx.Rollback()
			}
		}
		if creditsInsufficient {
			if light == "green" {
				light = "yellow"
			}
			reasons = append(reasons, fmt.Sprintf("Crediti carnet insufficienti (richiesti %d, disponibili %d)", creditCost, creditsRemaining))
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"athlete_id":           athleteID,
		"athlete_name":         athleteName,
		"status":               light, // green | yellow | red
		"medical_status":       medStatus,
		"medical_expires_at":   medExp,
		"overdue_orders":       overdueOrders,
		"reasons":              reasons,
		"attendance_recorded":  attendanceRecorded,
		"credit_cost":          creditCost,
		"credits_deducted":     creditsDeducted,
		"credits_remaining":    creditsRemaining,
		"credits_insufficient": creditsInsufficient,
	})
}
