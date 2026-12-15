package api

import (
	"database/sql"
	"net/http"
	"strings"

	"github.com/Rinascimento-Tech/miaasd/internal/auth"
)

func (s *Server) handleStatus(w http.ResponseWriter, _ *http.Request) {
	var count int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		writeError(w, http.StatusInternalServerError, "Errore database")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"needs_setup": count == 0,
		"version":     "0.1.0",
	})
}

type setupRequest struct {
	ClubName   string `json:"club_name"`
	SeasonName string `json:"season_name"`
	AdminName  string `json:"admin_name"`
	Email      string `json:"email"`
	Password   string `json:"password"`
}

func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	var count int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		writeError(w, http.StatusInternalServerError, "Errore database")
		return
	}
	if count > 0 {
		writeError(w, http.StatusConflict, "Setup già completato")
		return
	}

	var req setupRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	req.ClubName = cleanStr(req.ClubName)
	req.SeasonName = cleanStr(req.SeasonName)
	req.AdminName = cleanStr(req.AdminName)
	req.Email = strings.ToLower(cleanStr(req.Email))

	if req.ClubName == "" || req.AdminName == "" || req.Email == "" || len(req.Password) < 6 {
		writeError(w, http.StatusBadRequest, "Compila tutti i campi (password minimo 6 caratteri)")
		return
	}
	if req.SeasonName == "" {
		req.SeasonName = "2026/27"
	}

	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore hash password")
		return
	}

	orgID := newID()
	userID := newID()
	seasonID := newID()
	now := nowISO()

	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore transazione")
		return
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`INSERT INTO organizations (id, name, email, created_at) VALUES (?, ?, ?, ?)`,
		orgID, req.ClubName, req.Email, now); err != nil {
		writeError(w, http.StatusInternalServerError, "Errore creazione società")
		return
	}
	if _, err := tx.Exec(`INSERT INTO users (id, org_id, email, name, role, password_hash, created_at) VALUES (?, ?, ?, ?, 'admin', ?, ?)`,
		userID, orgID, req.Email, req.AdminName, hash, now); err != nil {
		writeError(w, http.StatusInternalServerError, "Errore creazione utente")
		return
	}
	if _, err := tx.Exec(`INSERT INTO seasons (id, org_id, name, is_active, created_at) VALUES (?, ?, ?, 1, ?)`,
		seasonID, orgID, req.SeasonName, now); err != nil {
		writeError(w, http.StatusInternalServerError, "Errore creazione stagione")
		return
	}

	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Errore salvataggio setup")
		return
	}

	tok, exp, err := auth.CreateSession(s.DB, userID, orgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore creazione sessione")
		return
	}
	auth.SetSessionCookie(w, r, tok, exp)

	writeJSON(w, http.StatusCreated, map[string]any{
		"user": auth.Principal{
			UserID: userID,
			OrgID:  orgID,
			Email:  req.Email,
			Name:   req.AdminName,
			Role:   "admin",
		},
	})
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	req.Email = strings.ToLower(cleanStr(req.Email))

	var p auth.Principal
	var hash string
	err := s.DB.QueryRow(`SELECT id, org_id, email, name, role, password_hash FROM users WHERE email = ?`, req.Email).
		Scan(&p.UserID, &p.OrgID, &p.Email, &p.Name, &p.Role, &hash)
	if err == sql.ErrNoRows || err != nil || !auth.CheckPassword(hash, req.Password) {
		writeError(w, http.StatusUnauthorized, "Credenziali non valide")
		return
	}

	tok, exp, err := auth.CreateSession(s.DB, p.UserID, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore creazione sessione")
		return
	}
	auth.SetSessionCookie(w, r, tok, exp)
	writeJSON(w, http.StatusOK, map[string]any{"user": p})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(auth.SessionCookieName); err == nil {
		auth.DeleteSession(s.DB, c.Value)
	}
	auth.ClearSessionCookie(w, r)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var orgName string
	_ = s.DB.QueryRow(`SELECT name FROM organizations WHERE id = ?`, p.OrgID).Scan(&orgName)

	var activeSeason struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	_ = s.DB.QueryRow(`SELECT id, name FROM seasons WHERE org_id = ? AND is_active = 1 LIMIT 1`, p.OrgID).
		Scan(&activeSeason.ID, &activeSeason.Name)

	writeJSON(w, http.StatusOK, map[string]any{
		"user":          p,
		"org_name":      orgName,
		"active_season": activeSeason,
	})
}
