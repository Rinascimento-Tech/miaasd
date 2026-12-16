package api

import (
	"bytes"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Rinascimento-Tech/miaasd/internal/auth"
	"github.com/Rinascimento-Tech/miaasd/internal/tabular"
)

// --- #15: Club Announcements (Bacheca) & Member/Parent PWA Portal ---

type Announcement struct {
	ID           string `json:"id"`
	GroupID      string `json:"group_id"`
	GroupName    string `json:"group_name"`
	Title        string `json:"title"`
	Body         string `json:"body"`
	AttachmentID string `json:"attachment_id"`
	CreatedBy    string `json:"created_by"`
	CreatedAt    string `json:"created_at"`
}

func (s *Server) handleListAnnouncements(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	rows, err := s.DB.Query(`
		SELECT a.id, a.group_id, COALESCE(g.name, ''), a.title, a.body, a.attachment_id, a.created_by, a.created_at
		FROM announcements a
		LEFT JOIN groups g ON g.id = a.group_id
		WHERE a.org_id = ?
		ORDER BY a.created_at DESC LIMIT 100
	`, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore caricamento bacheca")
		return
	}
	defer rows.Close()
	out := []Announcement{}
	for rows.Next() {
		var an Announcement
		if err := rows.Scan(&an.ID, &an.GroupID, &an.GroupName, &an.Title, &an.Body, &an.AttachmentID, &an.CreatedBy, &an.CreatedAt); err == nil {
			out = append(out, an)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateAnnouncement(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var an Announcement
	if err := decodeJSON(r, &an); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	an.Title = cleanStr(an.Title)
	an.Body = cleanStr(an.Body)
	an.GroupID = cleanStr(an.GroupID)
	if an.Title == "" || an.Body == "" {
		writeError(w, http.StatusBadRequest, "Titolo e testo annuncio sono obbligatori")
		return
	}
	if p.Role == "coach" {
		if an.GroupID == "" || !s.coachAssignedGroupIDs(p)[an.GroupID] {
			writeError(w, http.StatusForbidden, "Gli allenatori possono pubblicare annunci solo sui propri gruppi")
			return
		}
	}
	an.ID = newID()
	an.CreatedBy = p.Name
	an.CreatedAt = nowISO()
	_, err := s.DB.Exec(`
		INSERT INTO announcements (id, org_id, group_id, title, body, attachment_id, created_by, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, an.ID, p.OrgID, cleanStr(an.GroupID), an.Title, an.Body, cleanStr(an.AttachmentID), an.CreatedBy, an.CreatedAt)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore pubblicazione annuncio")
		return
	}
	writeJSON(w, http.StatusCreated, an)
}

func (s *Server) handleDeleteAnnouncement(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	id := r.PathValue("id")
	res, err := s.DB.Exec(`DELETE FROM announcements WHERE id = ? AND org_id = ?`, id, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore eliminazione")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Annuncio non trovato")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleCreatePortalMagicLink(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var req struct {
		AthleteID string `json:"athlete_id"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var email string
	if err := s.DB.QueryRow(`
		SELECT CASE WHEN guardian_email != '' THEN guardian_email ELSE email END
		FROM athletes WHERE id = ? AND org_id = ?
	`, req.AthleteID, p.OrgID).Scan(&email); err != nil {
		writeError(w, http.StatusNotFound, "Atleta non trovato")
		return
	}
	tok, err := auth.NewToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore generazione link")
		return
	}
	now := time.Now().UTC()
	exp := now.Add(30 * 24 * time.Hour).Format(time.RFC3339)
	_, err = s.DB.Exec(`
		INSERT INTO member_magic_links (token, org_id, athlete_id, email, expires_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`, tok, p.OrgID, req.AthleteID, email, exp, now.Format(time.RFC3339))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore salvataggio magic link")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{
		"token":      tok,
		"portal_url": "/portal/" + tok,
		"expires_at": exp,
	})
}

func (s *Server) lookupPortalToken(tok string) (orgID, athleteID string, err error) {
	var expStr string
	err = s.DB.QueryRow(`SELECT org_id, athlete_id, expires_at FROM member_magic_links WHERE token = ?`, tok).
		Scan(&orgID, &athleteID, &expStr)
	if err != nil {
		return "", "", err
	}
	exp, err := time.Parse(time.RFC3339, expStr)
	if err != nil || time.Now().UTC().After(exp) {
		return "", "", fmt.Errorf("expired")
	}
	return orgID, athleteID, nil
}

func (s *Server) handlePublicPortalOverview(w http.ResponseWriter, r *http.Request) {
	orgID, athleteID, err := s.lookupPortalToken(r.PathValue("token"))
	if err != nil {
		writeError(w, http.StatusUnauthorized, "Link portale non valido o scaduto")
		return
	}

	club, _ := s.loadClub(orgID)
	var first, last, cf, medExp, medType string
	_ = s.DB.QueryRow(`
		SELECT a.first_name, a.last_name, a.tax_code,
		       COALESCE((SELECT m.expires_at FROM medical_certificates m WHERE m.athlete_id = a.id ORDER BY m.expires_at DESC, m.created_at DESC LIMIT 1), ''),
		       COALESCE((SELECT m.cert_type FROM medical_certificates m WHERE m.athlete_id = a.id ORDER BY m.expires_at DESC, m.created_at DESC LIMIT 1), '')
		FROM athletes a WHERE a.id = ? AND a.org_id = ?
	`, athleteID, orgID).Scan(&first, &last, &cf, &medExp, &medType)

	// Athlete's groups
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

	// Upcoming events with RSVP & window rules
	type portalEvent struct {
		ID                   string `json:"id"`
		Title                string `json:"title"`
		Location             string `json:"location"`
		StartsAt             string `json:"starts_at"`
		EndsAt               string `json:"ends_at"`
		RSVP                 string `json:"rsvp"`
		RSVPOpenDaysBefore   int    `json:"rsvp_open_days_before"`
		RSVPCloseHoursBefore int    `json:"rsvp_close_hours_before"`
		RSVPAllowed          bool   `json:"rsvp_allowed"`
		RSVPOpensAt          string `json:"rsvp_opens_at,omitempty"`
		RSVPClosesAt         string `json:"rsvp_closes_at,omitempty"`
		RSVPStatusMessage    string `json:"rsvp_status_message,omitempty"`
		CreditCost           int    `json:"credit_cost"`
	}
	nowT := s.now()
	events := []portalEvent{}
	nowPrefix := nowT.UTC().Format("2006-01-02")
	eRows, err := s.DB.Query(`
		SELECT e.id, COALESCE(e.group_id, ''), e.title,
		       CASE WHEN v.name IS NOT NULL AND v.name != ''
		            THEN v.name || CASE WHEN v.space_name != '' THEN ' — ' || v.space_name ELSE '' END
		            ELSE e.location END,
		       e.starts_at, e.ends_at, COALESCE(att.status, ''),
		       e.rsvp_open_days_before, e.rsvp_close_hours_before, e.credit_cost
		FROM events e
		LEFT JOIN venues v ON v.id = e.venue_id
		LEFT JOIN attendances att ON att.event_id = e.id AND att.athlete_id = ?
		WHERE e.org_id = ? AND e.starts_at >= ?
		ORDER BY e.starts_at ASC LIMIT 20
	`, athleteID, orgID, nowPrefix)
	if err == nil {
		for eRows.Next() {
			var ev portalEvent
			var gid string
			if err := eRows.Scan(&ev.ID, &gid, &ev.Title, &ev.Location, &ev.StartsAt, &ev.EndsAt, &ev.RSVP, &ev.RSVPOpenDaysBefore, &ev.RSVPCloseHoursBefore, &ev.CreditCost); err == nil {
				if gid == "" || groupSet[gid] {
					eval := evaluateRSVPWindow(ev.StartsAt, ev.RSVPOpenDaysBefore, ev.RSVPCloseHoursBefore, nowT)
					ev.RSVPAllowed = eval.Allowed
					ev.RSVPOpensAt = eval.OpensAt
					ev.RSVPClosesAt = eval.ClosesAt
					ev.RSVPStatusMessage = eval.Message
					events = append(events, ev)
				}
			}
		}
		eRows.Close()
	}

	// Active carnet/credit packages for this athlete
	type portalPackage struct {
		ID               string `json:"id"`
		PackageName      string `json:"package_name"`
		PackageKind      string `json:"package_kind"`
		RemainingEntries int    `json:"remaining_entries"`
		ExpiresAt        string `json:"expires_at"`
		Status           string `json:"status"`
	}
	todayStr := nowT.In(romeLocation()).Format("2006-01-02")
	creditsBalance := athleteAvailableCreditsQ(s.DB, orgID, athleteID, todayStr)
	portalPackages := []portalPackage{}
	pRows, err := s.DB.Query(`
		SELECT ap.id, pk.name, pk.kind, ap.remaining_entries, ap.expires_at, ap.status
		FROM athlete_packages ap
		JOIN packages pk ON pk.id = ap.package_id
		WHERE ap.org_id = ? AND ap.athlete_id = ?
		ORDER BY ap.status ASC, ap.created_at DESC
	`, orgID, athleteID)
	if err == nil {
		for pRows.Next() {
			var pp portalPackage
			if err := pRows.Scan(&pp.ID, &pp.PackageName, &pp.PackageKind, &pp.RemainingEntries, &pp.ExpiresAt, &pp.Status); err == nil {
				portalPackages = append(portalPackages, pp)
			}
		}
		pRows.Close()
	}

	// Orders summary
	type portalOrder struct {
		ID             string                 `json:"id"`
		Title          string                 `json:"title"`
		AmountCents    int64                  `json:"amount_cents"`
		PaidCents      int64                  `json:"paid_cents"`
		RemainingCents int64                  `json:"remaining_cents"`
		Status         string                 `json:"status"`
		DueDate        string                 `json:"due_date"`
		Receipts       []publicReceiptSummary `json:"receipts"`
	}
	orders := []portalOrder{}
	oRows, err := s.DB.Query(`
		SELECT o.id, o.title, o.amount_cents,
		       COALESCE((SELECT SUM(t.amount_cents) FROM transactions t WHERE t.order_id = o.id), 0),
		       o.due_date
		FROM orders o WHERE o.org_id = ? AND o.athlete_id = ? ORDER BY o.created_at DESC
	`, orgID, athleteID)
	if err == nil {
		for oRows.Next() {
			var po portalOrder
			if err := oRows.Scan(&po.ID, &po.Title, &po.AmountCents, &po.PaidCents, &po.DueDate); err == nil {
				rem := po.AmountCents - po.PaidCents
				if rem < 0 {
					rem = 0
				}
				po.RemainingCents = rem
				switch {
				case rem == 0 && po.AmountCents > 0:
					po.Status = "paid"
				case po.PaidCents > 0:
					po.Status = "partial"
				default:
					po.Status = "unpaid"
				}
				po.Receipts = s.listOrderReceiptSummaries(orgID, po.ID)
				orders = append(orders, po)
			}
		}
		oRows.Close()
	}

	stripeCfg := s.loadStripePaymentSettings(orgID)
	stripeEnabled := stripeCfg.Enabled && strings.TrimSpace(stripeCfg.SecretKey) != ""

	// Announcements targeted to all or athlete's groups
	anns := []Announcement{}
	aRows, err := s.DB.Query(`SELECT id, group_id, title, body, created_by, created_at FROM announcements WHERE org_id = ? ORDER BY created_at DESC LIMIT 20`, orgID)
	if err == nil {
		for aRows.Next() {
			var an Announcement
			if err := aRows.Scan(&an.ID, &an.GroupID, &an.Title, &an.Body, &an.CreatedBy, &an.CreatedAt); err == nil {
				if an.GroupID == "" || groupSet[an.GroupID] {
					anns = append(anns, an)
				}
			}
		}
		aRows.Close()
	}

	sec, _ := s.orgQRSecret(orgID)
	qrToken := signQRPayload(sec, orgID, athleteID)
	portalToken := r.PathValue("token")

	writeJSON(w, http.StatusOK, map[string]any{
		"club_name":          club.Name,
		"brand_color":        club.BrandColor,
		"athlete_name":       strings.TrimSpace(first + " " + last),
		"tax_code":           cf,
		"medical_status":     computeMedicalStatus(medExp, nowT.UTC()),
		"medical_expires_at": medExp,
		"medical_type":       medType,
		"qr_token":           qrToken,
		"ical_url":           "/api/public/ical/portal/" + portalToken + ".ics",
		"credits_balance":    creditsBalance,
		"packages":           portalPackages,
		"stripe_enabled":     stripeEnabled,
		"fee_mode":           stripeCfg.FeeMode,
		"fee_percent_bps":    stripeCfg.FeePercentBps,
		"fee_fixed_cents":    stripeCfg.FeeFixedCents,
		"events":             events,
		"orders":             orders,
		"announcements":      anns,
	})
}

func (s *Server) handlePublicPortalRSVP(w http.ResponseWriter, r *http.Request) {
	orgID, athleteID, err := s.lookupPortalToken(r.PathValue("token"))
	if err != nil {
		writeError(w, http.StatusUnauthorized, "Link portale non valido")
		return
	}
	var req struct {
		EventID string `json:"event_id"`
		Status  string `json:"status"` // present | absent | excused
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Status != "present" && req.Status != "absent" && req.Status != "excused" {
		writeError(w, http.StatusBadRequest, "Stato RSVP non valido")
		return
	}
	var evGroupID, startsAt string
	var openDays, closeHours, creditCost int
	if err := s.DB.QueryRow(`
		SELECT COALESCE(group_id, ''), starts_at, rsvp_open_days_before, rsvp_close_hours_before, credit_cost
		FROM events WHERE id = ? AND org_id = ?
	`, req.EventID, orgID).Scan(&evGroupID, &startsAt, &openDays, &closeHours, &creditCost); err != nil {
		writeError(w, http.StatusNotFound, "Evento non trovato")
		return
	}
	if evGroupID != "" {
		var inGroup int
		_ = s.DB.QueryRow(`SELECT COUNT(*) FROM group_members WHERE group_id = ? AND athlete_id = ?`, evGroupID, athleteID).Scan(&inGroup)
		if inGroup == 0 {
			writeError(w, http.StatusForbidden, "Non sei iscritto al gruppo di questo evento")
			return
		}
	}
	nowT := s.now()
	eval := evaluateRSVPWindow(startsAt, openDays, closeHours, nowT)
	if !eval.Allowed {
		writeError(w, http.StatusForbidden, eval.Message)
		return
	}

	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore transazione RSVP")
		return
	}
	defer tx.Rollback()

	creditRes, err := syncEventAttendanceCreditsTx(tx, orgID, req.EventID, athleteID, req.Status, nowT)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore aggiornamento crediti carnet")
		return
	}
	if req.Status == "present" && creditRes.Insufficient {
		writeError(w, http.StatusConflict, fmt.Sprintf("Crediti carnet insufficienti: richiesti %d, disponibili %d", creditRes.CreditCost, creditRes.Remaining))
		return
	}

	_, err = tx.Exec(`
		INSERT INTO attendances (event_id, athlete_id, status, updated_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(event_id, athlete_id) DO UPDATE SET status = excluded.status, updated_at = excluded.updated_at
	`, req.EventID, athleteID, req.Status, nowT.UTC().Format(time.RFC3339))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore salvataggio RSVP")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Errore conferma RSVP")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":            req.Status,
		"credit_cost":       creditRes.CreditCost,
		"credits_delta":     creditRes.Delta,
		"credits_remaining": creditRes.Remaining,
	})
}

// --- #16: Governance Registers (Libro Soci, Registro Volontari, Assemblee/Verbali) ---

type LibroSociEntry struct {
	ID           string `json:"id"`
	MemberNumber int    `json:"member_number"`
	AthleteID    string `json:"athlete_id"`
	StaffID      string `json:"staff_id"`
	FullName     string `json:"full_name"`
	TaxCode      string `json:"tax_code"`
	MemberType   string `json:"member_type"` // ordinario | fondatore | sostenitore
	AdmittedAt   string `json:"admitted_at"`
	ResignedAt   string `json:"resigned_at"`
	FeePaid      bool   `json:"fee_paid"`
	Notes        string `json:"notes"`
}

func (s *Server) handleListLibroSoci(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	rows, err := s.DB.Query(`
		SELECT id, member_number, athlete_id, staff_id, full_name, tax_code, member_type, admitted_at, resigned_at, fee_paid, notes
		FROM libro_soci WHERE org_id = ? ORDER BY member_number ASC
	`, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore caricamento Libro Soci")
		return
	}
	defer rows.Close()
	out := []LibroSociEntry{}
	for rows.Next() {
		var e LibroSociEntry
		var fp int
		if err := rows.Scan(&e.ID, &e.MemberNumber, &e.AthleteID, &e.StaffID, &e.FullName, &e.TaxCode, &e.MemberType, &e.AdmittedAt, &e.ResignedAt, &fp, &e.Notes); err == nil {
			e.FeePaid = fp == 1
			out = append(out, e)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateLibroSoci(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var e LibroSociEntry
	if err := decodeJSON(r, &e); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	e.FullName = cleanStr(e.FullName)
	if e.FullName == "" {
		writeError(w, http.StatusBadRequest, "Nome e cognome socio obbligatori")
		return
	}
	if e.MemberType != "fondatore" && e.MemberType != "sostenitore" {
		e.MemberType = "ordinario"
	}
	if e.AdmittedAt == "" {
		e.AdmittedAt = time.Now().Format("2006-01-02")
	}
	if e.MemberNumber <= 0 {
		var maxNum int
		_ = s.DB.QueryRow(`SELECT COALESCE(MAX(member_number), 0) FROM libro_soci WHERE org_id = ?`, p.OrgID).Scan(&maxNum)
		e.MemberNumber = maxNum + 1
	}
	e.ID = newID()
	fp := 0
	if e.FeePaid {
		fp = 1
	}
	_, err := s.DB.Exec(`
		INSERT INTO libro_soci (id, org_id, member_number, athlete_id, staff_id, full_name, tax_code, member_type, admitted_at, resigned_at, fee_paid, notes, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, e.ID, p.OrgID, e.MemberNumber, cleanStr(e.AthleteID), cleanStr(e.StaffID), e.FullName, strings.ToUpper(cleanStr(e.TaxCode)),
		e.MemberType, e.AdmittedAt, cleanStr(e.ResignedAt), fp, cleanStr(e.Notes), nowISO())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore iscrizione Libro Soci")
		return
	}
	writeJSON(w, http.StatusCreated, e)
}

func (s *Server) handleBulkResignLibroSoci(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var req struct {
		IDs        []string `json:"ids"`
		ResignedAt string   `json:"resigned_at"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.ResignedAt == "" {
		req.ResignedAt = time.Now().Format("2006-01-02")
	}
	updated := 0
	for _, id := range req.IDs {
		if res, err := s.DB.Exec(`UPDATE libro_soci SET resigned_at = ? WHERE id = ? AND org_id = ?`, req.ResignedAt, id, p.OrgID); err == nil {
			if n, _ := res.RowsAffected(); n > 0 {
				updated++
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]int{"updated": updated})
}

func (s *Server) handleExportLibroSoci(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	format := strings.ToLower(cleanStr(r.URL.Query().Get("format")))
	rows, err := s.DB.Query(`
		SELECT member_number, full_name, tax_code, member_type, admitted_at, resigned_at, fee_paid, notes
		FROM libro_soci WHERE org_id = ? ORDER BY member_number ASC
	`, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore export Libro Soci")
		return
	}
	defer rows.Close()
	headers := []string{"N. Tessera", "Socio", "Codice Fiscale", "Categoria", "Data Accettazione", "Data Dimissione", "Quota Pagata", "Note"}
	var dataRows [][]string
	for rows.Next() {
		var num, fp int
		var fn, cf, mt, adm, res, notes string
		if err := rows.Scan(&num, &fn, &cf, &mt, &adm, &res, &fp, &notes); err == nil {
			paid := "No"
			if fp == 1 {
				paid = "Sì"
			}
			dataRows = append(dataRows, []string{fmt.Sprintf("%d", num), fn, cf, mt, adm, res, paid, notes})
		}
	}
	var buf bytes.Buffer
	dateStr := time.Now().Format("2006-01-02")
	if format == "xlsx" {
		_ = tabular.WriteXLSX(&buf, "Libro Soci", headers, dataRows)
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="libro-soci-%s.xlsx"`, dateStr))
	} else {
		_ = tabular.WriteCSV(&buf, headers, dataRows)
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="libro-soci-%s.csv"`, dateStr))
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

type Volunteer struct {
	ID        string `json:"id"`
	AthleteID string `json:"athlete_id"`
	StaffID   string `json:"staff_id"`
	FullName  string `json:"full_name"`
	TaxCode   string `json:"tax_code"`
	RoleDesc  string `json:"role_desc"`
	StartedAt string `json:"started_at"`
	EndedAt   string `json:"ended_at"`
	Notes     string `json:"notes"`
}

func (s *Server) handleListVolunteers(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	rows, err := s.DB.Query(`SELECT id, athlete_id, staff_id, full_name, tax_code, role_desc, started_at, ended_at, notes FROM volunteers WHERE org_id = ? ORDER BY full_name`, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore Registro Volontari")
		return
	}
	defer rows.Close()
	out := []Volunteer{}
	for rows.Next() {
		var v Volunteer
		if err := rows.Scan(&v.ID, &v.AthleteID, &v.StaffID, &v.FullName, &v.TaxCode, &v.RoleDesc, &v.StartedAt, &v.EndedAt, &v.Notes); err == nil {
			out = append(out, v)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateVolunteer(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var v Volunteer
	if err := decodeJSON(r, &v); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	v.FullName = cleanStr(v.FullName)
	if v.FullName == "" {
		writeError(w, http.StatusBadRequest, "Nome volontario obbligatorio")
		return
	}
	if v.StartedAt == "" {
		v.StartedAt = time.Now().Format("2006-01-02")
	}
	v.ID = newID()
	_, err := s.DB.Exec(`
		INSERT INTO volunteers (id, org_id, athlete_id, staff_id, full_name, tax_code, role_desc, started_at, ended_at, notes, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, v.ID, p.OrgID, cleanStr(v.AthleteID), cleanStr(v.StaffID), v.FullName, strings.ToUpper(cleanStr(v.TaxCode)),
		cleanStr(v.RoleDesc), v.StartedAt, cleanStr(v.EndedAt), cleanStr(v.Notes), nowISO())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore salvataggio volontario")
		return
	}
	writeJSON(w, http.StatusCreated, v)
}

func (s *Server) handleDeleteVolunteer(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	_, _ = s.DB.Exec(`DELETE FROM volunteers WHERE id = ? AND org_id = ?`, r.PathValue("id"), p.OrgID)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type Assembly struct {
	ID             string `json:"id"`
	Kind           string `json:"kind"` // ordinaria | straordinaria
	Title          string `json:"title"`
	HeldAt         string `json:"held_at"`
	Location       string `json:"location"`
	AttendeesCount int    `json:"attendees_count"`
	QuorumMet      bool   `json:"quorum_met"`
	Agenda         string `json:"agenda"`
	MinutesText    string `json:"minutes_text"`
}

func (s *Server) handleListAssemblies(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	rows, err := s.DB.Query(`SELECT id, kind, title, held_at, location, attendees_count, quorum_met, agenda, minutes_text FROM assemblies WHERE org_id = ? ORDER BY held_at DESC`, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore caricamento assemblee")
		return
	}
	defer rows.Close()
	out := []Assembly{}
	for rows.Next() {
		var a Assembly
		var qm int
		if err := rows.Scan(&a.ID, &a.Kind, &a.Title, &a.HeldAt, &a.Location, &a.AttendeesCount, &qm, &a.Agenda, &a.MinutesText); err == nil {
			a.QuorumMet = qm == 1
			out = append(out, a)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateAssembly(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var a Assembly
	if err := decodeJSON(r, &a); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	a.Title = cleanStr(a.Title)
	if a.Title == "" || cleanStr(a.HeldAt) == "" {
		writeError(w, http.StatusBadRequest, "Titolo e data assemblea obbligatori")
		return
	}
	if a.Kind != "straordinaria" {
		a.Kind = "ordinaria"
	}
	if cleanStr(a.MinutesText) == "" {
		a.MinutesText = fmt.Sprintf("VERBALE ASSEMBLEA %s\nData: %s\nLuogo: %s\nPresenti: %d\n\nOrdine del giorno:\n%s\n\nDeliberazioni:\nL'assemblea, constatata la regolare costituzione, approva all'unanimità.",
			strings.ToUpper(a.Kind), a.HeldAt, a.Location, a.AttendeesCount, a.Agenda)
	}
	a.ID = newID()
	qm := 0
	if a.QuorumMet {
		qm = 1
	}
	_, err := s.DB.Exec(`
		INSERT INTO assemblies (id, org_id, kind, title, held_at, location, attendees_count, quorum_met, agenda, minutes_text, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, a.ID, p.OrgID, a.Kind, a.Title, cleanStr(a.HeldAt), cleanStr(a.Location), a.AttendeesCount, qm, cleanStr(a.Agenda), a.MinutesText, nowISO())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore creazione assemblea")
		return
	}
	writeJSON(w, http.StatusCreated, a)
}

// --- #17: Staff Compensations (Co.Co.Co. sportivi) & Expense Reimbursements ---

type StaffCompensation struct {
	ID                string `json:"id"`
	StaffID           string `json:"staff_id"`
	StaffName         string `json:"staff_name"`
	StaffTaxCode      string `json:"staff_tax_code"`
	Kind              string `json:"kind"` // cococo | reimbursement
	PeriodLabel       string `json:"period_label"`
	AmountCents       int64  `json:"amount_cents"`
	PaidAt            string `json:"paid_at"`
	Signed            bool   `json:"signed"`
	Notes             string `json:"notes"`
	AnnualTotalCents  int64  `json:"annual_total_cents"`
	Threshold5kAlert  bool   `json:"threshold_5k_alert"`
	Threshold15kAlert bool   `json:"threshold_15k_alert"`
}

func (s *Server) handleListCompensations(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	year := cleanStr(r.URL.Query().Get("year"))
	if year == "" {
		year = time.Now().Format("2006")
	}

	rows, err := s.DB.Query(`
		SELECT c.id, c.staff_id, s.last_name || ' ' || s.first_name, s.tax_code,
		       c.kind, c.period_label, c.amount_cents, c.paid_at, c.signed, c.notes
		FROM staff_compensations c
		JOIN staff_members s ON s.id = c.staff_id
		WHERE c.org_id = ? AND c.paid_at LIKE ?
		ORDER BY c.paid_at DESC
	`, p.OrgID, year+"%")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore caricamento compensi")
		return
	}
	defer rows.Close()

	out := []StaffCompensation{}
	annualByStaff := map[string]int64{}
	for rows.Next() {
		var c StaffCompensation
		var sg int
		if err := rows.Scan(&c.ID, &c.StaffID, &c.StaffName, &c.StaffTaxCode, &c.Kind, &c.PeriodLabel, &c.AmountCents, &c.PaidAt, &sg, &c.Notes); err == nil {
			c.Signed = sg == 1
			if c.Kind == "cococo" {
				annualByStaff[c.StaffID] += c.AmountCents
			}
			out = append(out, c)
		}
	}
	for i := range out {
		tot := annualByStaff[out[i].StaffID]
		out[i].AnnualTotalCents = tot
		out[i].Threshold5kAlert = tot > 500000
		out[i].Threshold15kAlert = tot > 1500000
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateCompensation(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var c StaffCompensation
	if err := decodeJSON(r, &c); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if c.StaffID == "" || c.AmountCents <= 0 {
		writeError(w, http.StatusBadRequest, "Collaboratore e importo (> 0) sono obbligatori")
		return
	}
	if c.Kind != "reimbursement" {
		c.Kind = "cococo"
	}
	if c.PaidAt == "" {
		c.PaidAt = time.Now().Format("2006-01-02")
	}
	c.ID = newID()
	sg := 0
	if c.Signed {
		sg = 1
	}
	_, err := s.DB.Exec(`
		INSERT INTO staff_compensations (id, org_id, staff_id, kind, period_label, amount_cents, paid_at, signed, notes, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, c.ID, p.OrgID, c.StaffID, c.Kind, cleanStr(c.PeriodLabel), c.AmountCents, c.PaidAt, sg, cleanStr(c.Notes), nowISO())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore registrazione compenso")
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (s *Server) handleToggleCompensationSigned(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	id := r.PathValue("id")
	_, _ = s.DB.Exec(`UPDATE staff_compensations SET signed = CASE WHEN signed = 1 THEN 0 ELSE 1 END WHERE id = ? AND org_id = ?`, id, p.OrgID)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleDeleteCompensation(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	_, _ = s.DB.Exec(`DELETE FROM staff_compensations WHERE id = ? AND org_id = ?`, r.PathValue("id"), p.OrgID)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
