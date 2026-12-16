package migration

// NewSportrickAdapter returns the migration adapter for Sportrick (Italian gyms, pools & fitness SSDs).
func NewSportrickAdapter() MigrationAdapter {
	return &ColumnAdapter{
		AdapterInfo: AdapterInfo{
			ID:               "sportrick",
			Name:             "Sportrick",
			Category:         "Palestre, Piscine & Fitness",
			Description:      "Importa anagrafiche clienti/iscritti, scadenze certificati medici, corsi e abbonamenti attivi da Sportrick.",
			SupportedFormats: []string{"xlsx", "csv", "zip"},
			Entities:         []string{"athletes", "guardians", "medical_certificates", "groups", "fees"},
			ExportSteps: []string{
				"Accedi al backoffice Sportrick e apri la sezione Utenti / Clienti (oppure Report → Anagrafiche).",
				"Esporta l'elenco in Excel (.xlsx) o CSV includendo Codice Fiscale, scadenza certificato medico, corsi e abbonamento attivo.",
				"Se hai esportato separatamente la lista Abbonamenti/Vendite, unisci i file in un archivio .zip.",
				"Carica il file qui sotto per importare clienti, corsi (gruppi), certificati e abbonamenti.",
			},
			ExportTips: "Le colonne tipiche di Sportrick (Codice Utente Sportrick, Scadenza Certificato Medico, Corso / Attività, Abbonamento / Pacchetto) vengono riconosciute automaticamente.",
		},
		SignatureHeaders: []SignatureHeader{
			{Aliases: []string{"id utente sportrick", "codice utente sportrick", "tessera sportrick"}, Weight: 40},
			{Aliases: []string{"scadenza cert. medico", "certificato medico valido al", "stato cert. medico"}, Weight: 25},
			{Aliases: []string{"abbonamento / pacchetto", "listino sportrick", "scadenza abbonamento"}, Weight: 25},
			{Aliases: []string{"corso / disciplina", "corsi attivi sportrick"}, Weight: 20},
			{Aliases: []string{"pagato euro", "importo vendita", "documento vendita"}, Weight: 15},
		},
		SheetNameHints: []string{"sportrick", "clienti", "abbonamenti"},
		FieldAliases: map[string][]string{
			"first_name":         {"nome"},
			"last_name":          {"cognome"},
			"tax_code":           {"codice fiscale", "cf"},
			"birth_date":         {"data di nascita", "data nascita"},
			"email":              {"email", "e-mail"},
			"phone":              {"cellulare", "telefono"},
			"address":            {"indirizzo", "via"},
			"city":               {"citta", "comune"},
			"postal_code":        {"cap"},
			"province":           {"provincia", "prov"},
			"guardian_name":      {"genitore / tutore", "tutore", "genitore"},
			"guardian_tax_code":  {"cf genitore", "codice fiscale genitore"},
			"medical_expires_at": {"scadenza cert. medico", "certificato medico valido al", "scadenza certificato medico"},
			"medical_type":       {"tipo cert. medico", "tipo certificato"},
			"group_name":         {"corso / disciplina", "corsi attivi sportrick", "corso", "attivita"},
			"fee_title":          {"abbonamento / pacchetto", "listino sportrick", "abbonamento"},
			"fee_amount":         {"importo vendita", "prezzo abbonamento", "importo"},
			"fee_paid":           {"pagato euro", "importo pagato", "pagato"},
			"fee_status":         {"stato vendita", "stato pagamento"},
			"fee_due_date":       {"scadenza abbonamento", "scadenza pagamento"},
			"fee_paid_at":        {"data vendita", "data pagamento"},
			"fee_method":         {"modalita pagamento", "metodo pagamento"},
			"receipt_number":     {"documento vendita", "numero ricevuta"},
			"notes":              {"note utente", "note"},
		},
		DefaultFeeTitle: "Abbonamento Sportrick",
	}
}
