package tabular

import (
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
