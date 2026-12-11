package api

import (
	"fmt"
	"net/http"
	"time"
)

type Transaction struct {
	ID            string `json:"id"`
	OrderID       string `json:"order_id"`
	AmountCents   int64  `json:"amount_cents"`
	Method        string `json:"method"`
	PaidAt        string `json:"paid_at"`
	ReceiptNumber string `json:"receipt_number"`
	Notes         string `json:"notes"`
}

type Order struct {
	ID           string        `json:"id"`
	SeasonID     string        `json:"season_id"`
	AthleteID    string        `json:"athlete_id"`
	AthleteName  string        `json:"athlete_name"`
	Title        string        `json:"title"`
	AmountCents  int64         `json:"amount_cents"`
	PaidCents    int64         `json:"paid_cents"`
	Status       string        `json:"status"` // unpaid | partial | paid
	DueDate      string        `json:"due_date"`
	Notes        string        `json:"notes"`
	Transactions []Transaction `json:"transactions"`
}

func (s *Server) handleListOrders(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	seasonID, err := s.activeSeasonID(p.OrgID)
	if err != nil {
		writeJSON(w, http.StatusOK, []Order{})
		return
	}

	rows, err := s.DB.Query(`
		SELECT o.id, o.season_id, o.athlete_id, a.first_name || ' ' || a.last_name,
		       o.title, o.amount_cents, o.due_date, o.notes
		FROM orders o
		JOIN athletes a ON a.id = o.athlete_id
		WHERE o.org_id = ? AND o.season_id = ?
		ORDER BY o.created_at DESC
	`, p.OrgID, seasonID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore caricamento quote")
		return
	}

	out := []Order{}
	for rows.Next() {
		var o Order
		if err := rows.Scan(&o.ID, &o.SeasonID, &o.AthleteID, &o.AthleteName, &o.Title, &o.AmountCents, &o.DueDate, &o.Notes); err != nil {
			continue
		}
		o.Transactions = []Transaction{}
		out = append(out, o)
	}
	rows.Close()

	txMap := map[string][]Transaction{}
	tRows, err := s.DB.Query(`
		SELECT t.id, t.order_id, t.amount_cents, t.method, t.paid_at, t.receipt_number, t.notes
		FROM transactions t
		JOIN orders o ON o.id = t.order_id
		WHERE o.org_id = ? AND o.season_id = ?
		ORDER BY t.paid_at DESC, t.created_at DESC
	`, p.OrgID, seasonID)
	if err == nil {
		for tRows.Next() {
			var t Transaction
			if err := tRows.Scan(&t.ID, &t.OrderID, &t.AmountCents, &t.Method, &t.PaidAt, &t.ReceiptNumber, &t.Notes); err == nil {
				txMap[t.OrderID] = append(txMap[t.OrderID], t)
			}
		}
		tRows.Close()
	}

	for i := range out {
		if txs := txMap[out[i].ID]; len(txs) > 0 {
			out[i].Transactions = txs
		}
		for _, t := range out[i].Transactions {
			out[i].PaidCents += t.AmountCents
		}
		switch {
		case out[i].PaidCents >= out[i].AmountCents && out[i].AmountCents > 0:
			out[i].Status = "paid"
		case out[i].PaidCents > 0:
			out[i].Status = "partial"
		default:
			out[i].Status = "unpaid"
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateOrder(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	seasonID, err := s.activeSeasonID(p.OrgID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Nessuna stagione attiva")
		return
	}
	var req struct {
		AthleteID   string `json:"athlete_id"`
		Title       string `json:"title"`
		AmountCents int64  `json:"amount_cents"`
		DueDate     string `json:"due_date"`
		Notes       string `json:"notes"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	req.Title = cleanStr(req.Title)
	if req.AthleteID == "" || req.Title == "" || req.AmountCents <= 0 {
		writeError(w, http.StatusBadRequest, "Atleta, descrizione e importo (> 0) sono obbligatori")
		return
	}

	var exists int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM athletes WHERE id = ? AND org_id = ?`, req.AthleteID, p.OrgID).Scan(&exists); err != nil || exists == 0 {
		writeError(w, http.StatusNotFound, "Atleta non trovato")
		return
	}

	id := newID()
	_, err = s.DB.Exec(`
		INSERT INTO orders (id, org_id, season_id, athlete_id, title, amount_cents, due_date, notes, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, id, p.OrgID, seasonID, req.AthleteID, req.Title, req.AmountCents, cleanStr(req.DueDate), cleanStr(req.Notes), nowISO())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore creazione quota")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

func (s *Server) handleDeleteOrder(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	id := r.PathValue("id")
	res, err := s.DB.Exec(`DELETE FROM orders WHERE id = ? AND org_id = ?`, id, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore eliminazione quota")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Quota non trovata")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleRecordPayment(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	orderID := r.PathValue("id")
	var req struct {
		AmountCents int64  `json:"amount_cents"`
		Method      string `json:"method"`
		PaidAt      string `json:"paid_at"`
		Notes       string `json:"notes"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.AmountCents <= 0 {
		writeError(w, http.StatusBadRequest, "Importo pagamento non valido")
		return
	}
	if req.Method == "" {
		req.Method = "bonifico"
	}
	if req.PaidAt == "" {
		req.PaidAt = time.Now().Format("2006-01-02")
	}

	var exists int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM orders WHERE id = ? AND org_id = ?`, orderID, p.OrgID).Scan(&exists); err != nil || exists == 0 {
		writeError(w, http.StatusNotFound, "Quota non trovata")
		return
	}

	// Sequential receipt number per organization per calendar year
	year := req.PaidAt
	if len(year) >= 4 {
		year = year[:4]
	} else {
		year = time.Now().Format("2006")
	}
	var seq int
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM transactions WHERE org_id = ? AND receipt_number LIKE ?`, p.OrgID, year+"/%").Scan(&seq)
	receiptNum := fmt.Sprintf("%s/%04d", year, seq+1)

	id := newID()
	_, err := s.DB.Exec(`
		INSERT INTO transactions (id, org_id, order_id, amount_cents, method, paid_at, receipt_number, notes, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, id, p.OrgID, orderID, req.AmountCents, req.Method, req.PaidAt, receiptNum, cleanStr(req.Notes), nowISO())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore registrazione pagamento")
		return
	}

	writeJSON(w, http.StatusCreated, Transaction{
		ID:            id,
		OrderID:       orderID,
		AmountCents:   req.AmountCents,
		Method:        req.Method,
		PaidAt:        req.PaidAt,
		ReceiptNumber: receiptNum,
		Notes:         cleanStr(req.Notes),
	})
}

func (s *Server) handleGetReceipt(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	txID := r.PathValue("id")

	var res struct {
		ID              string `json:"id"`
		ReceiptNumber   string `json:"receipt_number"`
		AmountCents     int64  `json:"amount_cents"`
		Method          string `json:"method"`
		PaidAt          string `json:"paid_at"`
		OrderTitle      string `json:"order_title"`
		SeasonName      string `json:"season_name"`
		AthleteName     string `json:"athlete_name"`
		AthleteTaxCode  string `json:"athlete_tax_code"`
		AthleteBirth    string `json:"athlete_birth_date"`
		GuardianName    string `json:"guardian_name"`
		GuardianTaxCode string `json:"guardian_tax_code"`
		Club            Club   `json:"club"`
	}

	err := s.DB.QueryRow(`
		SELECT t.id, t.receipt_number, t.amount_cents, t.method, t.paid_at,
		       o.title, se.name,
		       a.first_name || ' ' || a.last_name, a.tax_code, a.birth_date,
		       a.guardian_name, a.guardian_tax_code,
		       c.id, c.name, c.tax_code, c.vat_number, c.email, c.phone, c.address, c.city, c.president_name, c.federation, c.iban
		FROM transactions t
		JOIN orders o ON o.id = t.order_id
		JOIN seasons se ON se.id = o.season_id
		JOIN athletes a ON a.id = o.athlete_id
		JOIN organizations c ON c.id = t.org_id
		WHERE t.id = ? AND t.org_id = ?
	`, txID, p.OrgID).Scan(
		&res.ID, &res.ReceiptNumber, &res.AmountCents, &res.Method, &res.PaidAt,
		&res.OrderTitle, &res.SeasonName,
		&res.AthleteName, &res.AthleteTaxCode, &res.AthleteBirth,
		&res.GuardianName, &res.GuardianTaxCode,
		&res.Club.ID, &res.Club.Name, &res.Club.TaxCode, &res.Club.VatNumber, &res.Club.Email,
		&res.Club.Phone, &res.Club.Address, &res.Club.City, &res.Club.PresidentName, &res.Club.Federation, &res.Club.IBAN,
	)
	if err != nil {
		writeError(w, http.StatusNotFound, "Ricevuta non trovata")
		return
	}
	writeJSON(w, http.StatusOK, res)
}
