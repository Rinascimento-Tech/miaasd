package migration

import "strings"

// NewGoleeAdapter returns the migration adapter for Golee (Italian ASD/SSD platform).
func NewGoleeAdapter() MigrationAdapter {
	return &ColumnAdapter{
		AdapterInfo: AdapterInfo{
			ID:               "golee",
			Name:             "Golee",
			Category:         "ASD / SSD",
			Description:      "Importa tesserati, squadre, visite mediche, tutori e quote esportati da Golee (.xlsx o .csv).",
			SupportedFormats: []string{"xlsx", "csv", "zip"},
			Entities:         []string{"athletes", "guardians", "medical_certificates", "groups", "fees"},
			ExportSteps: []string{
				"Accedi al pannello Golee della tua società e seleziona la stagione sportiva corrente.",
				"Vai su Persone → Tesserati (o Atleti), clicca su Esporta → Excel (.xlsx) includendo anagrafica, squadre, visita medica e contatti genitore.",
				"Se vuoi migrare anche le quote, vai su Contabilità → Quote / Pagamenti ed esporta il file Excel, poi crea un unico .zip con entrambi i file (oppure unisci i fogli in un unico .xlsx).",
				"Carica il file .xlsx, .csv o .zip in MiaASD: il formato Golee viene riconosciuto automaticamente.",
			},
			ExportTips:        "Se l'export Excel standard di Golee omette i dati del tutore o lo stato delle rate, puoi usare lo script helper qui sotto dalla console del browser sulla pagina Tesserati/Quote di Golee.",
			HelperScriptTitle: "Script browser helper per estrarre la tabella Tesserati/Quote da Golee",
			HelperScript: `// Incolla nella Console DevTools (F12) sulla pagina Tesserati o Quote di Golee
(() => {
  const table = document.querySelector('table');
  if (!table) return alert('Nessuna tabella trovata nella pagina corrente.');
  const rows = [...table.querySelectorAll('tr')].map(tr =>
    [...tr.querySelectorAll('th,td')].map(c => '"' + c.innerText.trim().replace(/"/g, '""') + '"').join(';')
  );
  const blob = new Blob(['\uFEFF' + rows.join('\n')], { type: 'text/csv;charset=utf-8' });
  const a = Object.assign(document.createElement('a'), { href: URL.createObjectURL(blob), download: 'golee-export.csv' });
  a.click();
})();`,
		},
		SignatureHeaders: []SignatureHeader{
			{Aliases: []string{"id tesserato", "codice tesserato", "id golee"}, Weight: 40},
			{Aliases: []string{"scadenza visita medica", "tipologia visita medica", "stato visita medica"}, Weight: 25},
			{Aliases: []string{"squadra principale", "squadre assegnate", "squadra / gruppo"}, Weight: 25},
			{Aliases: []string{"genitore 1 nome", "tutore legale", "cf genitore 1"}, Weight: 20},
			{Aliases: []string{"stato tesseramento", "matricola federale"}, Weight: 15},
			{Aliases: []string{"quota stagionale", "importo versato", "stato quota"}, Weight: 15},
		},
		SheetNameHints: []string{"golee", "tesserati"},
		FieldAliases: map[string][]string{
			"first_name":         {"nome tesserato", "nome"},
			"last_name":          {"cognome tesserato", "cognome"},
			"tax_code":           {"codice fiscale tesserato", "codice fiscale", "cf"},
			"birth_date":         {"data di nascita", "data nascita"},
			"email":              {"email tesserato", "email"},
			"phone":              {"cellulare tesserato", "cellulare", "telefono"},
			"address":            {"indirizzo di residenza", "indirizzo residenza", "indirizzo"},
			"city":               {"comune di residenza", "comune residenza", "citta"},
			"postal_code":        {"cap residenza", "cap"},
			"province":           {"provincia residenza", "provincia"},
			"guardian_name":      {"tutore legale", "genitore 1", "genitore / tutore"},
			"guardian_first_name": {"genitore 1 nome", "nome genitore 1", "nome tutore"},
			"guardian_last_name":  {"genitore 1 cognome", "cognome genitore 1", "cognome tutore"},
			"guardian_tax_code":  {"cf genitore 1", "codice fiscale genitore 1", "codice fiscale tutore"},
			"guardian_email":     {"email genitore 1", "email tutore"},
			"guardian_phone":     {"cellulare genitore 1", "telefono genitore 1", "telefono tutore"},
			"medical_expires_at": {"scadenza visita medica", "scadenza certificato medico", "data scadenza visita"},
			"medical_issued_at":  {"data visita medica", "data rilascio visita"},
			"medical_type":       {"tipologia visita medica", "tipo visita medica", "tipo certificato"},
			"group_name":         {"squadre assegnate", "squadra principale", "squadra / gruppo", "squadra", "gruppo"},
			"fee_title":          {"nome quota", "quota stagionale", "descrizione quota"},
			"fee_amount":         {"importo quota", "totale quota", "quota dovuta"},
			"fee_paid":           {"importo versato", "versato", "importo pagato"},
			"fee_status":         {"stato quota", "stato pagamento"},
			"fee_due_date":       {"scadenza rata", "scadenza quota"},
			"fee_paid_at":        {"data versamento", "data pagamento"},
			"fee_method":         {"modalita versamento", "metodo pagamento"},
			"receipt_number":     {"numero ricevuta", "n. ricevuta"},
			"notes":              {"note tesserato", "note"},
		},
		DefaultFeeTitle: "Quota stagionale Golee",
		RowHook: func(rec *CanonicalRecord, get func(string) string, raw map[string]string) {
			if mat := raw["matricola federale"]; mat != "" {
				note := "Matricola: " + mat
				if rec.Notes == "" {
					rec.Notes = note
				} else if !strings.Contains(rec.Notes, note) {
					rec.Notes += " | " + note
				}
			}
		},
	}
}
