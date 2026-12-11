package api

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Club struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	TaxCode       string `json:"tax_code"`
	VatNumber     string `json:"vat_number"`
	Email         string `json:"email"`
	Phone         string `json:"phone"`
	Address       string `json:"address"`
	City          string `json:"city"`
	PresidentName string `json:"president_name"`
	Federation    string `json:"federation"`
	IBAN          string `json:"iban"`
	Notes         string `json:"notes"`
}

func (s *Server) handleGetClub(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var c Club
	err := s.DB.QueryRow(`
		SELECT id, name, tax_code, vat_number, email, phone, address, city, president_name, federation, iban, notes
		FROM organizations WHERE id = ?
	`, p.OrgID).Scan(
		&c.ID, &c.Name, &c.TaxCode, &c.VatNumber, &c.Email, &c.Phone,
		&c.Address, &c.City, &c.PresidentName, &c.Federation, &c.IBAN, &c.Notes,
	)
	if err != nil {
		writeError(w, http.StatusNotFound, "Società non trovata")
		return
	}
	writeJSON(w, http.StatusOK, c)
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
	_, err := s.DB.Exec(`
		UPDATE organizations
		SET name = ?, tax_code = ?, vat_number = ?, email = ?, phone = ?,
		    address = ?, city = ?, president_name = ?, federation = ?, iban = ?, notes = ?
		WHERE id = ?
	`, c.Name, cleanStr(c.TaxCode), cleanStr(c.VatNumber), cleanStr(c.Email), cleanStr(c.Phone),
		cleanStr(c.Address), cleanStr(c.City), cleanStr(c.PresidentName), cleanStr(c.Federation),
		cleanStr(c.IBAN), cleanStr(c.Notes), p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore aggiornamento società")
		return
	}
	c.ID = p.OrgID
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleDownloadBackup(w http.ResponseWriter, r *http.Request) {
	tmpDir, err := os.MkdirTemp("", "miaasd-backup-*")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Impossibile preparare il backup")
		return
	}
	defer os.RemoveAll(tmpDir)

	dst := filepath.Join(tmpDir, "backup.db")
	escaped := strings.ReplaceAll(dst, "'", "''")
	if _, err := s.DB.Exec(fmt.Sprintf("VACUUM INTO '%s'", escaped)); err != nil {
		writeError(w, http.StatusInternalServerError, "Errore creazione snapshot SQLite")
		return
	}

	data, err := os.ReadFile(dst)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore lettura backup")
		return
	}

	filename := fmt.Sprintf("miaasd-backup-%s.db", time.Now().Format("2006-01-02"))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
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
