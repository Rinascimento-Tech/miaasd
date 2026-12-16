package api_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Rinascimento-Tech/miaasd/internal/api"
	"github.com/Rinascimento-Tech/miaasd/internal/db"
)

func TestOnboardingChecklistAutoProgressAndDismiss(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	srv := api.NewServer(conn, ":memory:")
	h := srv.Routes(nil)

	setupRec := doJSON(t, h, http.MethodPost, "/api/setup", map[string]any{
		"club_name":   "ASD Test Onboarding",
		"admin_name":  "Admin",
		"email":       "admin@asdtest.it",
		"password":    "SecretPass123!",
		"season_name": "2026/2027",
	}, nil)
	if setupRec.Code != http.StatusCreated {
		t.Fatalf("setup = %d: %s", setupRec.Code, setupRec.Body.String())
	}
	cookies := setupRec.Result().Cookies()

	getOnboarding := func() api.OnboardingStatus {
		rec := doJSON(t, h, http.MethodGet, "/api/onboarding", nil, cookies)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /api/onboarding = %d: %s", rec.Code, rec.Body.String())
		}
		var st api.OnboardingStatus
		if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
			t.Fatalf("decode onboarding: %v", err)
		}
		return st
	}

	mustJSON := func(method, path string, payload map[string]any) {
		rec := doJSON(t, h, method, path, payload, cookies)
		if rec.Code < 200 || rec.Code >= 300 {
			t.Fatalf("%s %s = %d: %s", method, path, rec.Code, rec.Body.String())
		}
	}

	// 0. Fresh org starts with 0/6 completed
	st := getOnboarding()
	if st.TotalCount != 6 || st.CompletedCount != 0 || st.ProgressPercent != 0 || st.AllCompleted || st.Dismissed {
		t.Fatalf("unexpected initial onboarding state: %+v", st)
	}

	// 1. Update club profile
	mustJSON(http.MethodPut, "/api/club", map[string]any{
		"name":     "ASD Test Onboarding",
		"tax_code": "94012345678",
		"email":    "segreteria@asdtest.it",
		"city":     "Firenze",
	})
	st = getOnboarding()
	if st.CompletedCount != 1 {
		t.Fatalf("expected 1 completed after club profile, got %d", st.CompletedCount)
	}

	// 2. Create a group
	mustJSON(http.MethodPost, "/api/groups", map[string]any{
		"name":  "Under 14",
		"sport": "Pallavolo",
	})
	st = getOnboarding()
	if st.CompletedCount != 2 {
		t.Fatalf("expected 2 completed after group, got %d", st.CompletedCount)
	}

	// 3. Create an athlete
	mustJSON(http.MethodPost, "/api/athletes", map[string]any{
		"first_name": "Giulia",
		"last_name":  "Bianchi",
	})
	st = getOnboarding()
	if st.CompletedCount != 3 {
		t.Fatalf("expected 3 completed after athlete, got %d", st.CompletedCount)
	}

	// 4. Create a fee template
	mustJSON(http.MethodPost, "/api/fee-templates", map[string]any{
		"name": "Quota Annuale",
		"installments": []map[string]any{
			{"title": "Rata unica", "amount_cents": 25000, "due_date": "2026-10-15"},
		},
	})
	st = getOnboarding()
	if st.CompletedCount != 4 {
		t.Fatalf("expected 4 completed after fee template, got %d", st.CompletedCount)
	}

	// 5. Create an online enrollment form
	mustJSON(http.MethodPost, "/api/enroll-forms", map[string]any{
		"title": "Iscrizione 2026/27",
		"slug":  "iscrizione-2026",
	})
	st = getOnboarding()
	if st.CompletedCount != 5 {
		t.Fatalf("expected 5 completed after enroll form, got %d", st.CompletedCount)
	}

	// 6. Create an event (automation/calendar milestone) -> 6/6 completed
	mustJSON(http.MethodPost, "/api/events", map[string]any{
		"title":     "Allenamento Under 14",
		"starts_at": "2026-12-20T18:00:00Z",
		"ends_at":   "2026-12-20T19:30:00Z",
	})
	st = getOnboarding()
	if st.CompletedCount != 6 || st.ProgressPercent != 100 || !st.AllCompleted || st.CompletedAt == "" {
		t.Fatalf("expected 6/6 all_completed with completed_at, got %+v", st)
	}

	// 7. Dismiss & reopen checklist persists in SQLite
	mustJSON(http.MethodPut, "/api/onboarding", map[string]any{"dismissed": true})
	st = getOnboarding()
	if !st.Dismissed {
		t.Fatalf("expected dismissed=true")
	}
	mustJSON(http.MethodPut, "/api/onboarding", map[string]any{"dismissed": false})
	st = getOnboarding()
	if st.Dismissed {
		t.Fatalf("expected dismissed=false after reopen")
	}
}
