package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Rinascimento-Tech/miaasd/internal/tabular"
)

// --- #12: Template-based Document Generator for Italian ASD Forms ---

type DocumentTemplate struct {
	ID        string `json:"id"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	Category  string `json:"category"`
	BodyText  string `json:"body_text"`
	IsBuiltin bool   `json:"is_builtin"`
}

var builtinDocTemplates = []DocumentTemplate{
	{
		ID: "builtin:dote_sport", Code: "dote_sport", Name: "Attestazione pagamento e frequenza (Bando Dote Sport)", Category: "fiscale", IsBuiltin: true,
		BodyText: "ATTESTAZIONE DI ISCRIZIONE, FREQUENZA E PAGAMENTO\n\nIl sottoscritto {{club.president_name}}, in qualità di Presidente e Legale Rappresentante di {{club.name}} ({{club.legal_form}}), C.F. {{club.tax_code}}, con sede in {{club.address}} {{club.city}}, affiliata {{club.federation}},\n\nATTESTA\n\nche l'atleta {{athlete.full_name}} (C.F. {{athlete.tax_code}}, nato/a il {{athlete.birth_date}}) è regolarmente iscritto/a e frequentante per la stagione sportiva {{season.name}}, con quote versate pari a {{athlete.paid_total}}.\n\nSi rilascia la presente attestazione per gli usi consentiti dalla legge (inclusa richiesta Dote Sport / contributi regionali).\n\n{{club.city}}, {{today}}",
	},
	{
		ID: "builtin:crediti_scolastici", Code: "crediti_scolastici", Name: "Certificazione crediti scolastici / formativi", Category: "scuola", IsBuiltin: true,
		BodyText: "CERTIFICAZIONE ATTIVITÀ SPORTIVA PER CREDITI FORMATIVI SCOLASTICI\n\nSi certifica che lo/la studente/ssa {{athlete.full_name}} (C.F. {{athlete.tax_code}}, nato/a il {{athlete.birth_date}}) ha svolto con continuità e impegno attività sportiva dilettantistica presso {{club.name}} durante la stagione sportiva {{season.name}}.\n\nL'associazione è regolarmente affiliata a {{club.federation}} e iscritta al Registro Nazionale delle Attività Sportive Dilettantistiche (RASD).\n\n{{club.city}}, {{today}}",
	},
	{
		ID: "builtin:trasporto_uscita_minori", Code: "trasporto_uscita_minori", Name: "Autorizzazione trasporto minori e uscita autonoma", Category: "minori", IsBuiltin: true,
		BodyText: "AUTORIZZAZIONE TRASPORTO E USCITA AUTONOMA MINORENNE\n\nIl/La sottoscritto/a {{guardian.name}} (C.F. {{guardian.tax_code}}), in qualità di genitore/tutore del minore {{athlete.full_name}} (C.F. {{athlete.tax_code}}, nato/a il {{athlete.birth_date}}),\n\nAUTORIZZA\n\n1) {{club.name}} e i suoi dirigenti/tecnici incaricati al trasporto del minore in occasione di gare, tornei e trasferte della stagione {{season.name}};\n2) l'uscita autonoma del minore dall'impianto sportivo al termine degli allenamenti, sollevando l'associazione da responsabilità successive all'orario di fine attività.\n\nData: {{today}}\nFirma del Genitore/Tutore: _____________________________",
	},
	{
		ID: "builtin:liberatoria_gdpr", Code: "liberatoria_gdpr", Name: "Liberatoria foto/video e informativa GDPR", Category: "privacy", IsBuiltin: true,
		BodyText: "INFORMATIVA PRIVACY (REG. UE 2016/679) E LIBERATORIA IMMAGINI\n\nTitolare del trattamento: {{club.name}}, C.F. {{club.tax_code}}, {{club.address}} {{club.city}}, email {{club.email}}.\n\nIl/La sottoscritto/a {{guardian.name}} (per l'atleta {{athlete.full_name}}, C.F. {{athlete.tax_code}}) dichiara di aver ricevuto l'informativa ai sensi dell'art. 13 GDPR e autorizza la realizzazione e pubblicazione a titolo gratuito di foto e video delle attività sportive sui canali istituzionali dell'associazione.\n\nData: {{today}}\nFirma: _____________________________",
	},
	{
		ID: "builtin:richiesta_visita_agonistica", Code: "richiesta_visita_agonistica", Name: "Richiesta visita medica sportiva agonistica", Category: "sanitario", IsBuiltin: true,
		BodyText: "RICHIESTA DI VISITA MEDICA PER IDONEITÀ ALLA PRATICA SPORTIVA AGONISTICA\n(ai sensi del D.M. 18/02/1982)\n\nLa società {{club.name}} (C.F. {{club.tax_code}}), affiliata {{club.federation}}, richiede per il/la proprio/a tesserato/a:\n\nAtleta: {{athlete.full_name}}\nCodice Fiscale: {{athlete.tax_code}}\nData di nascita: {{athlete.birth_date}}\n\nl'effettuazione della visita medica specialistica per il rilascio del certificato di idoneità all'attività sportiva agonistica per la stagione {{season.name}}.\n\n{{club.city}}, {{today}}",
	},
}

func (s *Server) handleListDocTemplates(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	out := append([]DocumentTemplate(nil), builtinDocTemplates...)
	rows, err := s.DB.Query(`SELECT id, code, name, category, body_text FROM document_templates WHERE org_id = ? ORDER BY created_at DESC`, p.OrgID)
	if err == nil {
		for rows.Next() {
			var dt DocumentTemplate
			if err := rows.Scan(&dt.ID, &dt.Code, &dt.Name, &dt.Category, &dt.BodyText); err == nil {
				out = append(out, dt)
			}
		}
		rows.Close()
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateDocTemplate(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var dt DocumentTemplate
	if err := decodeJSON(r, &dt); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	dt.Name = cleanStr(dt.Name)
	if dt.Name == "" || cleanStr(dt.BodyText) == "" {
		writeError(w, http.StatusBadRequest, "Nome e testo del modello sono obbligatori")
		return
	}
	dt.ID = newID()
	if dt.Category == "" {
		dt.Category = "generale"
	}
	_, err := s.DB.Exec(`
		INSERT INTO document_templates (id, org_id, code, name, category, body_text, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, dt.ID, p.OrgID, slugify(dt.Name), dt.Name, cleanStr(dt.Category), dt.BodyText, nowISO())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore creazione modello documento")
		return
	}
	writeJSON(w, http.StatusCreated, dt)
}

func (s *Server) handleDeleteDocTemplate(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	id := r.PathValue("id")
	res, err := s.DB.Exec(`DELETE FROM document_templates WHERE id = ? AND org_id = ?`, id, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore eliminazione")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Modello non trovato")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleRenderDocTemplate(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var req struct {
		TemplateID string `json:"template_id"`
		AthleteID  string `json:"athlete_id"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	var tplName, tplBody string
	for _, b := range builtinDocTemplates {
		if b.ID == req.TemplateID || b.Code == req.TemplateID {
			tplName = b.Name
			tplBody = b.BodyText
			break
		}
	}
	if tplBody == "" {
		if err := s.DB.QueryRow(`SELECT name, body_text FROM document_templates WHERE id = ? AND org_id = ?`, req.TemplateID, p.OrgID).
			Scan(&tplName, &tplBody); err != nil {
			writeError(w, http.StatusNotFound, "Modello documento non trovato")
			return
		}
	}

	var first, last, cf, birth, email, phone, addr, gName, gCF string
	if err := s.DB.QueryRow(`
		SELECT first_name, last_name, tax_code, birth_date, email, phone, address, guardian_name, guardian_tax_code
		FROM athletes WHERE id = ? AND org_id = ?
	`, req.AthleteID, p.OrgID).Scan(&first, &last, &cf, &birth, &email, &phone, &addr, &gName, &gCF); err != nil {
		writeError(w, http.StatusNotFound, "Atleta non trovato")
		return
	}

	club, err := s.loadClub(p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore caricamento società")
		return
	}
	var seasonName string
	_ = s.DB.QueryRow(`SELECT name FROM seasons WHERE org_id = ? AND is_active = 1 LIMIT 1`, p.OrgID).Scan(&seasonName)

	var paidCents int64
	_ = s.DB.QueryRow(`
		SELECT COALESCE(SUM(t.amount_cents), 0)
		FROM transactions t JOIN orders o ON o.id = t.order_id
		WHERE t.org_id = ? AND o.athlete_id = ?
	`, p.OrgID, req.AthleteID).Scan(&paidCents)

	vars := map[string]string{
		"athlete.full_name":   strings.TrimSpace(first + " " + last),
		"athlete.first_name":  first,
		"athlete.last_name":   last,
		"athlete.tax_code":    cf,
		"athlete.birth_date":  birth,
		"athlete.email":       email,
		"athlete.phone":       phone,
		"athlete.address":     addr,
		"athlete.paid_total":  fmt.Sprintf("€ %.2f", float64(paidCents)/100.0),
		"guardian.name":       gName,
		"guardian.tax_code":   gCF,
		"club.name":           club.Name,
		"club.legal_form":     club.LegalForm,
		"club.tax_code":       club.TaxCode,
		"club.vat_number":     club.VatNumber,
		"club.address":        club.Address,
		"club.city":           club.City,
		"club.email":          club.Email,
		"club.pec":            club.PEC,
		"club.president_name": club.PresidentName,
		"club.federation":     club.Federation,
		"season.name":         seasonName,
		"today":               time.Now().Format("02/01/2006"),
	}

	rendered := tplBody
	for k, v := range vars {
		rendered = strings.ReplaceAll(rendered, "{{"+k+"}}", v)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"title":    tplName,
		"content":  rendered,
		"club":     club,
		"rendered": rendered,
	})
}

// --- #19: Custom Athlete Fields, Season Renewal Wizard & Multi-Season Archive ---

type CustomFieldDef struct {
	ID          string   `json:"id"`
	FieldKey    string   `json:"field_key"`
	Label       string   `json:"label"`
	FieldType   string   `json:"field_type"` // text | number | date | select
	Options     []string `json:"options"`
	ShowInTable bool     `json:"show_in_table"`
}

func (s *Server) handleListCustomFields(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	rows, err := s.DB.Query(`SELECT id, field_key, label, field_type, options_json, show_in_table FROM custom_field_defs WHERE org_id = ? ORDER BY created_at ASC`, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore caricamento campi")
		return
	}
	defer rows.Close()
	out := []CustomFieldDef{}
	for rows.Next() {
		var cf CustomFieldDef
		var optJSON string
		var show int
		if err := rows.Scan(&cf.ID, &cf.FieldKey, &cf.Label, &cf.FieldType, &optJSON, &show); err == nil {
			_ = json.Unmarshal([]byte(optJSON), &cf.Options)
			if cf.Options == nil {
				cf.Options = []string{}
			}
			cf.ShowInTable = show == 1
			out = append(out, cf)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateCustomField(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var cf CustomFieldDef
	if err := decodeJSON(r, &cf); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	cf.Label = cleanStr(cf.Label)
	if cf.Label == "" {
		writeError(w, http.StatusBadRequest, "Nome campo obbligatorio")
		return
	}
	if cf.FieldKey == "" {
		cf.FieldKey = slugify(cf.Label)
	}
	if cf.FieldType != "number" && cf.FieldType != "date" && cf.FieldType != "select" {
		cf.FieldType = "text"
	}
	if cf.Options == nil {
		cf.Options = []string{}
	}
	cf.ID = newID()
	optBytes, _ := json.Marshal(cf.Options)
	show := 0
	if cf.ShowInTable {
		show = 1
	}
	_, err := s.DB.Exec(`
		INSERT INTO custom_field_defs (id, org_id, field_key, label, field_type, options_json, show_in_table, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, cf.ID, p.OrgID, cf.FieldKey, cf.Label, cf.FieldType, string(optBytes), show, nowISO())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore creazione campo personalizzato")
		return
	}
	writeJSON(w, http.StatusCreated, cf)
}

func (s *Server) handleDeleteCustomField(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	id := r.PathValue("id")
	res, err := s.DB.Exec(`DELETE FROM custom_field_defs WHERE id = ? AND org_id = ?`, id, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore eliminazione")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Campo non trovato")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleUpdateAthleteProfile(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	id := r.PathValue("id")
	if p.Role == "coach" && !s.coachCanAccessAthlete(p, id) {
		writeError(w, http.StatusForbidden, "Puoi modificare solo gli atleti dei tuoi gruppi")
		return
	}
	var req struct {
		CustomFields      map[string]string `json:"custom_fields"`
		SportsNotes       string            `json:"sports_notes"`
		SportsEvaluations string            `json:"sports_evaluations"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.CustomFields == nil {
		req.CustomFields = map[string]string{}
	}
	cfBytes, _ := json.Marshal(req.CustomFields)
	res, err := s.DB.Exec(`
		UPDATE athletes SET custom_fields_json = ?, sports_notes = ?, sports_evaluations = ?
		WHERE id = ? AND org_id = ?
	`, string(cfBytes), cleanStr(req.SportsNotes), cleanStr(req.SportsEvaluations), id, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore aggiornamento profilo sportivo")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Atleta non trovato")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleRenewSeason(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var req struct {
		NewSeasonName string   `json:"new_season_name"`
		StartDate     string   `json:"start_date"`
		EndDate       string   `json:"end_date"`
		GroupIDs      []string `json:"group_ids"`
		Activate      bool     `json:"activate"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	req.NewSeasonName = cleanStr(req.NewSeasonName)
	if req.NewSeasonName == "" {
		writeError(w, http.StatusBadRequest, "Nome nuova stagione obbligatorio")
		return
	}

	sourceSeasonID, err := s.activeSeasonID(p.OrgID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Nessuna stagione sorgente attiva")
		return
	}

	// Load source groups to copy
	selectedSet := map[string]bool{}
	for _, gid := range req.GroupIDs {
		selectedSet[gid] = true
	}
	type srcGroup struct{ ID, Name, Sport, Coach, Sched string }
	var toCopy []srcGroup
	gRows, err := s.DB.Query(`SELECT id, name, sport, coach_name, schedule_note FROM groups WHERE org_id = ? AND season_id = ?`, p.OrgID, sourceSeasonID)
	if err == nil {
		for gRows.Next() {
			var g srcGroup
			if err := gRows.Scan(&g.ID, &g.Name, &g.Sport, &g.Coach, &g.Sched); err == nil {
				if len(selectedSet) == 0 || selectedSet[g.ID] {
					toCopy = append(toCopy, g)
				}
			}
		}
		gRows.Close()
	}

	// Load members of each source group
	membersByGroup := map[string][]string{}
	for _, g := range toCopy {
		mRows, err := s.DB.Query(`
			SELECT gm.athlete_id FROM group_members gm
			JOIN athletes a ON a.id = gm.athlete_id
			WHERE gm.group_id = ? AND a.status = 'active'
		`, g.ID)
		if err == nil {
			for mRows.Next() {
				var aid string
				if err := mRows.Scan(&aid); err == nil {
					membersByGroup[g.ID] = append(membersByGroup[g.ID], aid)
				}
			}
			mRows.Close()
		}
	}

	newSeasonID := newID()
	now := nowISO()
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore transazione")
		return
	}
	defer tx.Rollback()

	activeInt := 0
	if req.Activate {
		activeInt = 1
		_, _ = tx.Exec(`UPDATE seasons SET is_active = 0 WHERE org_id = ?`, p.OrgID)
	}
	if _, err := tx.Exec(`
		INSERT INTO seasons (id, org_id, name, start_date, end_date, is_active, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, newSeasonID, p.OrgID, req.NewSeasonName, cleanStr(req.StartDate), cleanStr(req.EndDate), activeInt, now); err != nil {
		writeError(w, http.StatusInternalServerError, "Errore creazione nuova stagione")
		return
	}

	copiedMembers := 0
	for _, g := range toCopy {
		newGID := newID()
		_, _ = tx.Exec(`
			INSERT INTO groups (id, org_id, season_id, name, sport, coach_name, schedule_note, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		`, newGID, p.OrgID, newSeasonID, g.Name, g.Sport, g.Coach, g.Sched, now)
		for _, aid := range membersByGroup[g.ID] {
			_, _ = tx.Exec(`INSERT OR IGNORE INTO group_members (group_id, athlete_id, joined_at) VALUES (?, ?, ?)`, newGID, aid, now)
			copiedMembers++
		}
	}

	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Errore salvataggio rinnovo stagione")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"season_id":      newSeasonID,
		"groups_copied":  len(toCopy),
		"members_copied": copiedMembers,
	})
}

func (s *Server) handleArchiveAthletes(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	seasonID := cleanStr(r.URL.Query().Get("season_id"))

	var query string
	var args []any
	if seasonID != "" {
		query = `
			SELECT DISTINCT a.id, a.first_name, a.last_name, a.tax_code, a.birth_date, a.email, a.status, g.name
			FROM athletes a
			JOIN group_members gm ON gm.athlete_id = a.id
			JOIN groups g ON g.id = gm.group_id
			WHERE a.org_id = ? AND g.season_id = ?
			ORDER BY a.last_name, a.first_name`
		args = []any{p.OrgID, seasonID}
	} else {
		query = `
			SELECT id, first_name, last_name, tax_code, birth_date, email, status, ''
			FROM athletes WHERE org_id = ? AND status = 'archived'
			ORDER BY last_name, first_name`
		args = []any{p.OrgID}
	}

	rows, err := s.DB.Query(query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore caricamento archivio")
		return
	}
	defer rows.Close()

	type item struct {
		ID        string `json:"id"`
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
		TaxCode   string `json:"tax_code"`
		BirthDate string `json:"birth_date"`
		Email     string `json:"email"`
		Status    string `json:"status"`
		GroupName string `json:"group_name"`
	}
	out := []item{}
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.ID, &it.FirstName, &it.LastName, &it.TaxCode, &it.BirthDate, &it.Email, &it.Status, &it.GroupName); err == nil {
			out = append(out, it)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleArchiveStaff(category string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p := principalFrom(r)
		rows, err := s.DB.Query(`
			SELECT id, first_name, last_name, tax_code, email, role_title, qualification, qualification_expires_at
			FROM staff_members WHERE org_id = ? AND category = ?
			ORDER BY last_name, first_name
		`, p.OrgID, category)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Errore archivio staff")
			return
		}
		defer rows.Close()
		type item struct {
			ID            string `json:"id"`
			FirstName     string `json:"first_name"`
			LastName      string `json:"last_name"`
			TaxCode       string `json:"tax_code"`
			Email         string `json:"email"`
			RoleTitle     string `json:"role_title"`
			Qualification string `json:"qualification"`
			ExpiresAt     string `json:"qualification_expires_at"`
		}
		out := []item{}
		for rows.Next() {
			var it item
			if err := rows.Scan(&it.ID, &it.FirstName, &it.LastName, &it.TaxCode, &it.Email, &it.RoleTitle, &it.Qualification, &it.ExpiresAt); err == nil {
				out = append(out, it)
			}
		}
		writeJSON(w, http.StatusOK, out)
	}
}

// --- #20: Federation Membership Cards (Tesseramenti) ---

type MembershipCard struct {
	ID          string `json:"id"`
	SeasonID    string `json:"season_id"`
	AthleteID   string `json:"athlete_id"`
	AthleteName string `json:"athlete_name"`
	TaxCode     string `json:"tax_code"`
	Federation  string `json:"federation"`
	CardNumber  string `json:"card_number"`
	IssuedAt    string `json:"issued_at"`
	ExpiresAt   string `json:"expires_at"`
	Status      string `json:"status"` // active | expiring | expired
	Notes       string `json:"notes"`
}

func computeCardStatus(expiresAt string, now time.Time) string {
	if expiresAt == "" {
		return "active"
	}
	t, err := time.Parse("2006-01-02", expiresAt)
	if err != nil {
		return "active"
	}
	days := int(t.Sub(now.Truncate(24*time.Hour)).Hours() / 24)
	if days < 0 {
		return "expired"
	}
	if days <= 30 {
		return "expiring"
	}
	return "active"
}

func (s *Server) handleListMembershipCards(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	seasonID, err := s.activeSeasonID(p.OrgID)
	if err != nil {
		writeJSON(w, http.StatusOK, []MembershipCard{})
		return
	}
	athleteID := cleanStr(r.URL.Query().Get("athlete_id"))
	query := `
		SELECT mc.id, mc.season_id, mc.athlete_id, a.first_name || ' ' || a.last_name, a.tax_code,
		       mc.federation, mc.card_number, mc.issued_at, mc.expires_at, mc.notes
		FROM membership_cards mc
		JOIN athletes a ON a.id = mc.athlete_id
		WHERE mc.org_id = ? AND mc.season_id = ?`
	args := []any{p.OrgID, seasonID}
	if athleteID != "" {
		query += ` AND mc.athlete_id = ?`
		args = append(args, athleteID)
	}
	query += ` ORDER BY a.last_name ASC, mc.created_at DESC`

	rows, err := s.DB.Query(query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore caricamento tesseramenti")
		return
	}
	defer rows.Close()
	now := time.Now().UTC()
	raw := []MembershipCard{}
	for rows.Next() {
		var mc MembershipCard
		if err := rows.Scan(&mc.ID, &mc.SeasonID, &mc.AthleteID, &mc.AthleteName, &mc.TaxCode, &mc.Federation, &mc.CardNumber, &mc.IssuedAt, &mc.ExpiresAt, &mc.Notes); err == nil {
			mc.Status = computeCardStatus(mc.ExpiresAt, now)
			raw = append(raw, mc)
		}
	}
	rows.Close()

	out := make([]MembershipCard, 0, len(raw))
	for _, mc := range raw {
		if p.Role == "coach" && !s.coachCanAccessAthlete(p, mc.AthleteID) {
			continue
		}
		out = append(out, mc)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateMembershipCard(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	seasonID, err := s.activeSeasonID(p.OrgID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Nessuna stagione attiva")
		return
	}
	var mc MembershipCard
	if err := decodeJSON(r, &mc); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	mc.Federation = cleanStr(mc.Federation)
	if mc.AthleteID == "" || mc.Federation == "" {
		writeError(w, http.StatusBadRequest, "Atleta e Federazione/EPS sono obbligatori")
		return
	}
	mc.ID = newID()
	mc.SeasonID = seasonID
	_, err = s.DB.Exec(`
		INSERT INTO membership_cards (id, org_id, season_id, athlete_id, federation, card_number, issued_at, expires_at, notes, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, mc.ID, p.OrgID, seasonID, mc.AthleteID, mc.Federation, cleanStr(mc.CardNumber), cleanStr(mc.IssuedAt), cleanStr(mc.ExpiresAt), cleanStr(mc.Notes), nowISO())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore salvataggio tesseramento")
		return
	}
	mc.Status = computeCardStatus(mc.ExpiresAt, time.Now().UTC())
	writeJSON(w, http.StatusCreated, mc)
}

func (s *Server) handleDeleteMembershipCard(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	id := r.PathValue("id")
	res, err := s.DB.Exec(`DELETE FROM membership_cards WHERE id = ? AND org_id = ?`, id, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore eliminazione")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Tessera non trovata")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleExportMembershipCards(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	seasonID, _ := s.activeSeasonID(p.OrgID)
	format := strings.ToLower(cleanStr(r.URL.Query().Get("format")))
	if format != "xlsx" {
		format = "csv"
	}

	rows, err := s.DB.Query(`
		SELECT a.last_name, a.first_name, a.tax_code, a.birth_date, mc.federation, mc.card_number, mc.issued_at, mc.expires_at
		FROM membership_cards mc
		JOIN athletes a ON a.id = mc.athlete_id
		WHERE mc.org_id = ? AND mc.season_id = ?
		ORDER BY mc.federation, a.last_name, a.first_name
	`, p.OrgID, seasonID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore export tesseramenti")
		return
	}
	defer rows.Close()

	headers := []string{"Cognome", "Nome", "Codice Fiscale", "Data Nascita", "Federazione/EPS", "Numero Tessera", "Data Emissione", "Scadenza"}
	var dataRows [][]string
	for rows.Next() {
		var l, f, cf, bd, fed, num, iss, exp string
		if err := rows.Scan(&l, &f, &cf, &bd, &fed, &num, &iss, &exp); err == nil {
			dataRows = append(dataRows, []string{l, f, cf, bd, fed, num, iss, exp})
		}
	}

	var buf bytes.Buffer
	dateStr := time.Now().Format("2006-01-02")
	if format == "xlsx" {
		_ = tabular.WriteXLSX(&buf, "Tesseramenti", headers, dataRows)
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="miaasd-tesseramenti-%s.xlsx"`, dateStr))
	} else {
		_ = tabular.WriteCSV(&buf, headers, dataRows)
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="miaasd-tesseramenti-%s.csv"`, dateStr))
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}
