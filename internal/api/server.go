package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/baldarn/miaasd/internal/auth"
	"github.com/baldarn/miaasd/internal/storage"
	"github.com/google/uuid"
)

type ctxKey string

const principalKey ctxKey = "principal"

type Server struct {
	DB      *sql.DB
	DBPath  string
	Store   storage.Store
	storeMu sync.Mutex
}

func NewServer(db *sql.DB, dbPath string, stores ...storage.Store) *Server {
	var st storage.Store
	if len(stores) > 0 {
		st = stores[0]
	}
	return &Server{DB: db, DBPath: dbPath, Store: st}
}

func (s *Server) Routes(spaHandler http.Handler) http.Handler {
	mux := http.NewServeMux()

	// Public & Auth routes
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/status", s.handleStatus)
	mux.HandleFunc("POST /api/setup", s.handleSetup)
	mux.HandleFunc("POST /api/login", s.handleLogin)
	mux.HandleFunc("POST /api/logout", s.handleLogout)
	mux.HandleFunc("GET /api/public/enroll/{slug}", s.handlePublicGetEnrollForm)
	mux.HandleFunc("POST /api/public/enroll/{slug}", s.handlePublicSubmitEnrollForm)

	// Protected routes
	mux.Handle("GET /api/me", s.requireAuth(s.handleMe))
	mux.Handle("GET /api/dashboard", s.requireAuth(s.handleDashboard))

	// Club & Seasons
	mux.Handle("GET /api/club", s.requireAuth(s.handleGetClub))
	mux.Handle("PUT /api/club", s.requireAuth(s.handleUpdateClub))
	mux.Handle("GET /api/club/backup", s.requireAuth(s.handleDownloadBackup))
	mux.Handle("GET /api/seasons", s.requireAuth(s.handleListSeasons))
	mux.Handle("POST /api/seasons", s.requireAuth(s.handleCreateSeason))
	mux.Handle("POST /api/seasons/{id}/activate", s.requireAuth(s.handleActivateSeason))

	// Athletes, Medical Certificates & Groups
	mux.Handle("GET /api/athletes", s.requireAuth(s.handleListAthletes))
	mux.Handle("POST /api/athletes", s.requireAuth(s.handleCreateAthlete))
	mux.Handle("PUT /api/athletes/{id}", s.requireAuth(s.handleUpdateAthlete))
	mux.Handle("DELETE /api/athletes/{id}", s.requireAuth(s.handleDeleteAthlete))
	mux.Handle("POST /api/athletes/{id}/medical", s.requireAuth(s.handleAddMedicalCert))

	mux.Handle("GET /api/groups", s.requireAuth(s.handleListGroups))
	mux.Handle("POST /api/groups", s.requireAuth(s.handleCreateGroup))
	mux.Handle("DELETE /api/groups/{id}", s.requireAuth(s.handleDeleteGroup))
	mux.Handle("POST /api/groups/{id}/members", s.requireAuth(s.handleSetGroupMembers))

	// Finance: Orders, Payments & Receipts
	mux.Handle("GET /api/orders", s.requireAuth(s.handleListOrders))
	mux.Handle("POST /api/orders", s.requireAuth(s.handleCreateOrder))
	mux.Handle("DELETE /api/orders/{id}", s.requireAuth(s.handleDeleteOrder))
	mux.Handle("POST /api/orders/{id}/payments", s.requireAuth(s.handleRecordPayment))
	mux.Handle("GET /api/receipts/{id}", s.requireAuth(s.handleGetReceipt))

	// Calendar & Attendance
	mux.Handle("GET /api/events", s.requireAuth(s.handleListEvents))
	mux.Handle("POST /api/events", s.requireAuth(s.handleCreateEvent))
	mux.Handle("DELETE /api/events/{id}", s.requireAuth(s.handleDeleteEvent))
	mux.Handle("GET /api/events/{id}/attendance", s.requireAuth(s.handleGetAttendance))
	mux.Handle("PUT /api/events/{id}/attendance", s.requireAuth(s.handleSaveAttendance))

	// Enrollment Forms
	mux.Handle("GET /api/enroll-forms", s.requireAuth(s.handleListEnrollForms))
	mux.Handle("POST /api/enroll-forms", s.requireAuth(s.handleCreateEnrollForm))
	mux.Handle("DELETE /api/enroll-forms/{id}", s.requireAuth(s.handleDeleteEnrollForm))

	// File Attachments
	mux.Handle("GET /api/attachments", s.requireAuth(s.handleListAttachments))
	mux.Handle("POST /api/attachments", s.requireAuth(s.handleUploadAttachment))
	mux.Handle("GET /api/attachments/{id}", s.requireAuth(s.handleGetAttachment))
	mux.Handle("DELETE /api/attachments/{id}", s.requireAuth(s.handleDeleteAttachment))

	// Embedded SPA fallback
	if spaHandler != nil {
		mux.Handle("/", spaHandler)
	}

	return mux
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) requireAuth(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(auth.SessionCookieName)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "Autenticazione richiesta")
			return
		}
		p, err := auth.LookupSession(s.DB, cookie.Value)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "Sessione scaduta o non valida")
			return
		}
		ctx := context.WithValue(r.Context(), principalKey, p)
		next(w, r.WithContext(ctx))
	})
}

func principalFrom(r *http.Request) *auth.Principal {
	p, _ := r.Context().Value(principalKey).(*auth.Principal)
	return p
}

func (s *Server) activeSeasonID(orgID string) (string, error) {
	var id string
	err := s.DB.QueryRow(`SELECT id FROM seasons WHERE org_id = ? AND is_active = 1 LIMIT 1`, orgID).Scan(&id)
	if err == nil {
		return id, nil
	}
	err = s.DB.QueryRow(`SELECT id FROM seasons WHERE org_id = ? ORDER BY created_at DESC LIMIT 1`, orgID).Scan(&id)
	return id, err
}

func newID() string {
	return uuid.NewString()
}

func nowISO() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 2<<20))
	if err := dec.Decode(dst); err != nil {
		return errors.New("payload JSON non valido")
	}
	return nil
}

func cleanStr(s string) string {
	return strings.TrimSpace(s)
}
