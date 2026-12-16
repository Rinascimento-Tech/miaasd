package api

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Rinascimento-Tech/miaasd/internal/migration"
	"github.com/Rinascimento-Tech/miaasd/internal/storage"
	"github.com/Rinascimento-Tech/miaasd/internal/tabular"
)

const (
	maxImportUploadBytes = 25 << 20 // 25 MiB for multi-file ZIP bundles with PDFs
	maxDryRunDiffItems   = 100
)

type importRowError struct {
	Row     int    `json:"row"`
	Sheet   string `json:"sheet,omitempty"`
	Message string `json:"message"`
}

type importFieldDiff struct {
	Field string `json:"field"`
	Label string `json:"label"`
	Old   string `json:"old"`
	New   string `json:"new"`
}

type importDiffItem struct {
	Row               int               `json:"row"`
	Sheet             string            `json:"sheet,omitempty"`
	Action            string            `json:"action"` // "create", "update", "skip"
	AthleteName       string            `json:"athlete_name"`
	TaxCode           string            `json:"tax_code,omitempty"`
	Reason            string            `json:"reason,omitempty"`
	FieldChanges      []importFieldDiff `json:"field_changes,omitempty"`
	GroupsToAdd       []string          `json:"groups_to_add,omitempty"`
	MedicalAction     string            `json:"medical_action,omitempty"`
	MedicalPDF        string            `json:"medical_pdf,omitempty"`
	InstallmentsToAdd []string          `json:"installments_to_add,omitempty"`
	ReceiptPDFs       []string          `json:"receipt_pdfs,omitempty"`
}

type importDryRunSummary struct {
	AthletesCreate     int              `json:"athletes_create"`
	AthletesUpdate     int              `json:"athletes_update"`
	AthletesSkip       int              `json:"athletes_skip"`
	GroupsCreate       int              `json:"groups_create"`
	MedicalCertsCreate int              `json:"medical_certs_create"`
	MedicalPDFsAttach  int              `json:"medical_pdfs_attach"`
	SeasonsCreate      int              `json:"seasons_create"`
	OrdersCreate       int              `json:"orders_create"`
	TransactionsCreate int              `json:"transactions_create"`
	ReceiptPDFsAttach  int              `json:"receipt_pdfs_attach"`
	LibroSociCreate    int              `json:"libro_soci_create"`
	DiffItems          []importDiffItem `json:"diff_items"`
	DiffTotal          int              `json:"diff_total"`
}

func (s *Server) handleListImportPresets(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, migration.DefaultRegistry.List())
}

func (s *Server) handleImportPreview(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	r.Body = http.MaxBytesReader(w, r.Body, maxImportUploadBytes+64*1024)
	if err := r.ParseMultipartForm(maxImportUploadBytes); err != nil {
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

	data, err := io.ReadAll(io.LimitReader(file, maxImportUploadBytes+1))
	if err != nil || len(data) == 0 || len(data) > maxImportUploadBytes {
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

type existingAthleteSnapshot struct {
	ID              string
	FirstName       string
	LastName        string
	TaxCode         string
	BirthDate       string
	Email           string
	Phone           string
	Address         string
	GuardianName    string
	GuardianTaxCode string
	GuardianEmail   string
	GuardianPhone   string
	Notes           string
}

func (s *Server) computeImportDryRun(orgID string, parsed *migration.ParseResult, duplicateMode string, importFees, importLibroSoci bool) (importDryRunSummary, []importRowError) {
	summary := importDryRunSummary{
		DiffItems: []importDiffItem{},
	}
	errs := make([]importRowError, 0, len(parsed.Errors))
	for _, e := range parsed.Errors {
		errs = append(errs, importRowError{Row: e.Row, Sheet: e.Sheet, Message: e.Message})
		summary.AthletesSkip++
	}

	existingByCF := s.loadExistingAthletesByCF(orgID)
	seasonID, _ := s.activeSeasonID(orgID)
	existingSeasons := s.loadExistingSeasons(orgID)
	plannedSeasons := map[string]bool{}
	existingGroups := s.loadExistingGroups(orgID, seasonID)
	plannedGroups := map[string]bool{}
	seenCF := map[string]bool{}

	addDiff := func(item importDiffItem) {
		summary.DiffTotal++
		if len(summary.DiffItems) < maxDryRunDiffItems {
			summary.DiffItems = append(summary.DiffItems, item)
		}
	}

	for _, rec := range parsed.Records {
		athleteName := strings.TrimSpace(rec.FirstName + " " + rec.LastName)
		if rec.TaxCode != "" && seenCF[rec.TaxCode] {
			errs = append(errs, importRowError{Row: rec.Row, Sheet: rec.Sheet, Message: fmt.Sprintf("CF duplicato nel file (%s)", rec.TaxCode)})
			summary.AthletesSkip++
			addDiff(importDiffItem{
				Row:         rec.Row,
				Sheet:       rec.Sheet,
				Action:      "skip",
				AthleteName: athleteName,
				TaxCode:     rec.TaxCode,
				Reason:      "CF duplicato nel file",
			})
			continue
		}
		if rec.TaxCode != "" {
			seenCF[rec.TaxCode] = true
		}

		diff := importDiffItem{
			Row:         rec.Row,
			Sheet:       rec.Sheet,
			AthleteName: athleteName,
			TaxCode:     rec.TaxCode,
		}

		existing, exists := existingByCF[rec.TaxCode]
		existingID := ""
		if rec.TaxCode != "" && exists {
			if duplicateMode == "skip" {
				summary.AthletesSkip++
				diff.Action = "skip"
				diff.Reason = "CF già presente (modalità salta)"
				addDiff(diff)
				continue
			}
			existingID = existing.ID
			summary.AthletesUpdate++
			diff.Action = "update"
			diff.FieldChanges = computeAthleteFieldDiffs(existing, rec)
		} else {
			summary.AthletesCreate++
			diff.Action = "create"
		}

		// Medical certificate & PDF
		var targetMedCertID string
		var targetMedHasAttachment bool
		if rec.MedicalExpiresAt != "" {
			if existingID != "" {
				var attID string
				if err := s.DB.QueryRow(`SELECT id, attachment_id FROM medical_certificates WHERE org_id = ? AND athlete_id = ? AND expires_at = ? LIMIT 1`,
					orgID, existingID, rec.MedicalExpiresAt).Scan(&targetMedCertID, &attID); err == nil {
					targetMedHasAttachment = attID != ""
				}
			}
			if targetMedCertID == "" {
				summary.MedicalCertsCreate++
				diff.MedicalAction = fmt.Sprintf("Nuovo certificato (%s, scad. %s)", medicalTypeLabel(rec.MedicalType), rec.MedicalExpiresAt)
			}
		} else if existingID != "" && rec.MedicalAttachment != nil {
			var attID string
			if err := s.DB.QueryRow(`SELECT id, attachment_id FROM medical_certificates WHERE org_id = ? AND athlete_id = ? ORDER BY expires_at DESC, created_at DESC LIMIT 1`,
				orgID, existingID).Scan(&targetMedCertID, &attID); err == nil {
				targetMedHasAttachment = attID != ""
			}
		}

		if rec.MedicalAttachment != nil {
			if targetMedCertID == "" && rec.MedicalExpiresAt == "" {
				summary.MedicalCertsCreate++
				diff.MedicalAction = "Nuovo certificato da PDF"
			}
			if !targetMedHasAttachment {
				summary.MedicalPDFsAttach++
				diff.MedicalPDF = rec.MedicalAttachment.Filename
				if diff.MedicalAction == "" {
					diff.MedicalAction = "Allega PDF a certificato esistente"
				}
			}
		}

		// Groups
		if seasonID != "" {
			for _, g := range rec.Groups {
				gTrim := strings.TrimSpace(g)
				key := strings.ToLower(gTrim)
				if key != "" {
					diff.GroupsToAdd = append(diff.GroupsToAdd, gTrim)
					if existingGroups[key] == "" && !plannedGroups[key] {
						plannedGroups[key] = true
						summary.GroupsCreate++
					}
				}
			}
		}

		// Historical installments, orders, transactions & receipt PDFs
		if importFees {
			for _, fee := range rec.AllFees() {
				if fee.AmountCents <= 0 {
					continue
				}
				targetSeasonID := seasonID
				if sName := strings.TrimSpace(fee.Season); sName != "" {
					sKey := strings.ToLower(sName)
					if sid, ok := existingSeasons[sKey]; ok {
						targetSeasonID = sid
					} else {
						targetSeasonID = ""
						if !plannedSeasons[sKey] {
							plannedSeasons[sKey] = true
							summary.SeasonsCreate++
						}
					}
				}
				if targetSeasonID == "" && strings.TrimSpace(fee.Season) == "" {
					continue
				}

				var existingOrderID string
				if existingID != "" && targetSeasonID != "" {
					existingOrderID = s.findExistingOrderID(s.DB, orgID, targetSeasonID, existingID, fee)
				}
				if existingOrderID == "" {
					summary.OrdersCreate++
					if fee.PaidCents > 0 {
						summary.TransactionsCreate++
					}
					diff.InstallmentsToAdd = append(diff.InstallmentsToAdd, formatInstallmentSummary(fee, false))
				} else if fee.PaidCents > 0 {
					if !s.transactionExists(s.DB, orgID, existingOrderID, fee) {
						summary.TransactionsCreate++
						diff.InstallmentsToAdd = append(diff.InstallmentsToAdd, formatInstallmentSummary(fee, true))
					}
				}
			}

			for _, rAtt := range rec.ReceiptAttachments {
				alreadyHas := false
				if existingID != "" {
					var c int
					if err := s.DB.QueryRow(`SELECT COUNT(*) FROM attachments WHERE org_id = ? AND entity_type = 'athlete_document' AND entity_id = ? AND filename = ?`,
						orgID, existingID, sanitizeFilename(rAtt.Filename)).Scan(&c); err == nil && c > 0 {
						alreadyHas = true
					}
				}
				if !alreadyHas {
					summary.ReceiptPDFsAttach++
					diff.ReceiptPDFs = append(diff.ReceiptPDFs, rAtt.Filename)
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

		addDiff(diff)
	}

	return summary, errs
}

func computeAthleteFieldDiffs(old existingAthleteSnapshot, rec migration.CanonicalRecord) []importFieldDiff {
	var changes []importFieldDiff
	add := func(field, label, oldVal, newVal string, allowEmpty bool) {
		if !allowEmpty && newVal == "" {
			return
		}
		if strings.TrimSpace(oldVal) != strings.TrimSpace(newVal) {
			changes = append(changes, importFieldDiff{
				Field: field,
				Label: label,
				Old:   oldVal,
				New:   newVal,
			})
		}
	}
	add("first_name", "Nome", old.FirstName, rec.FirstName, true)
	add("last_name", "Cognome", old.LastName, rec.LastName, true)
	add("birth_date", "Data nascita", old.BirthDate, rec.BirthDate, false)
	add("email", "Email", old.Email, rec.Email, false)
	add("phone", "Telefono", old.Phone, rec.Phone, false)
	add("address", "Indirizzo", old.Address, rec.Address, false)
	add("guardian_name", "Tutore", old.GuardianName, rec.GuardianName, false)
	add("guardian_tax_code", "CF Tutore", old.GuardianTaxCode, rec.GuardianTaxCode, false)
	add("guardian_email", "Email Tutore", old.GuardianEmail, rec.GuardianEmail, false)
	add("guardian_phone", "Tel. Tutore", old.GuardianPhone, rec.GuardianPhone, false)
	add("notes", "Note", old.Notes, rec.Notes, false)
	return changes
}

func medicalTypeLabel(t string) string {
	if t == "agonistico" {
		return "Agonistico"
	}
	return "Non agonistico"
}

func formatEuroCents(cents int) string {
	eur := cents / 100
	rem := cents % 100
	if rem < 0 {
		rem = -rem
	}
	return fmt.Sprintf("€ %d,%02d", eur, rem)
}

func formatInstallmentSummary(fee migration.FeeRecord, txOnly bool) string {
	var parts []string
	prefix := fee.Title
	if fee.Season != "" {
		prefix = "[" + fee.Season + "] " + prefix
	}
	if txOnly {
		parts = append(parts, "Pagamento "+prefix)
	} else {
		parts = append(parts, prefix)
	}
	parts = append(parts, formatEuroCents(fee.AmountCents))
	if fee.PaidCents > 0 {
		if fee.PaidCents >= fee.AmountCents {
			parts = append(parts, "Pagato")
		} else {
			parts = append(parts, "Versato "+formatEuroCents(fee.PaidCents))
		}
	} else if fee.DueDate != "" {
		parts = append(parts, "Scad. "+fee.DueDate)
	}
	if fee.ReceiptNumber != "" {
		parts = append(parts, "Ric. "+fee.ReceiptNumber)
	}
	return strings.Join(parts, " · ")
}

type sqlQueryRower interface {
	QueryRow(query string, args ...any) *sql.Row
}

func (s *Server) findExistingOrderID(q sqlQueryRower, orgID, seasonID, athleteID string, fee migration.FeeRecord) string {
	var id string
	if fee.DueDate != "" {
		_ = q.QueryRow(`SELECT id FROM orders WHERE org_id = ? AND season_id = ? AND athlete_id = ? AND title = ? AND amount_cents = ? AND due_date = ? LIMIT 1`,
			orgID, seasonID, athleteID, fee.Title, fee.AmountCents, fee.DueDate).Scan(&id)
		return id
	}
	_ = q.QueryRow(`SELECT id FROM orders WHERE org_id = ? AND season_id = ? AND athlete_id = ? AND title = ? AND amount_cents = ? LIMIT 1`,
		orgID, seasonID, athleteID, fee.Title, fee.AmountCents).Scan(&id)
	return id
}

func (s *Server) transactionExists(q sqlQueryRower, orgID, orderID string, fee migration.FeeRecord) bool {
	if fee.ReceiptNumber != "" {
		var c int
		if err := q.QueryRow(`SELECT COUNT(*) FROM transactions WHERE org_id = ? AND order_id = ? AND receipt_number = ?`,
			orgID, orderID, fee.ReceiptNumber).Scan(&c); err == nil && c > 0 {
			return true
		}
	}
	var c int
	if err := q.QueryRow(`SELECT COUNT(*) FROM transactions WHERE org_id = ? AND order_id = ? AND amount_cents = ? AND (? = '' OR paid_at = ?)`,
		orgID, orderID, fee.PaidCents, fee.PaidAt, fee.PaidAt).Scan(&c); err == nil && c > 0 {
		return true
	}
	return false
}

func (s *Server) loadExistingAthletesByCF(orgID string) map[string]existingAthleteSnapshot {
	existingByCF := map[string]existingAthleteSnapshot{}
	exRows, err := s.DB.Query(`
		SELECT id, first_name, last_name, tax_code, birth_date, email, phone, address,
		       guardian_name, guardian_tax_code, guardian_email, guardian_phone, notes
		FROM athletes WHERE org_id = ? AND status = 'active' AND tax_code != ''
	`, orgID)
	if err == nil {
		for exRows.Next() {
			var snap existingAthleteSnapshot
			if err := exRows.Scan(&snap.ID, &snap.FirstName, &snap.LastName, &snap.TaxCode, &snap.BirthDate,
				&snap.Email, &snap.Phone, &snap.Address, &snap.GuardianName, &snap.GuardianTaxCode,
				&snap.GuardianEmail, &snap.GuardianPhone, &snap.Notes); err == nil {
				existingByCF[strings.ToUpper(strings.TrimSpace(snap.TaxCode))] = snap
			}
		}
		exRows.Close()
	}
	return existingByCF
}

func (s *Server) loadExistingSeasons(orgID string) map[string]string {
	seasonsByName := map[string]string{}
	rows, err := s.DB.Query(`SELECT id, name FROM seasons WHERE org_id = ?`, orgID)
	if err == nil {
		for rows.Next() {
			var id, name string
			if err := rows.Scan(&id, &name); err == nil {
				seasonsByName[strings.ToLower(strings.TrimSpace(name))] = id
			}
		}
		rows.Close()
	}
	return seasonsByName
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
	r.Body = http.MaxBytesReader(w, r.Body, maxImportUploadBytes+64*1024)
	if err := r.ParseMultipartForm(maxImportUploadBytes); err != nil {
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

	data, err := io.ReadAll(io.LimitReader(file, maxImportUploadBytes+1))
	if err != nil || len(data) == 0 || len(data) > maxImportUploadBytes {
		writeError(w, http.StatusBadRequest, "Errore lettura file")
		return
	}

	parsed, err := migration.DefaultRegistry.Parse(header.Filename, data, presetID, customMapping)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Impossibile leggere il file: "+err.Error())
		return
	}

	res, err := s.commitParsedImport(r.Context(), p.OrgID, parsed, duplicateMode, importFees, importLibroSoci)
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
	MedicalPDFsAttached int              `json:"medical_pdfs_attached"`
	SeasonsCreated      int              `json:"seasons_created"`
	OrdersCreated       int              `json:"orders_created"`
	TransactionsCreated int              `json:"transactions_created"`
	ReceiptPDFsAttached int              `json:"receipt_pdfs_attached"`
	LibroSociCreated    int              `json:"libro_soci_created"`
	PresetID            string           `json:"preset_id"`
	PresetName          string           `json:"preset_name"`
	Warnings            []string         `json:"warnings"`
	Errors              []importRowError `json:"errors"`
}

func (s *Server) commitParsedImport(ctx context.Context, orgID string, parsed *migration.ParseResult, duplicateMode string, importFees, importLibroSoci bool) (*importCommitResult, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	var store storage.Store
	var writtenStorageKeys []string
	defer func() {
		if tx != nil {
			_ = tx.Rollback()
			if store != nil {
				for _, key := range writtenStorageKeys {
					_ = store.Delete(ctx, key)
				}
			}
		}
	}()

	getStore := func() (storage.Store, error) {
		if store != nil {
			return store, nil
		}
		st, err := s.ensureStore()
		if err != nil {
			return nil, err
		}
		store = st
		return store, nil
	}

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

	seasonsByName := map[string]string{}
	sRows, err := tx.Query(`SELECT id, name FROM seasons WHERE org_id = ?`, orgID)
	if err != nil {
		return nil, fmt.Errorf("lettura stagioni esistenti: %w", err)
	}
	for sRows.Next() {
		var id, name string
		if err := sRows.Scan(&id, &name); err != nil {
			sRows.Close()
			return nil, fmt.Errorf("scansione stagioni esistenti: %w", err)
		}
		seasonsByName[strings.ToLower(strings.TrimSpace(name))] = id
	}
	if err := sRows.Err(); err != nil {
		sRows.Close()
		return nil, fmt.Errorf("iterazione stagioni esistenti: %w", err)
	}
	sRows.Close()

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

		// Medical certificate & optional PDF attachment
		var targetMedCertID string
		var targetMedAttachmentID string
		if rec.MedicalExpiresAt != "" {
			errMed := tx.QueryRow(`SELECT id, attachment_id FROM medical_certificates WHERE org_id = ? AND athlete_id = ? AND expires_at = ? LIMIT 1`,
				orgID, athleteID, rec.MedicalExpiresAt).Scan(&targetMedCertID, &targetMedAttachmentID)
			if errMed != nil && !errors.Is(errMed, sql.ErrNoRows) {
				return nil, fmt.Errorf("riga %d verifica certificato medico: %w", rec.Row, errMed)
			}
			if targetMedCertID == "" {
				medType := rec.MedicalType
				if medType == "" {
					medType = "non_agonistico"
				}
				targetMedCertID = newID()
				if _, err := tx.Exec(`
					INSERT INTO medical_certificates (id, org_id, athlete_id, cert_type, issued_at, expires_at, created_at)
					VALUES (?, ?, ?, ?, ?, ?, ?)
				`, targetMedCertID, orgID, athleteID, medType, rec.MedicalIssuedAt, rec.MedicalExpiresAt, now); err != nil {
					return nil, fmt.Errorf("riga %d certificato medico: %w", rec.Row, err)
				}
				out.MedicalCertsCreated++
			}
		} else if rec.MedicalAttachment != nil {
			errMed := tx.QueryRow(`SELECT id, attachment_id FROM medical_certificates WHERE org_id = ? AND athlete_id = ? ORDER BY expires_at DESC, created_at DESC LIMIT 1`,
				orgID, athleteID).Scan(&targetMedCertID, &targetMedAttachmentID)
			if errMed != nil && !errors.Is(errMed, sql.ErrNoRows) {
				return nil, fmt.Errorf("riga %d ricerca certificato medico per PDF: %w", rec.Row, errMed)
			}
			if targetMedCertID == "" {
				medType := rec.MedicalType
				if medType == "" {
					medType = "non_agonistico"
				}
				targetMedCertID = newID()
				if _, err := tx.Exec(`
					INSERT INTO medical_certificates (id, org_id, athlete_id, cert_type, issued_at, expires_at, created_at)
					VALUES (?, ?, ?, ?, ?, ?, ?)
				`, targetMedCertID, orgID, athleteID, medType, rec.MedicalIssuedAt, "", now); err != nil {
					return nil, fmt.Errorf("riga %d creazione certificato medico per PDF: %w", rec.Row, err)
				}
				out.MedicalCertsCreated++
			}
		}

		if rec.MedicalAttachment != nil && targetMedCertID != "" && targetMedAttachmentID == "" {
			st, err := getStore()
			if err != nil {
				return nil, fmt.Errorf("riga %d storage allegati non disponibile: %w", rec.Row, err)
			}
			ext, ok := allowedContentType("medical_certificate", rec.MedicalAttachment.ContentType)
			if ok {
				attID := newID()
				fname := sanitizeFilename(rec.MedicalAttachment.Filename)
				storageKey := fmt.Sprintf("%s/medical_certificate/%s%s", orgID, attID, ext)
				size, err := st.Put(ctx, storageKey, bytes.NewReader(rec.MedicalAttachment.Data), rec.MedicalAttachment.ContentType)
				if err != nil {
					return nil, fmt.Errorf("riga %d salvataggio PDF medico %q: %w", rec.Row, fname, err)
				}
				writtenStorageKeys = append(writtenStorageKeys, storageKey)
				label := rec.MedicalAttachment.Label
				if label == "" {
					label = "Certificato medico"
				}
				if _, err := tx.Exec(`
					INSERT INTO attachments (id, org_id, entity_type, entity_id, filename, content_type, size_bytes, storage_key, label, created_at)
					VALUES (?, ?, 'medical_certificate', ?, ?, ?, ?, ?, ?, ?)
				`, attID, orgID, targetMedCertID, fname, rec.MedicalAttachment.ContentType, size, storageKey, label, now); err != nil {
					return nil, fmt.Errorf("riga %d registrazione allegato medico: %w", rec.Row, err)
				}
				if _, err := tx.Exec(`UPDATE medical_certificates SET attachment_id = ? WHERE id = ? AND org_id = ?`, attID, targetMedCertID, orgID); err != nil {
					return nil, fmt.Errorf("riga %d collegamento PDF medico: %w", rec.Row, err)
				}
				out.MedicalPDFsAttached++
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

		// Historical installments, orders, payment receipts, and receipt PDFs
		if importFees {
			for _, fee := range rec.AllFees() {
				if fee.AmountCents <= 0 {
					continue
				}
				targetSeasonID := seasonID
				if sName := strings.TrimSpace(fee.Season); sName != "" {
					sKey := strings.ToLower(sName)
					if sid, ok := seasonsByName[sKey]; ok {
						targetSeasonID = sid
					} else {
						sid = newID()
						if _, err := tx.Exec(`
							INSERT INTO seasons (id, org_id, name, is_active, created_at)
							VALUES (?, ?, ?, 0, ?)
						`, sid, orgID, sName, now); err != nil {
							return nil, fmt.Errorf("riga %d creazione stagione storica %q: %w", rec.Row, sName, err)
						}
						seasonsByName[sKey] = sid
						targetSeasonID = sid
						out.SeasonsCreated++
					}
				}
				if targetSeasonID == "" {
					continue
				}

				orderID := s.findExistingOrderID(tx, orgID, targetSeasonID, athleteID, fee)
				if orderID == "" {
					orderID = newID()
					if _, err := tx.Exec(`
						INSERT INTO orders (id, org_id, season_id, athlete_id, title, amount_cents, due_date, notes, created_at)
						VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
					`, orderID, orgID, targetSeasonID, athleteID, fee.Title, fee.AmountCents, fee.DueDate, fee.Notes, now); err != nil {
						return nil, fmt.Errorf("riga %d creazione quota: %w", rec.Row, err)
					}
					out.OrdersCreated++
				}

				if fee.PaidCents > 0 && !s.transactionExists(tx, orgID, orderID, fee) {
					paidAt := fee.PaidAt
					if paidAt == "" {
						paidAt = time.Now().UTC().Format("2006-01-02")
					}
					method := fee.Method
					if method == "" {
						method = "bonifico"
					}
					if _, err := tx.Exec(`
						INSERT INTO transactions (id, org_id, order_id, amount_cents, method, paid_at, receipt_number, notes, created_at)
						VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
					`, newID(), orgID, orderID, fee.PaidCents, method, paidAt, fee.ReceiptNumber, fee.Notes, now); err != nil {
						return nil, fmt.Errorf("riga %d registrazione pagamento: %w", rec.Row, err)
					}
					out.TransactionsCreated++
				}
			}

			for _, rAtt := range rec.ReceiptAttachments {
				fname := sanitizeFilename(rAtt.Filename)
				var existsAtt int
				if err := tx.QueryRow(`SELECT COUNT(*) FROM attachments WHERE org_id = ? AND entity_type = 'athlete_document' AND entity_id = ? AND filename = ?`,
					orgID, athleteID, fname).Scan(&existsAtt); err != nil {
					return nil, fmt.Errorf("riga %d verifica allegato ricevuta: %w", rec.Row, err)
				}
				if existsAtt > 0 {
					continue
				}
				st, err := getStore()
				if err != nil {
					return nil, fmt.Errorf("riga %d storage allegati non disponibile: %w", rec.Row, err)
				}
				ext, ok := allowedContentType("athlete_document", rAtt.ContentType)
				if !ok {
					continue
				}
				attID := newID()
				storageKey := fmt.Sprintf("%s/athlete_document/%s%s", orgID, attID, ext)
				size, err := st.Put(ctx, storageKey, bytes.NewReader(rAtt.Data), rAtt.ContentType)
				if err != nil {
					return nil, fmt.Errorf("riga %d salvataggio PDF ricevuta %q: %w", rec.Row, fname, err)
				}
				writtenStorageKeys = append(writtenStorageKeys, storageKey)
				label := rAtt.Label
				if label == "" {
					label = "Ricevuta pagamento"
				}
				if _, err := tx.Exec(`
					INSERT INTO attachments (id, org_id, entity_type, entity_id, filename, content_type, size_bytes, storage_key, label, created_at)
					VALUES (?, ?, 'athlete_document', ?, ?, ?, ?, ?, ?, ?)
				`, attID, orgID, athleteID, fname, rAtt.ContentType, size, storageKey, label, now); err != nil {
					return nil, fmt.Errorf("riga %d registrazione PDF ricevuta: %w", rec.Row, err)
				}
				out.ReceiptPDFsAttached++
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
