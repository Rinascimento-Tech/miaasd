package migration

import "strings"

// NewBookyWayAdapter returns the migration adapter for BookyWay (Italian fitness, pilates, yoga & crossfit studios).
func NewBookyWayAdapter() MigrationAdapter {
	return &ColumnAdapter{
		AdapterInfo: AdapterInfo{
			ID:               "bookyway",
			Name:             "BookyWay",
			Category:         "Palestre, Pilates & Yoga",
			Description:      "Importa utenti/clienti, scadenze certificati medici, corsi/classi e abbonamenti o crediti da BookyWay.",
			SupportedFormats: []string{"xlsx", "csv", "zip"},
			Entities:         []string{"athletes", "guardians", "medical_certificates", "groups", "fees"},
			ExportSteps: []string{
				"Accedi al pannello amministratore di BookyWay (app.bookyway.com).",
				"Vai su Utenti → Lista Utenti e clicca su Esporta Excel / CSV.",
				"Includi anagrafica, scadenza certificato medico, corsi/classi e crediti o abbonamenti attivi.",
				"Carica il file qui sotto in MiaASD per creare automaticamente anagrafiche, gruppi e scadenzario medico.",
			},
			ExportTips:        "Eventuali crediti residui BookyWay vengono salvati nelle note dell'atleta così non perdi il conteggio durante il passaggio.",
			HelperScriptTitle: "Script browser helper per estrarre la lista Utenti/Crediti da BookyWay",
			HelperScript: `// Incolla nella Console DevTools (F12) sulla pagina Utenti di BookyWay
(() => {
  const table = document.querySelector('table');
  if (!table) return alert('Nessuna tabella trovata nella pagina.');
  const rows = [...table.querySelectorAll('tr')].map(tr =>
    [...tr.querySelectorAll('th,td')].map(c => '"' + c.innerText.trim().replace(/"/g, '""') + '"').join(';')
  );
  const blob = new Blob(['\uFEFF' + rows.join('\n')], { type: 'text/csv;charset=utf-8' });
  const a = Object.assign(document.createElement('a'), { href: URL.createObjectURL(blob), download: 'bookyway-utenti.csv' });
  a.click();
})();`,
		},
		SignatureHeaders: []SignatureHeader{
			{Aliases: []string{"id utente bookyway", "bookyway id", "crediti residui", "crediti bookyway"}, Weight: 40},
			{Aliases: []string{"scadenza certificato bookyway", "certificato medico scad", "scadenza certificato"}, Weight: 20},
			{Aliases: []string{"corsi prenotabili", "classi / corsi", "attivita bookyway"}, Weight: 25},
			{Aliases: []string{"abbonamento bookyway", "scadenza crediti", "tipo abbonamento"}, Weight: 25},
		},
		SheetNameHints: []string{"bookyway", "utenti"},
		FieldAliases: map[string][]string{
			"first_name":         {"nome utente", "nome"},
			"last_name":          {"cognome utente", "cognome"},
			"tax_code":           {"codice fiscale", "cf"},
			"birth_date":         {"data di nascita", "data nascita"},
			"email":              {"email utente", "email"},
			"phone":              {"cellulare", "telefono"},
			"address":            {"indirizzo"},
			"city":               {"citta", "comune"},
			"postal_code":        {"cap"},
			"medical_expires_at": {"scadenza certificato bookyway", "certificato medico scad", "scadenza certificato"},
			"medical_type":       {"tipo certificato"},
			"group_name":         {"corsi prenotabili", "classi / corsi", "attivita bookyway", "corso"},
			"fee_title":          {"abbonamento bookyway", "tipo abbonamento", "abbonamento"},
			"fee_amount":         {"prezzo abbonamento", "importo abbonamento", "importo"},
			"fee_paid":           {"importo pagato", "pagato"},
			"fee_status":         {"stato pagamento", "stato abbonamento"},
			"fee_due_date":       {"scadenza abbonamento", "scadenza crediti"},
			"fee_paid_at":        {"data pagamento", "data acquisto"},
			"fee_method":         {"metodo pagamento"},
			"notes":              {"note utente", "note"},
		},
		DefaultFeeTitle: "Abbonamento BookyWay",
		RowHook: func(rec *CanonicalRecord, get func(string) string, raw map[string]string) {
			if credits := raw["crediti residui"]; credits != "" {
				note := "Crediti residui BookyWay: " + credits
				if rec.Notes == "" {
					rec.Notes = note
				} else if !strings.Contains(rec.Notes, note) {
					rec.Notes += " | " + note
				}
			}
		},
	}
}
