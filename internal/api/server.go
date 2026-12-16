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

	"github.com/Rinascimento-Tech/miaasd/internal/auth"
	"github.com/Rinascimento-Tech/miaasd/internal/bridge"
	"github.com/Rinascimento-Tech/miaasd/internal/storage"
	"github.com/google/uuid"
)

type ctxKey string

const principalKey ctxKey = "principal"

// TenantQuota defines optional per-tenant resource limits enforced in Cloud mode.
// Zero values mean unlimited (default for self-hosted local installations).
type TenantQuota struct {
	StorageBytes  int64
	MonthlyEmails int
}

type Server struct {
	DB              *sql.DB
	DBPath          string
	Store           storage.Store
	Bridge          *bridge.Client
	AllowLocalRelay bool
	StripeAPIBase   string
	WhatsAppAPIBase string
	QuotaProvider   func() TenantQuota
	Now             func() time.Time
	storeMu         sync.Mutex
}

func (s *Server) now() time.Time {
	if s != nil && s.Now != nil {
		return s.Now()
	}
	return time.Now()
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
	mux.HandleFunc("GET /api/public/invite/{token}", s.handlePublicGetInvite)
	mux.HandleFunc("POST /api/public/invite/{token}", s.handlePublicAcceptInvite)
	mux.HandleFunc("GET /api/public/portal/{token}", s.handlePublicPortalOverview)
	mux.HandleFunc("POST /api/public/portal/{token}/rsvp", s.handlePublicPortalRSVP)
	mux.HandleFunc("POST /api/public/portal/{token}/checkout", s.handlePublicPortalCheckout)
	mux.HandleFunc("GET /api/public/pay/{token}", s.handlePublicGetPaymentLink)
	mux.HandleFunc("POST /api/public/pay/{token}/checkout", s.handlePublicPaymentLinkCheckout)
	mux.HandleFunc("GET /api/public/ical/org/{token}", s.handlePublicOrgICal)
	mux.HandleFunc("GET /api/public/ical/portal/{token}", s.handlePublicPortalICal)
	mux.HandleFunc("POST /api/webhooks/stripe/{org_id}", s.handleClubStripeWebhook)

	// Protected routes
	mux.Handle("GET /api/me", s.requireAuth(s.handleMe))
	mux.Handle("GET /api/dashboard", s.requireAuth(s.handleDashboard))
	mux.Handle("GET /api/onboarding", s.requireAuth(s.handleGetOnboarding))
	mux.Handle("PUT /api/onboarding", s.requireRole(s.handleUpdateOnboarding, "admin", "secretary"))

	// Club & Seasons (admin for mutations & backup)
	mux.Handle("GET /api/club", s.requireAuth(s.handleGetClub))
	mux.Handle("PUT /api/club", s.requireRole(s.handleUpdateClub, "admin"))
	mux.Handle("GET /api/club/backup", s.requireRole(s.handleDownloadBackup, "admin"))
	mux.Handle("GET /api/seasons", s.requireAuth(s.handleListSeasons))
	mux.Handle("POST /api/seasons", s.requireRole(s.handleCreateSeason, "admin"))
	mux.Handle("POST /api/seasons/{id}/activate", s.requireRole(s.handleActivateSeason, "admin"))

	// Athletes, Medical Certificates, Import/Export & Groups
	mux.Handle("GET /api/athletes", s.requireAuth(s.handleListAthletes))
	mux.Handle("POST /api/athletes", s.requireRole(s.handleCreateAthlete, "admin", "secretary"))
	mux.Handle("PUT /api/athletes/{id}", s.requireRole(s.handleUpdateAthlete, "admin", "secretary"))
	mux.Handle("DELETE /api/athletes/{id}", s.requireRole(s.handleDeleteAthlete, "admin", "secretary"))
	mux.Handle("POST /api/athletes/{id}/medical", s.requireRole(s.handleAddMedicalCert, "admin", "secretary"))
	mux.Handle("GET /api/athletes/import/presets", s.requireRole(s.handleListImportPresets, "admin", "secretary"))
	mux.Handle("POST /api/athletes/import/preview", s.requireRole(s.handleImportPreview, "admin", "secretary"))
	mux.Handle("POST /api/athletes/import/commit", s.requireRole(s.handleImportCommit, "admin", "secretary"))
	mux.Handle("GET /api/import/presets", s.requireRole(s.handleListImportPresets, "admin", "secretary"))
	mux.Handle("POST /api/import/preview", s.requireRole(s.handleImportPreview, "admin", "secretary"))
	mux.Handle("POST /api/import/commit", s.requireRole(s.handleImportCommit, "admin", "secretary"))
	mux.Handle("GET /api/athletes/export", s.requireRole(s.handleExportAthletes, "admin", "secretary"))

	mux.Handle("GET /api/groups", s.requireAuth(s.handleListGroups))
	mux.Handle("POST /api/groups", s.requireRole(s.handleCreateGroup, "admin", "secretary"))
	mux.Handle("DELETE /api/groups/{id}", s.requireRole(s.handleDeleteGroup, "admin", "secretary"))
	mux.Handle("POST /api/groups/{id}/members", s.requireRole(s.handleSetGroupMembers, "admin", "secretary"))

	// Staff & Users (RBAC)
	mux.Handle("GET /api/staff", s.requireRole(s.handleListStaff, "admin", "secretary"))
	mux.Handle("POST /api/staff", s.requireRole(s.handleCreateStaff, "admin"))
	mux.Handle("PUT /api/staff/{id}", s.requireRole(s.handleUpdateStaff, "admin"))
	mux.Handle("DELETE /api/staff/{id}", s.requireRole(s.handleDeleteStaff, "admin"))
	mux.Handle("GET /api/users", s.requireRole(s.handleListUsers, "admin"))
	mux.Handle("POST /api/users/invite", s.requireRole(s.handleInviteUser, "admin"))
	mux.Handle("PUT /api/users/{id}/role", s.requireRole(s.handleUpdateUserRole, "admin"))
	mux.Handle("DELETE /api/users/{id}", s.requireRole(s.handleDeleteUser, "admin"))
	mux.Handle("DELETE /api/users/invites/{token}", s.requireRole(s.handleRevokeInvite, "admin"))

	// Finance: Orders, Payments, Receipts, Fee Templates, Packages, Discounts, Accounting & Fiscal Reports
	mux.Handle("GET /api/orders", s.requireRole(s.handleListOrders, "admin", "secretary"))
	mux.Handle("POST /api/orders", s.requireRole(s.handleCreateOrder, "admin", "secretary"))
	mux.Handle("DELETE /api/orders/{id}", s.requireRole(s.handleDeleteOrder, "admin", "secretary"))
	mux.Handle("POST /api/orders/{id}/payments", s.requireRole(s.handleRecordPayment, "admin", "secretary"))
	mux.Handle("POST /api/orders/{id}/payment-link", s.requireRole(s.handleCreateOrderPaymentLink, "admin", "secretary"))
	mux.Handle("GET /api/receipts/{id}", s.requireRole(s.handleGetReceipt, "admin", "secretary"))
	mux.Handle("GET /api/payments/stripe/settings", s.requireRole(s.handleGetStripeSettings, "admin"))
	mux.Handle("PUT /api/payments/stripe/settings", s.requireRole(s.handleUpdateStripeSettings, "admin"))
	mux.Handle("POST /api/payments/stripe/test", s.requireRole(s.handleTestStripeConnection, "admin"))
	mux.Handle("GET /api/finance/receipt-settings", s.requireRole(s.handleGetReceiptSettings, "admin", "secretary"))
	mux.Handle("PUT /api/finance/receipt-settings", s.requireRole(s.handleUpdateReceiptSettings, "admin"))
	mux.Handle("GET /api/finance/730", s.requireRole(s.handleList730Summary, "admin", "secretary"))
	mux.Handle("GET /api/finance/730/{athlete_id}", s.requireRole(s.handleGet730Certificate, "admin", "secretary"))
	mux.Handle("GET /api/finance/reports", s.requireRole(s.handleFiscalReports, "admin", "secretary"))

	mux.Handle("GET /api/fee-templates", s.requireRole(s.handleListFeeTemplates, "admin", "secretary"))
	mux.Handle("POST /api/fee-templates", s.requireRole(s.handleCreateFeeTemplate, "admin", "secretary"))
	mux.Handle("DELETE /api/fee-templates/{id}", s.requireRole(s.handleDeleteFeeTemplate, "admin", "secretary"))
	mux.Handle("POST /api/fee-templates/{id}/assign", s.requireRole(s.handleAssignFeeTemplate, "admin", "secretary"))

	mux.Handle("GET /api/packages", s.requireRole(s.handleListPackages, "admin", "secretary"))
	mux.Handle("POST /api/packages", s.requireRole(s.handleCreatePackage, "admin", "secretary"))
	mux.Handle("DELETE /api/packages/{id}", s.requireRole(s.handleDeletePackage, "admin", "secretary"))
	mux.Handle("GET /api/athlete-packages", s.requireRole(s.handleListAthletePackages, "admin", "secretary"))
	mux.Handle("POST /api/athlete-packages", s.requireRole(s.handleAssignAthletePackage, "admin", "secretary"))
	mux.Handle("POST /api/athlete-packages/{id}/consume", s.requireRole(s.handleConsumePackageEntry, "admin", "secretary", "coach"))
	mux.Handle("GET /api/athlete-packages/{id}/ledger", s.requireRole(s.handleListPackageCreditLedger, "admin", "secretary", "coach"))

	mux.Handle("GET /api/discounts", s.requireRole(s.handleListDiscounts, "admin", "secretary"))
	mux.Handle("POST /api/discounts", s.requireRole(s.handleCreateDiscount, "admin", "secretary"))
	mux.Handle("DELETE /api/discounts/{id}", s.requireRole(s.handleDeleteDiscount, "admin", "secretary"))

	mux.Handle("GET /api/wallets", s.requireRole(s.handleListWallets, "admin", "secretary"))
	mux.Handle("POST /api/wallets", s.requireRole(s.handleCreateWallet, "admin", "secretary"))
	mux.Handle("DELETE /api/wallets/{id}", s.requireRole(s.handleDeleteWallet, "admin"))
	mux.Handle("GET /api/partners", s.requireRole(s.handleListPartners, "admin", "secretary"))
	mux.Handle("POST /api/partners", s.requireRole(s.handleCreatePartner, "admin", "secretary"))
	mux.Handle("DELETE /api/partners/{id}", s.requireRole(s.handleDeletePartner, "admin", "secretary"))
	mux.Handle("GET /api/ledger", s.requireRole(s.handleListLedger, "admin", "secretary"))
	mux.Handle("POST /api/ledger", s.requireRole(s.handleCreateLedgerEntry, "admin", "secretary"))
	mux.Handle("DELETE /api/ledger/{id}", s.requireRole(s.handleDeleteLedgerEntry, "admin", "secretary"))

	// Calendar, Venues, Attendance Analytics & QR Check-in (#13, #14)
	mux.Handle("GET /api/events", s.requireAuth(s.handleListEvents))
	mux.Handle("POST /api/events", s.requireAuth(s.handleCreateEvent))
	mux.Handle("PUT /api/events/{id}", s.requireAuth(s.handleUpdateEvent))
	mux.Handle("DELETE /api/events/{id}", s.requireAuth(s.handleDeleteEvent))
	mux.Handle("GET /api/events/{id}/attendance", s.requireAuth(s.handleGetAttendance))
	mux.Handle("PUT /api/events/{id}/attendance", s.requireAuth(s.handleSaveAttendance))
	mux.Handle("GET /api/calendar/ical-links", s.requireAuth(s.handleGetICalLinks))
	mux.Handle("POST /api/calendar/ical-token/rotate", s.requireRole(s.handleRotateICalToken, "admin"))
	mux.Handle("GET /api/venues", s.requireAuth(s.handleListVenues))
	mux.Handle("POST /api/venues", s.requireRole(s.handleCreateVenue, "admin", "secretary"))
	mux.Handle("DELETE /api/venues/{id}", s.requireRole(s.handleDeleteVenue, "admin", "secretary"))
	mux.Handle("GET /api/attendance/analytics", s.requireAuth(s.handleAttendanceAnalytics))
	mux.Handle("GET /api/athletes/{id}/qr", s.requireAuth(s.handleGetAthleteQR))
	mux.Handle("POST /api/checkin/scan", s.requireAuth(s.handleQRCheckinScan))

	// Enrollment Forms & Approval Queue
	mux.Handle("GET /api/enroll-forms", s.requireRole(s.handleListEnrollForms, "admin", "secretary"))
	mux.Handle("POST /api/enroll-forms", s.requireRole(s.handleCreateEnrollForm, "admin", "secretary"))
	mux.Handle("DELETE /api/enroll-forms/{id}", s.requireRole(s.handleDeleteEnrollForm, "admin", "secretary"))
	mux.Handle("GET /api/enroll-submissions", s.requireRole(s.handleListEnrollSubmissions, "admin", "secretary"))
	mux.Handle("POST /api/enroll-submissions/{id}/approve", s.requireRole(s.handleApproveEnrollSubmission, "admin", "secretary"))
	mux.Handle("POST /api/enroll-submissions/{id}/reject", s.requireRole(s.handleRejectEnrollSubmission, "admin", "secretary"))

	// File Attachments
	mux.Handle("GET /api/attachments", s.requireAuth(s.handleListAttachments))
	mux.Handle("POST /api/attachments", s.requireRole(s.handleUploadAttachment, "admin", "secretary"))
	mux.Handle("GET /api/attachments/{id}", s.requireAuth(s.handleGetAttachment))
	mux.Handle("DELETE /api/attachments/{id}", s.requireRole(s.handleDeleteAttachment, "admin", "secretary"))

	// Automated Email Notifications & Reminders (#8) & Bridge Tunnel (#2)
	mux.Handle("GET /api/notifications/settings", s.requireRole(s.handleGetNotificationSettings, "admin"))
	mux.Handle("PUT /api/notifications/settings", s.requireRole(s.handleUpdateNotificationSettings, "admin"))
	mux.Handle("GET /api/notifications/logs", s.requireRole(s.handleListNotificationLogs, "admin", "secretary"))
	mux.Handle("POST /api/notifications/test", s.requireRole(s.handleTestNotification, "admin"))
	mux.Handle("POST /api/notifications/run-now", s.requireRole(s.handleRunNotificationsNow, "admin"))
	mux.Handle("GET /api/notifications/whatsapp/templates", s.requireAuth(s.handleGetWhatsAppTemplates))
	mux.Handle("POST /api/notifications/whatsapp/test", s.requireRole(s.handleTestWhatsAppNotification, "admin"))
	mux.Handle("GET /api/bridge/settings", s.requireRole(s.handleGetBridgeSettings, "admin"))
	mux.Handle("PUT /api/bridge/settings", s.requireRole(s.handleUpdateBridgeSettings, "admin"))
	mux.Handle("POST /api/bridge/start-trial", s.requireRole(s.handleStartBridgeTrial, "admin"))

	// Document Templates (#12), Custom Fields & Renewal/Archive (#19), Membership Cards (#20)
	mux.Handle("GET /api/doc-templates", s.requireRole(s.handleListDocTemplates, "admin", "secretary"))
	mux.Handle("POST /api/doc-templates", s.requireRole(s.handleCreateDocTemplate, "admin", "secretary"))
	mux.Handle("DELETE /api/doc-templates/{id}", s.requireRole(s.handleDeleteDocTemplate, "admin", "secretary"))
	mux.Handle("POST /api/doc-templates/render", s.requireRole(s.handleRenderDocTemplate, "admin", "secretary"))

	mux.Handle("GET /api/custom-fields", s.requireAuth(s.handleListCustomFields))
	mux.Handle("POST /api/custom-fields", s.requireRole(s.handleCreateCustomField, "admin"))
	mux.Handle("DELETE /api/custom-fields/{id}", s.requireRole(s.handleDeleteCustomField, "admin"))
	mux.Handle("PUT /api/athletes/{id}/profile", s.requireRole(s.handleUpdateAthleteProfile, "admin", "secretary", "coach"))
	mux.Handle("POST /api/seasons/renew", s.requireRole(s.handleRenewSeason, "admin"))
	mux.Handle("GET /api/archive/athletes", s.requireRole(s.handleArchiveAthletes, "admin", "secretary"))
	mux.Handle("GET /api/archive/technical", s.requireRole(s.handleArchiveStaff("technical"), "admin", "secretary"))
	mux.Handle("GET /api/archive/managerial", s.requireRole(s.handleArchiveStaff("managerial"), "admin", "secretary"))

	mux.Handle("GET /api/membership-cards", s.requireAuth(s.handleListMembershipCards))
	mux.Handle("POST /api/membership-cards", s.requireRole(s.handleCreateMembershipCard, "admin", "secretary"))
	mux.Handle("DELETE /api/membership-cards/{id}", s.requireRole(s.handleDeleteMembershipCard, "admin", "secretary"))
	mux.Handle("GET /api/membership-cards/export", s.requireRole(s.handleExportMembershipCards, "admin", "secretary"))

	// Portal, Bacheca (#15), Governance (#16) & Staff Compensations (#17)
	mux.Handle("GET /api/announcements", s.requireAuth(s.handleListAnnouncements))
	mux.Handle("POST /api/announcements", s.requireRole(s.handleCreateAnnouncement, "admin", "secretary", "coach"))
	mux.Handle("DELETE /api/announcements/{id}", s.requireRole(s.handleDeleteAnnouncement, "admin", "secretary"))
	mux.Handle("POST /api/portal/magic-link", s.requireRole(s.handleCreatePortalMagicLink, "admin", "secretary"))

	mux.Handle("GET /api/governance/libro-soci", s.requireRole(s.handleListLibroSoci, "admin", "secretary"))
	mux.Handle("POST /api/governance/libro-soci", s.requireRole(s.handleCreateLibroSoci, "admin", "secretary"))
	mux.Handle("POST /api/governance/libro-soci/bulk-resign", s.requireRole(s.handleBulkResignLibroSoci, "admin"))
	mux.Handle("GET /api/governance/libro-soci/export", s.requireRole(s.handleExportLibroSoci, "admin", "secretary"))
	mux.Handle("GET /api/governance/volunteers", s.requireRole(s.handleListVolunteers, "admin", "secretary"))
	mux.Handle("POST /api/governance/volunteers", s.requireRole(s.handleCreateVolunteer, "admin", "secretary"))
	mux.Handle("DELETE /api/governance/volunteers/{id}", s.requireRole(s.handleDeleteVolunteer, "admin"))
	mux.Handle("GET /api/governance/assemblies", s.requireRole(s.handleListAssemblies, "admin", "secretary"))
	mux.Handle("POST /api/governance/assemblies", s.requireRole(s.handleCreateAssembly, "admin"))

	mux.Handle("GET /api/compensations", s.requireRole(s.handleListCompensations, "admin", "secretary"))
	mux.Handle("POST /api/compensations", s.requireRole(s.handleCreateCompensation, "admin"))
	mux.Handle("POST /api/compensations/{id}/toggle-signed", s.requireRole(s.handleToggleCompensationSigned, "admin"))
	mux.Handle("DELETE /api/compensations/{id}", s.requireRole(s.handleDeleteCompensation, "admin"))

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

func (s *Server) requireRole(next http.HandlerFunc, roles ...string) http.Handler {
	allowed := map[string]bool{}
	for _, r := range roles {
		allowed[r] = true
	}
	return s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		p := principalFrom(r)
		if p == nil || !allowed[p.Role] {
			writeError(w, http.StatusForbidden, "Permessi insufficienti per questa operazione")
			return
		}
		next(w, r)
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
