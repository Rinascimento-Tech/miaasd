package migration

import (
	"fmt"
	"strings"

	"github.com/Rinascimento-Tech/miaasd/internal/tabular"
)

// NewGoleeAdapter returns the migration adapter for Golee (Italian ASD/SSD platform).
func NewGoleeAdapter() MigrationAdapter {
	return &ColumnAdapter{
		AdapterInfo: AdapterInfo{
			ID:               "golee",
			Name:             "Golee",
			Category:         "ASD / SSD",
			Description:      "Importa tesserati, squadre, visite mediche (con PDF), tutori, rate storiche e ricevute esportati da Golee (.xlsx, .csv o .zip).",
			SupportedFormats: []string{"xlsx", "csv", "zip"},
			Entities:         []string{"athletes", "guardians", "medical_certificates", "medical_pdfs", "groups", "installments", "receipts"},
			ExportSteps: []string{
				"Accedi al pannello Golee della tua società e seleziona la stagione sportiva (o lo storico stagioni).",
				"Vai su Persone → Tesserati (o Atleti), clicca su Esporta → Excel (.xlsx) includendo anagrafica, squadre, visita medica e contatti genitore.",
				"Per migrare tutte le rate storiche e le ricevute, vai su Contabilità → Quote / Rate / Ricevute ed esporta i file Excel o CSV.",
				"Se vuoi allegare anche i PDF delle visite mediche o delle ricevute, inseriscili nello stesso archivio .zip (nominati con Codice Fiscale, Cognome_Nome o Numero Ricevuta) insieme ai file Excel/CSV e carica lo .zip in MiaASD.",
			},
			ExportTips:        "Puoi caricare un singolo .zip con tesserati.xlsx, rate_storiche.xlsx e le cartelle visite_mediche/ e ricevute/ con i PDF: MiaASD abbina automaticamente rate, ricevute e PDF prima di mostrarti l'anteprima diff.",
			HelperScriptTitle: "Script browser helper per estrarre la tabella Tesserati/Quote/Rate da Golee",
			HelperScript: `// Incolla nella Console DevTools (F12) sulla pagina Tesserati, Rate o Ricevute di Golee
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
			{Aliases: []string{"quota stagionale", "importo versato", "stato quota", "descrizione rata", "scadenza rata"}, Weight: 15},
		},
		SheetNameHints:       []string{"golee", "tesserati", "rate", "ricevute"},
		MergeSameAthleteRows: true,
		FieldAliases: map[string][]string{
			"first_name":          {"nome tesserato", "nome"},
			"last_name":           {"cognome tesserato", "cognome"},
			"tax_code":            {"codice fiscale tesserato", "codice fiscale", "cf"},
			"birth_date":          {"data di nascita", "data nascita"},
			"email":               {"email tesserato", "email"},
			"phone":               {"cellulare tesserato", "cellulare", "telefono"},
			"address":             {"indirizzo di residenza", "indirizzo residenza", "indirizzo"},
			"city":                {"comune di residenza", "comune residenza", "citta"},
			"postal_code":         {"cap residenza", "cap"},
			"province":            {"provincia residenza", "provincia"},
			"guardian_name":       {"tutore legale", "genitore 1", "genitore / tutore"},
			"guardian_first_name": {"genitore 1 nome", "nome genitore 1", "nome tutore"},
			"guardian_last_name":  {"genitore 1 cognome", "cognome genitore 1", "cognome tutore"},
			"guardian_tax_code":   {"cf genitore 1", "codice fiscale genitore 1", "codice fiscale tutore"},
			"guardian_email":      {"email genitore 1", "email tutore"},
			"guardian_phone":      {"cellulare genitore 1", "telefono genitore 1", "telefono tutore"},
			"medical_expires_at":  {"scadenza visita medica", "scadenza certificato medico", "data scadenza visita"},
			"medical_issued_at":   {"data visita medica", "data rilascio visita"},
			"medical_type":        {"tipologia visita medica", "tipo visita medica", "tipo certificato"},
			"medical_file":        {"file visita medica", "pdf visita medica", "allegato visita medica", "certificato pdf", "file certificato"},
			"group_name":          {"squadre assegnate", "squadra principale", "squadra / gruppo", "squadra", "gruppo"},
			"season_name":         {"stagione sportiva", "stagione", "anno sportivo"},
			"fee_title":           {"nome quota", "quota stagionale", "descrizione quota", "piano tariffario", "causale"},
			"installment_label":   {"descrizione rata", "nome rata", "numero rata", "n. rata", "rata"},
			"fee_amount":          {"importo rata", "importo quota", "totale quota", "quota dovuta", "importo dovuto"},
			"fee_paid":            {"importo pagato rata", "importo versato", "versato", "importo pagato", "importo incassato"},
			"fee_status":          {"stato rata", "stato quota", "stato pagamento"},
			"fee_due_date":        {"scadenza rata", "data scadenza rata", "scadenza quota"},
			"fee_paid_at":         {"data versamento", "data pagamento", "data incasso", "data ricevuta"},
			"fee_method":          {"modalita versamento", "metodo pagamento", "metodo incasso", "canale pagamento"},
			"receipt_number":      {"numero ricevuta", "n. ricevuta", "numero ricevuta fiscale", "protocollo ricevuta", "codice ricevuta"},
			"receipt_file":        {"file ricevuta", "pdf ricevuta", "allegato ricevuta", "ricevuta pdf"},
			"notes":               {"note tesserato", "note"},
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

			// Extract inline wide-format installments (e.g. "Rata 1 Importo", "Rata 1 Scadenza", "Rata 1 Stato", "Rata 1 Ricevuta")
			inlineFees := extractGoleeInlineInstallments(get, raw)
			if len(inlineFees) > 0 {
				rec.Fees = inlineFees
				f := rec.Fees[0]
				rec.Fee = &f
			}
		},
	}
}

func extractGoleeInlineInstallments(get func(string) string, raw map[string]string) []FeeRecord {
	baseTitle := strings.TrimSpace(get("fee_title"))
	if baseTitle == "" {
		baseTitle = "Quota stagionale Golee"
	}
	season := strings.TrimSpace(get("season_name"))

	firstNonEmpty := func(keys ...string) string {
		for _, k := range keys {
			if v := strings.TrimSpace(raw[k]); v != "" {
				return v
			}
		}
		return ""
	}

	var out []FeeRecord
	for n := 1; n <= 12; n++ {
		prefix := fmt.Sprintf("rata %d", n)
		amtStr := firstNonEmpty(
			prefix+" importo",
			"importo "+prefix,
			prefix+" dovuta",
			prefix,
		)
		paidStr := firstNonEmpty(
			prefix+" pagato",
			prefix+" versato",
			prefix+" importo pagato",
			prefix+" importo versato",
			"importo pagato "+prefix,
			"importo versato "+prefix,
		)
		statusStr := firstNonEmpty(
			prefix+" stato",
			"stato "+prefix,
		)
		dueStr := firstNonEmpty(
			prefix+" scadenza",
			"scadenza "+prefix,
			prefix+" data scadenza",
			"data scadenza "+prefix,
		)
		paidAtStr := firstNonEmpty(
			prefix+" data pagamento",
			prefix+" data versamento",
			prefix+" pagato il",
			"data pagamento "+prefix,
			"data versamento "+prefix,
		)
		methodStr := firstNonEmpty(
			prefix+" metodo",
			prefix+" modalita",
			prefix+" modalita versamento",
			"metodo "+prefix,
		)
		receiptStr := firstNonEmpty(
			prefix+" ricevuta",
			prefix+" numero ricevuta",
			"ricevuta "+prefix,
			"numero ricevuta "+prefix,
		)
		receiptFileStr := firstNonEmpty(
			prefix+" file ricevuta",
			prefix+" pdf ricevuta",
			prefix+" pdf",
			"file ricevuta "+prefix,
		)

		amt := tabular.ParseEuroCents(amtStr)
		paid := tabular.ParseEuroCents(paidStr)
		if amt == 0 && paid > 0 {
			amt = paid
		}
		if amt > 0 && paid == 0 && isPaidStatus(statusStr) {
			paid = amt
		}
		if amt == 0 && paid == 0 && receiptStr == "" {
			continue
		}

		label := fmt.Sprintf("Rata %d", n)
		out = append(out, FeeRecord{
			Season:           season,
			Title:            baseTitle + " — " + label,
			InstallmentLabel: label,
			AmountCents:      amt,
			PaidCents:        paid,
			DueDate:          tabular.NormalizeDate(dueStr),
			PaidAt:           tabular.NormalizeDate(paidAtStr),
			Method:           normalizePaymentMethod(methodStr),
			ReceiptNumber:    receiptStr,
			ReceiptFile:      receiptFileStr,
		})
	}
	return out
}
