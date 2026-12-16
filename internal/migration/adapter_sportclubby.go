package migration

// NewSportclubbyAdapter returns the migration adapter for Sportclubby.
func NewSportclubbyAdapter() MigrationAdapter {
	return &ColumnAdapter{
		AdapterInfo: AdapterInfo{
			ID:               "sportclubby",
			Name:             "Sportclubby",
			Category:         "Club & Corsi",
			Description:      "Importa clienti/utenti, iscrizioni corsi, certificati medici e abbonamenti/pagamenti dalla dashboard Admin di Sportclubby.",
			SupportedFormats: []string{"csv", "xlsx", "zip"},
			Entities:         []string{"athletes", "guardians", "medical_certificates", "groups", "fees"},
			ExportSteps: []string{
				"Accedi alla Dashboard Admin di Sportclubby (admin.sportclubby.com).",
				"Vai su Clienti / Utenti e clicca su Esporta (CSV o Excel) per scaricare l'anagrafica con certificati medici e corsi attivi.",
				"Facoltativamente esporta anche lo storico pagamenti/abbonamenti dalla sezione Abbonamenti / Pagamenti e comprimi i file in un .zip.",
				"Carica il file esportato in MiaASD per mappare utenti, corsi (come gruppi), certificati e pagamenti.",
			},
			ExportTips:        "Se la vista Clienti di Sportclubby non include in un solo CSV corsi e abbonamenti, puoi unire i due export in uno .zip oppure usare lo script helper qui sotto dalla console del browser.",
			HelperScriptTitle: "Script browser helper per estrarre la lista Clienti/Abbonamenti da Sportclubby",
			HelperScript: `// Incolla nella Console DevTools (F12) sulla pagina Clienti o Abbonamenti di Sportclubby Admin
(() => {
  const table = document.querySelector('table');
  if (!table) return alert('Nessuna tabella trovata nella pagina.');
  const rows = [...table.querySelectorAll('tr')].map(tr =>
    [...tr.querySelectorAll('th,td')].map(c => '"' + c.innerText.trim().replace(/"/g, '""') + '"').join(';')
  );
  const blob = new Blob(['\uFEFF' + rows.join('\n')], { type: 'text/csv;charset=utf-8' });
  const a = Object.assign(document.createElement('a'), { href: URL.createObjectURL(blob), download: 'sportclubby-export.csv' });
  a.click();
})();`,
		},
		SignatureHeaders: []SignatureHeader{
			{Aliases: []string{"id utente sportclubby", "sportclubby id", "id cliente"}, Weight: 35},
			{Aliases: []string{"corsi iscritti", "corso iscritto", "attivita / corso"}, Weight: 25},
			{Aliases: []string{"abbonamento attivo", "nome abbonamento", "pacchetto attivo"}, Weight: 25},
			{Aliases: []string{"scadenza certificato", "certificato medico scadenza", "stato certificato"}, Weight: 20},
			{Aliases: []string{"metodo di pagamento", "stato abbonamento"}, Weight: 15},
		},
		SheetNameHints: []string{"sportclubby", "clienti", "abbonamenti"},
		FieldAliases: map[string][]string{
			"first_name":         {"nome utente", "nome cliente", "nome"},
			"last_name":          {"cognome utente", "cognome cliente", "cognome"},
			"tax_code":           {"codice fiscale", "cf"},
			"birth_date":         {"data di nascita", "data nascita"},
			"email":              {"email utente", "email cliente", "email"},
			"phone":              {"telefono utente", "cellulare", "telefono"},
			"address":            {"indirizzo", "via"},
			"city":               {"citta", "comune"},
			"postal_code":        {"cap"},
			"guardian_name":      {"genitore / tutore", "genitore", "intestatario ricevuta"},
			"guardian_tax_code":  {"cf genitore", "cf intestatario"},
			"medical_expires_at": {"certificato medico scadenza", "scadenza certificato", "scadenza certificato medico"},
			"medical_type":       {"tipo certificato", "certificato tipo"},
			"group_name":         {"corsi iscritti", "corso iscritto", "attivita / corso", "corso"},
			"fee_title":          {"abbonamento attivo", "nome abbonamento", "pacchetto attivo"},
			"fee_amount":         {"prezzo abbonamento", "importo abbonamento", "importo"},
			"fee_paid":           {"importo pagato", "pagato"},
			"fee_status":         {"stato abbonamento", "stato pagamento"},
			"fee_paid_at":        {"data acquisto", "data pagamento"},
			"fee_due_date":       {"scadenza abbonamento", "scadenza pagamento"},
			"fee_method":         {"metodo di pagamento", "metodo pagamento"},
			"receipt_number":     {"numero ricevuta", "id ricevuta"},
			"notes":              {"note cliente", "note"},
		},
		DefaultFeeTitle: "Abbonamento Sportclubby",
	}
}
