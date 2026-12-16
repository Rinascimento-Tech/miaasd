package migration

// NewGenericAdapter returns the generic CSV/XLSX/ZIP adapter for custom spreadsheets.
func NewGenericAdapter() MigrationAdapter {
	return &ColumnAdapter{
		AdapterInfo: AdapterInfo{
			ID:               "generic",
			Name:             "CSV / Excel generico",
			Category:         "Generico",
			Description:      "Fogli Excel (.xlsx), CSV (.csv) o archivi ZIP personalizzati con mappatura colonne manuale o automatica.",
			SupportedFormats: []string{"csv", "xlsx", "zip"},
			Entities:         []string{"athletes", "guardians", "medical_certificates", "groups", "fees", "libro_soci"},
			ExportSteps: []string{
				"Esporta il tuo elenco atleti/soci in formato Excel (.xlsx) o CSV (.csv) con intestazioni nella prima riga.",
				"Assicurati che siano presenti almeno le colonne Nome e Cognome (oppure Nominativo).",
				"Facoltativamente includi Codice Fiscale, Scadenza Visita Medica, Gruppo/Corso, Quota/Importo Pagato e Numero Socio.",
				"Carica il file qui sotto e verifica l'anteprima prima di confermare l'importazione.",
			},
			ExportTips: "Puoi caricare anche file .xlsx multi-foglio o archivi .zip con più CSV (es. Anagrafiche + Visite + Quote): i fogli vengono collegati automaticamente tramite Codice Fiscale o Nominativo.",
		},
		DefaultFeeTitle: "Quota associativa",
	}
}
