package api

import (
	"net/http"
	"time"
)

type Transaction struct {
	ID               string `json:"id"`
	OrderID          string `json:"order_id"`
	AmountCents      int64  `json:"amount_cents"`
	Method           string `json:"method"`
	PaidAt           string `json:"paid_at"`
	ReceiptNumber    string `json:"receipt_number"`
	ExternalProvider string `json:"external_provider,omitempty"`
	ExternalRef      string `json:"external_ref,omitempty"`
	FeeCents         int64  `json:"fee_cents,omitempty"`
	FeeMode          string `json:"fee_mode,omitempty"`
	Notes            string `json:"notes"`
}

type Order struct {
	ID           string        `json:"id"`
	SeasonID     string        `json:"season_id"`
	AthleteID    string        `json:"athlete_id"`
	AthleteName  string        `json:"athlete_name"`
	AthletePhone string        `json:"athlete_phone"`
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
		       CASE WHEN a.guardian_phone != '' THEN a.guardian_phone ELSE a.phone END,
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
		if err := rows.Scan(&o.ID, &o.SeasonID, &o.AthleteID, &o.AthleteName, &o.AthletePhone, &o.Title, &o.AmountCents, &o.DueDate, &o.Notes); err != nil {
			continue
		}
		o.Transactions = []Transaction{}
		out = append(out, o)
	}
	rows.Close()

	txMap := map[string][]Transaction{}
	tRows, err := s.DB.Query(`
		SELECT t.id, t.order_id, t.amount_cents, t.method, t.paid_at, t.receipt_number,
		       t.external_provider, t.external_ref, t.fee_cents, t.fee_mode, t.notes
		FROM transactions t
		JOIN orders o ON o.id = t.order_id
		WHERE o.org_id = ? AND o.season_id = ?
		ORDER BY t.paid_at DESC, t.created_at DESC
	`, p.OrgID, seasonID)
	if err == nil {
		for tRows.Next() {
			var t Transaction
			if err := tRows.Scan(&t.ID, &t.OrderID, &t.AmountCents, &t.Method, &t.PaidAt, &t.ReceiptNumber,
				&t.ExternalProvider, &t.ExternalRef, &t.FeeCents, &t.FeeMode, &t.Notes); err == nil {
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
		AthleteID     string `json:"athlete_id"`
		Title         string `json:"title"`
		AmountCents   int64  `json:"amount_cents"`
		DueDate       string `json:"due_date"`
		DiscountID    string `json:"discount_id"`
		Deductible730 *bool  `json:"deductible_730"`
		Notes         string `json:"notes"`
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

	var discCents int64
	if cleanStr(req.DiscountID) != "" {
		var dk string
		var dv int64
		if err := s.DB.QueryRow(`SELECT kind, value FROM discounts WHERE id = ? AND org_id = ?`, req.DiscountID, p.OrgID).Scan(&dk, &dv); err == nil {
			if dk == "percent" {
				discCents = (req.AmountCents * dv) / 100
			} else {
				discCents = dv
			}
			if discCents > req.AmountCents {
				discCents = req.AmountCents
			}
		}
	}
	finalAmt := req.AmountCents - discCents
	if finalAmt <= 0 {
		writeError(w, http.StatusBadRequest, "L'importo netto dopo lo sconto deve essere > 0")
		return
	}
	ded := 1
	if req.Deductible730 != nil && !*req.Deductible730 {
		ded = 0
	}

	id := newID()
	_, err = s.DB.Exec(`
		INSERT INTO orders (id, org_id, season_id, athlete_id, title, amount_cents, due_date, discount_id, discount_cents, deductible_730, notes, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, id, p.OrgID, seasonID, req.AthleteID, req.Title, finalAmt, cleanStr(req.DueDate), cleanStr(req.DiscountID), discCents, ded, cleanStr(req.Notes), nowISO())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore creazione quota")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

func (s *Server) handleDeleteOrder(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	id := r.PathValue("id")
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore eliminazione quota")
		return
	}
	defer tx.Rollback()

	_, _ = tx.Exec(`
		DELETE FROM ledger_entries
		WHERE org_id = ? AND transaction_id IN (SELECT id FROM transactions WHERE order_id = ? AND org_id = ?)
	`, p.OrgID, id, p.OrgID)
	res, err := tx.Exec(`DELETE FROM orders WHERE id = ? AND org_id = ?`, id, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore eliminazione quota")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Quota non trovata")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Errore conferma eliminazione quota")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleRecordPayment(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	orderID := r.PathValue("id")
	var req struct {
		AmountCents   int64  `json:"amount_cents"`
		Method        string `json:"method"`
		PaidAt        string `json:"paid_at"`
		WalletID      string `json:"wallet_id"`
		Deductible730 *bool  `json:"deductible_730"`
		Notes         string `json:"notes"`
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

	var orderTitle, athleteName string
	var orderDed int
	if err := s.DB.QueryRow(`
		SELECT o.title, a.first_name || ' ' || a.last_name, o.deductible_730
		FROM orders o JOIN athletes a ON a.id = o.athlete_id
		WHERE o.id = ? AND o.org_id = ?
	`, orderID, p.OrgID).Scan(&orderTitle, &athleteName, &orderDed); err != nil {
		writeError(w, http.StatusNotFound, "Quota non trovata")
		return
	}

	ded := orderDed
	if req.Deductible730 != nil {
		if *req.Deductible730 {
			ded = 1
		} else {
			ded = 0
		}
	}

	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore avvio transazione")
		return
	}
	defer tx.Rollback()

	receiptNum := s.nextReceiptNumberQ(tx, p.OrgID, req.PaidAt)

	id := newID()
	now := nowISO()
	_, err = tx.Exec(`
		INSERT INTO transactions (id, org_id, order_id, amount_cents, method, paid_at, receipt_number, wallet_id, deductible_730, notes, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, id, p.OrgID, orderID, req.AmountCents, req.Method, req.PaidAt, receiptNum, cleanStr(req.WalletID), ded, cleanStr(req.Notes), now)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore registrazione pagamento")
		return
	}

	// Mirror payment into ledger_entries for Prima Nota / Estratto Conto / Rendiconto
	walletID := cleanStr(req.WalletID)
	if walletID == "" {
		_ = tx.QueryRow(`SELECT id FROM wallets WHERE org_id = ? ORDER BY created_at ASC LIMIT 1`, p.OrgID).Scan(&walletID)
	}
	if _, err := tx.Exec(`
		INSERT INTO ledger_entries (
			id, org_id, wallet_id, transfer_wallet_id, partner_id, transaction_id,
			entry_type, category, description, amount_cents, vat_rate, vat_cents,
			entry_date, method, receipt_number, deductible_730, notes, created_at
		) VALUES (?, ?, ?, '', '', ?, 'income', 'A.01', ?, ?, 0, 0, ?, ?, ?, ?, ?, ?)
	`, newID(), p.OrgID, walletID, id, orderTitle+" — "+athleteName, req.AmountCents, req.PaidAt, req.Method, receiptNum, ded, cleanStr(req.Notes), now); err != nil {
		writeError(w, http.StatusInternalServerError, "Errore registrazione prima nota")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Errore conferma pagamento")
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
		       a.guardian_name, a.guardian_tax_code
		FROM transactions t
		JOIN orders o ON o.id = t.order_id
		JOIN seasons se ON se.id = o.season_id
		JOIN athletes a ON a.id = o.athlete_id
		WHERE t.id = ? AND t.org_id = ?
	`, txID, p.OrgID).Scan(
		&res.ID, &res.ReceiptNumber, &res.AmountCents, &res.Method, &res.PaidAt,
		&res.OrderTitle, &res.SeasonName,
		&res.AthleteName, &res.AthleteTaxCode, &res.AthleteBirth,
		&res.GuardianName, &res.GuardianTaxCode,
	)
	if err != nil {
		writeError(w, http.StatusNotFound, "Ricevuta non trovata")
		return
	}
	club, err := s.loadClub(p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore caricamento società")
		return
	}
	res.Club = club
	writeJSON(w, http.StatusOK, res)
}
