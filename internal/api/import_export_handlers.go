package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Rinascimento-Tech/miaasd/internal/tabular"
)

var athleteImportAliases = map[string][]string{
	"first_name":         {"nome", "first_name", "firstname", "name"},
	"last_name":          {"cognome", "last_name", "lastname", "surname"},
	"tax_code":           {"codice fiscale", "cf", "tax_code", "codice_fiscale", "c.f."},
	"birth_date":         {"data di nascita", "data nascita", "nato il", "birth_date", "birthdate", "nascita"},
	"email":              {"email", "e-mail", "mail", "email atleta"},
	"phone":              {"telefono", "cellulare", "phone", "tel", "mobile"},
	"address":            {"indirizzo", "address", "residenza", "via"},
	"guardian_name":      {"genitore", "tutore", "guardian_name", "nome genitore", "genitore / tutore"},
	"guardian_tax_code":  {"cf genitore", "codice fiscale genitore", "guardian_tax_code"},
	"guardian_email":     {"email genitore", "guardian_email"},
	"guardian_phone":     {"telefono genitore", "guardian_phone"},
	"medical_expires_at": {"scadenza visita", "scadenza certificato", "certificato medico", "visita medica", "medical_expires_at", "scadenza"},
	"medical_type":       {"tipo visita", "tipo certificato", "medical_type"},
	"group_name":         {"gruppo", "squadra", "corso", "categoria", "group", "group_name"},
	"notes":              {"note", "notes"},
}

func suggestMapping(headers []string) map[string]string {
	out := map[string]string{}
	used := map[int]bool{}
	for field, aliases := range athleteImportAliases {
		for idx, h := range headers {
			if used[idx] {
				continue
			}
			norm := strings.ToLower(strings.TrimSpace(h))
			for _, a := range aliases {
				if norm == a {
					out[field] = h
					used[idx] = true
					break
				}
			}
			if _, ok := out[field]; ok {
				break
			}
		}
	}
	return out
}

func (s *Server) handleImportPreview(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes+64*1024)
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil {
		writeError(w, http.StatusBadRequest, "File troppo grande o richiesta non valida")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "Seleziona un file CSV o XLSX")
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxUploadBytes+1))
	if err != nil || len(data) == 0 || len(data) > maxUploadBytes {
		writeError(w, http.StatusBadRequest, "Errore lettura file")
		return
	}

	headers, rows, err := tabular.ParseFile(header.Filename, data)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Impossibile leggere il file: "+err.Error())
		return
	}
	sample := rows
	if len(sample) > 5 {
		sample = sample[:5]
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"filename":          header.Filename,
		"headers":           headers,
		"sample_rows":       sample,
		"total_rows":        len(rows),
		"suggested_mapping": suggestMapping(headers),
	})
}

type importRowError struct {
	Row     int    `json:"row"`
	Message string `json:"message"`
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

	mappingRaw := r.FormValue("mapping")
	mapping := map[string]string{}
	if mappingRaw != "" {
		if err := json.Unmarshal([]byte(mappingRaw), &mapping); err != nil {
			writeError(w, http.StatusBadRequest, "Mappatura colonne non valida")
			return
		}
	}
	duplicateMode := cleanStr(r.FormValue("duplicate_mode"))
	if duplicateMode != "update" {
		duplicateMode = "skip"
	}

	data, err := io.ReadAll(io.LimitReader(file, maxUploadBytes+1))
	if err != nil || len(data) == 0 || len(data) > maxUploadBytes {
		writeError(w, http.StatusBadRequest, "Errore lettura file")
		return
	}

	headers, rows, err := tabular.ParseFile(header.Filename, data)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Impossibile leggere il file: "+err.Error())
		return
	}
	if len(mapping) == 0 {
		mapping = suggestMapping(headers)
	}

	headerIdx := map[string]int{}
	for i, h := range headers {
		headerIdx[h] = i
	}
	getCell := func(row []string, field string) string {
		colName, ok := mapping[field]
		if !ok || colName == "" {
			return ""
		}
		idx, ok := headerIdx[colName]
		if !ok || idx < 0 || idx >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[idx])
	}

	// Existing tax codes -> athlete_id
	existingByCF := map[string]string{}
	exRows, err := s.DB.Query(`SELECT id, tax_code FROM athletes WHERE org_id = ? AND status = 'active' AND tax_code != ''`, p.OrgID)
	if err == nil {
		for exRows.Next() {
			var id, cf string
			if err := exRows.Scan(&id, &cf); err == nil {
				existingByCF[strings.ToUpper(strings.TrimSpace(cf))] = id
			}
		}
		exRows.Close()
	}

	// Existing groups in active season -> group_id (case-insensitive)
	seasonID, _ := s.activeSeasonID(p.OrgID)
	groupsByName := map[string]string{}
	if seasonID != "" {
		gRows, err := s.DB.Query(`SELECT id, name FROM groups WHERE org_id = ? AND season_id = ?`, p.OrgID, seasonID)
		if err == nil {
			for gRows.Next() {
				var id, name string
				if err := gRows.Scan(&id, &name); err == nil {
					groupsByName[strings.ToLower(strings.TrimSpace(name))] = id
				}
			}
			gRows.Close()
		}
	}

	now := nowISO()
	created, updated, skipped := 0, 0, 0
	errs := []importRowError{}
	seenCFInFile := map[string]bool{}

	for i, row := range rows {
		rowNum := i + 2 // 1-based including header
		firstName := getCell(row, "first_name")
		lastName := getCell(row, "last_name")
		if firstName == "" || lastName == "" {
			errs = append(errs, importRowError{Row: rowNum, Message: "Nome e cognome obbligatori"})
			skipped++
			continue
		}

		taxCode := strings.ToUpper(getCell(row, "tax_code"))
		birthDate := tabular.NormalizeDate(getCell(row, "birth_date"))
		email := getCell(row, "email")
		phone := getCell(row, "phone")
		address := getCell(row, "address")
		guardianName := getCell(row, "guardian_name")
		guardianCF := strings.ToUpper(getCell(row, "guardian_tax_code"))
		guardianEmail := getCell(row, "guardian_email")
		guardianPhone := getCell(row, "guardian_phone")
		medExp := tabular.NormalizeDate(getCell(row, "medical_expires_at"))
		medTypeRaw := strings.ToLower(getCell(row, "medical_type"))
		medType := "non_agonistico"
		if strings.Contains(medTypeRaw, "agon") && !strings.Contains(medTypeRaw, "non") {
			medType = "agonistico"
		}
		groupName := getCell(row, "group_name")
		notes := getCell(row, "notes")

		if taxCode != "" && seenCFInFile[taxCode] {
			errs = append(errs, importRowError{Row: rowNum, Message: fmt.Sprintf("CF duplicato nel file (%s)", taxCode)})
			skipped++
			continue
		}
		if taxCode != "" {
			seenCFInFile[taxCode] = true
		}

		var athleteID string
		if existingID, exists := existingByCF[taxCode]; taxCode != "" && exists {
			if duplicateMode == "skip" {
				skipped++
				continue
			}
			athleteID = existingID
			_, err := s.DB.Exec(`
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
			`, firstName, lastName,
				birthDate, birthDate, email, email, phone, phone, address, address,
				guardianName, guardianName, guardianCF, guardianCF, guardianEmail, guardianEmail,
				guardianPhone, guardianPhone, notes, notes, athleteID, p.OrgID)
			if err != nil {
				errs = append(errs, importRowError{Row: rowNum, Message: "Errore aggiornamento atleta"})
				skipped++
				continue
			}
			updated++
		} else {
			athleteID = newID()
			_, err := s.DB.Exec(`
				INSERT INTO athletes (
					id, org_id, first_name, last_name, tax_code, birth_date, email, phone, address,
					guardian_name, guardian_tax_code, guardian_email, guardian_phone, notes, status, created_at
				) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'active', ?)
			`, athleteID, p.OrgID, firstName, lastName, taxCode, birthDate, email, phone, address,
				guardianName, guardianCF, guardianEmail, guardianPhone, notes, now)
			if err != nil {
				errs = append(errs, importRowError{Row: rowNum, Message: "Errore creazione atleta"})
				skipped++
				continue
			}
			if taxCode != "" {
				existingByCF[taxCode] = athleteID
			}
			created++
		}

		if medExp != "" {
			_, _ = s.DB.Exec(`
				INSERT INTO medical_certificates (id, org_id, athlete_id, cert_type, expires_at, created_at)
				VALUES (?, ?, ?, ?, ?, ?)
			`, newID(), p.OrgID, athleteID, medType, medExp, now)
		}

		if groupName != "" && seasonID != "" {
			key := strings.ToLower(groupName)
			gid, ok := groupsByName[key]
			if !ok {
				gid = newID()
				if _, err := s.DB.Exec(`
					INSERT INTO groups (id, org_id, season_id, name, created_at)
					VALUES (?, ?, ?, ?, ?)
				`, gid, p.OrgID, seasonID, groupName, now); err == nil {
					groupsByName[key] = gid
				} else {
					gid = ""
				}
			}
			if gid != "" {
				_, _ = s.DB.Exec(`INSERT OR IGNORE INTO group_members (group_id, athlete_id, joined_at) VALUES (?, ?, ?)`, gid, athleteID, now)
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"created": created,
		"updated": updated,
		"skipped": skipped,
		"errors":  errs,
	})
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
