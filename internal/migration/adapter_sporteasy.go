package migration

// NewSportEasyAdapter returns the migration adapter for SportEasy (Italian/English exports).
func NewSportEasyAdapter() MigrationAdapter {
	return &ColumnAdapter{
		AdapterInfo: AdapterInfo{
			ID:               "sporteasy",
			Name:             "SportEasy",
			Category:         "Club & Team",
			Description:      "Importa roster atleti, collegamenti genitore-figlio, squadre, certificati medici e stato pagamenti da SportEasy (intestazioni IT/EN).",
			SupportedFormats: []string{"xlsx", "csv", "zip"},
			Entities:         []string{"athletes", "guardians", "medical_certificates", "groups", "fees"},
			ExportSteps: []string{
				"Accedi al tuo Club o Squadra su SportEasy (sporteasy.net).",
				"Vai su Membri (Members) → Esporta (Export) in formato Excel (.xlsx) o CSV.",
				"Includi le colonne giocatore/atleta, contatti genitore (Parent 1), squadre (Teams), certificato medico e stato quota (Payment status).",
				"Carica il file esportato qui sotto: MiaASD supporta sia l'export in italiano sia quello in inglese.",
			},
			ExportTips:        "SportEasy esporta spesso intestazioni in inglese (First name, Last name, Teams, Parent 1 email, Medical certificate expiration) oppure in italiano: entrambe sono riconosciute automaticamente.",
			HelperScriptTitle: "Script browser helper per estrarre la lista Membri da SportEasy",
			HelperScript: `// Incolla nella Console DevTools (F12) sulla pagina Membri/Members di SportEasy
(() => {
  const table = document.querySelector('table');
  if (!table) return alert('Nessuna tabella trovata nella pagina.');
  const rows = [...table.querySelectorAll('tr')].map(tr =>
    [...tr.querySelectorAll('th,td')].map(c => '"' + c.innerText.trim().replace(/"/g, '""') + '"').join(';')
  );
  const blob = new Blob(['\uFEFF' + rows.join('\n')], { type: 'text/csv;charset=utf-8' });
  const a = Object.assign(document.createElement('a'), { href: URL.createObjectURL(blob), download: 'sporteasy-members.csv' });
  a.click();
})();`,
		},
		SignatureHeaders: []SignatureHeader{
			{Aliases: []string{"sporteasy id", "member id", "id membro sporteasy"}, Weight: 40},
			{Aliases: []string{"parent 1 name", "parent 1 first name", "parent 1 email", "genitore 1 email"}, Weight: 30},
			{Aliases: []string{"medical certificate expiration", "medical certificate expiry", "certificato medico scadenza se"}, Weight: 25},
			{Aliases: []string{"teams", "team(s)", "squadre sporteasy"}, Weight: 20},
			{Aliases: []string{"membership payment status", "payment status", "membership fee"}, Weight: 20},
		},
		SheetNameHints: []string{"sporteasy", "members", "roster"},
		FieldAliases: map[string][]string{
			"first_name":          {"first name", "player first name", "nome"},
			"last_name":           {"last name", "player last name", "cognome"},
			"tax_code":            {"tax code", "fiscal code", "codice fiscale", "cf"},
			"birth_date":          {"date of birth", "birthday", "birth date", "data di nascita"},
			"email":               {"email", "player email", "member email"},
			"phone":               {"phone", "mobile phone", "cellulare", "telefono"},
			"address":             {"street address", "address", "indirizzo"},
			"city":                {"city", "citta"},
			"postal_code":         {"postal code", "zip code", "cap"},
			"guardian_name":       {"parent 1 name", "parent name", "guardian name", "genitore 1"},
			"guardian_first_name": {"parent 1 first name", "parent first name"},
			"guardian_last_name":  {"parent 1 last name", "parent last name"},
			"guardian_tax_code":   {"parent 1 tax code", "parent fiscal code", "cf genitore"},
			"guardian_email":      {"parent 1 email", "parent email", "genitore 1 email"},
			"guardian_phone":      {"parent 1 phone", "parent phone", "genitore 1 telefono"},
			"medical_expires_at":  {"medical certificate expiration", "medical certificate expiry", "medical expiration", "scadenza certificato medico"},
			"medical_type":        {"medical certificate type", "tipo certificato"},
			"group_name":          {"teams", "team(s)", "team", "squadre sporteasy", "squadre"},
			"fee_title":           {"membership name", "membership fee", "quota"},
			"fee_amount":          {"membership amount", "fee amount", "importo quota"},
			"fee_paid":            {"amount paid", "importo pagato"},
			"fee_status":          {"membership payment status", "payment status", "stato pagamento"},
			"fee_paid_at":         {"payment date", "data pagamento"},
			"fee_method":          {"payment method", "metodo pagamento"},
			"notes":               {"notes", "comments", "note"},
		},
		DefaultFeeTitle: "Quota SportEasy",
	}
}
