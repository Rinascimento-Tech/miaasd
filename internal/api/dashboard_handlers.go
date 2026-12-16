package api

import (
	"net/http"
	"time"
)

type MedicalAlert struct {
	AthleteID   string `json:"athlete_id"`
	AthleteName string `json:"athlete_name"`
	Phone       string `json:"phone"`
	ExpiresAt   string `json:"expires_at"`
	Status      string `json:"status"` // expired | expiring | missing
}

func computeMedicalStatus(expiresAt string, now time.Time) string {
	if expiresAt == "" {
		return "missing"
	}
	exp, err := time.Parse("2006-01-02", expiresAt)
	if err != nil {
		return "missing"
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	if exp.Before(today) {
		return "expired"
	}
	if exp.Before(today.AddDate(0, 0, 31)) {
		return "expiring"
	}
	return "valid"
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	seasonID, _ := s.activeSeasonID(p.OrgID)

	var athletesCount, groupsCount int
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM athletes WHERE org_id = ? AND status = 'active'`, p.OrgID).Scan(&athletesCount)
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM groups WHERE org_id = ? AND season_id = ?`, p.OrgID, seasonID).Scan(&groupsCount)

	// Medical certificate summary
	now := time.Now().UTC()
	medCounts := map[string]int{"valid": 0, "expiring": 0, "expired": 0, "missing": 0}
	alerts := []MedicalAlert{}

	rows, err := s.DB.Query(`
		SELECT a.id, a.first_name || ' ' || a.last_name,
		       CASE WHEN a.guardian_phone != '' THEN a.guardian_phone ELSE a.phone END,
		       COALESCE((SELECT MAX(m.expires_at) FROM medical_certificates m WHERE m.athlete_id = a.id), '')
		FROM athletes a
		WHERE a.org_id = ? AND a.status = 'active'
		ORDER BY a.last_name, a.first_name
	`, p.OrgID)
	if err == nil {
		for rows.Next() {
			var id, name, phone, exp string
			if err := rows.Scan(&id, &name, &phone, &exp); err == nil {
				st := computeMedicalStatus(exp, now)
				medCounts[st]++
				if st != "valid" && len(alerts) < 10 {
					alerts = append(alerts, MedicalAlert{
						AthleteID:   id,
						AthleteName: name,
						Phone:       phone,
						ExpiresAt:   exp,
						Status:      st,
					})
				}
			}
		}
		rows.Close()
	}

	// Cashflow for active season
	var totalDueCents, totalCollectedCents int64
	_ = s.DB.QueryRow(`SELECT COALESCE(SUM(amount_cents), 0) FROM orders WHERE org_id = ? AND season_id = ?`, p.OrgID, seasonID).Scan(&totalDueCents)
	_ = s.DB.QueryRow(`
		SELECT COALESCE(SUM(t.amount_cents), 0)
		FROM transactions t
		JOIN orders o ON o.id = t.order_id
		WHERE o.org_id = ? AND o.season_id = ?
	`, p.OrgID, seasonID).Scan(&totalCollectedCents)

	outstandingCents := totalDueCents - totalCollectedCents
	if outstandingCents < 0 {
		outstandingCents = 0
	}

	// Upcoming events
	type upcomingEvent struct {
		ID       string `json:"id"`
		Title    string `json:"title"`
		Location string `json:"location"`
		StartsAt string `json:"starts_at"`
	}
	upcoming := []upcomingEvent{}
	todayPrefix := now.Format("2006-01-02")
	evRows, err := s.DB.Query(`
		SELECT id, title, location, starts_at
		FROM events
		WHERE org_id = ? AND season_id = ? AND starts_at >= ?
		ORDER BY starts_at ASC LIMIT 6
	`, p.OrgID, seasonID, todayPrefix)
	if err == nil {
		defer evRows.Close()
		for evRows.Next() {
			var ev upcomingEvent
			if err := evRows.Scan(&ev.ID, &ev.Title, &ev.Location, &ev.StartsAt); err == nil {
				upcoming = append(upcoming, ev)
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"athletes_count":    athletesCount,
		"groups_count":      groupsCount,
		"medical":           medCounts,
		"medical_alerts":    alerts,
		"collected_cents":   totalCollectedCents,
		"outstanding_cents": outstandingCents,
		"total_due_cents":   totalDueCents,
		"upcoming_events":   upcoming,
	})
}
