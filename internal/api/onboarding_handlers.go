package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type OnboardingStep struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Description  string `json:"description"`
	Completed    bool   `json:"completed"`
	TargetTab    string `json:"target_tab"`
	TargetSubtab string `json:"target_subtab,omitempty"`
	ActionLabel  string `json:"action_label"`
	Metric       string `json:"metric,omitempty"`
}

type OnboardingStatus struct {
	Dismissed       bool             `json:"dismissed"`
	CompletedCount  int              `json:"completed_count"`
	TotalCount      int              `json:"total_count"`
	ProgressPercent int              `json:"progress_percent"`
	AllCompleted    bool             `json:"all_completed"`
	CompletedAt     string           `json:"completed_at,omitempty"`
	Steps           []OnboardingStep `json:"steps"`
}

func (s *Server) computeOnboardingStatus(orgID string) (OnboardingStatus, error) {
	var taxCode, vatNumber, city, address, completedAt string
	var dismissedInt int
	err := s.DB.QueryRow(`
		SELECT tax_code, vat_number, city, address, onboarding_dismissed, onboarding_completed_at
		FROM organizations WHERE id = ?
	`, orgID).Scan(&taxCode, &vatNumber, &city, &address, &dismissedInt, &completedAt)
	if err != nil {
		return OnboardingStatus{}, err
	}

	seasonID, _ := s.activeSeasonID(orgID)

	var groupsCount, athletesCount, feeTemplatesCount, ordersCount, enrollFormsCount, eventsCount int
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM groups WHERE org_id = ? AND season_id = ?`, orgID, seasonID).Scan(&groupsCount)
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM athletes WHERE org_id = ? AND status = 'active'`, orgID).Scan(&athletesCount)
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM fee_templates WHERE org_id = ?`, orgID).Scan(&feeTemplatesCount)
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM orders WHERE org_id = ?`, orgID).Scan(&ordersCount)
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM enrollment_forms WHERE org_id = ?`, orgID).Scan(&enrollFormsCount)
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM events WHERE org_id = ?`, orgID).Scan(&eventsCount)

	var notifEnabled, waEnabled, stripeEnabled int
	_ = s.DB.QueryRow(`SELECT COALESCE(enabled, 0), COALESCE(whatsapp_enabled, 0) FROM notification_settings WHERE org_id = ?`, orgID).Scan(&notifEnabled, &waEnabled)
	_ = s.DB.QueryRow(`SELECT COALESCE(enabled, 0) FROM club_payment_settings WHERE org_id = ?`, orgID).Scan(&stripeEnabled)

	profileDone := strings.TrimSpace(taxCode) != "" || strings.TrimSpace(vatNumber) != "" || strings.TrimSpace(city) != "" || strings.TrimSpace(address) != ""
	groupsDone := groupsCount > 0
	athletesDone := athletesCount > 0
	feesDone := feeTemplatesCount > 0 || ordersCount > 0
	enrollDone := enrollFormsCount > 0
	automationDone := notifEnabled == 1 || waEnabled == 1 || stripeEnabled == 1 || eventsCount > 0

	var groupsMetric, athletesMetric, feesMetric, enrollMetric, autoMetric string
	if groupsDone {
		if groupsCount == 1 {
			groupsMetric = "1 gruppo"
		} else {
			groupsMetric = fmt.Sprintf("%d gruppi", groupsCount)
		}
	}
	if athletesDone {
		if athletesCount == 1 {
			athletesMetric = "1 atleta"
		} else {
			athletesMetric = fmt.Sprintf("%d atleti", athletesCount)
		}
	}
	if feesDone {
		if feeTemplatesCount > 0 {
			feesMetric = fmt.Sprintf("%d tariffe", feeTemplatesCount)
		} else {
			feesMetric = fmt.Sprintf("%d quote", ordersCount)
		}
	}
	if enrollDone {
		if enrollFormsCount == 1 {
			enrollMetric = "1 modulo"
		} else {
			enrollMetric = fmt.Sprintf("%d moduli", enrollFormsCount)
		}
	}
	if automationDone {
		var parts []string
		if notifEnabled == 1 {
			parts = append(parts, "Email")
		}
		if waEnabled == 1 {
			parts = append(parts, "WhatsApp")
		}
		if stripeEnabled == 1 {
			parts = append(parts, "Stripe")
		}
		if len(parts) == 0 && eventsCount > 0 {
			parts = append(parts, "Calendario")
		}
		autoMetric = strings.Join(parts, " · ")
	}

	steps := []OnboardingStep{
		{
			ID:           "club_profile",
			Title:        "Completa i dati della società",
			Description:  "Inserisci codice fiscale, sede ed email della segreteria per ricevute e certificazioni 730.",
			Completed:    profileDone,
			TargetTab:    "club",
			TargetSubtab: "fiscal",
			ActionLabel:  "Configura club",
			Metric:       func() string { if profileDone { return "Profilo pronto" }; return "" }(),
		},
		{
			ID:          "groups",
			Title:       "Crea i gruppi o le squadre",
			Description: "Organizza la stagione attiva in gruppi (es. Under 14, Prima Squadra, Corsi) per assegnare quote e allenamenti.",
			Completed:   groupsDone,
			TargetTab:   "groups",
			ActionLabel: "Crea gruppo",
			Metric:      groupsMetric,
		},
		{
			ID:          "athletes",
			Title:       "Importa o aggiungi gli atleti",
			Description: "Inserisci i tesserati o importa in 1 click da Golee, Excel o CSV con anteprima automatica.",
			Completed:   athletesDone,
			TargetTab:   "athletes",
			ActionLabel: "Aggiungi o importa",
			Metric:      athletesMetric,
		},
		{
			ID:          "fees",
			Title:       "Imposta una quota o tariffa",
			Description: "Crea un listino di gruppo o una quota stagionale per generare rate e ricevute fiscali.",
			Completed:   feesDone,
			TargetTab:   "finance",
			ActionLabel: "Configura quote",
			Metric:      feesMetric,
		},
		{
			ID:          "enroll_form",
			Title:       "Pubblica un modulo di iscrizione online",
			Description: "Condividi il link pubblico su WhatsApp o sul sito: le famiglie si iscrivono e firmano in autonomia.",
			Completed:   enrollDone,
			TargetTab:   "enroll",
			ActionLabel: "Crea modulo",
			Metric:      enrollMetric,
		},
		{
			ID:           "automation",
			Title:        "Attiva promemoria o pagamenti online",
			Description:  "Collega email/WhatsApp per scadenze automatiche, attiva Stripe per incassare online o aggiungi il primo allenamento.",
			Completed:    automationDone,
			TargetTab:    "club",
			TargetSubtab: "notifications",
			ActionLabel:  "Configura automazioni",
			Metric:       autoMetric,
		},
	}

	completedCount := 0
	for _, st := range steps {
		if st.Completed {
			completedCount++
		}
	}
	totalCount := len(steps)
	progress := 0
	if totalCount > 0 {
		progress = (completedCount * 100) / totalCount
	}
	allCompleted := completedCount == totalCount
	if allCompleted && completedAt == "" {
		completedAt = s.now().UTC().Format(time.RFC3339)
		_, _ = s.DB.Exec(`UPDATE organizations SET onboarding_completed_at = ? WHERE id = ?`, completedAt, orgID)
	}

	return OnboardingStatus{
		Dismissed:       dismissedInt == 1,
		CompletedCount:  completedCount,
		TotalCount:      totalCount,
		ProgressPercent: progress,
		AllCompleted:    allCompleted,
		CompletedAt:     completedAt,
		Steps:           steps,
	}, nil
}

func (s *Server) handleGetOnboarding(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	st, err := s.computeOnboardingStatus(p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Impossibile caricare lo stato di configurazione")
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleUpdateOnboarding(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r)
	var req struct {
		Dismissed bool `json:"dismissed"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Richiesta non valida")
		return
	}
	val := 0
	if req.Dismissed {
		val = 1
	}
	if _, err := s.DB.Exec(`UPDATE organizations SET onboarding_dismissed = ? WHERE id = ?`, val, p.OrgID); err != nil {
		writeError(w, http.StatusInternalServerError, "Impossibile aggiornare la checklist")
		return
	}
	st, err := s.computeOnboardingStatus(p.OrgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Impossibile caricare lo stato di configurazione")
		return
	}
	writeJSON(w, http.StatusOK, st)
}
