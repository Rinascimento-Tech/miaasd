package migration

import "strings"

// NewTeamArtistAdapter returns the migration adapter for TeamArtist.
func NewTeamArtistAdapter() MigrationAdapter {
	return &ColumnAdapter{
		AdapterInfo: AdapterInfo{
			ID:               "teamartist",
			Name:             "TeamArtist",
			Category:         "Sport di squadra",
			Description:      "Importa anagrafiche atleti/tesserati, squadre, visite mediche, genitori e quote da TeamArtist.",
			SupportedFormats: []string{"xlsx", "csv", "zip"},
			Entities:         []string{"athletes", "guardians", "medical_certificates", "groups", "fees"},
			ExportSteps: []string{
				"Accedi a TeamArtist e seleziona la stagione sportiva.",
				"Vai in Anagrafica → Atleti / Tesserati e usa la funzione Esporta Excel (.xlsx) o CSV.",
				"Seleziona i campi anagrafici, squadra/categoria, scadenza visita medica, contatti genitori e quota stagione.",
				"Carica il file esportato qui sotto per migrare atleti, squadre, certificati e quote.",
			},
			ExportTips: "TeamArtist esporta spesso la categoria e la squadra in colonne dedicate e il numero di matricola FIGC/FIP/FIPAV: MiaASD conserva la matricola nelle note dell'atleta.",
		},
		SignatureHeaders: []SignatureHeader{
			{Aliases: []string{"id teamartist", "codice atleta ta", "n. tessera figc", "matricola figc"}, Weight: 40},
			{Aliases: []string{"categoria squadra", "squadra stagione", "ruolo atleta"}, Weight: 25},
			{Aliases: []string{"scadenza visita idoneita", "idoneita sportiva scadenza", "tipo idoneita"}, Weight: 25},
			{Aliases: []string{"padre / madre", "genitore riferimento", "cf genitore riferimento"}, Weight: 20},
			{Aliases: []string{"quota iscrizione stagione", "residuo quota"}, Weight: 15},
		},
		SheetNameHints: []string{"teamartist", "atleti", "squadre"},
		FieldAliases: map[string][]string{
			"first_name":         {"nome atleta", "nome"},
			"last_name":          {"cognome atleta", "cognome"},
			"tax_code":           {"codice fiscale atleta", "codice fiscale", "cf"},
			"birth_date":         {"data nascita", "data di nascita"},
			"email":              {"email atleta", "email"},
			"phone":              {"cellulare atleta", "cellulare", "telefono"},
			"address":            {"indirizzo", "via"},
			"city":               {"comune", "citta"},
			"postal_code":        {"cap"},
			"province":           {"provincia", "prov"},
			"guardian_name":      {"genitore riferimento", "padre / madre", "genitore"},
			"guardian_tax_code":  {"cf genitore riferimento", "cf genitore"},
			"guardian_email":     {"email genitore riferimento", "email genitore"},
			"guardian_phone":     {"telefono genitore riferimento", "telefono genitore"},
			"medical_expires_at": {"scadenza visita idoneita", "idoneita sportiva scadenza", "scadenza visita"},
			"medical_type":       {"tipo idoneita", "tipo visita"},
			"group_name":         {"squadra stagione", "categoria squadra", "squadra", "categoria"},
			"fee_title":          {"quota iscrizione stagione", "descrizione quota"},
			"fee_amount":         {"importo quota stagione", "importo quota", "quota dovuta"},
			"fee_paid":           {"quota versata", "importo versato", "pagato"},
			"fee_status":         {"stato quota", "stato pagamento"},
			"fee_paid_at":        {"data versamento", "data pagamento"},
			"fee_method":         {"modalita pagamento", "metodo pagamento"},
			"receipt_number":     {"numero ricevuta", "n. ricevuta"},
			"notes":              {"note atleta", "note"},
		},
		DefaultFeeTitle: "Quota stagione TeamArtist",
		RowHook: func(rec *CanonicalRecord, get func(string) string, raw map[string]string) {
			for _, key := range []string{"n tessera figc", "matricola figc", "ruolo atleta"} {
				if val := raw[key]; val != "" {
					if rec.Notes == "" {
						rec.Notes = val
					} else if !strings.Contains(rec.Notes, val) {
						rec.Notes += " | " + val
					}
				}
			}
		},
	}
}
