package tabular

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Sheet represents a single parsed table (from a CSV, an XLSX worksheet, or an entry in a ZIP bundle).
type Sheet struct {
	Name    string
	Headers []string
	Rows    [][]string
}

// BundleAttachment represents a PDF or image file extracted from a ZIP migration bundle.
type BundleAttachment struct {
	Path        string
	Filename    string
	ContentType string
	Data        []byte
}

// ParseFile parses a .csv, .xlsx, or .zip file and returns the first sheet's headers and data rows.
func ParseFile(filename string, data []byte) ([]string, [][]string, error) {
	sheets, err := ParseWorkbook(filename, data)
	if err != nil {
		return nil, nil, err
	}
	if len(sheets) == 0 {
		return nil, nil, fmt.Errorf("file vuoto")
	}
	return sheets[0].Headers, sheets[0].Rows, nil
}

// ParseWorkbook parses a .csv, multi-sheet .xlsx, or multi-file .zip archive into one or more sheets.
func ParseWorkbook(filename string, data []byte) ([]Sheet, error) {
	ext := strings.ToLower(filepath.Ext(filename))
	isZipMagic := len(data) >= 4 && data[0] == 'P' && data[1] == 'K' && data[2] == 3 && data[3] == 4
	if ext == ".xlsx" {
		return parseXLSXSheets(data)
	}
	if ext == ".zip" {
		return parseZIPBundle(data)
	}
	if isZipMagic {
		// Detect whether it's an XLSX workbook or a generic ZIP bundle of CSV/XLSX files.
		if sheets, err := parseXLSXSheets(data); err == nil {
			return sheets, nil
		}
		return parseZIPBundle(data)
	}
	headers, rows, err := parseCSV(data)
	if err != nil {
		return nil, err
	}
	base := strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))
	if base == "" {
		base = "Dati"
	}
	return []Sheet{{Name: base, Headers: headers, Rows: rows}}, nil
}

const (
	maxZIPFiles              = 25
	maxXLSXParts             = 200
	maxXLSXCols              = 512
	maxZIPUnpackedSum        = 25 << 20 // 25 MiB guard against zip bombs
	maxZIPAttachments        = 100
	maxSingleAttachmentBytes = 5 << 20  // 5 MiB per PDF/image
	maxZIPAttachmentsSum     = 25 << 20 // 25 MiB total unpacked attachments
)

// ExtractZIPAttachments extracts valid PDF and image attachments from a .zip bundle.
// For non-ZIP files (e.g. .csv or .xlsx), it returns nil, nil.
func ExtractZIPAttachments(filename string, data []byte) ([]BundleAttachment, error) {
	ext := strings.ToLower(filepath.Ext(filename))
	isZipMagic := len(data) >= 4 && data[0] == 'P' && data[1] == 'K' && data[2] == 3 && data[3] == 4
	if ext == ".xlsx" || (ext != ".zip" && !isZipMagic) {
		return nil, nil
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, nil
	}
	// If this is actually an XLSX workbook (contains xl/workbook.xml), do not treat it as an attachment bundle.
	for _, f := range zr.File {
		if strings.EqualFold(strings.ReplaceAll(f.Name, "\\", "/"), "xl/workbook.xml") {
			return nil, nil
		}
	}

	var out []BundleAttachment
	var totalRead int64
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		cleanPath := strings.TrimPrefix(strings.ReplaceAll(f.Name, "\\", "/"), "/")
		base := filepath.Base(cleanPath)
		if strings.HasPrefix(base, ".") || strings.HasPrefix(cleanPath, "__MACOSX/") || strings.Contains(cleanPath, "/__MACOSX/") {
			continue
		}
		fext := strings.ToLower(filepath.Ext(base))
		switch fext {
		case ".pdf", ".png", ".jpg", ".jpeg", ".webp":
		default:
			continue
		}
		if len(out) >= maxZIPAttachments {
			break
		}
		remaining := maxZIPAttachmentsSum - totalRead
		if remaining <= 0 {
			break
		}
		limit := int64(maxSingleAttachmentBytes)
		if remaining < limit {
			limit = remaining
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(rc, limit+1))
		rc.Close()
		if err != nil || len(b) == 0 || int64(len(b)) > limit {
			continue
		}
		detected := http.DetectContentType(b)
		if idx := strings.Index(detected, ";"); idx != -1 {
			detected = strings.TrimSpace(detected[:idx])
		}
		switch detected {
		case "application/pdf", "image/png", "image/jpeg", "image/webp":
		default:
			continue
		}
		totalRead += int64(len(b))
		out = append(out, BundleAttachment{
			Path:        cleanPath,
			Filename:    base,
			ContentType: detected,
			Data:        b,
		})
	}
	return out, nil
}

func parseZIPBundle(data []byte) ([]Sheet, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("open zip: %w", err)
	}
	var sheets []Sheet
	var totalRead int64
	count := 0
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		base := filepath.Base(f.Name)
		if strings.HasPrefix(base, ".") || strings.HasPrefix(f.Name, "__MACOSX/") {
			continue
		}
		ext := strings.ToLower(filepath.Ext(base))
		if ext != ".csv" && ext != ".xlsx" {
			continue
		}
		count++
		if count > maxZIPFiles {
			break
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		remaining := maxZIPUnpackedSum - totalRead
		if remaining <= 0 {
			rc.Close()
			break
		}
		entryData, err := io.ReadAll(io.LimitReader(rc, remaining+1))
		rc.Close()
		if err != nil || int64(len(entryData)) > remaining {
			continue
		}
		totalRead += int64(len(entryData))

		// Dispatch strictly by extension (no recursive ZIP parsing).
		var subSheets []Sheet
		if ext == ".xlsx" {
			subSheets, err = parseXLSXSheetsBudget(entryData, maxZIPUnpackedSum-totalRead)
		} else {
			h, r, perr := parseCSV(entryData)
			if perr == nil {
				subSheets = []Sheet{{Name: strings.TrimSuffix(base, filepath.Ext(base)), Headers: h, Rows: r}}
			} else {
				err = perr
			}
		}
		if err != nil {
			continue
		}
		for _, sh := range subSheets {
			if len(subSheets) == 1 {
				sh.Name = strings.TrimSuffix(base, filepath.Ext(base))
			} else {
				sh.Name = strings.TrimSuffix(base, filepath.Ext(base)) + " / " + sh.Name
			}
			sheets = append(sheets, sh)
		}
	}
	if len(sheets) == 0 {
		return nil, fmt.Errorf("nessun file CSV o XLSX valido trovato nell'archivio ZIP")
	}
	return sheets, nil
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
	// Skip leading completely empty rows before selecting headers.
	headerRowIdx := -1
	for i, row := range all {
		for _, cell := range row {
			if strings.TrimSpace(cell) != "" {
				headerRowIdx = i
				break
			}
		}
		if headerRowIdx >= 0 {
			break
		}
	}
	if headerRowIdx < 0 {
		return nil, nil, fmt.Errorf("file vuoto")
	}
	headers := make([]string, len(all[headerRowIdx]))
	for i, h := range all[headerRowIdx] {
		headers[i] = strings.TrimSpace(h)
	}
	var rows [][]string
	for _, row := range all[headerRowIdx+1:] {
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
		if idx > maxXLSXCols {
			return -2
		}
	}
	return idx - 1
}

type xlsxWorkbook struct {
	Sheets []struct {
		Name string `xml:"name,attr"`
		RID  string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		ID   string `xml:"id,attr"`
	} `xml:"sheets>sheet"`
}

type xlsxRelationships struct {
	Rels []struct {
		ID     string `xml:"Id,attr"`
		Target string `xml:"Target,attr"`
	} `xml:"Relationship"`
}

func parseXLSXSheets(data []byte) ([]Sheet, error) {
	return parseXLSXSheetsBudget(data, maxZIPUnpackedSum)
}

func parseXLSXSheetsBudget(data []byte, maxBytes int64) ([]Sheet, error) {
	if maxBytes <= 0 {
		return nil, fmt.Errorf("file XLSX supera il limite di memoria consentito")
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("open xlsx: %w", err)
	}

	files := map[string][]byte{}
	var totalRead int64
	partsRead := 0
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name := strings.ToLower(strings.TrimPrefix(strings.ReplaceAll(f.Name, "\\", "/"), "/"))
		if !strings.HasSuffix(name, ".xml") && !strings.HasSuffix(name, ".rels") {
			continue
		}
		partsRead++
		if partsRead > maxXLSXParts {
			return nil, fmt.Errorf("file XLSX contiene troppi elementi interni")
		}
		remaining := maxBytes - totalRead
		if remaining <= 0 {
			return nil, fmt.Errorf("file XLSX troppo grande una volta decompresso")
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(rc, remaining+1))
		rc.Close()
		if err != nil || int64(len(b)) > remaining {
			return nil, fmt.Errorf("file XLSX troppo grande una volta decompresso")
		}
		totalRead += int64(len(b))
		files[name] = b
	}

	var shared []string
	if b, ok := files["xl/sharedstrings.xml"]; ok {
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

	type sheetRef struct {
		name string
		path string
	}
	var refs []sheetRef

	relTargets := map[string]string{}
	if relBytes, ok := files["xl/_rels/workbook.xml.rels"]; ok {
		var rels xlsxRelationships
		if xml.Unmarshal(relBytes, &rels) == nil {
			for _, rel := range rels.Rels {
				t := strings.ReplaceAll(strings.TrimSpace(rel.Target), "\\", "/")
				if strings.HasPrefix(t, "/") {
					t = strings.TrimPrefix(path.Clean(t), "/")
				} else {
					t = strings.TrimPrefix(path.Clean("xl/"+t), "/")
				}
				relTargets[rel.ID] = strings.ToLower(t)
			}
		}
	}

	if wbBytes, ok := files["xl/workbook.xml"]; ok {
		var wb xlsxWorkbook
		if xml.Unmarshal(wbBytes, &wb) == nil {
			for idx, sh := range wb.Sheets {
				rid := sh.RID
				if rid == "" {
					rid = sh.ID
				}
				target := relTargets[rid]
				if target == "" {
					target = fmt.Sprintf("xl/worksheets/sheet%d.xml", idx+1)
				}
				name := strings.TrimSpace(sh.Name)
				if name == "" {
					name = fmt.Sprintf("Foglio%d", idx+1)
				}
				refs = append(refs, sheetRef{name: name, path: target})
			}
		}
	}

	if len(refs) == 0 {
		if _, ok := files["xl/worksheets/sheet1.xml"]; ok {
			refs = append(refs, sheetRef{name: "Foglio1", path: "xl/worksheets/sheet1.xml"})
		}
	}

	var out []Sheet
	for _, ref := range refs {
		sheetBytes, ok := files[ref.path]
		if !ok || len(sheetBytes) == 0 {
			continue
		}
		headers, rows, err := parseXLSXWorksheet(sheetBytes, shared)
		if err != nil {
			continue
		}
		out = append(out, Sheet{
			Name:    ref.name,
			Headers: headers,
			Rows:    rows,
		})
	}

	if len(out) == 0 {
		return nil, fmt.Errorf("nessun foglio valido trovato nel file XLSX")
	}
	return out, nil
}

func parseXLSXWorksheet(sheetBytes []byte, shared []string) ([]string, [][]string, error) {
	var ws xlsxWorksheet
	if err := xml.Unmarshal(sheetBytes, &ws); err != nil {
		return nil, nil, fmt.Errorf("parse xlsx worksheet: %w", err)
	}

	var grid [][]string
	for _, r := range ws.Rows {
		rowMap := map[int]string{}
		rowMax := -1
		for idx, c := range r.Cells {
			col := colLettersToIndex(c.Ref)
			if col == -2 || col >= maxXLSXCols {
				continue
			}
			if col < 0 {
				col = idx
				if col >= maxXLSXCols {
					continue
				}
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
	return WriteMultiSheetXLSX(w, []Sheet{{Name: sheetName, Headers: headers, Rows: rows}})
}

// WriteMultiSheetXLSX generates a minimal valid OOXML .xlsx workbook with one or more sheets.
func WriteMultiSheetXLSX(w io.Writer, sheets []Sheet) error {
	if len(sheets) == 0 {
		return fmt.Errorf("nessun foglio da scrivere")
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

	var ct strings.Builder
	ct.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>`)
	for i := range sheets {
		fmt.Fprintf(&ct, "\n  <Override PartName=\"/xl/worksheets/sheet%d.xml\" ContentType=\"application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml\"/>", i+1)
	}
	ct.WriteString("\n</Types>")
	if err := writePart("[Content_Types].xml", ct.String()); err != nil {
		return err
	}

	if err := writePart("_rels/.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>
</Relationships>`); err != nil {
		return err
	}

	var wb strings.Builder
	wb.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <sheets>`)
	var rels strings.Builder
	rels.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)

	for i, sh := range sheets {
		name := strings.TrimSpace(sh.Name)
		if name == "" {
			name = fmt.Sprintf("Foglio%d", i+1)
		}
		fmt.Fprintf(&wb, `<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, xmlEscape(name), i+1, i+1)
		fmt.Fprintf(&rels, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet%d.xml"/>`, i+1, i+1)
	}
	wb.WriteString(`</sheets></workbook>`)
	rels.WriteString(`</Relationships>`)

	if err := writePart("xl/workbook.xml", wb.String()); err != nil {
		return err
	}
	if err := writePart("xl/_rels/workbook.xml.rels", rels.String()); err != nil {
		return err
	}

	for idx, sh := range sheets {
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

		writeRow(1, sh.Headers)
		for i, r := range sh.Rows {
			writeRow(i+2, r)
		}
		sheet.WriteString(`</sheetData></worksheet>`)

		if err := writePart(fmt.Sprintf("xl/worksheets/sheet%d.xml", idx+1), sheet.String()); err != nil {
			return err
		}
	}
	return zw.Close()
}

// NormalizeDate converts Italian/ISO/Excel-serial dates to YYYY-MM-DD (returns "" if empty or unparseable).
func NormalizeDate(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	// Strip time suffix from ISO or space-separated timestamps (e.g. "2026-09-01T10:30:00Z" or "01/09/2026 10:30")
	if len(s) > 10 {
		if idx := strings.IndexAny(s, "T "); idx >= 8 {
			s = strings.TrimSpace(s[:idx])
		}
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
		"02/01/06",
		"02-01-06",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Format("2006-01-02")
		}
	}
	return ""
}

// ParseEuroCents parses Italian/international currency strings (e.g. "€ 1.250,50", "120.50", "80") into cents.
func ParseEuroCents(raw string) int {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0
	}
	s = strings.ReplaceAll(s, "€", "")
	s = strings.ReplaceAll(s, "EUR", "")
	s = strings.ReplaceAll(s, "eur", "")
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "\u00a0", "")
	if s == "" {
		return 0
	}
	hasComma := strings.Contains(s, ",")
	hasDot := strings.Contains(s, ".")
	switch {
	case hasComma && hasDot:
		if strings.LastIndex(s, ",") > strings.LastIndex(s, ".") {
			// Italian format: 1.250,50
			s = strings.ReplaceAll(s, ".", "")
			s = strings.ReplaceAll(s, ",", ".")
		} else {
			// English format: 1,250.50
			s = strings.ReplaceAll(s, ",", "")
		}
	case hasComma:
		// 120,50 -> 120.50
		s = strings.ReplaceAll(s, ",", ".")
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f <= 0 {
		return 0
	}
	return int(f*100 + 0.5)
}

var cfMonthMap = map[byte]int{
	'A': 1, 'B': 2, 'C': 3, 'D': 4, 'E': 5, 'H': 6,
	'L': 7, 'M': 8, 'P': 9, 'R': 10, 'S': 11, 'T': 12,
}

// ExtractBirthDateFromCF derives YYYY-MM-DD from a valid 16-character Italian Codice Fiscale.
func ExtractBirthDateFromCF(cf string) string {
	c := strings.ToUpper(strings.TrimSpace(cf))
	if len(c) != 16 {
		return ""
	}
	yy, err := strconv.Atoi(c[6:8])
	if err != nil {
		return ""
	}
	month, ok := cfMonthMap[c[8]]
	if !ok {
		return ""
	}
	dd, err := strconv.Atoi(c[9:11])
	if err != nil {
		return ""
	}
	if dd > 40 {
		dd -= 40
	}
	if dd < 1 || dd > 31 {
		return ""
	}
	curYear := time.Now().UTC().Year()
	curYY := curYear % 100
	century := 1900
	if yy <= curYY {
		century = 2000
	}
	year := century + yy
	t := time.Date(year, time.Month(month), dd, 0, 0, 0, 0, time.UTC)
	if int(t.Month()) != month || t.Day() != dd {
		return ""
	}
	return t.Format("2006-01-02")
}
