package tabular

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ParseFile parses a .csv or .xlsx file into headers and data rows.
func ParseFile(filename string, data []byte) ([]string, [][]string, error) {
	ext := strings.ToLower(filepath.Ext(filename))
	if ext == ".xlsx" || (len(data) >= 4 && data[0] == 'P' && data[1] == 'K' && data[2] == 3 && data[3] == 4) {
		return parseXLSX(data)
	}
	return parseCSV(data)
}

func parseCSV(data []byte) ([]string, [][]string, error) {
	// Strip UTF-8 BOM if present
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	text := string(data)
	firstLine := text
	if idx := strings.IndexAny(text, "\r\n"); idx != -1 {
		firstLine = text[:idx]
	}
	comma := ','
	if strings.Count(firstLine, ";") > strings.Count(firstLine, ",") {
		comma = ';'
	}

	r := csv.NewReader(strings.NewReader(text))
	r.Comma = comma
	r.FieldsPerRecord = -1
	r.LazyQuotes = true

	all, err := r.ReadAll()
	if err != nil {
		return nil, nil, fmt.Errorf("parse csv: %w", err)
	}
	return splitHeadersAndRows(all)
}

func splitHeadersAndRows(all [][]string) ([]string, [][]string, error) {
	if len(all) == 0 {
		return nil, nil, fmt.Errorf("file vuoto")
	}
	headers := make([]string, len(all[0]))
	for i, h := range all[0] {
		headers[i] = strings.TrimSpace(h)
	}
	var rows [][]string
	for _, row := range all[1:] {
		empty := true
		cleaned := make([]string, len(headers))
		for i := range headers {
			if i < len(row) {
				v := strings.TrimSpace(row[i])
				cleaned[i] = v
				if v != "" {
					empty = false
				}
			}
		}
		if !empty {
			rows = append(rows, cleaned)
		}
	}
	return headers, rows, nil
}

type xlsxSharedStrings struct {
	Items []struct {
		T string `xml:"t"`
		R []struct {
			T string `xml:"t"`
		} `xml:"r"`
	} `xml:"si"`
}

type xlsxWorksheet struct {
	Rows []struct {
		Cells []struct {
			Ref    string `xml:"r,attr"`
			Type   string `xml:"t,attr"`
			Value  string `xml:"v"`
			Inline struct {
				T string `xml:"t"`
				R []struct {
					T string `xml:"t"`
				} `xml:"r"`
			} `xml:"is"`
		} `xml:"c"`
	} `xml:"sheetData>row"`
}

func colLettersToIndex(ref string) int {
	idx := 0
	for i := 0; i < len(ref); i++ {
		c := ref[i]
		if c >= 'A' && c <= 'Z' {
			idx = idx*26 + int(c-'A'+1)
		} else if c >= 'a' && c <= 'z' {
			idx = idx*26 + int(c-'a'+1)
		} else {
			break
		}
	}
	return idx - 1
}

func parseXLSX(data []byte) ([]string, [][]string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, nil, fmt.Errorf("open xlsx: %w", err)
	}

	var shared []string
	var sheetBytes []byte

	for _, f := range zr.File {
		name := strings.ToLower(f.Name)
		if name == "xl/sharedstrings.xml" {
			rc, err := f.Open()
			if err == nil {
				b, _ := io.ReadAll(rc)
				rc.Close()
				var sst xlsxSharedStrings
				if xml.Unmarshal(b, &sst) == nil {
					for _, si := range sst.Items {
						if si.T != "" || len(si.R) == 0 {
							shared = append(shared, si.T)
						} else {
							var sb strings.Builder
							for _, run := range si.R {
								sb.WriteString(run.T)
							}
							shared = append(shared, sb.String())
						}
					}
				}
			}
		} else if name == "xl/worksheets/sheet1.xml" {
			rc, err := f.Open()
			if err == nil {
				sheetBytes, _ = io.ReadAll(rc)
				rc.Close()
			}
		}
	}

	if len(sheetBytes) == 0 {
		return nil, nil, fmt.Errorf("foglio sheet1.xml non trovato nel file XLSX")
	}

	var ws xlsxWorksheet
	if err := xml.Unmarshal(sheetBytes, &ws); err != nil {
		return nil, nil, fmt.Errorf("parse xlsx worksheet: %w", err)
	}

	var grid [][]string
	maxCols := 0
	for _, r := range ws.Rows {
		rowMap := map[int]string{}
		rowMax := -1
		for idx, c := range r.Cells {
			col := colLettersToIndex(c.Ref)
			if col < 0 {
				col = idx
			}
			var val string
			switch c.Type {
			case "s":
				if si, err := strconv.Atoi(strings.TrimSpace(c.Value)); err == nil && si >= 0 && si < len(shared) {
					val = shared[si]
				}
			case "inlineStr":
				if c.Inline.T != "" || len(c.Inline.R) == 0 {
					val = c.Inline.T
				} else {
					var sb strings.Builder
					for _, run := range c.Inline.R {
						sb.WriteString(run.T)
					}
					val = sb.String()
				}
			default:
				val = c.Value
			}
			rowMap[col] = strings.TrimSpace(val)
			if col > rowMax {
				rowMax = col
			}
		}
		if rowMax+1 > maxCols {
			maxCols = rowMax + 1
		}
		row := make([]string, rowMax+1)
		for k, v := range rowMap {
			row[k] = v
		}
		grid = append(grid, row)
	}
	return splitHeadersAndRows(grid)
}

// WriteCSV writes UTF-8 CSV with BOM for seamless opening in Italian Excel.
func WriteCSV(w io.Writer, headers []string, rows [][]string) error {
	if _, err := w.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	cw.Comma = ';'
	if err := cw.Write(headers); err != nil {
		return err
	}
	for _, r := range rows {
		if err := cw.Write(r); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

func indexToColLetters(idx int) string {
	idx++
	var res []byte
	for idx > 0 {
		idx--
		res = append([]byte{byte('A' + (idx % 26))}, res...)
		idx /= 26
	}
	return string(res)
}

func xmlEscape(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// WriteXLSX generates a minimal valid OOXML .xlsx workbook with inline strings.
func WriteXLSX(w io.Writer, sheetName string, headers []string, rows [][]string) error {
	if sheetName == "" {
		sheetName = "Dati"
	}
	zw := zip.NewWriter(w)

	writePart := func(name, content string) error {
		f, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = io.WriteString(f, content)
		return err
	}

	if err := writePart("[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>
  <Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>
</Types>`); err != nil {
		return err
	}

	if err := writePart("_rels/.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>
</Relationships>`); err != nil {
		return err
	}

	if err := writePart("xl/workbook.xml", fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <sheets><sheet name="%s" sheetId="1" r:id="rId1"/></sheets>
</workbook>`, xmlEscape(sheetName))); err != nil {
		return err
	}

	if err := writePart("xl/_rels/workbook.xml.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>
</Relationships>`); err != nil {
		return err
	}

	var sheet strings.Builder
	sheet.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	sheet.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)

	writeRow := func(rowNum int, cells []string) {
		fmt.Fprintf(&sheet, `<row r="%d">`, rowNum)
		for i, v := range cells {
			ref := fmt.Sprintf("%s%d", indexToColLetters(i), rowNum)
			fmt.Fprintf(&sheet, `<c r="%s" t="inlineStr"><is><t>%s</t></is></c>`, ref, xmlEscape(v))
		}
		sheet.WriteString(`</row>`)
	}

	writeRow(1, headers)
	for i, r := range rows {
		writeRow(i+2, r)
	}
	sheet.WriteString(`</sheetData></worksheet>`)

	if err := writePart("xl/worksheets/sheet1.xml", sheet.String()); err != nil {
		return err
	}
	return zw.Close()
}

// NormalizeDate converts Italian/ISO/Excel-serial dates to YYYY-MM-DD (returns "" if empty or unparseable).
func NormalizeDate(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	// Excel serial date (days since 1899-12-30)
	if f, err := strconv.ParseFloat(s, 64); err == nil && f > 15000 && f < 80000 {
		base := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
		return base.AddDate(0, 0, int(f)).Format("2006-01-02")
	}
	layouts := []string{
		"2006-01-02",
		"02/01/2006",
		"2/1/2006",
		"02-01-2006",
		"2-1-2006",
		"02.01.2006",
		"2006/01/02",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Format("2006-01-02")
		}
	}
	return ""
}
