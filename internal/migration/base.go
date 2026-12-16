package migration

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Rinascimento-Tech/miaasd/internal/tabular"
)

// SignatureHeader defines a weighted header signature used for competitor auto-detection.
type SignatureHeader struct {
	Aliases []string
	Weight  int
}

// ColumnAdapter is a reusable MigrationAdapter backed by declarative aliases, signatures,
// multi-sheet merging, and an optional competitor-specific row hook.
type ColumnAdapter struct {
	AdapterInfo      AdapterInfo
	SignatureHeaders []SignatureHeader
	SheetNameHints   []string
	FieldAliases     map[string][]string
	DefaultFeeTitle  string
	RowHook          func(rec *CanonicalRecord, get func(string) string, raw map[string]string)
}

// CanonicalFieldOrder defines the standard field order for mapping suggestions.
var CanonicalFieldOrder = []string{
	"first_name",
	"last_name",
	"full_name",
	"tax_code",
	"birth_date",
	"email",
	"phone",
	"address",
	"city",
	"postal_code",
	"province",
	"guardian_name",
	"guardian_first_name",
	"guardian_last_name",
	"guardian_tax_code",
	"guardian_email",
	"guardian_phone",
	"medical_expires_at",
	"medical_issued_at",
	"medical_type",
	"group_name",
	"notes",
	"fee_title",
	"fee_amount",
	"fee_paid",
	"fee_status",
	"fee_due_date",
	"fee_paid_at",
	"fee_method",
	"receipt_number",
	"member_number",
	"member_type",
	"admitted_at",
	"resigned_at",
	"member_fee_paid",
}

// BaseFieldAliases provides common Italian & English aliases shared by all adapters.
var BaseFieldAliases = map[string][]string{
	"first_name":          {"nome", "first_name", "firstname", "name", "nome atleta", "nome socio", "nome tesserato", "first name"},
	"last_name":           {"cognome", "last_name", "lastname", "surname", "cognome atleta", "cognome socio", "cognome tesserato", "last name"},
	"full_name":           {"nominativo", "nome e cognome", "cognome e nome", "atleta", "socio", "tesserato", "full_name", "full name"},
	"tax_code":            {"codice fiscale", "cf", "tax_code", "codice_fiscale", "c.f.", "cod. fiscale", "cod.fiscale", "codice fiscale atleta", "codice fiscale socio"},
	"birth_date":          {"data di nascita", "data nascita", "nato il", "birth_date", "birthdate", "nascita", "date of birth", "dob"},
	"email":               {"email", "e-mail", "mail", "email atleta", "email socio", "indirizzo email"},
	"phone":               {"telefono", "cellulare", "phone", "tel", "mobile", "cell", "recapito telefonico", "telefono cellulare"},
	"address":             {"indirizzo", "address", "residenza", "via", "indirizzo residenza", "via residenza"},
	"city":                {"citta", "comune", "comune residenza", "localita", "city"},
	"postal_code":         {"cap", "codice postale", "zip", "postal_code"},
	"province":            {"provincia", "prov", "pr", "province"},
	"guardian_name":       {"genitore", "tutore", "guardian_name", "nome genitore", "genitore / tutore", "genitore/tutore", "esercente responsabilita genitoriale", "parent", "parent name"},
	"guardian_first_name": {"nome genitore", "nome tutore", "parent first name"},
	"guardian_last_name":  {"cognome genitore", "cognome tutore", "parent last name"},
	"guardian_tax_code":   {"cf genitore", "codice fiscale genitore", "cf tutore", "codice fiscale tutore", "guardian_tax_code"},
	"guardian_email":      {"email genitore", "email tutore", "guardian_email", "parent email"},
	"guardian_phone":      {"telefono genitore", "cellulare genitore", "telefono tutore", "guardian_phone", "parent phone"},
	"medical_expires_at":  {"scadenza visita", "scadenza certificato", "scadenza certificato medico", "certificato medico", "visita medica", "medical_expires_at", "scadenza", "data scadenza certificato", "scadenza visita medica"},
	"medical_issued_at":   {"data visita", "data rilascio certificato", "data certificato", "rilascio certificato", "medical_issued_at"},
	"medical_type":        {"tipo visita", "tipo certificato", "tipo certificato medico", "tipologia certificato", "medical_type", "certificato tipo"},
	"group_name":          {"gruppo", "gruppi", "squadra", "squadre", "corso", "corsi", "categoria", "attivita", "group", "group_name", "team"},
	"notes":               {"note", "notes", "annotazioni", "osservazioni"},
	"fee_title":           {"quota", "descrizione quota", "causale", "abbonamento", "titolo quota", "fee_title", "piano", "servizio"},
	"fee_amount":          {"importo", "importo quota", "totale quota", "quota dovuta", "prezzo", "fee_amount", "importo totale"},
	"fee_paid":            {"importo pagato", "pagato", "versato", "incassato", "fee_paid"},
	"fee_status":          {"stato pagamento", "stato quota", "pagamento", "saldato", "payment status", "fee_status"},
	"fee_due_date":        {"scadenza quota", "data scadenza quota", "scadenza pagamento", "fee_due_date"},
	"fee_paid_at":         {"data pagamento", "pagato il", "data incasso", "data ricevuta", "fee_paid_at"},
	"fee_method":          {"metodo pagamento", "modalita pagamento", "tipo pagamento", "mezzo pagamento", "fee_method"},
	"receipt_number":      {"numero ricevuta", "n. ricevuta", "n ricevuta", "ricevuta", "rif. ricevuta", "receipt_number"},
	"member_number":       {"numero socio", "n. socio", "n socio", "numero libro soci", "tessera socio", "progressivo socio", "member_number"},
	"member_type":         {"tipo socio", "categoria socio", "qualifica socio", "member_type"},
	"admitted_at":         {"data ammissione", "data iscrizione socio", "ammissione socio", "data adesione", "admitted_at"},
	"resigned_at":         {"data dimissioni", "data cessazione", "data decadenza", "resigned_at"},
	"member_fee_paid":     {"quota associativa pagata", "quota socio pagata", "in regola", "member_fee_paid"},
}

func normalizeHeader(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	replacer := strings.NewReplacer(
		"à", "a", "è", "e", "é", "e", "ì", "i", "ò", "o", "ù", "u",
		"_", " ", "-", " ", "/", " ", ".", " ", "'", " ",
	)
	s = replacer.Replace(s)
	fields := strings.Fields(s)
	return strings.Join(fields, " ")
}

func (a *ColumnAdapter) Info() AdapterInfo {
	return a.AdapterInfo
}

func (a *ColumnAdapter) Detect(sheets []tabular.Sheet) int {
	if len(sheets) == 0 || len(a.SignatureHeaders) == 0 {
		return 0
	}
	headerSet := map[string]bool{}
	for _, sh := range sheets {
		for _, h := range sh.Headers {
			nh := normalizeHeader(h)
			if nh != "" {
				headerSet[nh] = true
			}
		}
	}

	score := 0
	for _, sig := range a.SignatureHeaders {
		for _, alias := range sig.Aliases {
			if headerSet[normalizeHeader(alias)] {
				score += sig.Weight
				break
			}
		}
	}

	for _, hint := range a.SheetNameHints {
		nh := normalizeHeader(hint)
		for _, sh := range sheets {
			if strings.Contains(normalizeHeader(sh.Name), nh) {
				score += 10
				break
			}
		}
	}

	if score > 100 {
		score = 100
	}
	return score
}

func (a *ColumnAdapter) mergedAliases(field string) []string {
	var list []string
	if custom, ok := a.FieldAliases[field]; ok {
		list = append(list, custom...)
	}
	if base, ok := BaseFieldAliases[field]; ok {
		list = append(list, base...)
	}
	return list
}

func (a *ColumnAdapter) SuggestMapping(headers []string) map[string]string {
	out := map[string]string{}
	used := map[int]bool{}
	normHeaders := make([]string, len(headers))
	for i, h := range headers {
		normHeaders[i] = normalizeHeader(h)
	}

	// Pass 1: exact normalized match against adapter-specific aliases first, then base aliases.
	for _, field := range CanonicalFieldOrder {
		aliases := a.mergedAliases(field)
		for _, alias := range aliases {
			na := normalizeHeader(alias)
			matched := false
			for idx, nh := range normHeaders {
				if used[idx] || nh == "" {
					continue
				}
				if nh == na {
					out[field] = headers[idx]
					used[idx] = true
					matched = true
					break
				}
			}
			if matched {
				break
			}
		}
	}
	return out
}

func (a *ColumnAdapter) Parse(sheets []tabular.Sheet, customMapping map[string]string) (*ParseResult, error) {
	if len(sheets) == 0 {
		return nil, fmt.Errorf("nessun foglio trovato nel file")
	}

	primaryIdx := pickPrimarySheet(sheets, a)
	primary := sheets[primaryIdx]

	mapping := a.SuggestMapping(primary.Headers)
	for k, v := range customMapping {
		if strings.TrimSpace(v) == "" {
			delete(mapping, k)
		} else {
			mapping[k] = v
		}
	}

	sheetPreviews := make([]SheetPreview, 0, len(sheets))
	for _, sh := range sheets {
		sheetPreviews = append(sheetPreviews, SheetPreview{
			Name:    sh.Name,
			Headers: sh.Headers,
			Rows:    len(sh.Rows),
		})
	}

	sample := primary.Rows
	if len(sample) > 5 {
		sample = sample[:5]
	}

	res := &ParseResult{
		AdapterID:        a.AdapterInfo.ID,
		AdapterName:      a.AdapterInfo.Name,
		Sheets:           sheetPreviews,
		Headers:          primary.Headers,
		SampleRows:       sample,
		TotalRows:        len(primary.Rows),
		SuggestedMapping: mapping,
		Warnings:         []string{},
		Errors:           []RowError{},
	}

	records, errs, warnings := a.parseSheetRows(primary, mapping, true)
	res.Records = records
	res.Errors = append(res.Errors, errs...)
	res.Warnings = append(res.Warnings, warnings...)

	// Merge secondary sheets (e.g. Visite Mediche, Quote/Ricevute, Libro Soci) by CF or full name.
	if len(sheets) > 1 {
		byCF := map[string]int{}
		byName := map[string]int{}
		for idx, rec := range res.Records {
			if rec.TaxCode != "" {
				if _, exists := byCF[rec.TaxCode]; !exists {
					byCF[rec.TaxCode] = idx
				}
			}
			key := normalizeHeader(rec.FirstName + " " + rec.LastName)
			if key != "" {
				if _, exists := byName[key]; !exists {
					byName[key] = idx
				}
			}
		}

		for idx, sh := range sheets {
			if idx == primaryIdx || len(sh.Rows) == 0 {
				continue
			}
			secMap := a.SuggestMapping(sh.Headers)
			secRecs, _, secWarns := a.parseSheetRows(sh, secMap, false)
			res.Warnings = append(res.Warnings, secWarns...)
			merged := 0
			for _, sr := range secRecs {
				targetIdx := -1
				if sr.TaxCode != "" {
					if i, ok := byCF[sr.TaxCode]; ok {
						targetIdx = i
					}
				}
				if targetIdx == -1 && (sr.FirstName != "" || sr.LastName != "") {
					if i, ok := byName[normalizeHeader(sr.FirstName+" "+sr.LastName)]; ok {
						targetIdx = i
					}
					if targetIdx == -1 {
						if i, ok := byName[normalizeHeader(sr.LastName+" "+sr.FirstName)]; ok {
							targetIdx = i
						}
					}
				}
				if targetIdx >= 0 {
					mergeRecord(&res.Records[targetIdx], &sr)
					merged++
				} else if sr.FirstName != "" && sr.LastName != "" {
					// Secondary sheet contains an additional athlete record not in sheet 1.
					res.Records = append(res.Records, sr)
					res.TotalRows++
					newIdx := len(res.Records) - 1
					if sr.TaxCode != "" {
						if _, exists := byCF[sr.TaxCode]; !exists {
							byCF[sr.TaxCode] = newIdx
						}
					}
					nk := normalizeHeader(sr.FirstName + " " + sr.LastName)
					if _, exists := byName[nk]; !exists {
						byName[nk] = newIdx
					}
					merged++
				}
			}
			if merged > 0 {
				res.Warnings = append(res.Warnings, fmt.Sprintf("Foglio aggiuntivo \"%s\": collegati %d record", sh.Name, merged))
			}
		}
	}

	return res, nil
}

func pickPrimarySheet(sheets []tabular.Sheet, a *ColumnAdapter) int {
	if len(sheets) == 1 {
		return 0
	}
	bestIdx := 0
	bestScore := -1
	for i, sh := range sheets {
		m := a.SuggestMapping(sh.Headers)
		score := len(m)
		if m["first_name"] != "" || m["last_name"] != "" || m["full_name"] != "" {
			score += 10
		}
		if m["tax_code"] != "" {
			score += 5
		}
		if len(sh.Rows) == 0 {
			score -= 10
		}
		if score > bestScore {
			bestScore = score
			bestIdx = i
		}
	}
	return bestIdx
}

func (a *ColumnAdapter) parseSheetRows(sh tabular.Sheet, mapping map[string]string, requireName bool) ([]CanonicalRecord, []RowError, []string) {
	headerIdx := map[string]int{}
	for i, h := range sh.Headers {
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

	var out []CanonicalRecord
	var errs []RowError
	var warnings []string

	for i, row := range sh.Rows {
		rowNum := i + 2
		rawMap := map[string]string{}
		for ci, h := range sh.Headers {
			if ci < len(row) {
				rawMap[normalizeHeader(h)] = strings.TrimSpace(row[ci])
			}
		}
		get := func(field string) string { return getCell(row, field) }

		firstName := get("first_name")
		lastName := get("last_name")
		if (firstName == "" || lastName == "") && get("full_name") != "" {
			f, l := splitFullName(get("full_name"))
			if firstName == "" {
				firstName = f
			}
			if lastName == "" {
				lastName = l
			}
		}

		taxCode := strings.ToUpper(strings.ReplaceAll(get("tax_code"), " ", ""))

		rec := CanonicalRecord{
			Row:              rowNum,
			Sheet:            sh.Name,
			FirstName:        firstName,
			LastName:         lastName,
			TaxCode:          taxCode,
			BirthDate:        tabular.NormalizeDate(get("birth_date")),
			Email:            get("email"),
			Phone:            get("phone"),
			Address:          composeAddress(get("address"), get("postal_code"), get("city"), get("province")),
			GuardianName:     composeGuardianName(get("guardian_name"), get("guardian_first_name"), get("guardian_last_name")),
			GuardianTaxCode:  strings.ToUpper(strings.ReplaceAll(get("guardian_tax_code"), " ", "")),
			GuardianEmail:    get("guardian_email"),
			GuardianPhone:    get("guardian_phone"),
			MedicalIssuedAt:  tabular.NormalizeDate(get("medical_issued_at")),
			MedicalExpiresAt: tabular.NormalizeDate(get("medical_expires_at")),
			MedicalType:      normalizeMedicalType(get("medical_type")),
			Groups:           splitGroups(get("group_name")),
			Notes:            get("notes"),
		}

		// CF-derived birth date fallback
		if rec.BirthDate == "" && rec.TaxCode != "" {
			if derived := tabular.ExtractBirthDateFromCF(rec.TaxCode); derived != "" {
				rec.BirthDate = derived
			}
		}

		// Fee / Payment / Receipt extraction
		feeAmount := tabular.ParseEuroCents(get("fee_amount"))
		feePaid := tabular.ParseEuroCents(get("fee_paid"))
		feeStatus := strings.ToLower(get("fee_status"))
		feeTitle := get("fee_title")
		receiptNo := get("receipt_number")
		feePaidAt := tabular.NormalizeDate(get("fee_paid_at"))
		feeDueDate := tabular.NormalizeDate(get("fee_due_date"))
		feeMethod := normalizePaymentMethod(get("fee_method"))

		if feeAmount == 0 && feePaid > 0 {
			feeAmount = feePaid
		}
		if feeAmount > 0 && feePaid == 0 && isPaidStatus(feeStatus) {
			feePaid = feeAmount
		}
		if feeAmount > 0 || feePaid > 0 || receiptNo != "" {
			if feeTitle == "" {
				if a.DefaultFeeTitle != "" {
					feeTitle = a.DefaultFeeTitle
				} else {
					feeTitle = "Quota importata"
				}
			}
			rec.Fee = &FeeRecord{
				Title:         feeTitle,
				AmountCents:   feeAmount,
				PaidCents:     feePaid,
				DueDate:       feeDueDate,
				PaidAt:        feePaidAt,
				Method:        feeMethod,
				ReceiptNumber: receiptNo,
			}
		}

		// Libro Soci extraction
		memberNumStr := strings.TrimSpace(get("member_number"))
		admittedAt := tabular.NormalizeDate(get("admitted_at"))
		resignedAt := tabular.NormalizeDate(get("resigned_at"))
		memberTypeRaw := get("member_type")
		memberFeePaidRaw := strings.ToLower(get("member_fee_paid"))
		if memberNumStr != "" || admittedAt != "" || memberTypeRaw != "" {
			num, _ := strconv.Atoi(strings.TrimLeft(memberNumStr, "0#N. "))
			rec.LibroSoci = &LibroSociRecord{
				MemberNumber: num,
				MemberType:   normalizeMemberType(memberTypeRaw),
				AdmittedAt:   admittedAt,
				ResignedAt:   resignedAt,
				FeePaid:      isTruthyItalian(memberFeePaidRaw),
			}
		}

		if a.RowHook != nil {
			a.RowHook(&rec, get, rawMap)
		}

		if requireName && (rec.FirstName == "" || rec.LastName == "") {
			errs = append(errs, RowError{
				Row:     rowNum,
				Sheet:   sh.Name,
				Message: "Nome e cognome obbligatori",
			})
			continue
		}
		if !requireName && rec.TaxCode == "" && rec.FirstName == "" && rec.LastName == "" {
			continue
		}

		out = append(out, rec)
	}

	return out, errs, warnings
}

func mergeRecord(dst, src *CanonicalRecord) {
	if dst.BirthDate == "" {
		dst.BirthDate = src.BirthDate
	}
	if dst.Email == "" {
		dst.Email = src.Email
	}
	if dst.Phone == "" {
		dst.Phone = src.Phone
	}
	if dst.Address == "" {
		dst.Address = src.Address
	}
	if dst.GuardianName == "" {
		dst.GuardianName = src.GuardianName
	}
	if dst.GuardianTaxCode == "" {
		dst.GuardianTaxCode = src.GuardianTaxCode
	}
	if dst.GuardianEmail == "" {
		dst.GuardianEmail = src.GuardianEmail
	}
	if dst.GuardianPhone == "" {
		dst.GuardianPhone = src.GuardianPhone
	}
	if dst.MedicalExpiresAt == "" && src.MedicalExpiresAt != "" {
		dst.MedicalExpiresAt = src.MedicalExpiresAt
		dst.MedicalIssuedAt = src.MedicalIssuedAt
		dst.MedicalType = src.MedicalType
	}
	for _, g := range src.Groups {
		if !containsFold(dst.Groups, g) {
			dst.Groups = append(dst.Groups, g)
		}
	}
	if dst.Fee == nil && src.Fee != nil {
		dst.Fee = src.Fee
	}
	if dst.LibroSoci == nil && src.LibroSoci != nil {
		dst.LibroSoci = src.LibroSoci
	}
	if src.Notes != "" {
		if dst.Notes == "" {
			dst.Notes = src.Notes
		} else if !strings.Contains(dst.Notes, src.Notes) {
			dst.Notes = dst.Notes + " | " + src.Notes
		}
	}
}

func containsFold(slice []string, item string) bool {
	for _, s := range slice {
		if strings.EqualFold(s, item) {
			return true
		}
	}
	return false
}

func splitFullName(full string) (string, string) {
	full = strings.TrimSpace(full)
	if full == "" {
		return "", ""
	}
	if strings.Contains(full, ",") {
		parts := strings.SplitN(full, ",", 2)
		return strings.TrimSpace(parts[1]), strings.TrimSpace(parts[0])
	}
	parts := strings.Fields(full)
	if len(parts) == 1 {
		return parts[0], ""
	}
	return parts[0], strings.Join(parts[1:], " ")
}

func composeAddress(addr, capCode, city, prov string) string {
	parts := []string{}
	if addr != "" {
		parts = append(parts, addr)
	}
	cityPart := strings.TrimSpace(strings.Join(nonEmpty(capCode, city), " "))
	if prov != "" && cityPart != "" {
		cityPart = fmt.Sprintf("%s (%s)", cityPart, strings.ToUpper(prov))
	} else if prov != "" {
		cityPart = strings.ToUpper(prov)
	}
	if cityPart != "" {
		parts = append(parts, cityPart)
	}
	return strings.Join(parts, ", ")
}

func composeGuardianName(full, first, last string) string {
	if full != "" {
		return full
	}
	return strings.TrimSpace(strings.Join(nonEmpty(first, last), " "))
}

func nonEmpty(items ...string) []string {
	var out []string
	for _, s := range items {
		if t := strings.TrimSpace(s); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func splitGroups(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == '|'
	})
	var out []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" && !containsFold(out, p) {
			out = append(out, p)
		}
	}
	return out
}

func normalizeMedicalType(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return "non_agonistico"
	}
	if strings.Contains(s, "agon") && !strings.Contains(s, "non") {
		return "agonistico"
	}
	if s == "a" || s == "ag" || s == "competitive" {
		return "agonistico"
	}
	return "non_agonistico"
}

func normalizePaymentMethod(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case s == "":
		return "bonifico"
	case strings.Contains(s, "contant") || strings.Contains(s, "cash"):
		return "contanti"
	case strings.Contains(s, "pos") || strings.Contains(s, "carta") || strings.Contains(s, "bancomat") || strings.Contains(s, "stripe") || strings.Contains(s, "card"):
		return "pos"
	case strings.Contains(s, "satispay"):
		return "satispay"
	case strings.Contains(s, "bonifico") || strings.Contains(s, "sepa") || strings.Contains(s, "bank") || strings.Contains(s, "transfer"):
		return "bonifico"
	default:
		return "altro"
	}
}

func isPaidStatus(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return false
	}
	if strings.Contains(s, "non pagat") || strings.Contains(s, "unpaid") || strings.Contains(s, "da pagare") || strings.Contains(s, "scadut") {
		return false
	}
	return strings.Contains(s, "pagat") || strings.Contains(s, "saldat") || strings.Contains(s, "paid") ||
		strings.Contains(s, "incassat") || strings.Contains(s, "regolar") || s == "ok" || s == "si" || s == "sì" || s == "true" || s == "1"
}

func isTruthyItalian(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	return s == "si" || s == "sì" || s == "yes" || s == "true" || s == "1" || s == "pagata" || s == "pagato" || s == "ok"
}

func normalizeMemberType(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case strings.Contains(s, "fondator"):
		return "fondatore"
	case strings.Contains(s, "onorari"):
		return "onorario"
	case strings.Contains(s, "sostenitor"):
		return "sostenitore"
	default:
		return "ordinario"
	}
}
