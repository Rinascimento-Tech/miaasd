package migration

import (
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
