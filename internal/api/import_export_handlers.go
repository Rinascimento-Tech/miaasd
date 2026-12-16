package api

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Rinascimento-Tech/miaasd/internal/migration"
	"github.com/Rinascimento-Tech/miaasd/internal/tabular"
)

type importRowError struct {
	Row     int    `json:"row"`
	Sheet   string `json:"sheet,omitempty"`
	Message string `json:"message"`
}

type importDryRunSummary struct {
	AthletesCreate     int `json:"athletes_create"`
	AthletesUpdate     int `json:"athletes_update"`
	AthletesSkip       int `json:"athletes_skip"`
	GroupsCreate       int `json:"groups_create"`
	MedicalCertsCreate int `json:"medical_certs_create"`
	OrdersCreate       int `json:"orders_create"`
	TransactionsCreate int `json:"transactions_create"`
	LibroSociCreate    int `json:"libro_soci_create"`
}

func (s *Server) handleListImportPresets(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, migration.DefaultRegistry.List())
}

func (s *Server) handleImportPreview(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes+64*1024)
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil {
		writeError(w, http.StatusBadRequest, "File troppo grande o richiesta non valida")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "Seleziona un file CSV, XLSX o ZIP")
		return
	}
	defer file.Close()

	presetID := cleanStr(r.FormValue("preset"))
	duplicateMode := cleanStr(r.FormValue("duplicate_mode"))
	if duplicateMode != "update" {
		duplicateMode = "skip"
	}
	importFees := r.FormValue("import_fees") != "false"
	importLibroSoci := r.FormValue("import_libro_soci") != "false"

	var customMapping map[string]string
	if mappingRaw := r.FormValue("mapping"); mappingRaw != "" {
		if err := json.Unmarshal([]byte(mappingRaw), &customMapping); err != nil {
			writeError(w, http.StatusBadRequest, "Mappatura colonne non valida")
			return
		}
	}

	data, err := io.ReadAll(io.LimitReader(file, maxUploadBytes+1))
	if err != nil || len(data) == 0 || len(data) > maxUploadBytes {
		writeError(w, http.StatusBadRequest, "Errore lettura file")
		return
	}

	parsed, err := migration.DefaultRegistry.Parse(header.Filename, data, presetID, customMapping)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Impossibile leggere il file: "+err.Error())
		return
	}

	dryRun, previewErrs := s.computeImportDryRun(p.OrgID, parsed, duplicateMode, importFees, importLibroSoci)

	writeJSON(w, http.StatusOK, map[string]any{
		"filename":          header.Filename,
		"headers":           parsed.Headers,
		"sample_rows":       parsed.SampleRows,
		"total_rows":        parsed.TotalRows,
		"suggested_mapping": parsed.SuggestedMapping,
		"preset_id":         parsed.AdapterID,
		"preset_name":       parsed.AdapterName,
		"auto_detected":     parsed.AutoDetected,
		"confidence":        parsed.Confidence,
		"sheets":            parsed.Sheets,
		"warnings":          parsed.Warnings,
		"errors":            previewErrs,
		"dry_run":           dryRun,
	})
}

func (s *Server) computeImportDryRun(orgID string, parsed *migration.ParseResult, duplicateMode string, importFees, importLibroSoci bool) (importDryRunSummary, []importRowError) {
	summary := importDryRunSummary{}
	errs := make([]importRowError, 0, len(parsed.Errors))
	for _, e := range parsed.Errors {
		errs = append(errs, importRowError{Row: e.Row, Sheet: e.Sheet, Message: e.Message})
		summary.AthletesSkip++
	}

	existingByCF := s.loadExistingAthletesByCF(orgID)
	seasonID, _ := s.activeSeasonID(orgID)
	existingGroups := s.loadExistingGroups(orgID, seasonID)
	plannedGroups := map[string]bool{}
	seenCF := map[string]bool{}

	for _, rec := range parsed.Records {
		if rec.TaxCode != "" && seenCF[rec.TaxCode] {
			errs = append(errs, importRowError{Row: rec.Row, Sheet: rec.Sheet, Message: fmt.Sprintf("CF duplicato nel file (%s)", rec.TaxCode)})
			summary.AthletesSkip++
			continue
		}
		if rec.TaxCode != "" {
			seenCF[rec.TaxCode] = true
		}

		existingID, exists := existingByCF[rec.TaxCode]
		if rec.TaxCode != "" && exists {
			if duplicateMode == "skip" {
				summary.AthletesSkip++
				continue
			}
			summary.AthletesUpdate++
		} else {
			existingID = ""
			summary.AthletesCreate++
		}

		if rec.MedicalExpiresAt != "" {
			alreadyHasMed := false
			if existingID != "" {
				var c int
				if err := s.DB.QueryRow(`SELECT COUNT(*) FROM medical_certificates WHERE org_id = ? AND athlete_id = ? AND expires_at = ?`, orgID, existingID, rec.MedicalExpiresAt).Scan(&c); err == nil && c > 0 {
					alreadyHasMed = true
				}
			}
			if !alreadyHasMed {
				summary.MedicalCertsCreate++
			}
		}
		if seasonID != "" {
			for _, g := range rec.Groups {
				key := strings.ToLower(strings.TrimSpace(g))
				if key != "" && existingGroups[key] == "" && !plannedGroups[key] {
					plannedGroups[key] = true
					summary.GroupsCreate++
				}
			}
		}
		if importFees && rec.Fee != nil && rec.Fee.AmountCents > 0 && seasonID != "" {
			alreadyHasOrder := false
			if existingID != "" {
				var c int
				if err := s.DB.QueryRow(`SELECT COUNT(*) FROM orders WHERE org_id = ? AND season_id = ? AND athlete_id = ? AND title = ? AND amount_cents = ?`, orgID, seasonID, existingID, rec.Fee.Title, rec.Fee.AmountCents).Scan(&c); err == nil && c > 0 {
					alreadyHasOrder = true
				}
			}
			if !alreadyHasOrder {
				summary.OrdersCreate++
				if rec.Fee.PaidCents > 0 {
					summary.TransactionsCreate++
				}
			}
		}
		if importLibroSoci && rec.LibroSoci != nil {
			alreadyHasLS := false
			if existingID != "" || rec.TaxCode != "" {
				var c int
				if err := s.DB.QueryRow(`SELECT COUNT(*) FROM libro_soci WHERE org_id = ? AND ((? != '' AND athlete_id = ?) OR (? != '' AND UPPER(TRIM(tax_code)) = ?))`, orgID, existingID, existingID, rec.TaxCode, rec.TaxCode).Scan(&c); err == nil && c > 0 {
					alreadyHasLS = true
				}
			}
			if !alreadyHasLS {
				summary.LibroSociCreate++
			}
		}
	}

	return summary, errs
}

func (s *Server) loadExistingAthletesByCF(orgID string) map[string]string {
	existingByCF := map[string]string{}
	exRows, err := s.DB.Query(`SELECT id, tax_code FROM athletes WHERE org_id = ? AND status = 'active' AND tax_code != ''`, orgID)
	if err == nil {
		for exRows.Next() {
			var id, cf string
			if err := exRows.Scan(&id, &cf); err == nil {
				existingByCF[strings.ToUpper(strings.TrimSpace(cf))] = id
			}
		}
		exRows.Close()
	}
	return existingByCF
}

func (s *Server) loadExistingGroups(orgID, seasonID string) map[string]string {
	groupsByName := map[string]string{}
	if seasonID == "" {
		return groupsByName
	}
	gRows, err := s.DB.Query(`SELECT id, name FROM groups WHERE org_id = ? AND season_id = ?`, orgID, seasonID)
	if err == nil {
		for gRows.Next() {
			var id, name string
			if err := gRows.Scan(&id, &name); err == nil {
				groupsByName[strings.ToLower(strings.TrimSpace(name))] = id
			}
		}
		gRows.Close()
	}
	return groupsByName
}

func (s *Server) handleImportCommit(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes+64*1024)
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil {
		writeError(w, http.StatusBadRequest, "File troppo grande o richiesta non valida")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "Campo file obbligatorio")
		return
	}
	defer file.Close()

	presetID := cleanStr(r.FormValue("preset"))
	mappingRaw := r.FormValue("mapping")
	var customMapping map[string]string
	if mappingRaw != "" {
		if err := json.Unmarshal([]byte(mappingRaw), &customMapping); err != nil {
			writeError(w, http.StatusBadRequest, "Mappatura colonne non valida")
			return
		}
	}
	duplicateMode := cleanStr(r.FormValue("duplicate_mode"))
	if duplicateMode != "update" {
		duplicateMode = "skip"
	}
	importFees := r.FormValue("import_fees") != "false"
	importLibroSoci := r.FormValue("import_libro_soci") != "false"

	data, err := io.ReadAll(io.LimitReader(file, maxUploadBytes+1))
	if err != nil || len(data) == 0 || len(data) > maxUploadBytes {
		writeError(w, http.StatusBadRequest, "Errore lettura file")
		return
	}

	parsed, err := migration.DefaultRegistry.Parse(header.Filename, data, presetID, customMapping)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Impossibile leggere il file: "+err.Error())
		return
	}

	res, err := s.commitParsedImport(p.OrgID, parsed, duplicateMode, importFees, importLibroSoci)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore durante l'importazione (transazione annullata): "+err.Error())
		return
	}

	writeJSON(w, http.StatusOK, res)
}

type importCommitResult struct {
	Created             int              `json:"created"`
	Updated             int              `json:"updated"`
	Skipped             int              `json:"skipped"`
	GroupsCreated       int              `json:"groups_created"`
	MedicalCertsCreated int              `json:"medical_certs_created"`
	OrdersCreated       int              `json:"orders_created"`
	TransactionsCreated int              `json:"transactions_created"`
	LibroSociCreated    int              `json:"libro_soci_created"`
	PresetID            string           `json:"preset_id"`
	PresetName          string           `json:"preset_name"`
	Warnings            []string         `json:"warnings"`
	Errors              []importRowError `json:"errors"`
}

func (s *Server) commitParsedImport(orgID string, parsed *migration.ParseResult, duplicateMode string, importFees, importLibroSoci bool) (*importCommitResult, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer func() {
		if tx != nil {
			_ = tx.Rollback()
		}
	}()

	existingByCF := map[string]string{}
	exRows, err := tx.Query(`SELECT id, tax_code FROM athletes WHERE org_id = ? AND status = 'active' AND tax_code != ''`, orgID)
	if err != nil {
		return nil, fmt.Errorf("lettura atleti esistenti: %w", err)
	}
	for exRows.Next() {
		var id, cf string
		if err := exRows.Scan(&id, &cf); err != nil {
			exRows.Close()
			return nil, fmt.Errorf("scansione atleti esistenti: %w", err)
		}
		existingByCF[strings.ToUpper(strings.TrimSpace(cf))] = id
	}
	if err := exRows.Err(); err != nil {
		exRows.Close()
		return nil, fmt.Errorf("iterazione atleti esistenti: %w", err)
	}
	exRows.Close()

	var seasonID string
	if err := tx.QueryRow(`SELECT id FROM seasons WHERE org_id = ? AND is_active = 1 LIMIT 1`, orgID).Scan(&seasonID); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("lettura stagione attiva: %w", err)
	}
	if seasonID == "" {
		if err := tx.QueryRow(`SELECT id FROM seasons WHERE org_id = ? ORDER BY created_at DESC LIMIT 1`, orgID).Scan(&seasonID); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("lettura ultima stagione: %w", err)
		}
	}

	groupsByName := map[string]string{}
	if seasonID != "" {
		gRows, err := tx.Query(`SELECT id, name FROM groups WHERE org_id = ? AND season_id = ?`, orgID, seasonID)
		if err != nil {
			return nil, fmt.Errorf("lettura gruppi esistenti: %w", err)
		}
		for gRows.Next() {
			var id, name string
			if err := gRows.Scan(&id, &name); err != nil {
				gRows.Close()
				return nil, fmt.Errorf("scansione gruppi esistenti: %w", err)
			}
			groupsByName[strings.ToLower(strings.TrimSpace(name))] = id
		}
		if err := gRows.Err(); err != nil {
			gRows.Close()
			return nil, fmt.Errorf("iterazione gruppi esistenti: %w", err)
		}
		gRows.Close()
	}

	var maxMemberNum int
	if err := tx.QueryRow(`SELECT COALESCE(MAX(member_number), 0) FROM libro_soci WHERE org_id = ?`, orgID).Scan(&maxMemberNum); err != nil {
		return nil, fmt.Errorf("lettura progressivo libro soci: %w", err)
	}

	now := nowISO()
	out := &importCommitResult{
		PresetID:   parsed.AdapterID,
		PresetName: parsed.AdapterName,
		Warnings:   parsed.Warnings,
		Errors:     make([]importRowError, 0, len(parsed.Errors)),
	}
	for _, e := range parsed.Errors {
		out.Errors = append(out.Errors, importRowError{Row: e.Row, Sheet: e.Sheet, Message: e.Message})
		out.Skipped++
	}

	seenCFInFile := map[string]bool{}
	for _, rec := range parsed.Records {
		if rec.TaxCode != "" && seenCFInFile[rec.TaxCode] {
			out.Errors = append(out.Errors, importRowError{Row: rec.Row, Sheet: rec.Sheet, Message: fmt.Sprintf("CF duplicato nel file (%s)", rec.TaxCode)})
			out.Skipped++
			continue
		}
		if rec.TaxCode != "" {
			seenCFInFile[rec.TaxCode] = true
		}

		var athleteID string
		if existingID, exists := existingByCF[rec.TaxCode]; rec.TaxCode != "" && exists {
			if duplicateMode == "skip" {
				out.Skipped++
				continue
			}
			athleteID = existingID
			if _, err := tx.Exec(`
				UPDATE athletes
				SET first_name = ?, last_name = ?,
				    birth_date = CASE WHEN ? != '' THEN ? ELSE birth_date END,
				    email = CASE WHEN ? != '' THEN ? ELSE email END,
				    phone = CASE WHEN ? != '' THEN ? ELSE phone END,
				    address = CASE WHEN ? != '' THEN ? ELSE address END,
				    guardian_name = CASE WHEN ? != '' THEN ? ELSE guardian_name END,
				    guardian_tax_code = CASE WHEN ? != '' THEN ? ELSE guardian_tax_code END,
				    guardian_email = CASE WHEN ? != '' THEN ? ELSE guardian_email END,
				    guardian_phone = CASE WHEN ? != '' THEN ? ELSE guardian_phone END,
				    notes = CASE WHEN ? != '' THEN ? ELSE notes END
				WHERE id = ? AND org_id = ?
			`, rec.FirstName, rec.LastName,
				rec.BirthDate, rec.BirthDate, rec.Email, rec.Email, rec.Phone, rec.Phone, rec.Address, rec.Address,
				rec.GuardianName, rec.GuardianName, rec.GuardianTaxCode, rec.GuardianTaxCode, rec.GuardianEmail, rec.GuardianEmail,
				rec.GuardianPhone, rec.GuardianPhone, rec.Notes, rec.Notes, athleteID, orgID); err != nil {
				return nil, fmt.Errorf("riga %d aggiornamento atleta: %w", rec.Row, err)
			}
			out.Updated++
		} else {
			athleteID = newID()
			if _, err := tx.Exec(`
				INSERT INTO athletes (
					id, org_id, first_name, last_name, tax_code, birth_date, email, phone, address,
					guardian_name, guardian_tax_code, guardian_email, guardian_phone, notes, status, created_at
				) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'active', ?)
			`, athleteID, orgID, rec.FirstName, rec.LastName, rec.TaxCode, rec.BirthDate, rec.Email, rec.Phone, rec.Address,
				rec.GuardianName, rec.GuardianTaxCode, rec.GuardianEmail, rec.GuardianPhone, rec.Notes, now); err != nil {
				return nil, fmt.Errorf("riga %d creazione atleta: %w", rec.Row, err)
			}
			if rec.TaxCode != "" {
				existingByCF[rec.TaxCode] = athleteID
			}
			out.Created++
		}

		// Medical certificate (avoid duplicate entry with identical expiry date)
		if rec.MedicalExpiresAt != "" {
			var existingMed int
			if err := tx.QueryRow(`SELECT COUNT(*) FROM medical_certificates WHERE org_id = ? AND athlete_id = ? AND expires_at = ?`, orgID, athleteID, rec.MedicalExpiresAt).Scan(&existingMed); err != nil {
				return nil, fmt.Errorf("riga %d verifica certificato medico: %w", rec.Row, err)
			}
			if existingMed == 0 {
				medType := rec.MedicalType
				if medType == "" {
					medType = "non_agonistico"
				}
				if _, err := tx.Exec(`
					INSERT INTO medical_certificates (id, org_id, athlete_id, cert_type, issued_at, expires_at, created_at)
					VALUES (?, ?, ?, ?, ?, ?, ?)
				`, newID(), orgID, athleteID, medType, rec.MedicalIssuedAt, rec.MedicalExpiresAt, now); err != nil {
					return nil, fmt.Errorf("riga %d certificato medico: %w", rec.Row, err)
				}
				out.MedicalCertsCreated++
			}
		}

		// Groups (supports multiple comma/semicolon-separated groups per athlete)
		if seasonID != "" {
			for _, groupName := range rec.Groups {
				groupName = strings.TrimSpace(groupName)
				if groupName == "" {
					continue
				}
				key := strings.ToLower(groupName)
				gid, ok := groupsByName[key]
				if !ok {
					gid = newID()
					if _, err := tx.Exec(`
						INSERT INTO groups (id, org_id, season_id, name, created_at)
						VALUES (?, ?, ?, ?, ?)
					`, gid, orgID, seasonID, groupName, now); err != nil {
						return nil, fmt.Errorf("riga %d creazione gruppo %q: %w", rec.Row, groupName, err)
					}
					groupsByName[key] = gid
					out.GroupsCreated++
				}
				if _, err := tx.Exec(`INSERT OR IGNORE INTO group_members (group_id, athlete_id, joined_at) VALUES (?, ?, ?)`, gid, athleteID, now); err != nil {
					return nil, fmt.Errorf("riga %d associazione gruppo %q: %w", rec.Row, groupName, err)
				}
			}
		}

		// Optional fees / orders / transactions (deduplicated per athlete+season+title+amount)
		if importFees && rec.Fee != nil && rec.Fee.AmountCents > 0 && seasonID != "" {
			var existingOrderID string
			errOrd := tx.QueryRow(`SELECT id FROM orders WHERE org_id = ? AND season_id = ? AND athlete_id = ? AND title = ? AND amount_cents = ? LIMIT 1`,
				orgID, seasonID, athleteID, rec.Fee.Title, rec.Fee.AmountCents).Scan(&existingOrderID)
			if errOrd != nil && !errors.Is(errOrd, sql.ErrNoRows) {
				return nil, fmt.Errorf("riga %d verifica quota: %w", rec.Row, errOrd)
			}
			if existingOrderID == "" {
				orderID := newID()
				if _, err := tx.Exec(`
					INSERT INTO orders (id, org_id, season_id, athlete_id, title, amount_cents, due_date, notes, created_at)
					VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
				`, orderID, orgID, seasonID, athleteID, rec.Fee.Title, rec.Fee.AmountCents, rec.Fee.DueDate, rec.Fee.Notes, now); err != nil {
					return nil, fmt.Errorf("riga %d creazione quota: %w", rec.Row, err)
				}
				out.OrdersCreated++

				if rec.Fee.PaidCents > 0 {
					paidAt := rec.Fee.PaidAt
					if paidAt == "" {
						paidAt = time.Now().UTC().Format("2006-01-02")
					}
					method := rec.Fee.Method
					if method == "" {
						method = "bonifico"
					}
					if _, err := tx.Exec(`
						INSERT INTO transactions (id, org_id, order_id, amount_cents, method, paid_at, receipt_number, notes, created_at)
						VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
					`, newID(), orgID, orderID, rec.Fee.PaidCents, method, paidAt, rec.Fee.ReceiptNumber, rec.Fee.Notes, now); err != nil {
						return nil, fmt.Errorf("riga %d registrazione pagamento: %w", rec.Row, err)
					}
					out.TransactionsCreated++
				}
			}
		}

		// Optional Libro Soci entry (deduplicated by athlete_id or case-insensitive tax_code)
		if importLibroSoci && rec.LibroSoci != nil {
			var existsLS int
			if err := tx.QueryRow(`SELECT COUNT(*) FROM libro_soci WHERE org_id = ? AND (athlete_id = ? OR (? != '' AND UPPER(TRIM(tax_code)) = ?))`, orgID, athleteID, rec.TaxCode, rec.TaxCode).Scan(&existsLS); err != nil {
				return nil, fmt.Errorf("riga %d verifica libro soci: %w", rec.Row, err)
			}
			if existsLS == 0 {
				memberNum := rec.LibroSoci.MemberNumber
				if memberNum <= 0 {
					maxMemberNum++
					memberNum = maxMemberNum
				} else if memberNum > maxMemberNum {
					maxMemberNum = memberNum
				}
				memberType := rec.LibroSoci.MemberType
				if memberType == "" {
					memberType = "ordinario"
				}
				feePaidInt := 0
				if rec.LibroSoci.FeePaid {
					feePaidInt = 1
				}
				fullName := strings.TrimSpace(rec.FirstName + " " + rec.LastName)
				if _, err := tx.Exec(`
					INSERT INTO libro_soci (id, org_id, member_number, athlete_id, full_name, tax_code, member_type, admitted_at, resigned_at, fee_paid, notes, created_at)
					VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
				`, newID(), orgID, memberNum, athleteID, fullName, rec.TaxCode, memberType, rec.LibroSoci.AdmittedAt, rec.LibroSoci.ResignedAt, feePaidInt, rec.LibroSoci.Notes, now); err != nil {
					return nil, fmt.Errorf("riga %d libro soci: %w", rec.Row, err)
				}
				out.LibroSociCreated++
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	tx = nil
	return out, nil
}

func (s *Server) handleExportAthletes(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	format := strings.ToLower(cleanStr(r.URL.Query().Get("format")))
	if format != "xlsx" {
		format = "csv"
	}
	scope := strings.ToLower(cleanStr(r.URL.Query().Get("scope")))
	groupFilter := cleanStr(r.URL.Query().Get("group_id"))
	now := time.Now().UTC()

	seasonID, _ := s.activeSeasonID(p.OrgID)
	groupNames := map[string]string{}
	athleteGroups := map[string][]string{}
	if seasonID != "" {
		gRows, err := s.DB.Query(`SELECT id, name FROM groups WHERE org_id = ? AND season_id = ?`, p.OrgID, seasonID)
		if err == nil {
			for gRows.Next() {
				var id, name string
				if err := gRows.Scan(&id, &name); err == nil {
					groupNames[id] = name
				}
			}
			gRows.Close()
		}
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
					athleteGroups[aid] = append(athleteGroups[aid], gid)
				}
			}
			gmRows.Close()
		}
	}

	rows, err := s.DB.Query(`
		SELECT a.id, a.first_name, a.last_name, a.tax_code, a.birth_date, a.email, a.phone, a.address,
		       a.guardian_name, a.guardian_tax_code, a.guardian_email, a.guardian_phone, a.notes,
		       COALESCE((SELECT m.expires_at FROM medical_certificates m WHERE m.athlete_id = a.id ORDER BY m.expires_at DESC, m.created_at DESC LIMIT 1), ''),
		       COALESCE((SELECT m.cert_type FROM medical_certificates m WHERE m.athlete_id = a.id ORDER BY m.expires_at DESC, m.created_at DESC LIMIT 1), '')
		FROM athletes a
		WHERE a.org_id = ? AND a.status = 'active'
		ORDER BY a.last_name ASC, a.first_name ASC
	`, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore export atleti")
		return
	}
	defer rows.Close()

	var headers []string
	var dataRows [][]string
	sheetName := "Atleti"

	switch scope {
	case "medical":
		sheetName = "Visite Mediche"
		headers = []string{"Cognome", "Nome", "Codice Fiscale", "Gruppi", "Tipo Certificato", "Scadenza", "Stato", "Email", "Telefono"}
	case "groups":
		sheetName = "Roster Gruppi"
		headers = []string{"Gruppo", "Cognome", "Nome", "Codice Fiscale", "Data Nascita", "Visita Medica", "Email", "Telefono"}
	default:
		headers = []string{
			"Cognome", "Nome", "Codice Fiscale", "Data Nascita", "Email", "Telefono", "Indirizzo",
			"Genitore", "CF Genitore", "Email Genitore", "Telefono Genitore",
			"Gruppi", "Tipo Visita", "Scadenza Visita", "Stato Visita", "Note",
		}
	}

	for rows.Next() {
		var id, first, last, cf, birth, email, phone, addr, gName, gCF, gEmail, gPhone, notes, medExp, medType string
		if err := rows.Scan(&id, &first, &last, &cf, &birth, &email, &phone, &addr, &gName, &gCF, &gEmail, &gPhone, &notes, &medExp, &medType); err != nil {
			continue
		}
		gids := athleteGroups[id]
		if groupFilter != "" {
			matched := false
			for _, gid := range gids {
				if gid == groupFilter {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		gLabelList := []string{}
		for _, gid := range gids {
			if n := groupNames[gid]; n != "" {
				gLabelList = append(gLabelList, n)
			}
		}
		gLabels := strings.Join(gLabelList, ", ")
		medStatus := computeMedicalStatus(medExp, now)

		switch scope {
		case "medical":
			dataRows = append(dataRows, []string{last, first, cf, gLabels, medType, medExp, medStatus, email, phone})
		case "groups":
			if len(gLabelList) == 0 {
				dataRows = append(dataRows, []string{"Senza gruppo", last, first, cf, birth, medExp, email, phone})
			} else {
				for _, gn := range gLabelList {
					dataRows = append(dataRows, []string{gn, last, first, cf, birth, medExp, email, phone})
				}
			}
		default:
			dataRows = append(dataRows, []string{
				last, first, cf, birth, email, phone, addr,
				gName, gCF, gEmail, gPhone,
				gLabels, medType, medExp, medStatus, notes,
			})
		}
	}

	var buf bytes.Buffer
	dateStr := time.Now().Format("2006-01-02")
	if format == "xlsx" {
		if err := tabular.WriteXLSX(&buf, sheetName, headers, dataRows); err != nil {
			writeError(w, http.StatusInternalServerError, "Errore generazione XLSX")
			return
		}
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="miaasd-%s-%s.xlsx"`, scopeOrDefault(scope), dateStr))
	} else {
		if err := tabular.WriteCSV(&buf, headers, dataRows); err != nil {
			writeError(w, http.StatusInternalServerError, "Errore generazione CSV")
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="miaasd-%s-%s.csv"`, scopeOrDefault(scope), dateStr))
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

func scopeOrDefault(scope string) string {
	if scope == "" {
		return "atleti"
	}
	return scope
}
