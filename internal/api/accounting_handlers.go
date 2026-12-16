package api

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Rinascimento-Tech/miaasd/internal/tabular"
)

// Standard Italian ASD/ETS cash-basis accounting categories (DM 5 marzo 2020)
var AccountingCategories = map[string]string{
	"A.01": "Quote associative e tesseramenti",
	"A.02": "Quote di frequenza / corsi sportivi",
	"A.03": "Contributi da privati e donazioni",
	"A.04": "Contributi pubblici (Comune, Regione, CONI)",
	"A.05": "Sponsorizzazioni e pubblicità",
	"A.06": "Ricavi da gare, manifestazioni e camp",
	"A.07": "Altri proventi istituzionali",
	"B.01": "Affitti palestre, campi e impianti",
	"B.02": "Compensi istruttori, allenatori e collaboratori sportivi",
	"B.03": "Rimborsi spese e trasferte",
	"B.04": "Tesseramenti federali, affiliazioni e iscrizioni gare",
	"B.05": "Materiale sportivo, divise e attrezzature",
	"B.06": "Utenze, pulizia e manutenzione impianti",
	"B.07": "Assicurazioni e visite mediche",
	"B.08": "Consulenze fiscali, legali e servizi bancari",
	"B.09": "Comunicazione, sito web e software",
	"B.10": "Spese per manifestazioni ed eventi",
	"B.11": "Altri oneri e spese generali",
}

// --- Receipt numbering helper (#11) ---

type sqlQueryer interface {
	QueryRow(query string, args ...any) *sql.Row
	Query(query string, args ...any) (*sql.Rows, error)
}

func parseReceiptSeq(num, prefix string) int {
	if !strings.HasPrefix(num, prefix) {
		return 0
	}
	s := strings.TrimPrefix(num, prefix)
	if n, err := strconv.Atoi(s); err == nil && n > 0 {
		return n
	}
	return 0
}

func (s *Server) nextReceiptNumber(orgID, dateStr string) string {
	return s.nextReceiptNumberQ(s.DB, orgID, dateStr)
}

func (s *Server) nextReceiptNumberQ(q sqlQueryer, orgID, dateStr string) string {
	var prefix string
	var startNum, yearlyReset int
	_ = q.QueryRow(`SELECT receipt_prefix, receipt_start_number, receipt_yearly_reset FROM organizations WHERE id = ?`, orgID).
		Scan(&prefix, &startNum, &yearlyReset)
	if startNum < 1 {
		startNum = 1
	}

	year := time.Now().Format("2006")
	if len(dateStr) >= 4 {
		year = dateStr[:4]
	}

	fullPrefix := prefix
	if yearlyReset == 1 {
		fullPrefix = prefix + year + "/"
	}

	maxSeq := startNum - 1
	scanMax := func(query string, args ...any) {
		rows, err := q.Query(query, args...)
		if err != nil {
			return
		}
		defer rows.Close()
		for rows.Next() {
			var rn string
			if err := rows.Scan(&rn); err == nil {
				if seq := parseReceiptSeq(rn, fullPrefix); seq > maxSeq {
					maxSeq = seq
				}
			}
		}
	}

	likePattern := fullPrefix + "%"
	scanMax(`SELECT receipt_number FROM transactions WHERE org_id = ? AND receipt_number LIKE ?`, orgID, likePattern)
	scanMax(`SELECT receipt_number FROM ledger_entries WHERE org_id = ? AND receipt_number LIKE ?`, orgID, likePattern)

	return fmt.Sprintf("%s%04d", fullPrefix, maxSeq+1)
}

func (s *Server) handleGetReceiptSettings(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var prefix string
	var startNum, yearlyReset int
	if err := s.DB.QueryRow(`SELECT receipt_prefix, receipt_start_number, receipt_yearly_reset FROM organizations WHERE id = ?`, p.OrgID).
		Scan(&prefix, &startNum, &yearlyReset); err != nil {
		writeError(w, http.StatusNotFound, "Società non trovata")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"receipt_prefix":       prefix,
		"receipt_start_number": startNum,
		"receipt_yearly_reset": yearlyReset == 1,
	})
}

func (s *Server) handleUpdateReceiptSettings(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var req struct {
		Prefix       string `json:"receipt_prefix"`
		StartNumber  int    `json:"receipt_start_number"`
		YearlyReset  bool   `json:"receipt_yearly_reset"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.StartNumber < 1 {
		req.StartNumber = 1
	}
	yr := 0
	if req.YearlyReset {
		yr = 1
	}
	_, err := s.DB.Exec(`
		UPDATE organizations SET receipt_prefix = ?, receipt_start_number = ?, receipt_yearly_reset = ? WHERE id = ?
	`, cleanStr(req.Prefix), req.StartNumber, yr, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore salvataggio impostazioni numerazione")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"receipt_prefix":       cleanStr(req.Prefix),
		"receipt_start_number": req.StartNumber,
		"receipt_yearly_reset": req.YearlyReset,
	})
}

// --- #9: Fee Templates with Installments, Packages, Discounts ---

type InstallmentSpec struct {
	Label       string `json:"label"`
	AmountCents int64  `json:"amount_cents"`
	DueDate     string `json:"due_date"`
}

type FeeTemplate struct {
	ID           string            `json:"id"`
	SeasonID     string            `json:"season_id"`
	GroupID      string            `json:"group_id"`
	GroupName    string            `json:"group_name"`
	Name         string            `json:"name"`
	TotalCents   int64             `json:"total_cents"`
	Installments []InstallmentSpec `json:"installments"`
}

func (s *Server) handleListFeeTemplates(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	seasonID, err := s.activeSeasonID(p.OrgID)
	if err != nil {
		writeJSON(w, http.StatusOK, []FeeTemplate{})
		return
	}
	rows, err := s.DB.Query(`
		SELECT ft.id, ft.season_id, ft.group_id, COALESCE(g.name, ''), ft.name, ft.total_cents, ft.installments_json
		FROM fee_templates ft
		LEFT JOIN groups g ON g.id = ft.group_id
		WHERE ft.org_id = ? AND ft.season_id = ?
		ORDER BY ft.created_at DESC
	`, p.OrgID, seasonID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore caricamento piani quota")
		return
	}
	defer rows.Close()

	out := []FeeTemplate{}
	for rows.Next() {
		var ft FeeTemplate
		var instJSON string
		if err := rows.Scan(&ft.ID, &ft.SeasonID, &ft.GroupID, &ft.GroupName, &ft.Name, &ft.TotalCents, &instJSON); err == nil {
			_ = json.Unmarshal([]byte(instJSON), &ft.Installments)
			if ft.Installments == nil {
				ft.Installments = []InstallmentSpec{}
			}
			out = append(out, ft)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateFeeTemplate(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	seasonID, err := s.activeSeasonID(p.OrgID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Nessuna stagione attiva")
		return
	}
	var ft FeeTemplate
	if err := decodeJSON(r, &ft); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ft.Name = cleanStr(ft.Name)
	if ft.Name == "" || len(ft.Installments) == 0 {
		writeError(w, http.StatusBadRequest, "Nome piano e almeno una rata sono obbligatori")
		return
	}
	var total int64
	for i := range ft.Installments {
		ft.Installments[i].Label = cleanStr(ft.Installments[i].Label)
		if ft.Installments[i].Label == "" {
			ft.Installments[i].Label = fmt.Sprintf("Rata %d", i+1)
		}
		total += ft.Installments[i].AmountCents
	}
	ft.ID = newID()
	ft.SeasonID = seasonID
	ft.TotalCents = total
	instBytes, _ := json.Marshal(ft.Installments)

	_, err = s.DB.Exec(`
		INSERT INTO fee_templates (id, org_id, season_id, group_id, name, total_cents, installments_json, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, ft.ID, p.OrgID, seasonID, cleanStr(ft.GroupID), ft.Name, ft.TotalCents, string(instBytes), nowISO())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore creazione piano quota")
		return
	}
	writeJSON(w, http.StatusCreated, ft)
}

func (s *Server) handleDeleteFeeTemplate(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	id := r.PathValue("id")
	res, err := s.DB.Exec(`DELETE FROM fee_templates WHERE id = ? AND org_id = ?`, id, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore eliminazione")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Piano quota non trovato")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleAssignFeeTemplate(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	tplID := r.PathValue("id")
	var req struct {
		GroupID    string `json:"group_id"`
		DiscountID string `json:"discount_id"`
	}
	_ = decodeJSON(r, &req)

	var seasonID, defaultGroupID, tplName, instJSON string
	if err := s.DB.QueryRow(`SELECT season_id, group_id, name, installments_json FROM fee_templates WHERE id = ? AND org_id = ?`, tplID, p.OrgID).
		Scan(&seasonID, &defaultGroupID, &tplName, &instJSON); err != nil {
		writeError(w, http.StatusNotFound, "Piano quota non trovato")
		return
	}
	groupID := cleanStr(req.GroupID)
	if groupID == "" {
		groupID = defaultGroupID
	}
	if groupID == "" {
		writeError(w, http.StatusBadRequest, "Seleziona un gruppo a cui assegnare il piano")
		return
	}

	var installments []InstallmentSpec
	_ = json.Unmarshal([]byte(instJSON), &installments)

	var discKind string
	var discVal int64
	if cleanStr(req.DiscountID) != "" {
		_ = s.DB.QueryRow(`SELECT kind, value FROM discounts WHERE id = ? AND org_id = ?`, req.DiscountID, p.OrgID).Scan(&discKind, &discVal)
	}

	aRows, err := s.DB.Query(`
		SELECT gm.athlete_id FROM group_members gm
		JOIN athletes a ON a.id = gm.athlete_id
		WHERE gm.group_id = ? AND a.org_id = ? AND a.status = 'active'
	`, groupID, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore lettura membri gruppo")
		return
	}
	var athleteIDs []string
	for aRows.Next() {
		var aid string
		if err := aRows.Scan(&aid); err == nil {
			athleteIDs = append(athleteIDs, aid)
		}
	}
	aRows.Close()

	now := nowISO()
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore avvio transazione")
		return
	}
	defer tx.Rollback()

	ordersCreated := 0
	for _, aid := range athleteIDs {
		remainingFixed := discVal
		for _, inst := range installments {
			amt := inst.AmountCents
			var discCents int64
			if discKind == "percent" && discVal > 0 {
				discCents = (amt * discVal) / 100
			} else if discKind == "fixed" && remainingFixed > 0 {
				discCents = remainingFixed
				if discCents > amt {
					discCents = amt
				}
				remainingFixed -= discCents
			}
			if discCents > amt {
				discCents = amt
			}
			finalAmt := amt - discCents
			if finalAmt <= 0 {
				continue
			}
			title := tplName + " — " + inst.Label
			if _, err := tx.Exec(`
				INSERT INTO orders (id, org_id, season_id, athlete_id, title, amount_cents, due_date, discount_id, discount_cents, deductible_730, created_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?)
			`, newID(), p.OrgID, seasonID, aid, title, finalAmt, inst.DueDate, cleanStr(req.DiscountID), discCents, now); err != nil {
				writeError(w, http.StatusInternalServerError, "Errore assegnazione quote")
				return
			}
			ordersCreated++
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Errore conferma assegnazione quote")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"athletes_count": len(athleteIDs),
		"orders_created": ordersCreated,
	})
}

type Package struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Kind         string `json:"kind"` // entries | period
	DurationDays int    `json:"duration_days"`
	TotalEntries int    `json:"total_entries"`
	PriceCents   int64  `json:"price_cents"`
	Notes        string `json:"notes"`
}

func (s *Server) handleListPackages(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	rows, err := s.DB.Query(`SELECT id, name, kind, duration_days, total_entries, price_cents, notes FROM packages WHERE org_id = ? ORDER BY name ASC`, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore caricamento pacchetti")
		return
	}
	defer rows.Close()
	out := []Package{}
	for rows.Next() {
		var pk Package
		if err := rows.Scan(&pk.ID, &pk.Name, &pk.Kind, &pk.DurationDays, &pk.TotalEntries, &pk.PriceCents, &pk.Notes); err == nil {
			out = append(out, pk)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreatePackage(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var pk Package
	if err := decodeJSON(r, &pk); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	pk.Name = cleanStr(pk.Name)
	if pk.Name == "" || pk.PriceCents <= 0 {
		writeError(w, http.StatusBadRequest, "Nome pacchetto e prezzo (> 0) sono obbligatori")
		return
	}
	if pk.Kind != "period" {
		pk.Kind = "entries"
	}
	pk.ID = newID()
	_, err := s.DB.Exec(`
		INSERT INTO packages (id, org_id, name, kind, duration_days, total_entries, price_cents, notes, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, pk.ID, p.OrgID, pk.Name, pk.Kind, pk.DurationDays, pk.TotalEntries, pk.PriceCents, cleanStr(pk.Notes), nowISO())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore creazione pacchetto")
		return
	}
	writeJSON(w, http.StatusCreated, pk)
}

func (s *Server) handleDeletePackage(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	id := r.PathValue("id")
	res, err := s.DB.Exec(`DELETE FROM packages WHERE id = ? AND org_id = ?`, id, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore eliminazione")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Pacchetto non trovato")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type AthletePackage struct {
	ID               string `json:"id"`
	AthleteID        string `json:"athlete_id"`
	AthleteName      string `json:"athlete_name"`
	PackageID        string `json:"package_id"`
	PackageName      string `json:"package_name"`
	PackageKind      string `json:"package_kind"`
	RemainingEntries int    `json:"remaining_entries"`
	StartsAt         string `json:"starts_at"`
	ExpiresAt        string `json:"expires_at"`
	Status           string `json:"status"`
}

func (s *Server) handleListAthletePackages(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	rows, err := s.DB.Query(`
		SELECT ap.id, ap.athlete_id, a.first_name || ' ' || a.last_name,
		       ap.package_id, pk.name, pk.kind, ap.remaining_entries, ap.starts_at, ap.expires_at, ap.status
		FROM athlete_packages ap
		JOIN athletes a ON a.id = ap.athlete_id
		JOIN packages pk ON pk.id = ap.package_id
		WHERE ap.org_id = ?
		ORDER BY ap.created_at DESC
	`, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore caricamento abbonamenti")
		return
	}
	defer rows.Close()
	out := []AthletePackage{}
	for rows.Next() {
		var ap AthletePackage
		if err := rows.Scan(&ap.ID, &ap.AthleteID, &ap.AthleteName, &ap.PackageID, &ap.PackageName, &ap.PackageKind, &ap.RemainingEntries, &ap.StartsAt, &ap.ExpiresAt, &ap.Status); err == nil {
			out = append(out, ap)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleAssignAthletePackage(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var req struct {
		AthleteID   string `json:"athlete_id"`
		PackageID   string `json:"package_id"`
		StartsAt    string `json:"starts_at"`
		CreateOrder bool   `json:"create_order"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var pkName, pkKind string
	var durDays, totEntries int
	var priceCents int64
	if err := s.DB.QueryRow(`SELECT name, kind, duration_days, total_entries, price_cents FROM packages WHERE id = ? AND org_id = ?`, req.PackageID, p.OrgID).
		Scan(&pkName, &pkKind, &durDays, &totEntries, &priceCents); err != nil {
		writeError(w, http.StatusNotFound, "Pacchetto non trovato")
		return
	}
	startsAt := cleanStr(req.StartsAt)
	if startsAt == "" {
		startsAt = time.Now().Format("2006-01-02")
	}
	expiresAt := ""
	if durDays > 0 {
		if t, err := time.Parse("2006-01-02", startsAt); err == nil {
			expiresAt = t.AddDate(0, 0, durDays).Format("2006-01-02")
		}
	}
	id := newID()
	now := nowISO()
	_, err := s.DB.Exec(`
		INSERT INTO athlete_packages (id, org_id, athlete_id, package_id, remaining_entries, starts_at, expires_at, status, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, 'active', ?)
	`, id, p.OrgID, req.AthleteID, req.PackageID, totEntries, startsAt, expiresAt, now)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore assegnazione pacchetto")
		return
	}
	if req.CreateOrder {
		if seasonID, err := s.activeSeasonID(p.OrgID); err == nil && priceCents > 0 {
			_, _ = s.DB.Exec(`
				INSERT INTO orders (id, org_id, season_id, athlete_id, title, amount_cents, due_date, deductible_730, created_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, 1, ?)
			`, newID(), p.OrgID, seasonID, req.AthleteID, pkName, priceCents, startsAt, now)
		}
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "expires_at": expiresAt, "remaining_entries": totEntries})
}

func (s *Server) handleConsumePackageEntry(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	id := r.PathValue("id")
	var athleteID string
	var rem int
	if err := s.DB.QueryRow(`SELECT athlete_id, remaining_entries FROM athlete_packages WHERE id = ? AND org_id = ?`, id, p.OrgID).Scan(&athleteID, &rem); err != nil {
		writeError(w, http.StatusNotFound, "Abbonamento non trovato")
		return
	}
	if p.Role == "coach" && !s.coachCanAccessAthlete(p, athleteID) {
		writeError(w, http.StatusForbidden, "Puoi scalare ingressi solo per gli atleti dei tuoi gruppi")
		return
	}
	res, err := s.DB.Exec(`
		UPDATE athlete_packages
		SET remaining_entries = remaining_entries - 1,
		    status = CASE WHEN remaining_entries - 1 <= 0 THEN 'exhausted' ELSE 'active' END
		WHERE id = ? AND org_id = ? AND remaining_entries > 0
	`, id, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore aggiornamento abbonamento")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusBadRequest, "Nessun ingresso residuo")
		return
	}
	_, _ = s.DB.Exec(`
		INSERT INTO package_credit_ledger (id, org_id, athlete_package_id, athlete_id, event_id, delta, reason, created_at)
		VALUES (?, ?, ?, ?, '', -1, 'manual_consume', ?)
	`, newID(), p.OrgID, id, athleteID, nowISO())
	var newRem int
	var status string
	_ = s.DB.QueryRow(`SELECT remaining_entries, status FROM athlete_packages WHERE id = ? AND org_id = ?`, id, p.OrgID).Scan(&newRem, &status)
	writeJSON(w, http.StatusOK, map[string]any{"remaining_entries": newRem, "status": status})
}

type Discount struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Kind  string `json:"kind"` // fixed (cents) | percent (0..100)
	Value int64  `json:"value"`
}

func (s *Server) handleListDiscounts(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	rows, err := s.DB.Query(`SELECT id, name, kind, value FROM discounts WHERE org_id = ? ORDER BY name ASC`, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore caricamento sconti")
		return
	}
	defer rows.Close()
	out := []Discount{}
	for rows.Next() {
		var d Discount
		if err := rows.Scan(&d.ID, &d.Name, &d.Kind, &d.Value); err == nil {
			out = append(out, d)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateDiscount(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var d Discount
	if err := decodeJSON(r, &d); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	d.Name = cleanStr(d.Name)
	if d.Name == "" || d.Value <= 0 {
		writeError(w, http.StatusBadRequest, "Nome sconto e valore (> 0) obbligatori")
		return
	}
	if d.Kind != "percent" {
		d.Kind = "fixed"
	}
	if d.Kind == "percent" && d.Value > 100 {
		d.Value = 100
	}
	d.ID = newID()
	_, err := s.DB.Exec(`INSERT INTO discounts (id, org_id, name, kind, value, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		d.ID, p.OrgID, d.Name, d.Kind, d.Value, nowISO())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore creazione sconto")
		return
	}
	writeJSON(w, http.StatusCreated, d)
}

func (s *Server) handleDeleteDiscount(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	id := r.PathValue("id")
	res, err := s.DB.Exec(`DELETE FROM discounts WHERE id = ? AND org_id = ?`, id, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore eliminazione sconto")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Sconto non trovato")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// --- #10: Full ASD Accounting (Wallets, Transfers, Partners, Ledger A.01-B.11) ---

type Wallet struct {
	ID                  string `json:"id"`
	Name                string `json:"name"`
	Kind                string `json:"kind"` // bank | cash | card
	InitialBalanceCents int64  `json:"initial_balance_cents"`
	CurrentBalanceCents int64  `json:"current_balance_cents"`
	IBAN                string `json:"iban"`
}

func (s *Server) handleListWallets(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	rows, err := s.DB.Query(`SELECT id, name, kind, initial_balance_cents, iban FROM wallets WHERE org_id = ? ORDER BY created_at ASC`, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore caricamento conti")
		return
	}
	out := []Wallet{}
	for rows.Next() {
		var wl Wallet
		if err := rows.Scan(&wl.ID, &wl.Name, &wl.Kind, &wl.InitialBalanceCents, &wl.IBAN); err == nil {
			wl.CurrentBalanceCents = wl.InitialBalanceCents
			out = append(out, wl)
		}
	}
	rows.Close()

	// Compute live balances from ledger_entries
	lRows, err := s.DB.Query(`SELECT wallet_id, transfer_wallet_id, entry_type, amount_cents FROM ledger_entries WHERE org_id = ?`, p.OrgID)
	if err == nil {
		deltas := map[string]int64{}
		for lRows.Next() {
			var wid, twid, et string
			var amt int64
			if err := lRows.Scan(&wid, &twid, &et, &amt); err == nil {
				switch et {
				case "income":
					deltas[wid] += amt
				case "expense":
					deltas[wid] -= amt
				case "transfer":
					deltas[wid] -= amt
					if twid != "" {
						deltas[twid] += amt
					}
				}
			}
		}
		lRows.Close()
		for i := range out {
			out[i].CurrentBalanceCents += deltas[out[i].ID]
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateWallet(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var wl Wallet
	if err := decodeJSON(r, &wl); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	wl.Name = cleanStr(wl.Name)
	if wl.Name == "" {
		writeError(w, http.StatusBadRequest, "Nome conto/cassa obbligatorio")
		return
	}
	if wl.Kind != "cash" && wl.Kind != "card" {
		wl.Kind = "bank"
	}
	wl.ID = newID()
	wl.CurrentBalanceCents = wl.InitialBalanceCents
	_, err := s.DB.Exec(`
		INSERT INTO wallets (id, org_id, name, kind, initial_balance_cents, iban, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, wl.ID, p.OrgID, wl.Name, wl.Kind, wl.InitialBalanceCents, strings.ToUpper(cleanStr(wl.IBAN)), nowISO())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore creazione conto")
		return
	}
	writeJSON(w, http.StatusCreated, wl)
}

func (s *Server) handleDeleteWallet(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	id := r.PathValue("id")
	res, err := s.DB.Exec(`DELETE FROM wallets WHERE id = ? AND org_id = ?`, id, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore eliminazione conto")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Conto non trovato")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type Partner struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"` // supplier | sponsor | entity | other
	TaxCode   string `json:"tax_code"`
	VatNumber string `json:"vat_number"`
	Email     string `json:"email"`
	Phone     string `json:"phone"`
	IBAN      string `json:"iban"`
	Notes     string `json:"notes"`
}

func (s *Server) handleListPartners(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	rows, err := s.DB.Query(`SELECT id, name, kind, tax_code, vat_number, email, phone, iban, notes FROM partners WHERE org_id = ? ORDER BY name ASC`, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore caricamento controparti")
		return
	}
	defer rows.Close()
	out := []Partner{}
	for rows.Next() {
		var pt Partner
		if err := rows.Scan(&pt.ID, &pt.Name, &pt.Kind, &pt.TaxCode, &pt.VatNumber, &pt.Email, &pt.Phone, &pt.IBAN, &pt.Notes); err == nil {
			out = append(out, pt)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreatePartner(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var pt Partner
	if err := decodeJSON(r, &pt); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	pt.Name = cleanStr(pt.Name)
	if pt.Name == "" {
		writeError(w, http.StatusBadRequest, "Nome fornitore/sponsor obbligatorio")
		return
	}
	if pt.Kind == "" {
		pt.Kind = "supplier"
	}
	pt.ID = newID()
	_, err := s.DB.Exec(`
		INSERT INTO partners (id, org_id, name, kind, tax_code, vat_number, email, phone, iban, notes, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, pt.ID, p.OrgID, pt.Name, pt.Kind, strings.ToUpper(cleanStr(pt.TaxCode)), cleanStr(pt.VatNumber),
		cleanStr(pt.Email), cleanStr(pt.Phone), strings.ToUpper(cleanStr(pt.IBAN)), cleanStr(pt.Notes), nowISO())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore creazione controparte")
		return
	}
	writeJSON(w, http.StatusCreated, pt)
}

func (s *Server) handleDeletePartner(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	id := r.PathValue("id")
	res, err := s.DB.Exec(`DELETE FROM partners WHERE id = ? AND org_id = ?`, id, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore eliminazione")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Controparte non trovata")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type LedgerEntry struct {
	ID                 string `json:"id"`
	WalletID           string `json:"wallet_id"`
	WalletName         string `json:"wallet_name"`
	TransferWalletID   string `json:"transfer_wallet_id"`
	TransferWalletName string `json:"transfer_wallet_name"`
	PartnerID          string `json:"partner_id"`
	PartnerName        string `json:"partner_name"`
	TransactionID      string `json:"transaction_id"`
	EntryType          string `json:"entry_type"` // income | expense | transfer
	Category           string `json:"category"`
	CategoryLabel      string `json:"category_label"`
	Description        string `json:"description"`
	AmountCents        int64  `json:"amount_cents"`
	VatRate            int    `json:"vat_rate"`
	VatCents           int64  `json:"vat_cents"`
	EntryDate          string `json:"entry_date"`
	Method             string `json:"method"`
	ReceiptNumber      string `json:"receipt_number"`
	Notes              string `json:"notes"`
}

func (s *Server) handleListLedger(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	year := cleanStr(r.URL.Query().Get("year"))
	walletFilter := cleanStr(r.URL.Query().Get("wallet_id"))

	query := `
		SELECT l.id, l.wallet_id, COALESCE(w1.name, ''), l.transfer_wallet_id, COALESCE(w2.name, ''),
		       l.partner_id, COALESCE(pt.name, ''), l.transaction_id, l.entry_type, l.category,
		       l.description, l.amount_cents, l.vat_rate, l.vat_cents, l.entry_date, l.method, l.receipt_number, l.notes
		FROM ledger_entries l
		LEFT JOIN wallets w1 ON w1.id = l.wallet_id
		LEFT JOIN wallets w2 ON w2.id = l.transfer_wallet_id
		LEFT JOIN partners pt ON pt.id = l.partner_id
		WHERE l.org_id = ?`
	args := []any{p.OrgID}
	if year != "" {
		query += ` AND l.entry_date LIKE ?`
		args = append(args, year+"%")
	}
	if walletFilter != "" {
		query += ` AND (l.wallet_id = ? OR l.transfer_wallet_id = ?)`
		args = append(args, walletFilter, walletFilter)
	}
	query += ` ORDER BY l.entry_date DESC, l.created_at DESC`

	rows, err := s.DB.Query(query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore caricamento prima nota")
		return
	}
	defer rows.Close()

	out := []LedgerEntry{}
	for rows.Next() {
		var le LedgerEntry
		if err := rows.Scan(
			&le.ID, &le.WalletID, &le.WalletName, &le.TransferWalletID, &le.TransferWalletName,
			&le.PartnerID, &le.PartnerName, &le.TransactionID, &le.EntryType, &le.Category,
			&le.Description, &le.AmountCents, &le.VatRate, &le.VatCents, &le.EntryDate,
			&le.Method, &le.ReceiptNumber, &le.Notes,
		); err == nil {
			le.CategoryLabel = AccountingCategories[le.Category]
			out = append(out, le)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateLedgerEntry(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var req struct {
		WalletID         string `json:"wallet_id"`
		TransferWalletID string `json:"transfer_wallet_id"`
		PartnerID        string `json:"partner_id"`
		EntryType        string `json:"entry_type"` // income | expense | transfer
		Category         string `json:"category"`
		Description      string `json:"description"`
		AmountCents      int64  `json:"amount_cents"`
		VatRate          int    `json:"vat_rate"`
		EntryDate        string `json:"entry_date"`
		Method           string `json:"method"`
		IssueReceipt     bool   `json:"issue_receipt"`
		Notes            string `json:"notes"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	req.Description = cleanStr(req.Description)
	if req.Description == "" || req.AmountCents <= 0 {
		writeError(w, http.StatusBadRequest, "Descrizione e importo (> 0) sono obbligatori")
		return
	}
	if req.EntryType != "expense" && req.EntryType != "transfer" {
		req.EntryType = "income"
	}
	if req.EntryType == "transfer" && (cleanStr(req.WalletID) == "" || cleanStr(req.TransferWalletID) == "" || req.WalletID == req.TransferWalletID) {
		writeError(w, http.StatusBadRequest, "Per un giroconto seleziona due conti diversi")
		return
	}
	if req.EntryDate == "" {
		req.EntryDate = time.Now().Format("2006-01-02")
	}
	if req.Category == "" {
		if req.EntryType == "expense" {
			req.Category = "B.11"
		} else if req.EntryType == "income" {
			req.Category = "A.07"
		} else {
			req.Category = "GIROCONTO"
		}
	}
	if req.Method == "" {
		req.Method = "bonifico"
	}

	var vatCents int64
	if req.VatRate > 0 {
		// VAT portion included in gross amount (scorporo IVA per cassa)
		vatCents = (req.AmountCents * int64(req.VatRate)) / int64(100+req.VatRate)
	}

	receiptNum := ""
	if req.IssueReceipt && req.EntryType != "transfer" {
		receiptNum = s.nextReceiptNumber(p.OrgID, req.EntryDate)
	}

	id := newID()
	_, err := s.DB.Exec(`
		INSERT INTO ledger_entries (
			id, org_id, wallet_id, transfer_wallet_id, partner_id, transaction_id,
			entry_type, category, description, amount_cents, vat_rate, vat_cents,
			entry_date, method, receipt_number, notes, created_at
		) VALUES (?, ?, ?, ?, ?, '', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, id, p.OrgID, cleanStr(req.WalletID), cleanStr(req.TransferWalletID), cleanStr(req.PartnerID),
		req.EntryType, req.Category, req.Description, req.AmountCents, req.VatRate, vatCents,
		req.EntryDate, req.Method, receiptNum, cleanStr(req.Notes), nowISO())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore registrazione movimento contabile")
		return
	}

	writeJSON(w, http.StatusCreated, LedgerEntry{
		ID:               id,
		WalletID:         cleanStr(req.WalletID),
		TransferWalletID: cleanStr(req.TransferWalletID),
		PartnerID:        cleanStr(req.PartnerID),
		EntryType:        req.EntryType,
		Category:         req.Category,
		CategoryLabel:    AccountingCategories[req.Category],
		Description:      req.Description,
		AmountCents:      req.AmountCents,
		VatRate:          req.VatRate,
		VatCents:         vatCents,
		EntryDate:        req.EntryDate,
		Method:           req.Method,
		ReceiptNumber:    receiptNum,
		Notes:            cleanStr(req.Notes),
	})
}

func (s *Server) handleDeleteLedgerEntry(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	id := r.PathValue("id")
	res, err := s.DB.Exec(`DELETE FROM ledger_entries WHERE id = ? AND org_id = ?`, id, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore eliminazione movimento")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Movimento non trovato")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// --- #11: Annual Cumulative 730 Tax Certificate & 4 Fiscal Reports ---

type Tax730Payment struct {
	ReceiptNumber string `json:"receipt_number"`
	PaidAt        string `json:"paid_at"`
	Method        string `json:"method"`
	OrderTitle    string `json:"order_title"`
	AmountCents   int64  `json:"amount_cents"`
}

type Tax730Certificate struct {
	Year            int             `json:"year"`
	AthleteID       string          `json:"athlete_id"`
	AthleteName     string          `json:"athlete_name"`
	AthleteTaxCode  string          `json:"athlete_tax_code"`
	AthleteBirth    string          `json:"athlete_birth_date"`
	GuardianName    string          `json:"guardian_name"`
	GuardianTaxCode string          `json:"guardian_tax_code"`
	TotalCents      int64           `json:"total_cents"`
	Payments        []Tax730Payment `json:"payments"`
	Club            Club            `json:"club"`
}

func (s *Server) handleList730Summary(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	yearStr := cleanStr(r.URL.Query().Get("year"))
	if yearStr == "" {
		yearStr = time.Now().Format("2006")
	}
	rows, err := s.DB.Query(`
		SELECT a.id, a.first_name || ' ' || a.last_name, a.tax_code, a.guardian_name, a.guardian_tax_code,
		       COUNT(t.id), COALESCE(SUM(t.amount_cents), 0)
		FROM transactions t
		JOIN orders o ON o.id = t.order_id
		JOIN athletes a ON a.id = o.athlete_id
		WHERE t.org_id = ? AND t.paid_at LIKE ? AND t.deductible_730 = 1 AND LOWER(t.method) != 'contanti'
		GROUP BY a.id
		ORDER BY a.last_name ASC, a.first_name ASC
	`, p.OrgID, yearStr+"%")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore riepilogo 730")
		return
	}
	defer rows.Close()

	type rowItem struct {
		AthleteID       string `json:"athlete_id"`
		AthleteName     string `json:"athlete_name"`
		AthleteTaxCode  string `json:"athlete_tax_code"`
		GuardianName    string `json:"guardian_name"`
		GuardianTaxCode string `json:"guardian_tax_code"`
		PaymentsCount   int    `json:"payments_count"`
		TotalCents      int64  `json:"total_cents"`
	}
	out := []rowItem{}
	for rows.Next() {
		var it rowItem
		if err := rows.Scan(&it.AthleteID, &it.AthleteName, &it.AthleteTaxCode, &it.GuardianName, &it.GuardianTaxCode, &it.PaymentsCount, &it.TotalCents); err == nil {
			out = append(out, it)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleGet730Certificate(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	athleteID := r.PathValue("athlete_id")
	yearStr := cleanStr(r.URL.Query().Get("year"))
	if yearStr == "" {
		yearStr = time.Now().Format("2006")
	}
	yearInt, _ := strconv.Atoi(yearStr)

	var cert Tax730Certificate
	cert.Year = yearInt
	cert.AthleteID = athleteID
	if err := s.DB.QueryRow(`
		SELECT first_name || ' ' || last_name, tax_code, birth_date, guardian_name, guardian_tax_code
		FROM athletes WHERE id = ? AND org_id = ?
	`, athleteID, p.OrgID).Scan(&cert.AthleteName, &cert.AthleteTaxCode, &cert.AthleteBirth, &cert.GuardianName, &cert.GuardianTaxCode); err != nil {
		writeError(w, http.StatusNotFound, "Atleta non trovato")
		return
	}

	rows, err := s.DB.Query(`
		SELECT t.receipt_number, t.paid_at, t.method, o.title, t.amount_cents
		FROM transactions t
		JOIN orders o ON o.id = t.order_id
		WHERE t.org_id = ? AND o.athlete_id = ? AND t.paid_at LIKE ? AND t.deductible_730 = 1 AND LOWER(t.method) != 'contanti'
		ORDER BY t.paid_at ASC
	`, p.OrgID, athleteID, yearStr+"%")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore caricamento pagamenti 730")
		return
	}
	cert.Payments = []Tax730Payment{}
	for rows.Next() {
		var pm Tax730Payment
		if err := rows.Scan(&pm.ReceiptNumber, &pm.PaidAt, &pm.Method, &pm.OrderTitle, &pm.AmountCents); err == nil {
			cert.TotalCents += pm.AmountCents
			cert.Payments = append(cert.Payments, pm)
		}
	}
	rows.Close()

	club, err := s.loadClub(p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore caricamento società")
		return
	}
	cert.Club = club
	writeJSON(w, http.StatusOK, cert)
}

func formatEuroPlain(cents int64) string {
	return fmt.Sprintf("%.2f", float64(cents)/100.0)
}

func (s *Server) handleFiscalReports(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	reportType := strings.ToLower(cleanStr(r.URL.Query().Get("type")))
	if reportType == "" {
		reportType = "prima_nota"
	}
	year := cleanStr(r.URL.Query().Get("year"))
	if year == "" {
		year = time.Now().Format("2006")
	}
	walletID := cleanStr(r.URL.Query().Get("wallet_id"))
	format := strings.ToLower(cleanStr(r.URL.Query().Get("format")))

	// Load all ledger entries for year (optionally filtered by wallet for estratto_conto)
	query := `
		SELECT l.entry_date, l.entry_type, l.category, l.description, l.amount_cents, l.vat_rate, l.vat_cents,
		       l.method, l.receipt_number, l.wallet_id, COALESCE(w1.name, ''), l.transfer_wallet_id, COALESCE(w2.name, ''), COALESCE(pt.name, '')
		FROM ledger_entries l
		LEFT JOIN wallets w1 ON w1.id = l.wallet_id
		LEFT JOIN wallets w2 ON w2.id = l.transfer_wallet_id
		LEFT JOIN partners pt ON pt.id = l.partner_id
		WHERE l.org_id = ? AND l.entry_date LIKE ?`
	args := []any{p.OrgID, year + "%"}
	if reportType == "estratto_conto" && walletID != "" {
		query += ` AND (l.wallet_id = ? OR l.transfer_wallet_id = ?)`
		args = append(args, walletID, walletID)
	}
	query += ` ORDER BY l.entry_date ASC, l.created_at ASC`

	rows, err := s.DB.Query(query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore generazione report fiscale")
		return
	}

	type rawRow struct {
		Date, Type, Cat, Desc, Method, Receipt, WalletID, WalletName, TWalletID, TWalletName, Partner string
		Amount, VatCents                                                                              int64
		VatRate                                                                                       int
	}
	var entries []rawRow
	for rows.Next() {
		var rr rawRow
		if err := rows.Scan(&rr.Date, &rr.Type, &rr.Cat, &rr.Desc, &rr.Amount, &rr.VatRate, &rr.VatCents,
			&rr.Method, &rr.Receipt, &rr.WalletID, &rr.WalletName, &rr.TWalletID, &rr.TWalletName, &rr.Partner); err == nil {
			entries = append(entries, rr)
		}
	}
	rows.Close()

	var headers []string
	var exportRows [][]string
	var jsonPayload any

	switch reportType {
	case "rendiconto":
		totals := map[string]int64{}
		var totalIncome, totalExpense int64
		for _, e := range entries {
			if e.Type == "transfer" {
				continue
			}
			totals[e.Cat] += e.Amount
			if e.Type == "income" {
				totalIncome += e.Amount
			} else {
				totalExpense += e.Amount
			}
		}
		var cats []string
		for k := range totals {
			cats = append(cats, k)
		}
		sort.Strings(cats)

		type catRow struct {
			Category    string `json:"category"`
			Label       string `json:"label"`
			Side        string `json:"side"`
			AmountCents int64  `json:"amount_cents"`
		}
		out := []catRow{}
		headers = []string{"Codice", "Voce Rendiconto", "Sezione", "Totale (€)"}
		for _, c := range cats {
			side := "Entrate"
			if strings.HasPrefix(c, "B.") {
				side = "Uscite"
			}
			label := AccountingCategories[c]
			if label == "" {
				label = c
			}
			out = append(out, catRow{Category: c, Label: label, Side: side, AmountCents: totals[c]})
			exportRows = append(exportRows, []string{c, label, side, formatEuroPlain(totals[c])})
		}
		jsonPayload = map[string]any{
			"year":                year,
			"rows":                out,
			"total_income_cents":  totalIncome,
			"total_expense_cents": totalExpense,
			"net_cents":           totalIncome - totalExpense,
		}

	case "iva":
		type qRow struct {
			Quarter       string `json:"quarter"`
			VatDebitCents int64  `json:"vat_debit_cents"`
			VatCreditCents int64 `json:"vat_credit_cents"`
			BalanceCents  int64  `json:"balance_cents"`
		}
		quarters := [4]qRow{
			{Quarter: "Q1 (Gen-Mar)"},
			{Quarter: "Q2 (Apr-Giu)"},
			{Quarter: "Q3 (Lug-Set)"},
			{Quarter: "Q4 (Ott-Dic)"},
		}
		for _, e := range entries {
			if e.VatCents <= 0 || e.Type == "transfer" {
				continue
			}
			month := 1
			if len(e.Date) >= 7 {
				if m, err := strconv.Atoi(e.Date[5:7]); err == nil && m >= 1 && m <= 12 {
					month = m
				}
			}
			qi := (month - 1) / 3
			if e.Type == "income" {
				quarters[qi].VatDebitCents += e.VatCents
			} else if e.Type == "expense" {
				quarters[qi].VatCreditCents += e.VatCents
			}
		}
		headers = []string{"Trimestre", "IVA a Debito (€)", "IVA a Credito (€)", "Saldo IVA (€)"}
		for i := range quarters {
			quarters[i].BalanceCents = quarters[i].VatDebitCents - quarters[i].VatCreditCents
			exportRows = append(exportRows, []string{
				quarters[i].Quarter,
				formatEuroPlain(quarters[i].VatDebitCents),
				formatEuroPlain(quarters[i].VatCreditCents),
				formatEuroPlain(quarters[i].BalanceCents),
			})
		}
		jsonPayload = map[string]any{"year": year, "quarters": quarters}

	default: // prima_nota & estratto_conto
		headers = []string{"Data", "Tipo", "Categoria", "Descrizione", "Conto", "Controparte", "Metodo", "Ricevuta", "Entrata (€)", "Uscita (€)", "Saldo progressivo (€)"}
		var running int64
		if reportType == "estratto_conto" && walletID != "" {
			_ = s.DB.QueryRow(`SELECT initial_balance_cents FROM wallets WHERE id = ? AND org_id = ?`, walletID, p.OrgID).Scan(&running)
			if year != "" {
				var priorDelta int64
				_ = s.DB.QueryRow(`
					SELECT COALESCE(SUM(CASE
						WHEN entry_type = 'income' AND wallet_id = ? THEN amount_cents
						WHEN entry_type = 'expense' AND wallet_id = ? THEN -amount_cents
						WHEN entry_type = 'transfer' AND transfer_wallet_id = ? THEN amount_cents
						WHEN entry_type = 'transfer' AND wallet_id = ? THEN -amount_cents
						ELSE 0
					END), 0)
					FROM ledger_entries
					WHERE org_id = ? AND (wallet_id = ? OR transfer_wallet_id = ?) AND entry_date < ?
				`, walletID, walletID, walletID, walletID, p.OrgID, walletID, walletID, year+"-01-01").Scan(&priorDelta)
				running += priorDelta
			}
		}
		type line struct {
			Date         string `json:"date"`
			Type         string `json:"type"`
			Category     string `json:"category"`
			Description  string `json:"description"`
			WalletName   string `json:"wallet_name"`
			Partner      string `json:"partner"`
			Method       string `json:"method"`
			Receipt      string `json:"receipt_number"`
			InCents      int64  `json:"in_cents"`
			OutCents     int64  `json:"out_cents"`
			BalanceCents int64  `json:"balance_cents"`
		}
		lines := []line{}
		for _, e := range entries {
			var inC, outC int64
			switch e.Type {
			case "income":
				inC = e.Amount
				running += e.Amount
			case "expense":
				outC = e.Amount
				running -= e.Amount
			case "transfer":
				if walletID != "" {
					if e.TWalletID == walletID {
						inC = e.Amount
						running += e.Amount
					} else {
						outC = e.Amount
						running -= e.Amount
					}
				}
			}
			wn := e.WalletName
			if e.Type == "transfer" && e.TWalletName != "" {
				wn = e.WalletName + " → " + e.TWalletName
			}
			lines = append(lines, line{
				Date: e.Date, Type: e.Type, Category: e.Cat, Description: e.Desc,
				WalletName: wn, Partner: e.Partner, Method: e.Method, Receipt: e.Receipt,
				InCents: inC, OutCents: outC, BalanceCents: running,
			})
			exportRows = append(exportRows, []string{
				e.Date, e.Type, e.Cat, e.Desc, wn, e.Partner, e.Method, e.Receipt,
				formatEuroPlain(inC), formatEuroPlain(outC), formatEuroPlain(running),
			})
		}
		jsonPayload = map[string]any{"year": year, "lines": lines, "ending_balance_cents": running}
	}

	if format == "xlsx" {
		var buf bytes.Buffer
		_ = tabular.WriteXLSX(&buf, reportType, headers, exportRows)
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="miaasd-%s-%s.xlsx"`, reportType, year))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(buf.Bytes())
		return
	}
	if format == "csv" {
		var buf bytes.Buffer
		_ = tabular.WriteCSV(&buf, headers, exportRows)
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="miaasd-%s-%s.csv"`, reportType, year))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(buf.Bytes())
		return
	}
	writeJSON(w, http.StatusOK, jsonPayload)
}
