package migration

import "strings"

// NewTeamSystemAdapter returns the migration adapter for TeamSystem Sportivi in Cloud & Wellness in Cloud.
func NewTeamSystemAdapter() MigrationAdapter {
	return &ColumnAdapter{
		AdapterInfo: AdapterInfo{
			ID:               "teamsystem",
			Name:             "TeamSystem (Sportivi / Wellness in Cloud)",
			Category:         "ASD / SSD & Fitness",
			Description:      "Importa anagrafiche soci/tesserati, tutori, corsi/gruppi, certificati medici, abbonamenti e pagamenti da TeamSystem Sportivi in Cloud e Wellness in Cloud.",
			SupportedFormats: []string{"xlsx", "csv", "zip"},
			Entities:         []string{"athletes", "guardians", "medical_certificates", "groups", "fees", "libro_soci"},
			ExportSteps: []string{
				"In TeamSystem Sportivi in Cloud (o Wellness in Cloud) apri la sezione Anagrafiche → Soci / Clienti / Tesserati.",
				"Applica i filtri desiderati (es. stagione attiva o soci attivi) e clicca su Esporta Excel (.xlsx) o CSV.",
				"Per esportare anche abbonamenti, rate o certificati separati, esportali dalle rispettive viste (Certificati Medici, Abbonamenti/Pagamenti) e raggruppali in un archivio .zip.",
				"Carica il file qui sotto: MiaASD riconosce automaticamente sia il tracciato Sportivi in Cloud che Wellness in Cloud.",
			},
			ExportTips: "Supporta entrambe le varianti TeamSystem: colonne 'Codice Socio / Disciplina / Squadra' (Sportivi in Cloud) e 'Codice Cliente / Abbonamento / Corso' (Wellness in Cloud).",
		},
		SignatureHeaders: []SignatureHeader{
			{Aliases: []string{"codice anagrafica", "codice cliente ts", "codice socio ts", "id anagrafica"}, Weight: 35},
			{Aliases: []string{"scadenza certificato medico sportivo", "certificato medico valido fino al", "data fine certificato"}, Weight: 25},
			{Aliases: []string{"descrizione abbonamento", "listino / abbonamento", "piano quote"}, Weight: 25},
			{Aliases: []string{"disciplina / squadra", "corso / attivita ts", "reparto / corso"}, Weight: 20},
			{Aliases: []string{"soggetto pagante", "cf soggetto pagante", "tutore / genitore"}, Weight: 20},
			{Aliases: []string{"numero documento", "n. documento incasso", "stato incasso"}, Weight: 15},
		},
		SheetNameHints: []string{"teamsystem", "sportivi", "wellness", "anagrafiche"},
		FieldAliases: map[string][]string{
			"first_name":         {"nome"},
			"last_name":          {"cognome"},
			"full_name":          {"ragione sociale / nominativo", "nominativo"},
			"tax_code":           {"codice fiscale", "cod. fiscale", "cf"},
			"birth_date":         {"data di nascita", "data nascita"},
			"email":              {"email principale", "e-mail", "email"},
			"phone":              {"cellulare principale", "cellulare", "telefono"},
			"address":            {"indirizzo residenza", "via residenza", "indirizzo"},
			"city":               {"comune residenza", "citta", "comune"},
			"postal_code":        {"cap residenza", "cap"},
			"province":           {"provincia residenza", "provincia"},
			"guardian_name":      {"soggetto pagante", "tutore / genitore", "genitore"},
			"guardian_tax_code":  {"cf soggetto pagante", "codice fiscale genitore", "cf tutore"},
			"guardian_email":     {"email soggetto pagante", "email genitore"},
			"guardian_phone":     {"telefono soggetto pagante", "telefono genitore"},
			"medical_expires_at": {"scadenza certificato medico sportivo", "certificato medico valido fino al", "data fine certificato", "scadenza certificato"},
			"medical_issued_at":  {"data rilascio certificato", "data inizio certificato"},
			"medical_type":       {"tipo certificato medico", "tipologia certificato"},
			"group_name":         {"disciplina / squadra", "corso / attivita ts", "reparto / corso", "squadra", "corso", "gruppo"},
			"fee_title":          {"descrizione abbonamento", "listino / abbonamento", "piano quote", "abbonamento"},
			"fee_amount":         {"importo totale", "importo abbonamento", "importo rata", "importo"},
			"fee_paid":           {"importo incassato", "importo pagato", "incassato"},
			"fee_status":         {"stato incasso", "stato pagamento"},
			"fee_due_date":       {"data scadenza rata", "scadenza abbonamento"},
			"fee_paid_at":        {"data incasso", "data pagamento"},
			"fee_method":         {"modalita di incasso", "metodo pagamento"},
			"receipt_number":     {"n. documento incasso", "numero documento", "numero ricevuta"},
			"member_number":      {"numero libro soci", "codice socio", "n. socio"},
			"admitted_at":        {"data iscrizione socio", "data ammissione"},
			"notes":              {"note anagrafica", "note"},
		},
		DefaultFeeTitle: "Abbonamento TeamSystem",
		RowHook: func(rec *CanonicalRecord, get func(string) string, raw map[string]string) {
			if code := raw["codice anagrafica"]; code != "" {
				note := "Cod. TeamSystem: " + code
				if rec.Notes == "" {
					rec.Notes = note
				} else if !strings.Contains(rec.Notes, note) {
					rec.Notes += " | " + note
				}
			}
		},
	}
}
