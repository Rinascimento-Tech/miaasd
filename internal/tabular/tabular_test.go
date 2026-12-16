package tabular

import (
	"archive/zip"
	"bytes"
	"testing"
)

func TestXLSXRoundTripAndDateNormalization(t *testing.T) {
	headers := []string{"Nome", "Cognome", "Data Nascita"}
	rows := [][]string{
		{"Giulia", "Bianchi", "15/03/2012"},
		{"Marco", "Rossi", "2010-11-05"},
	}

	var buf bytes.Buffer
	if err := WriteXLSX(&buf, "Atleti", headers, rows); err != nil {
		t.Fatalf("WriteXLSX: %v", err)
	}

	gotH, gotR, err := ParseFile("atleti.xlsx", buf.Bytes())
	if err != nil {
		t.Fatalf("ParseFile xlsx: %v", err)
	}
	if len(gotH) != 3 || gotH[0] != "Nome" || len(gotR) != 2 || gotR[0][1] != "Bianchi" {
		t.Fatalf("unexpected xlsx roundtrip: headers=%v rows=%v", gotH, gotR)
	}

	if got := NormalizeDate("15/03/2012"); got != "2012-03-15" {
		t.Fatalf("NormalizeDate italian = %q", got)
	}
	if got := NormalizeDate("45658"); got != "2025-01-01" {
		t.Fatalf("NormalizeDate excel serial = %q", got)
	}
	if got := NormalizeDate("2026-09-01T14:30:00Z"); got != "2026-09-01" {
		t.Fatalf("NormalizeDate iso timestamp = %q", got)
	}
}

func TestMultiSheetXLSXAndZIPBundle(t *testing.T) {
	var xlsxBuf bytes.Buffer
	err := WriteMultiSheetXLSX(&xlsxBuf, []Sheet{
		{Name: "Atleti", Headers: []string{"Nome", "Cognome"}, Rows: [][]string{{"Luca", "Verdi"}}},
		{Name: "Quote", Headers: []string{"CF", "Importo"}, Rows: [][]string{{"VRDLCU10A01F205X", "150,00"}}},
	})
	if err != nil {
		t.Fatalf("WriteMultiSheetXLSX: %v", err)
	}
	sheets, err := ParseWorkbook("export.xlsx", xlsxBuf.Bytes())
	if err != nil {
		t.Fatalf("ParseWorkbook xlsx: %v", err)
	}
	if len(sheets) != 2 || sheets[0].Name != "Atleti" || sheets[1].Name != "Quote" {
		t.Fatalf("unexpected sheets: %+v", sheets)
	}

	// ZIP bundle of two CSVs
	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	f1, _ := zw.Create("anagrafica.csv")
	_, _ = f1.Write([]byte("Nome;Cognome\nAnna;Neri\n"))
	f2, _ := zw.Create("visite.csv")
	_, _ = f2.Write([]byte("CF;Scadenza\nNRANNA12C55F205K;31/12/2026\n"))
	_ = zw.Close()

	zSheets, err := ParseWorkbook("bundle.zip", zipBuf.Bytes())
	if err != nil {
		t.Fatalf("ParseWorkbook zip: %v", err)
	}
	if len(zSheets) != 2 || zSheets[0].Name != "anagrafica" || zSheets[1].Name != "visite" {
		t.Fatalf("unexpected zip sheets: %+v", zSheets)
	}
}

func TestParseEuroCentsAndCFBirthDate(t *testing.T) {
	cases := map[string]int{
		"120":        12000,
		"120,50":     12050,
		"€ 1.250,75": 125075,
		"99.90 EUR":  9990,
		"1,200.50":   120050,
		"":           0,
	}
	for in, want := range cases {
		if got := ParseEuroCents(in); got != want {
			t.Errorf("ParseEuroCents(%q) = %d, want %d", in, got, want)
		}
	}

	// Male: 1985-04-12 -> 85D12
	if got := ExtractBirthDateFromCF("RSSMRA85D12F205Z"); got != "1985-04-12" {
		t.Errorf("ExtractBirthDateFromCF male = %q", got)
	}
	// Female: 2012-03-15 -> 12C55 (15+40)
	if got := ExtractBirthDateFromCF("BNCGLI12C55F205X"); got != "2012-03-15" {
		t.Errorf("ExtractBirthDateFromCF female = %q", got)
	}
}

func TestCSVSemicolonAndBOM(t *testing.T) {
	raw := append([]byte{0xEF, 0xBB, 0xBF}, []byte("Nome;Cognome;CF\nLuca;Verdi;VRDLCU10A01F205X\n")...)
	h, r, err := ParseFile("export.csv", raw)
	if err != nil {
		t.Fatalf("ParseFile csv: %v", err)
	}
	if len(h) != 3 || len(r) != 1 || r[0][2] != "VRDLCU10A01F205X" {
		t.Fatalf("unexpected csv: h=%v r=%v", h, r)
	}
}

func TestExtractZIPAttachments(t *testing.T) {
	pdfBytes := []byte("%PDF-1.4\n1 0 obj\n<<>>\nendobj\n%%EOF\n")
	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	add := func(name string, content []byte) {
		f, _ := zw.Create(name)
		_, _ = f.Write(content)
	}
	add("tesserati.csv", []byte("Nome;Cognome\nGiulia;Bianchi\n"))
	add("visite_mediche/BNCGLI12C55F205X.pdf", pdfBytes)
	add("ricevute/RIC-2026-001.pdf", pdfBytes)
	add("__MACOSX/._BNCGLI12C55F205X.pdf", pdfBytes)
	add("fake.pdf", []byte("not a real pdf"))
	_ = zw.Close()

	atts, err := ExtractZIPAttachments("golee_bundle.zip", zipBuf.Bytes())
	if err != nil {
		t.Fatalf("ExtractZIPAttachments: %v", err)
	}
	if len(atts) != 2 {
		t.Fatalf("expected 2 valid attachments, got %d: %+v", len(atts), atts)
	}
	if atts[0].ContentType != "application/pdf" || atts[1].ContentType != "application/pdf" {
		t.Fatalf("unexpected content types: %+v", atts)
	}

	// Non-ZIP / XLSX should return nil
	var xlsxBuf bytes.Buffer
	_ = WriteXLSX(&xlsxBuf, "Atleti", []string{"Nome"}, [][]string{{"Giulia"}})
	xlsxAtts, err := ExtractZIPAttachments("export.xlsx", xlsxBuf.Bytes())
	if err != nil || len(xlsxAtts) != 0 {
		t.Fatalf("expected 0 attachments for xlsx, got %d err=%v", len(xlsxAtts), err)
	}
}
