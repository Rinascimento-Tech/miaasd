package migration

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Rinascimento-Tech/miaasd/internal/tabular"
)

func loadFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return b
}

func TestRegistryListContainsAllCompetitors(t *testing.T) {
	list := DefaultRegistry.List()
	want := []string{
		"generic", "golee", "assofacile", "sportclubby", "teamsystem",
		"teamartist", "geplass", "sporteasy", "sportrick", "bookyway",
	}
	if len(list) != len(want) {
		t.Fatalf("got %d adapters, want %d", len(list), len(want))
	}
	for i, id := range want {
		if list[i].ID != id {
			t.Errorf("adapter[%d] = %q, want %q", i, list[i].ID, id)
		}
		if len(list[i].ExportSteps) == 0 {
			t.Errorf("adapter %q missing export steps", id)
		}
	}
}

func TestCompetitorAutoDetectionAndParsing(t *testing.T) {
	cases := []struct {
		fixture       string
		wantAdapter   string
		wantRecords   int
		checkRecord0  func(t *testing.T, r CanonicalRecord)
	}{
		{
			fixture:     "golee_tesserati.csv",
			wantAdapter: "golee",
			wantRecords: 2,
			checkRecord0: func(t *testing.T, r CanonicalRecord) {
				if r.FirstName != "Giulia" || r.LastName != "Bianchi" {
					t.Errorf("name = %s %s", r.FirstName, r.LastName)
				}
				// Birth date missing in CSV -> derived from CF BNCGLI12C55F205X (2012-03-15)
				if r.BirthDate != "2012-03-15" {
					t.Errorf("CF-derived birth_date = %q, want 2012-03-15", r.BirthDate)
				}
				if r.GuardianName != "Marco Bianchi" || r.GuardianTaxCode != "BNCMRC80A01F205K" {
					t.Errorf("guardian = %q / %q", r.GuardianName, r.GuardianTaxCode)
				}
				if r.MedicalType != "agonistico" || r.MedicalExpiresAt != "2026-10-15" {
					t.Errorf("medical = %s %s", r.MedicalType, r.MedicalExpiresAt)
				}
				if len(r.Groups) != 2 || r.Groups[0] != "Under 15 Femminile" {
					t.Errorf("groups = %v", r.Groups)
				}
				if r.Fee == nil || r.Fee.AmountCents != 35000 || r.Fee.PaidCents != 35000 || r.Fee.ReceiptNumber != "RIC-2026-001" {
					t.Errorf("fee = %+v", r.Fee)
				}
				if !strings.Contains(r.Notes, "FIPAV-8821") {
					t.Errorf("notes missing matricola: %q", r.Notes)
				}
			},
		},
		{
			fixture:     "assofacile_soci.csv",
			wantAdapter: "assofacile",
			wantRecords: 2,
			checkRecord0: func(t *testing.T, r CanonicalRecord) {
				if r.FirstName != "Mario" || r.LastName != "Rossi" {
					t.Errorf("name = %s %s", r.FirstName, r.LastName)
				}
				if r.LibroSoci == nil || r.LibroSoci.MemberNumber != 1 || r.LibroSoci.MemberType != "fondatore" || r.LibroSoci.AdmittedAt != "2020-01-10" || !r.LibroSoci.FeePaid {
					t.Errorf("libro_soci = %+v", r.LibroSoci)
				}
				if r.Fee == nil || r.Fee.AmountCents != 28000 || r.Fee.PaidCents != 28000 || r.Fee.ReceiptNumber != "AF-2026/014" {
					t.Errorf("fee = %+v", r.Fee)
				}
			},
		},
		{
			fixture:     "sportclubby_utenti.csv",
			wantAdapter: "sportclubby",
			wantRecords: 2,
			checkRecord0: func(t *testing.T, r CanonicalRecord) {
				if r.FirstName != "Chiara" || r.LastName != "Moretti" {
					t.Errorf("name = %s %s", r.FirstName, r.LastName)
				}
				if len(r.Groups) != 2 || r.Groups[0] != "Padel Intermedio" || r.Groups[1] != "Pilates" {
					t.Errorf("groups = %v", r.Groups)
				}
				if r.Fee == nil || r.Fee.AmountCents != 18000 || r.Fee.PaidCents != 18000 || r.Fee.Method != "pos" {
					t.Errorf("fee = %+v", r.Fee)
				}
			},
		},
		{
			fixture:     "teamsystem_sportivi.csv",
			wantAdapter: "teamsystem",
			wantRecords: 1,
			checkRecord0: func(t *testing.T, r CanonicalRecord) {
				if r.FirstName != "Matteo" || r.LastName != "Ferri" || r.GuardianName != "Andrea Ferri" {
					t.Errorf("record = %+v", r)
				}
				if r.LibroSoci == nil || r.LibroSoci.MemberNumber != 45 {
					t.Errorf("libro_soci = %+v", r.LibroSoci)
				}
				if r.Fee == nil || r.Fee.AmountCents != 42000 || r.Fee.PaidCents != 42000 {
					t.Errorf("fee = %+v", r.Fee)
				}
			},
		},
		{
			fixture:     "teamsystem_wellness.csv",
			wantAdapter: "teamsystem",
			wantRecords: 1,
			checkRecord0: func(t *testing.T, r CanonicalRecord) {
				if r.FirstName != "Sara" || r.LastName != "Lombardi" {
					t.Errorf("name = %s %s", r.FirstName, r.LastName)
				}
				if len(r.Groups) != 2 || r.Fee == nil || r.Fee.AmountCents != 54000 {
					t.Errorf("groups=%v fee=%+v", r.Groups, r.Fee)
				}
			},
		},
		{
			fixture:     "teamartist_atleti.csv",
			wantAdapter: "teamartist",
			wantRecords: 1,
			checkRecord0: func(t *testing.T, r CanonicalRecord) {
				if r.FirstName != "Tommaso" || r.LastName != "Rinaldi" {
					t.Errorf("name = %s %s", r.FirstName, r.LastName)
				}
				if r.MedicalType != "agonistico" || r.MedicalExpiresAt != "2027-04-01" {
					t.Errorf("medical = %s %s", r.MedicalType, r.MedicalExpiresAt)
				}
				if !strings.Contains(r.Notes, "FIGC-55410") || !strings.Contains(r.Notes, "Centrocampista") {
					t.Errorf("notes = %q", r.Notes)
				}
			},
		},
		{
			fixture:     "geplass_soci.csv",
			wantAdapter: "geplass",
			wantRecords: 1,
			checkRecord0: func(t *testing.T, r CanonicalRecord) {
				if r.FirstName != "Elena" || r.LastName != "Marchetti" {
					t.Errorf("name = %s %s", r.FirstName, r.LastName)
				}
				if r.LibroSoci == nil || r.LibroSoci.MemberNumber != 12 || !r.LibroSoci.FeePaid {
					t.Errorf("libro_soci = %+v", r.LibroSoci)
				}
				if r.Fee == nil || r.Fee.ReceiptNumber != "GEP-2026-12" || r.Fee.PaidCents != 19000 {
					t.Errorf("fee = %+v", r.Fee)
				}
			},
		},
		{
			fixture:     "sporteasy_members.csv",
			wantAdapter: "sporteasy",
			wantRecords: 1,
			checkRecord0: func(t *testing.T, r CanonicalRecord) {
				if r.FirstName != "Lorenzo" || r.LastName != "De Luca" {
					t.Errorf("name = %s %s", r.FirstName, r.LastName)
				}
				if r.GuardianName != "Francesca De Luca" || r.GuardianEmail != "francesca.deluca@example.test" {
					t.Errorf("guardian = %q / %q", r.GuardianName, r.GuardianEmail)
				}
				if len(r.Groups) != 2 || r.Groups[0] != "Mini Rugby U12" {
					t.Errorf("groups = %v", r.Groups)
				}
				if r.Fee == nil || r.Fee.AmountCents != 26000 || r.Fee.PaidCents != 26000 || r.Fee.Method != "pos" {
					t.Errorf("fee = %+v", r.Fee)
				}
			},
		},
		{
			fixture:     "sportrick_utenti.csv",
			wantAdapter: "sportrick",
			wantRecords: 1,
			checkRecord0: func(t *testing.T, r CanonicalRecord) {
				if r.FirstName != "Federica" || r.LastName != "Colombo" {
					t.Errorf("name = %s %s", r.FirstName, r.LastName)
				}
				if r.MedicalExpiresAt != "2027-09-30" || r.Fee == nil || r.Fee.AmountCents != 32000 || r.Fee.ReceiptNumber != "SPR-2026-410" {
					t.Errorf("record = %+v", r)
				}
			},
		},
		{
			fixture:     "bookyway_utenti.csv",
			wantAdapter: "bookyway",
			wantRecords: 1,
			checkRecord0: func(t *testing.T, r CanonicalRecord) {
				if r.FirstName != "Beatrice" || r.LastName != "Fontana" {
					t.Errorf("name = %s %s", r.FirstName, r.LastName)
				}
				if len(r.Groups) != 2 || !strings.Contains(r.Notes, "Crediti residui BookyWay: 14") {
					t.Errorf("groups=%v notes=%q", r.Groups, r.Notes)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.fixture, func(t *testing.T) {
			data := loadFixture(t, tc.fixture)
			res, err := DefaultRegistry.Parse(tc.fixture, data, "auto", nil)
			if err != nil {
				t.Fatalf("Parse(%s): %v", tc.fixture, err)
			}
			if res.AdapterID != tc.wantAdapter || !res.AutoDetected {
				t.Fatalf("detected adapter = %q (auto=%v, conf=%d), want %q", res.AdapterID, res.AutoDetected, res.Confidence, tc.wantAdapter)
			}
			if len(res.Records) != tc.wantRecords {
				t.Fatalf("records = %d, want %d (errors=%+v)", len(res.Records), tc.wantRecords, res.Errors)
			}
			tc.checkRecord0(t, res.Records[0])
		})
	}
}

func TestMultiSheetXLSXMergeAndGenericFallback(t *testing.T) {
	var buf bytes.Buffer
	err := tabular.WriteMultiSheetXLSX(&buf, []tabular.Sheet{
		{
			Name:    "Anagrafiche",
			Headers: []string{"Nome", "Cognome", "Codice Fiscale", "Gruppo"},
			Rows:    [][]string{{"Giulia", "Bianchi", "BNCGLI12C55F205X", "Under 15"}},
		},
		{
			Name:    "Visite Mediche",
			Headers: []string{"Codice Fiscale", "Tipo Certificato", "Scadenza Certificato"},
			Rows:    [][]string{{"BNCGLI12C55F205X", "Agonistico", "31/12/2026"}},
		},
		{
			Name:    "Quote",
			Headers: []string{"Codice Fiscale", "Causale", "Importo", "Stato Pagamento", "Numero Ricevuta"},
			Rows:    [][]string{{"BNCGLI12C55F205X", "Quota Annuale", "300,00", "Pagato", "REC-01"}},
		},
	})
	if err != nil {
		t.Fatalf("WriteMultiSheetXLSX: %v", err)
	}

	res, err := DefaultRegistry.Parse("custom.xlsx", buf.Bytes(), "auto", nil)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if res.AdapterID != "generic" || res.AutoDetected {
		t.Fatalf("expected generic fallback, got %q (auto=%v)", res.AdapterID, res.AutoDetected)
	}
	if len(res.Records) != 1 {
		t.Fatalf("expected 1 merged record, got %d", len(res.Records))
	}
	rec := res.Records[0]
	if rec.MedicalExpiresAt != "2026-12-31" || rec.MedicalType != "agonistico" {
		t.Errorf("merged medical = %s %s", rec.MedicalType, rec.MedicalExpiresAt)
	}
	if rec.Fee == nil || rec.Fee.AmountCents != 30000 || rec.Fee.PaidCents != 30000 || rec.Fee.ReceiptNumber != "REC-01" {
		t.Errorf("merged fee = %+v", rec.Fee)
	}
}

func TestGoleeHistoricalInstallmentsReceiptsAndPDFBundle(t *testing.T) {
	pdfBytes := []byte("%PDF-1.4\n1 0 obj\n<<>>\nendobj\n%%EOF\n")
	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	add := func(name string, content []byte) {
		f, _ := zw.Create(name)
		_, _ = f.Write(content)
	}

	add("tesserati.csv", []byte(strings.Join([]string{
		"ID Tesserato;Cognome;Nome;Codice Fiscale;Email;Tipologia visita medica;Scadenza visita medica;File visita medica;Squadre assegnate",
		"GOL-1;Bianchi;Giulia;BNCGLI12C55F205X;giulia@example.test;Agonistico;15/10/2026;;Under 15 Femminile",
		"GOL-2;Verdi;Luca;VRDLCU10A01F205Z;luca@example.test;Non agonistico;30/11/2026;verdi_cert.pdf;Under 17 Maschile",
	}, "\n")))

	add("rate_storiche.csv", []byte(strings.Join([]string{
		"Codice Fiscale;Stagione sportiva;Quota stagionale;Descrizione rata;Importo rata;Importo pagato rata;Stato rata;Scadenza rata;Data pagamento;Modalita versamento;Numero ricevuta",
		"BNCGLI12C55F205X;2025/26;Quota Stagione 2025/26;Rata 1;150,00;150,00;Pagato;15/09/2025;10/09/2025;Bonifico;RIC-2025-001",
		"BNCGLI12C55F205X;2025/26;Quota Stagione 2025/26;Rata 2;150,00;150,00;Pagato;15/01/2026;12/01/2026;POS;RIC-2026-002",
		"BNCGLI12C55F205X;2026/27;Quota Stagione 2026/27;Rata 1;180,00;0,00;Da pagare;15/09/2026;;;",
		"VRDLCU10A01F205Z;2026/27;Quota Stagione 2026/27;Rata 1;200,00;200,00;Pagato;15/09/2026;14/09/2026;Bonifico;RIC-2026-003",
	}, "\n")))

	add("visite_mediche/BNCGLI12C55F205X.pdf", pdfBytes)
	add("certificati/verdi_cert.pdf", pdfBytes)
	add("ricevute/RIC-2025-001.pdf", pdfBytes)
	add("ricevute/sconosciuto.pdf", pdfBytes)
	_ = zw.Close()

	res, err := DefaultRegistry.Parse("golee_export.zip", zipBuf.Bytes(), "auto", nil)
	if err != nil {
		t.Fatalf("Parse zip: %v", err)
	}
	if res.AdapterID != "golee" || !res.AutoDetected {
		t.Fatalf("expected golee auto-detect, got %q auto=%v", res.AdapterID, res.AutoDetected)
	}
	if len(res.Records) != 2 {
		t.Fatalf("expected 2 athletes, got %d", len(res.Records))
	}

	giulia := res.Records[0]
	if len(giulia.AllFees()) != 3 {
		t.Fatalf("expected 3 historical installments for Giulia, got %d: %+v", len(giulia.AllFees()), giulia.AllFees())
	}
	if giulia.Fees[0].Season != "2025/26" || giulia.Fees[0].ReceiptNumber != "RIC-2025-001" || giulia.Fees[0].PaidCents != 15000 {
		t.Errorf("giulia fee[0] = %+v", giulia.Fees[0])
	}
	if giulia.Fees[2].Season != "2026/27" || giulia.Fees[2].PaidCents != 0 || giulia.Fees[2].DueDate != "2026-09-15" {
		t.Errorf("giulia fee[2] = %+v", giulia.Fees[2])
	}
	if giulia.MedicalAttachment == nil || giulia.MedicalAttachment.Filename != "BNCGLI12C55F205X.pdf" {
		t.Errorf("giulia medical attachment = %+v", giulia.MedicalAttachment)
	}
	if len(giulia.ReceiptAttachments) != 1 || giulia.ReceiptAttachments[0].Filename != "RIC-2025-001.pdf" {
		t.Errorf("giulia receipt attachments = %+v", giulia.ReceiptAttachments)
	}

	luca := res.Records[1]
	if luca.MedicalAttachment == nil || luca.MedicalAttachment.Filename != "verdi_cert.pdf" {
		t.Errorf("luca medical attachment = %+v", luca.MedicalAttachment)
	}
	if len(res.UnmatchedFiles) != 1 || res.UnmatchedFiles[0] != "ricevute/sconosciuto.pdf" {
		t.Errorf("unmatched files = %v", res.UnmatchedFiles)
	}
}

func TestGoleeInlineInstallmentsAndSameSheetMultiRowMerge(t *testing.T) {
	// 1. Wide-format inline Rata 1 / Rata 2 columns
	wideCSV := strings.Join([]string{
		"ID Tesserato;Cognome;Nome;Codice Fiscale;Stagione sportiva;Quota stagionale;Rata 1 Importo;Rata 1 Scadenza;Rata 1 Stato;Rata 1 Ricevuta;Rata 2 Importo;Rata 2 Scadenza;Rata 2 Stato",
		"GOL-10;Rossi;Matteo;RSSMTT11A01F205K;2025/26;Quota Basket;150,00;15/09/2025;Pagato;RIC-10-1;150,00;15/01/2026;Da pagare",
	}, "\n")
	res, err := DefaultRegistry.Parse("golee_wide.csv", []byte(wideCSV), "golee", nil)
	if err != nil {
		t.Fatalf("Parse wide: %v", err)
	}
	if len(res.Records) != 1 || len(res.Records[0].AllFees()) != 2 {
		t.Fatalf("expected 1 athlete with 2 inline installments, got %+v", res.Records)
	}
	f0, f1 := res.Records[0].Fees[0], res.Records[0].Fees[1]
	if f0.PaidCents != 15000 || f0.ReceiptNumber != "RIC-10-1" || f1.PaidCents != 0 || f1.DueDate != "2026-01-15" {
		t.Errorf("unexpected inline fees: f0=%+v f1=%+v", f0, f1)
	}

	// 2. Single-sheet multi-row installments for same CF
	multiRowCSV := strings.Join([]string{
		"ID Tesserato;Cognome;Nome;Codice Fiscale;Quota stagionale;Descrizione rata;Importo rata;Importo pagato rata;Numero ricevuta",
		"GOL-10;Rossi;Matteo;RSSMTT11A01F205K;Quota Basket;Rata 1;150,00;150,00;RIC-10-1",
		"GOL-10;Rossi;Matteo;RSSMTT11A01F205K;Quota Basket;Rata 2;150,00;100,00;RIC-10-2",
	}, "\n")
	res2, err := DefaultRegistry.Parse("golee_rows.csv", []byte(multiRowCSV), "golee", nil)
	if err != nil {
		t.Fatalf("Parse multi-row: %v", err)
	}
	if len(res2.Records) != 1 || len(res2.Records[0].AllFees()) != 2 {
		t.Fatalf("expected 1 merged athlete with 2 installments, got %d records: %+v", len(res2.Records), res2.Records)
	}
}
