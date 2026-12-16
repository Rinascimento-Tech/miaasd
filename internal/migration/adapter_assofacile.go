package migration

import "strings"

// NewAssoFacileAdapter returns the migration adapter for AssoFacile (Italian ASD/SSD/ETS software).
func NewAssoFacileAdapter() MigrationAdapter {
	return &ColumnAdapter{
		AdapterInfo: AdapterInfo{
			ID:               "assofacile",
			Name:             "AssoFacile",
			Category:         "ASD / SSD / ETS",
			Description:      "Importa anagrafiche soci/tesserati, Libro Soci, certificati medici, quote associative e ricevute da AssoFacile.",
			SupportedFormats: []string{"xlsx", "csv", "zip"},
			Entities:         []string{"athletes", "guardians", "medical_certificates", "groups", "fees", "libro_soci"},
			ExportSteps: []string{
				"Accedi ad AssoFacile e apri la sezione Anagrafiche → Soci / Tesserati.",
				"Clicca su Esporta Excel (.xlsx) o CSV selezionando le colonne anagrafiche, numero socio, data ammissione, certificato medico e gruppo/attività.",
				"Per includere anche ricevute e quote associative, esporta l'elenco da Contabilità → Ricevute / Quote e inserisci entrambi i file in un archivio .zip (o in fogli separati dello stesso .xlsx).",
				"Carica il file qui sotto per verificare anteprima e riepilogo prima del salvataggio.",
			},
			ExportTips: "AssoFacile usa spesso la numerazione progressiva del Libro Soci e ricevute con formato italiano (es. 1.250,00 €). MiaASD importa automaticamente sia il Libro Soci che le ricevute collegate al socio tramite Codice Fiscale.",
		},
		SignatureHeaders: []SignatureHeader{
			{Aliases: []string{"n. libro soci", "numero libro soci", "num. tessera socio", "progressivo libro soci"}, Weight: 40},
			{Aliases: []string{"data delibera ammissione", "data ammissione socio", "qualifica socio"}, Weight: 30},
			{Aliases: []string{"ricevuta n.", "n. ricevuta fiscale", "causale ricevuta"}, Weight: 25},
			{Aliases: []string{"esercente patria potesta", "cf esercente patria potesta"}, Weight: 25},
			{Aliases: []string{"scadenza certificato sanitario", "tipo certificato sanitario"}, Weight: 20},
			{Aliases: []string{"quota associativa", "stato quota associativa"}, Weight: 15},
		},
		SheetNameHints: []string{"assofacile", "libro soci", "soci"},
		FieldAliases: map[string][]string{
			"first_name":         {"nome socio", "nome"},
			"last_name":          {"cognome socio", "cognome"},
			"full_name":          {"denominazione socio", "nominativo socio", "nominativo"},
			"tax_code":           {"codice fiscale socio", "cod. fiscale", "codice fiscale"},
			"birth_date":         {"data nascita", "data di nascita"},
			"email":              {"e-mail socio", "email socio", "email"},
			"phone":              {"cellulare socio", "telefono socio", "cellulare", "telefono"},
			"address":            {"indirizzo residenza", "via / piazza", "indirizzo"},
			"city":               {"comune residenza", "comune", "citta"},
			"postal_code":        {"cap residenza", "cap"},
			"province":           {"prov. residenza", "provincia", "prov"},
			"guardian_name":      {"esercente patria potesta", "genitore / tutore", "tutore"},
			"guardian_tax_code":  {"cf esercente patria potesta", "codice fiscale genitore", "cf tutore"},
			"guardian_email":     {"email genitore", "email tutore"},
			"guardian_phone":     {"telefono genitore", "cellulare genitore"},
			"medical_expires_at": {"scadenza certificato sanitario", "scadenza certificato medico", "scadenza visita"},
			"medical_issued_at":  {"data rilascio certificato", "data certificato sanitario"},
			"medical_type":       {"tipo certificato sanitario", "tipologia certificato", "tipo visita"},
			"group_name":         {"corso / attivita", "attivita sportiva", "gruppo", "squadra", "corso"},
			"fee_title":          {"causale ricevuta", "descrizione quota", "quota associativa"},
			"fee_amount":         {"importo ricevuta", "importo quota", "quota associativa importo", "importo"},
			"fee_paid":           {"importo incassato", "importo pagato", "pagato"},
			"fee_status":         {"stato quota associativa", "stato pagamento"},
			"fee_paid_at":        {"data ricevuta", "data incasso", "data pagamento"},
			"fee_due_date":       {"scadenza quota", "data scadenza"},
			"fee_method":         {"modalita incasso", "modalita pagamento", "metodo pagamento"},
			"receipt_number":     {"ricevuta n.", "n. ricevuta fiscale", "numero ricevuta"},
			"member_number":      {"n. libro soci", "numero libro soci", "progressivo libro soci", "num. tessera socio", "numero socio"},
			"member_type":        {"qualifica socio", "categoria socio", "tipo socio"},
			"admitted_at":        {"data delibera ammissione", "data ammissione socio", "data ammissione"},
			"resigned_at":        {"data cessazione socio", "data dimissioni", "data decadenza"},
			"member_fee_paid":    {"stato quota associativa", "quota associativa pagata"},
			"notes":              {"note socio", "note"},
		},
		DefaultFeeTitle: "Quota associativa AssoFacile",
		RowHook: func(rec *CanonicalRecord, get func(string) string, raw map[string]string) {
			if rec.LibroSoci != nil && rec.Fee != nil && rec.Fee.PaidCents > 0 {
				rec.LibroSoci.FeePaid = true
			}
			if tessera := raw["numero tessera ente"]; tessera != "" {
				note := "Tessera ente: " + tessera
				if rec.Notes == "" {
					rec.Notes = note
				} else if !strings.Contains(rec.Notes, note) {
					rec.Notes += " | " + note
				}
			}
		},
	}
}
