package api

import (
	"database/sql"
	"net/http"
	"strings"
	"time"

	"github.com/Rinascimento-Tech/miaasd/internal/auth"
)

type StaffMember struct {
	ID                     string   `json:"id"`
	Category               string   `json:"category"` // technical | managerial
	FirstName              string   `json:"first_name"`
	LastName               string   `json:"last_name"`
	TaxCode                string   `json:"tax_code"`
	Email                  string   `json:"email"`
	Phone                  string   `json:"phone"`
	RoleTitle              string   `json:"role_title"`
	Qualification          string   `json:"qualification"`
	QualificationExpiresAt string   `json:"qualification_expires_at"`
	UserID                 string   `json:"user_id"`
	Notes                  string   `json:"notes"`
	GroupIDs               []string `json:"group_ids"`
}

func (s *Server) coachAssignedGroupIDs(p *auth.Principal) map[string]bool {
	if p == nil || p.Role != "coach" {
		return nil
	}
	out := map[string]bool{}
	rows, err := s.DB.Query(`
		SELECT sg.group_id
		FROM staff_groups sg
		JOIN staff_members sm ON sm.id = sg.staff_id
		WHERE sm.org_id = ? AND sm.user_id = ?
	`, p.OrgID, p.UserID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var gid string
		if err := rows.Scan(&gid); err == nil {
			out[gid] = true
		}
	}
	return out
}

func (s *Server) coachCanAccessAthlete(p *auth.Principal, athleteID string) bool {
	if p == nil || p.Role != "coach" {
		return true
	}
	allowed := s.coachAssignedGroupIDs(p)
	if len(allowed) == 0 {
		return false
	}
	rows, err := s.DB.Query(`
		SELECT gm.group_id FROM group_members gm
		JOIN groups g ON g.id = gm.group_id
		WHERE gm.athlete_id = ? AND g.org_id = ?
	`, athleteID, p.OrgID)
	if err != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var gid string
		if err := rows.Scan(&gid); err == nil && allowed[gid] {
			return true
		}
	}
	return false
}

func (s *Server) handleListStaff(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	cat := cleanStr(r.URL.Query().Get("category"))

	query := `
		SELECT id, category, first_name, last_name, tax_code, email, phone,
		       role_title, qualification, qualification_expires_at, user_id, notes
		FROM staff_members
		WHERE org_id = ?`
	args := []any{p.OrgID}
	if cat == "technical" || cat == "managerial" {
		query += ` AND category = ?`
		args = append(args, cat)
	}
	query += ` ORDER BY last_name ASC, first_name ASC`

	rows, err := s.DB.Query(query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore caricamento staff")
		return
	}

	out := []StaffMember{}
	for rows.Next() {
		var sm StaffMember
		if err := rows.Scan(
			&sm.ID, &sm.Category, &sm.FirstName, &sm.LastName, &sm.TaxCode, &sm.Email, &sm.Phone,
			&sm.RoleTitle, &sm.Qualification, &sm.QualificationExpiresAt, &sm.UserID, &sm.Notes,
		); err == nil {
			sm.GroupIDs = []string{}
			out = append(out, sm)
		}
	}
	rows.Close()

	sgRows, err := s.DB.Query(`
		SELECT sg.staff_id, sg.group_id
		FROM staff_groups sg
		JOIN staff_members sm ON sm.id = sg.staff_id
		WHERE sm.org_id = ?
	`, p.OrgID)
	if err == nil {
		gmap := map[string][]string{}
		for sgRows.Next() {
			var sid, gid string
			if err := sgRows.Scan(&sid, &gid); err == nil {
				gmap[sid] = append(gmap[sid], gid)
			}
		}
		sgRows.Close()
		for i := range out {
			if g := gmap[out[i].ID]; len(g) > 0 {
				out[i].GroupIDs = g
			}
		}
	}

	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateStaff(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var sm StaffMember
	if err := decodeJSON(r, &sm); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	sm.FirstName = cleanStr(sm.FirstName)
	sm.LastName = cleanStr(sm.LastName)
	if sm.FirstName == "" || sm.LastName == "" {
		writeError(w, http.StatusBadRequest, "Nome e cognome sono obbligatori")
		return
	}
	if sm.Category != "managerial" {
		sm.Category = "technical"
	}
	sm.ID = newID()
	sm.TaxCode = strings.ToUpper(cleanStr(sm.TaxCode))

	_, err := s.DB.Exec(`
		INSERT INTO staff_members (
			id, org_id, category, first_name, last_name, tax_code, email, phone,
			role_title, qualification, qualification_expires_at, user_id, notes, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, sm.ID, p.OrgID, sm.Category, sm.FirstName, sm.LastName, sm.TaxCode,
		cleanStr(sm.Email), cleanStr(sm.Phone), cleanStr(sm.RoleTitle), cleanStr(sm.Qualification),
		cleanStr(sm.QualificationExpiresAt), cleanStr(sm.UserID), cleanStr(sm.Notes), nowISO())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore creazione membro staff")
		return
	}
	for _, gid := range sm.GroupIDs {
		_, _ = s.DB.Exec(`INSERT OR IGNORE INTO staff_groups (staff_id, group_id) VALUES (?, ?)`, sm.ID, gid)
	}
	if sm.GroupIDs == nil {
		sm.GroupIDs = []string{}
	}
	writeJSON(w, http.StatusCreated, sm)
}

func (s *Server) handleUpdateStaff(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	id := r.PathValue("id")
	var sm StaffMember
	if err := decodeJSON(r, &sm); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	sm.FirstName = cleanStr(sm.FirstName)
	sm.LastName = cleanStr(sm.LastName)
	if sm.FirstName == "" || sm.LastName == "" {
		writeError(w, http.StatusBadRequest, "Nome e cognome sono obbligatori")
		return
	}
	if sm.Category != "managerial" {
		sm.Category = "technical"
	}

	res, err := s.DB.Exec(`
		UPDATE staff_members
		SET category = ?, first_name = ?, last_name = ?, tax_code = ?, email = ?, phone = ?,
		    role_title = ?, qualification = ?, qualification_expires_at = ?, user_id = ?, notes = ?
		WHERE id = ? AND org_id = ?
	`, sm.Category, sm.FirstName, sm.LastName, strings.ToUpper(cleanStr(sm.TaxCode)),
		cleanStr(sm.Email), cleanStr(sm.Phone), cleanStr(sm.RoleTitle), cleanStr(sm.Qualification),
		cleanStr(sm.QualificationExpiresAt), cleanStr(sm.UserID), cleanStr(sm.Notes), id, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore aggiornamento staff")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Membro staff non trovato")
		return
	}

	_, _ = s.DB.Exec(`DELETE FROM staff_groups WHERE staff_id = ?`, id)
	for _, gid := range sm.GroupIDs {
		_, _ = s.DB.Exec(`INSERT OR IGNORE INTO staff_groups (staff_id, group_id) VALUES (?, ?)`, id, gid)
	}
	sm.ID = id
	if sm.GroupIDs == nil {
		sm.GroupIDs = []string{}
	}
	writeJSON(w, http.StatusOK, sm)
}

func (s *Server) handleDeleteStaff(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	id := r.PathValue("id")
	res, err := s.DB.Exec(`DELETE FROM staff_members WHERE id = ? AND org_id = ?`, id, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore eliminazione staff")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Membro staff non trovato")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type UserAccount struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	Name      string `json:"name"`
	Role      string `json:"role"`
	CreatedAt string `json:"created_at"`
}

type UserInvite struct {
	Token      string `json:"token"`
	Email      string `json:"email"`
	Name       string `json:"name"`
	Role       string `json:"role"`
	StaffID    string `json:"staff_id"`
	ExpiresAt  string `json:"expires_at"`
	AcceptedAt string `json:"accepted_at"`
	InviteURL  string `json:"invite_url"`
}

func validRole(role string) bool {
	return role == "admin" || role == "secretary" || role == "coach"
}

func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	users := []UserAccount{}
	rows, err := s.DB.Query(`
		SELECT id, email, name, role, created_at
		FROM users WHERE org_id = ? ORDER BY created_at ASC
	`, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore caricamento utenti")
		return
	}
	for rows.Next() {
		var u UserAccount
		if err := rows.Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.CreatedAt); err == nil {
			users = append(users, u)
		}
	}
	rows.Close()

	invites := []UserInvite{}
	iRows, err := s.DB.Query(`
		SELECT token, email, name, role, staff_id, expires_at, accepted_at
		FROM user_invites WHERE org_id = ? AND accepted_at = '' ORDER BY created_at DESC
	`, p.OrgID)
	if err == nil {
		for iRows.Next() {
			var inv UserInvite
			if err := iRows.Scan(&inv.Token, &inv.Email, &inv.Name, &inv.Role, &inv.StaffID, &inv.ExpiresAt, &inv.AcceptedAt); err == nil {
				inv.InviteURL = "/invite/" + inv.Token
				invites = append(invites, inv)
			}
		}
		iRows.Close()
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"users":   users,
		"invites": invites,
	})
}

func (s *Server) handleInviteUser(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var req struct {
		Email   string `json:"email"`
		Name    string `json:"name"`
		Role    string `json:"role"`
		StaffID string `json:"staff_id"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	req.Email = strings.ToLower(cleanStr(req.Email))
	req.Name = cleanStr(req.Name)
	if req.Email == "" || req.Name == "" {
		writeError(w, http.StatusBadRequest, "Nome e email sono obbligatori")
		return
	}
	if !validRole(req.Role) {
		writeError(w, http.StatusBadRequest, "Ruolo non valido (usa admin, secretary o coach)")
		return
	}

	var exists int
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM users WHERE email = ?`, req.Email).Scan(&exists)
	if exists > 0 {
		writeError(w, http.StatusConflict, "Esiste già un utente con questa email")
		return
	}

	tok, err := auth.NewToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore generazione token")
		return
	}
	now := time.Now().UTC()
	exp := now.Add(7 * 24 * time.Hour).Format(time.RFC3339)

	_, err = s.DB.Exec(`
		INSERT INTO user_invites (token, org_id, email, name, role, staff_id, expires_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, tok, p.OrgID, req.Email, req.Name, req.Role, cleanStr(req.StaffID), exp, now.Format(time.RFC3339))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore creazione invito")
		return
	}

	writeJSON(w, http.StatusCreated, UserInvite{
		Token:     tok,
		Email:     req.Email,
		Name:      req.Name,
		Role:      req.Role,
		StaffID:   cleanStr(req.StaffID),
		ExpiresAt: exp,
		InviteURL: "/invite/" + tok,
	})
}

func (s *Server) handleUpdateUserRole(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	uid := r.PathValue("id")
	var req struct {
		Role string `json:"role"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !validRole(req.Role) {
		writeError(w, http.StatusBadRequest, "Ruolo non valido")
		return
	}
	if uid == p.UserID && req.Role != "admin" {
		writeError(w, http.StatusBadRequest, "Non puoi rimuovere il ruolo admin dal tuo account")
		return
	}
	res, err := s.DB.Exec(`UPDATE users SET role = ? WHERE id = ? AND org_id = ?`, req.Role, uid, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore aggiornamento ruolo")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Utente non trovato")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	uid := r.PathValue("id")
	if uid == p.UserID {
		writeError(w, http.StatusBadRequest, "Non puoi eliminare il tuo account")
		return
	}
	_, _ = s.DB.Exec(`UPDATE staff_members SET user_id = '' WHERE org_id = ? AND user_id = ?`, p.OrgID, uid)
	res, err := s.DB.Exec(`DELETE FROM users WHERE id = ? AND org_id = ?`, uid, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore eliminazione utente")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Utente non trovato")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleRevokeInvite(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	tok := r.PathValue("token")
	res, err := s.DB.Exec(`DELETE FROM user_invites WHERE token = ? AND org_id = ?`, tok, p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore revoca invito")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "Invito non trovato")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handlePublicGetInvite(w http.ResponseWriter, r *http.Request) {
	tok := r.PathValue("token")
	var email, name, role, expStr, acceptedAt, orgName string
	err := s.DB.QueryRow(`
		SELECT i.email, i.name, i.role, i.expires_at, i.accepted_at, o.name
		FROM user_invites i
		JOIN organizations o ON o.id = i.org_id
		WHERE i.token = ?
	`, tok).Scan(&email, &name, &role, &expStr, &acceptedAt, &orgName)
	if err == sql.ErrNoRows || err != nil {
		writeError(w, http.StatusNotFound, "Invito non trovato")
		return
	}
	if acceptedAt != "" {
		writeError(w, http.StatusGone, "Invito già utilizzato")
		return
	}
	exp, err := time.Parse(time.RFC3339, expStr)
	if err != nil || time.Now().UTC().After(exp) {
		writeError(w, http.StatusGone, "Invito scaduto")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"email":    email,
		"name":     name,
		"role":     role,
		"org_name": orgName,
	})
}

func (s *Server) handlePublicAcceptInvite(w http.ResponseWriter, r *http.Request) {
	tok := r.PathValue("token")
	var req struct {
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(req.Password) < 6 {
		writeError(w, http.StatusBadRequest, "La password deve avere almeno 6 caratteri")
		return
	}

	var orgID, email, name, role, staffID, expStr, acceptedAt string
	err := s.DB.QueryRow(`
		SELECT org_id, email, name, role, staff_id, expires_at, accepted_at
		FROM user_invites WHERE token = ?
	`, tok).Scan(&orgID, &email, &name, &role, &staffID, &expStr, &acceptedAt)
	if err != nil {
		writeError(w, http.StatusNotFound, "Invito non trovato")
		return
	}
	if acceptedAt != "" {
		writeError(w, http.StatusGone, "Invito già utilizzato")
		return
	}
	if exp, err := time.Parse(time.RFC3339, expStr); err != nil || time.Now().UTC().After(exp) {
		writeError(w, http.StatusGone, "Invito scaduto")
		return
	}

	if cleanStr(req.Name) != "" {
		name = cleanStr(req.Name)
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore hash password")
		return
	}

	userID := newID()
	now := nowISO()
	tx, err := s.DB.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore transazione")
		return
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`
		INSERT INTO users (id, org_id, email, name, role, password_hash, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, userID, orgID, email, name, role, hash, now); err != nil {
		writeError(w, http.StatusConflict, "Impossibile creare l'utente (email già registrata)")
		return
	}
	if _, err := tx.Exec(`UPDATE user_invites SET accepted_at = ? WHERE token = ?`, now, tok); err != nil {
		writeError(w, http.StatusInternalServerError, "Errore aggiornamento invito")
		return
	}
	if staffID != "" {
		_, _ = tx.Exec(`UPDATE staff_members SET user_id = ? WHERE id = ? AND org_id = ?`, userID, staffID, orgID)
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "Errore salvataggio utente")
		return
	}

	sessionTok, sessionExp, err := auth.CreateSession(s.DB, userID, orgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Errore creazione sessione")
		return
	}
	auth.SetSessionCookie(w, r, sessionTok, sessionExp)

	writeJSON(w, http.StatusCreated, map[string]any{
		"user": auth.Principal{
			UserID: userID,
			OrgID:  orgID,
			Email:  email,
			Name:   name,
			Role:   role,
		},
	})
}
