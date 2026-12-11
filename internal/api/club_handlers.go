package api

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Affiliation struct {
	Entity string `json:"entity"`
	Code   string `json:"code"`
}

type Club struct {
	ID                    string        `json:"id"`
	Name                  string        `json:"name"`
	LegalForm             string        `json:"legal_form"`
	FoundationYear        int           `json:"foundation_year"`
	TaxCode               string        `json:"tax_code"`
	VatNumber             string        `json:"vat_number"`
	Email                 string        `json:"email"`
	PEC                   string        `json:"pec"`
	Phone                 string        `json:"phone"`
	Address               string        `json:"address"`
	City                  string        `json:"city"`
	AccountingRegime      string        `json:"accounting_regime"`
	FiscalRegime          string        `json:"fiscal_regime"`
	AtecoCode             string        `json:"ateco_code"`
	SDICode               string        `json:"sdi_code"`
	PresidentName         string        `json:"president_name"`
	PresidentTaxCode      string        `json:"president_tax_code"`
	BankName              string        `json:"bank_name"`
	IBAN                  string        `json:"iban"`
	Federation            string        `json:"federation"`
	Sports                []string      `json:"sports"`
	Affiliations          []Affiliation `json:"affiliations"`
	BrandColor            string        `json:"brand_color"`
	LogoAttachmentID      string        `json:"logo_attachment_id"`
	SignatureAttachmentID string        `json:"signature_attachment_id"`
	LogoURL               string        `json:"logo_url"`
	SignatureURL          string        `json:"signature_url"`
	Notes                 string        `json:"notes"`
}

func (s *Server) loadClub(orgID string) (Club, error) {
	var c Club
	var sportsJSON, affJSON string
	err := s.DB.QueryRow(`
		SELECT id, name, legal_form, foundation_year, tax_code, vat_number, email, pec, phone,
		       address, city, accounting_regime, fiscal_regime, ateco_code, sdi_code,
		       president_name, president_tax_code, bank_name, iban, federation,
		       sports, affiliations, brand_color, logo_attachment_id, signature_attachment_id, notes
		FROM organizations WHERE id = ?
	`, orgID).Scan(
		&c.ID, &c.Name, &c.LegalForm, &c.FoundationYear, &c.TaxCode, &c.VatNumber, &c.Email, &c.PEC, &c.Phone,
		&c.Address, &c.City, &c.AccountingRegime, &c.FiscalRegime, &c.AtecoCode, &c.SDICode,
		&c.PresidentName, &c.PresidentTaxCode, &c.BankName, &c.IBAN, &c.Federation,
		&sportsJSON, &affJSON, &c.BrandColor, &c.LogoAttachmentID, &c.SignatureAttachmentID, &c.Notes,
	)
	if err != nil {
		return c, err
	}

	c.Sports = []string{}
	if strings.TrimSpace(sportsJSON) != "" {
		_ = json.Unmarshal([]byte(sportsJSON), &c.Sports)
		if c.Sports == nil {
			c.Sports = []string{}
		}
	}
	c.Affiliations = []Affiliation{}
	if strings.TrimSpace(affJSON) != "" {
		_ = json.Unmarshal([]byte(affJSON), &c.Affiliations)
		if c.Affiliations == nil {
			c.Affiliations = []Affiliation{}
		}
	}
	// Backwards-compatible fallback: if affiliations is empty but legacy federation is set, reflect it
	if len(c.Affiliations) == 0 && strings.TrimSpace(c.Federation) != "" {
		c.Affiliations = []Affiliation{{Entity: strings.TrimSpace(c.Federation)}}
	}
	if c.BrandColor == "" {
		c.BrandColor = "#059669"
	}
	if c.LegalForm == "" {
		c.LegalForm = "ASD"
	}
	c.LogoURL = attachmentURL(c.LogoAttachmentID)
	c.SignatureURL = attachmentURL(c.SignatureAttachmentID)
	return c, nil
}

func (s *Server) handleGetClub(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	c, err := s.loadClub(p.OrgID)
	if err != nil {
		writeError(w, http.StatusNotFound, "Società non trovata")
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func normalizeHexColor(v string) string {
	v = strings.TrimSpace(v)
	if len(v) == 7 && v[0] == '#' {
		for _, ch := range v[1:] {
			if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')) {
				return "#059669"
			}
		}
		return strings.ToLower(v)
	}
	return "#059669"
}

func (s *Server) handleUpdateClub(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var c Club
	if err := decodeJSON(r, &c); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	c.Name = cleanStr(c.Name)
	if c.Name == "" {
		writeError(w, http.StatusBadRequest, "Il nome società è obbligatorio")
		return
	}
	if c.LegalForm == "" {
		c.LegalForm = "ASD"
	}
	if c.FoundationYear < 0 || c.FoundationYear > 2100 {
		c.FoundationYear = 0
	}

	cleanSports := []string{}
	for _, sp := range c.Sports {
		if sp = cleanStr(sp); sp != "" {
			cleanSports = append(cleanSports, sp)
		}
	}
	cleanAff := []Affiliation{}
	affNames := []string{}
	for _, af := range c.Affiliations {
		af.Entity = cleanStr(af.Entity)
		af.Code = cleanStr(af.Code)
		if af.Entity != "" {
			cleanAff = append(cleanAff, af)
			if af.Code != "" {
				affNames = append(affNames, af.Entity+" ("+af.Code+")")
			} else {
				affNames = append(affNames, af.Entity)
			}
		}
	}
	federation := cleanStr(c.Federation)
	if len(affNames) > 0 {
		federation = strings.Join(affNames, ", ")
	}

	sportsBytes, _ := json.Marshal(cleanSports)
	affBytes, _ := json.Marshal(cleanAff)
	brandColor := normalizeHexColor(c.BrandColor)

	_, err := s.DB.Exec(`
		UPDATE organizations
		SET name = ?, legal_form = ?, foundation_year = ?, tax_code = ?, vat_number = ?,
		    email = ?, pec = ?, phone = ?, address = ?, city = ?,
		    accounting_regime = ?, fiscal_regime = ?, ateco_code = ?, sdi_code = ?,
		    president_name = ?, president_tax_code = ?, bank_name = ?, iban = ?,
		    federation = ?, sports = ?, affiliations = ?, brand_color = ?, notes = ?
		WHERE id = ?
	`, c.Name, cleanStr(c.LegalForm), c.FoundationYear, strings.ToUpper(cleanStr(c.TaxCode)), cleanStr(c.VatNumber),
		cleanStr(c.Email), cleanStr(c.PEC), cleanStr(c.Phone), cleanStr(c.Address), cleanStr(c.City),
		cleanStr(c.AccountingRegime), cleanStr(c.FiscalRegime), cleanStr(c.AtecoCode), strings.ToUpper(cleanStr(c.SDICode)),
		cleanStr(c.PresidentName), strings.ToUpper(cleanStr(c.PresidentTaxCode)), cleanStr(c.BankName), strings.ToUpper(cleanStr(c.IBAN)),
		federation, string(sportsBytes), string(affBytes), brandColor, cleanStr(c.Notes), p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore aggiornamento società")
		return
	}

	updated, err := s.loadClub(p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore ricaricamento società")
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDownloadBackup(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	tmpDir, err := os.MkdirTemp("", "miaasd-backup-*")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Impossibile preparare il backup")
		return
	}
	defer os.RemoveAll(tmpDir)

	dst := filepath.Join(tmpDir, "miaasd.db")
	escaped := strings.ReplaceAll(dst, "'", "''")
	if _, err := s.DB.Exec(fmt.Sprintf("VACUUM INTO '%s'", escaped)); err != nil {
		writeError(w, http.StatusInternalServerError, "Errore creazione snapshot SQLite")
		return
	}

	// Optional raw SQLite download for backwards compatibility (?format=db)
	if r.URL.Query().Get("format") == "db" {
		f, err := os.Open(dst)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Errore lettura backup")
			return
		}
		defer f.Close()
		filename := fmt.Sprintf("miaasd-backup-%s.db", time.Now().Format("2006-01-02"))
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, f)
		return
	}

	// Default: full ZIP archive containing miaasd.db + uploads/ written to temp file to avoid RAM spikes
	zipPath := filepath.Join(tmpDir, "backup.zip")
	zipFile, err := os.Create(zipPath)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore creazione archivio ZIP")
		return
	}
	zw := zip.NewWriter(zipFile)

	dbFile, err := os.Open(dst)
	if err != nil {
		_ = zw.Close()
		_ = zipFile.Close()
		writeError(w, http.StatusInternalServerError, "Errore lettura snapshot DB")
		return
	}
	dbEntry, err := zw.Create("miaasd.db")
	if err != nil {
		dbFile.Close()
		_ = zw.Close()
		_ = zipFile.Close()
		writeError(w, http.StatusInternalServerError, "Errore creazione archivio ZIP")
		return
	}
	if _, err := io.Copy(dbEntry, dbFile); err != nil {
		dbFile.Close()
		_ = zw.Close()
		_ = zipFile.Close()
		writeError(w, http.StatusInternalServerError, "Errore scrittura DB in ZIP")
		return
	}
	dbFile.Close()

	if store, err := s.ensureStore(); err == nil {
		rows, err := s.DB.Query(`SELECT storage_key FROM attachments WHERE org_id = ? ORDER BY created_at ASC`, p.OrgID)
		if err == nil {
			var keys []string
			for rows.Next() {
				var k string
				if err := rows.Scan(&k); err == nil && k != "" {
					keys = append(keys, k)
				}
			}
			rows.Close()

			for _, k := range keys {
				rc, err := store.Get(r.Context(), k)
				if err != nil {
					continue
				}
				entry, err := zw.Create("uploads/" + strings.TrimPrefix(k, "/"))
				if err == nil {
					_, _ = io.Copy(entry, rc)
				}
				rc.Close()
			}
		}
	}

	if err := zw.Close(); err != nil {
		_ = zipFile.Close()
		writeError(w, http.StatusInternalServerError, "Errore chiusura archivio ZIP")
		return
	}
	if err := zipFile.Close(); err != nil {
		writeError(w, http.StatusInternalServerError, "Errore salvataggio archivio ZIP")
		return
	}

	outFile, err := os.Open(zipPath)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore lettura archivio ZIP")
		return
	}
	defer outFile.Close()

	filename := fmt.Sprintf("miaasd-backup-%s.zip", time.Now().Format("2006-01-02"))
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, outFile)
}

type Season struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	IsActive  bool   `json:"is_active"`
}

func (s *Server) handleListSeasons(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	rows, err := s.DB.Query(`
		SELECT id, name, start_date, end_date, is_active
		FROM seasons WHERE org_id = ? ORDER BY is_active DESC, created_at DESC
	`, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore caricamento stagioni")
		return
	}
	defer rows.Close()

	out := []Season{}
	for rows.Next() {
		var se Season
		var active int
		if err := rows.Scan(&se.ID, &se.Name, &se.StartDate, &se.EndDate, &active); err == nil {
			se.IsActive = active == 1
			out = append(out, se)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateSeason(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var req Season
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	req.Name = cleanStr(req.Name)
	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "Nome stagione obbligatorio")
		return
	}
	id := newID()
	_, err := s.DB.Exec(`
		INSERT INTO seasons (id, org_id, name, start_date, end_date, is_active, created_at)
		VALUES (?, ?, ?, ?, ?, 0, ?)
	`, id, p.OrgID, req.Name, cleanStr(req.StartDate), cleanStr(req.EndDate), nowISO())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore creazione stagione")
		return
	}
	req.ID = id
	writeJSON(w, http.StatusCreated, req)
}

func (s *Server) handleActivateSeason(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	id := r.PathValue("id")
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore transazione")
		return
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`UPDATE seasons SET is_active = 0 WHERE org_id = ?`, p.OrgID); err != nil {
		writeError(w, http.StatusInternalServerError, "Errore aggiornamento stagioni")
		return
	}
	res, err := tx.Exec(`UPDATE seasons SET is_active = 1 WHERE id = ? AND org_id = ?`, id, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore attivazione stagione")
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		writeError(w, http.StatusNotFound, "Stagione non trovata")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Errore salvataggio")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
