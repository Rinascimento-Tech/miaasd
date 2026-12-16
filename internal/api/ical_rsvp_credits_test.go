package api_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Rinascimento-Tech/miaasd/internal/api"
	"github.com/Rinascimento-Tech/miaasd/internal/db"
)

func setupTestClub(t *testing.T) (*api.Server, http.Handler, []*http.Cookie) {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	srv := api.NewServer(conn, ":memory:")
	h := srv.Routes(nil)

	rec := doJSON(t, h, "POST", "/api/setup", map[string]string{
		"club_name":   "ASD Polisportiva Test",
		"season_name": "2026/27",
		"admin_name":  "Admin Test",
		"email":       "admin@polisportiva.it",
		"password":    "segreto123",
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup = %d, %s", rec.Code, rec.Body.String())
	}
	return srv, h, rec.Result().Cookies()
}

func TestICalFeedsOrgGroupPortalAndRotation(t *testing.T) {
	_, h, cookies := setupTestClub(t)

	// Create two groups
	rec := doJSON(t, h, "POST", "/api/groups", map[string]string{"name": "Under 14", "sport": "Volley"}, cookies)
	var grpU14 struct{ ID string `json:"id"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &grpU14)

	rec = doJSON(t, h, "POST", "/api/groups", map[string]string{"name": "Senior", "sport": "Volley"}, cookies)
	var grpSen struct{ ID string `json:"id"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &grpSen)

	// Create venue
	rec = doJSON(t, h, "POST", "/api/venues", map[string]any{
		"name":       "PalaSport",
		"space_name": "Campo A",
	}, cookies)
	var venue struct{ ID string `json:"id"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &venue)

	// Create athlete in Under 14
	rec = doJSON(t, h, "POST", "/api/athletes", map[string]string{
		"first_name": "Giulia",
		"last_name":  "Verdi",
	}, cookies)
	var ath struct{ ID string `json:"id"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &ath)
	_ = doJSON(t, h, "POST", "/api/groups/"+grpU14.ID+"/members", map[string]any{"athlete_ids": []string{ath.ID}}, cookies)

	// Create 3 events
	rec = doJSON(t, h, "POST", "/api/events", map[string]any{
		"title":       "Allenamento U14, speciale",
		"group_id":    grpU14.ID,
		"venue_id":    venue.ID,
		"starts_at":   "2026-12-22T18:00",
		"ends_at":     "2026-12-22T19:30",
		"notes":       "Portare ginocchiere\nAcqua",
		"credit_cost": 2,
	}, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create event U14 = %d, %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, h, "POST", "/api/events", map[string]any{
		"title":     "Allenamento Senior",
		"group_id":  grpSen.ID,
		"starts_at": "2026-12-23T20:00",
		"ends_at":   "2026-12-23T21:30",
	}, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create event Senior = %d", rec.Code)
	}

	rec = doJSON(t, h, "POST", "/api/events", map[string]any{
		"title":     "Festa di Natale",
		"location":  "Palestra Centrale",
		"starts_at": "2026-12-24T17:00",
	}, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create club event = %d", rec.Code)
	}

	// Get iCal links
	rec = doJSON(t, h, "GET", "/api/calendar/ical-links", nil, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("ical-links = %d, %s", rec.Code, rec.Body.String())
	}
	var links struct {
		ICalToken  string `json:"ical_token"`
		OrgFeed    string `json:"org_feed"`
		GroupFeeds []struct {
			GroupID   string `json:"group_id"`
			GroupName string `json:"group_name"`
			FeedURL   string `json:"feed_url"`
		} `json:"group_feeds"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &links)
	if links.ICalToken == "" || !strings.HasSuffix(links.OrgFeed, ".ics") {
		t.Fatalf("unexpected ical links: %+v", links)
	}
	if len(links.GroupFeeds) != 2 {
		t.Fatalf("expected 2 group feeds, got %d", len(links.GroupFeeds))
	}

	// Fetch public org feed (no auth cookies)
	rec = doJSON(t, h, "GET", links.OrgFeed, nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("public org ical = %d, %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/calendar") {
		t.Fatalf("expected text/calendar, got %q", ct)
	}
	ics := rec.Body.String()
	for _, want := range []string{
		"BEGIN:VCALENDAR\r\n",
		"BEGIN:VTIMEZONE\r\n",
		"TZID:Europe/Rome\r\n",
		"SUMMARY:Allenamento U14\\, speciale\r\n",
		"LOCATION:PalaSport — Campo A\r\n",
		"Costo carnet: 2 crediti",
		"Allenamento Senior",
		"Festa di Natale",
		"END:VCALENDAR\r\n",
	} {
		if !strings.Contains(ics, want) {
			t.Errorf("org ics missing %q\nfull:\n%s", want, ics)
		}
	}

	// Fetch group-filtered feed (Under 14)
	rec = doJSON(t, h, "GET", links.OrgFeed+"?group_id="+grpU14.ID, nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("group ical = %d", rec.Code)
	}
	groupICS := rec.Body.String()
	if !strings.Contains(groupICS, "Allenamento U14") || !strings.Contains(groupICS, "Festa di Natale") {
		t.Errorf("group ics missing expected events:\n%s", groupICS)
	}
	if strings.Contains(groupICS, "Allenamento Senior") {
		t.Errorf("group ics should not include Senior event")
	}

	// Portal personal iCal feed
	rec = doJSON(t, h, "POST", "/api/portal/magic-link", map[string]string{"athlete_id": ath.ID}, cookies)
	var magic struct{ Token string `json:"token"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &magic)

	rec = doJSON(t, h, "GET", "/api/public/portal/"+magic.Token, nil, nil)
	var portal struct {
		ICalURL string `json:"ical_url"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &portal)
	if portal.ICalURL == "" {
		t.Fatalf("expected ical_url in portal overview")
	}
	rec = doJSON(t, h, "GET", portal.ICalURL, nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("portal ical = %d, %s", rec.Code, rec.Body.String())
	}
	portalICS := rec.Body.String()
	if !strings.Contains(portalICS, "Allenamento U14") || !strings.Contains(portalICS, "Festa di Natale") {
		t.Errorf("portal ics missing athlete events")
	}
	if strings.Contains(portalICS, "Allenamento Senior") {
		t.Errorf("portal ics leaked other group event")
	}

	// Rotate token invalidates old org feed
	rec = doJSON(t, h, "POST", "/api/calendar/ical-token/rotate", nil, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("rotate = %d, %s", rec.Code, rec.Body.String())
	}
	var rotated struct {
		OrgFeed string `json:"org_feed"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &rotated)
	if rotated.OrgFeed == links.OrgFeed {
		t.Fatalf("expected rotated feed URL to change")
	}
	if rec := doJSON(t, h, "GET", links.OrgFeed, nil, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("old feed should return 404 after rotation, got %d", rec.Code)
	}
	if rec := doJSON(t, h, "GET", rotated.OrgFeed, nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("new feed should return 200, got %d", rec.Code)
	}
}

func TestRSVPOpenWindowRules(t *testing.T) {
	srv, h, cookies := setupTestClub(t)
	loc, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		loc = time.Local
	}
	currentNow := time.Date(2026, 12, 16, 12, 0, 0, 0, loc)
	srv.Now = func() time.Time { return currentNow }

	// Create athlete and portal link
	rec := doJSON(t, h, "POST", "/api/athletes", map[string]string{"first_name": "Marco", "last_name": "Neri"}, cookies)
	var ath struct{ ID string `json:"id"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &ath)

	rec = doJSON(t, h, "POST", "/api/portal/magic-link", map[string]string{"athlete_id": ath.ID}, cookies)
	var magic struct{ Token string `json:"token"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &magic)

	// Event on 2026-12-20 18:00: opens 3 days before (Dec 17 18:00), closes 2 hours before (Dec 20 16:00)
	rec = doJSON(t, h, "POST", "/api/events", map[string]any{
		"title":                   "Allenamento a finestre",
		"starts_at":               "2026-12-20T18:00",
		"ends_at":                 "2026-12-20T19:30",
		"rsvp_open_days_before":   3,
		"rsvp_close_hours_before": 2,
	}, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create event = %d, %s", rec.Code, rec.Body.String())
	}
	var ev struct{ ID string `json:"id"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &ev)

	// 1. Before open window (Dec 16 12:00) -> portal says not allowed, RSVP returns 403
	rec = doJSON(t, h, "GET", "/api/public/portal/"+magic.Token, nil, nil)
	var portal struct {
		Events []struct {
			ID                string `json:"id"`
			RSVPAllowed       bool   `json:"rsvp_allowed"`
			RSVPOpensAt       string `json:"rsvp_opens_at"`
			RSVPStatusMessage string `json:"rsvp_status_message"`
		} `json:"events"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &portal)
	if len(portal.Events) != 1 || portal.Events[0].RSVPAllowed {
		t.Fatalf("expected rsvp_allowed=false before window, got %+v", portal.Events)
	}
	if portal.Events[0].RSVPOpensAt == "" || portal.Events[0].RSVPStatusMessage == "" {
		t.Fatalf("expected rsvp_opens_at and rsvp_status_message, got %+v", portal.Events[0])
	}
	rec = doJSON(t, h, "POST", "/api/public/portal/"+magic.Token+"/rsvp", map[string]string{
		"event_id": ev.ID,
		"status":   "present",
	}, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 before open window, got %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Inside open window (Dec 18 10:00) -> allowed
	currentNow = time.Date(2026, 12, 18, 10, 0, 0, 0, loc)
	rec = doJSON(t, h, "GET", "/api/public/portal/"+magic.Token, nil, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &portal)
	if !portal.Events[0].RSVPAllowed {
		t.Fatalf("expected rsvp_allowed=true inside window, got %+v", portal.Events[0])
	}
	rec = doJSON(t, h, "POST", "/api/public/portal/"+magic.Token+"/rsvp", map[string]string{
		"event_id": ev.ID,
		"status":   "present",
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 inside window, got %d: %s", rec.Code, rec.Body.String())
	}

	// 3. After close window (Dec 20 16:30) -> rejected 403
	currentNow = time.Date(2026, 12, 20, 16, 30, 0, 0, loc)
	rec = doJSON(t, h, "POST", "/api/public/portal/"+magic.Token+"/rsvp", map[string]string{
		"event_id": ev.ID,
		"status":   "absent",
	}, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 after close window, got %d: %s", rec.Code, rec.Body.String())
	}

	// 4. Updating event via PUT to clear window rules re-enables RSVP
	rec = doJSON(t, h, "PUT", "/api/events/"+ev.ID, map[string]any{
		"title":                   "Allenamento a finestre",
		"starts_at":               "2026-12-20T18:00",
		"ends_at":                 "2026-12-20T19:30",
		"rsvp_open_days_before":   0,
		"rsvp_close_hours_before": 0,
	}, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("update event = %d, %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h, "POST", "/api/public/portal/"+magic.Token+"/rsvp", map[string]string{
		"event_id": ev.ID,
		"status":   "absent",
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 after clearing window rules, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestAutomatedCarnetCreditsDeductionAndRefund(t *testing.T) {
	srv, h, cookies := setupTestClub(t)
	loc, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		loc = time.Local
	}
	currentNow := time.Date(2026, 12, 16, 15, 0, 0, 0, loc)
	srv.Now = func() time.Time { return currentNow }

	// Create athlete
	rec := doJSON(t, h, "POST", "/api/athletes", map[string]string{"first_name": "Luca", "last_name": "Bianchi"}, cookies)
	var ath struct{ ID string `json:"id"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &ath)

	// Create 3 carnet packages: 2 entries (15d), 5 entries (180d), 10 entries (already expired)
	rec = doJSON(t, h, "POST", "/api/packages", map[string]any{
		"name": "Carnet Breve 2", "kind": "entries", "total_entries": 2, "duration_days": 15, "price_cents": 2000,
	}, cookies)
	var pkgA struct{ ID string `json:"id"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &pkgA)

	rec = doJSON(t, h, "POST", "/api/packages", map[string]any{
		"name": "Carnet Lungo 5", "kind": "entries", "total_entries": 5, "duration_days": 180, "price_cents": 4500,
	}, cookies)
	var pkgB struct{ ID string `json:"id"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &pkgB)

	rec = doJSON(t, h, "POST", "/api/packages", map[string]any{
		"name": "Carnet Scaduto 10", "kind": "entries", "total_entries": 10, "duration_days": 10, "price_cents": 5000,
	}, cookies)
	var pkgExpired struct{ ID string `json:"id"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &pkgExpired)

	// Assign packages
	rec = doJSON(t, h, "POST", "/api/athlete-packages", map[string]any{
		"athlete_id": ath.ID, "package_id": pkgA.ID, "starts_at": "2026-12-16",
	}, cookies)
	var apA struct{ ID string `json:"id"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &apA)

	rec = doJSON(t, h, "POST", "/api/athlete-packages", map[string]any{
		"athlete_id": ath.ID, "package_id": pkgB.ID, "starts_at": "2026-12-16",
	}, cookies)
	var apB struct{ ID string `json:"id"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &apB)

	_ = doJSON(t, h, "POST", "/api/athlete-packages", map[string]any{
		"athlete_id": ath.ID, "package_id": pkgExpired.ID, "starts_at": "2025-01-01",
	}, cookies)

	// Portal magic link
	rec = doJSON(t, h, "POST", "/api/portal/magic-link", map[string]string{"athlete_id": ath.ID}, cookies)
	var magic struct{ Token string `json:"token"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &magic)

	// Verify initial balance = 7 (2 + 5, expired ignored)
	rec = doJSON(t, h, "GET", "/api/public/portal/"+magic.Token, nil, nil)
	var portal struct {
		CreditsBalance int    `json:"credits_balance"`
		QRToken        string `json:"qr_token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &portal)
	if portal.CreditsBalance != 7 {
		t.Fatalf("expected initial credits_balance=7, got %d", portal.CreditsBalance)
	}

	// Create Event 1 (cost 3) and Event 2 (cost 5)
	rec = doJSON(t, h, "POST", "/api/events", map[string]any{
		"title": "Lezione Intensiva", "starts_at": "2026-12-18T18:00", "credit_cost": 3,
	}, cookies)
	var ev1 struct{ ID string `json:"id"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &ev1)

	rec = doJSON(t, h, "POST", "/api/events", map[string]any{
		"title": "Stage Speciale", "starts_at": "2026-12-19T18:00", "credit_cost": 5,
	}, cookies)
	var ev2 struct{ ID string `json:"id"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &ev2)

	// 1. Portal RSVP present on Event 1 (cost 3): FIFO deducts 2 from apA (exhausted) + 1 from apB (4 left)
	rec = doJSON(t, h, "POST", "/api/public/portal/"+magic.Token+"/rsvp", map[string]string{
		"event_id": ev1.ID, "status": "present",
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("rsvp present = %d, %s", rec.Code, rec.Body.String())
	}
	var rsvpRes struct {
		CreditsDelta     int `json:"credits_delta"`
		CreditsRemaining int `json:"credits_remaining"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &rsvpRes)
	if rsvpRes.CreditsDelta != -3 || rsvpRes.CreditsRemaining != 4 {
		t.Fatalf("unexpected rsvp deduction: %+v", rsvpRes)
	}

	// Idempotent re-RSVP present -> no double charge
	rec = doJSON(t, h, "POST", "/api/public/portal/"+magic.Token+"/rsvp", map[string]string{
		"event_id": ev1.ID, "status": "present",
	}, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &rsvpRes)
	if rsvpRes.CreditsDelta != 0 || rsvpRes.CreditsRemaining != 4 {
		t.Fatalf("re-rsvp should be idempotent, got %+v", rsvpRes)
	}

	// 2. Portal RSVP absent on Event 1 -> refunds 3 back to original carnets (total 7)
	rec = doJSON(t, h, "POST", "/api/public/portal/"+magic.Token+"/rsvp", map[string]string{
		"event_id": ev1.ID, "status": "absent",
	}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("rsvp absent = %d, %s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &rsvpRes)
	if rsvpRes.CreditsDelta != 3 || rsvpRes.CreditsRemaining != 7 {
		t.Fatalf("expected +3 refund to 7, got %+v", rsvpRes)
	}

	// 3. Coach attendance save deducts 3, idempotent on second save, refunds on excused
	rec = doJSON(t, h, "PUT", "/api/events/"+ev1.ID+"/attendance", map[string]any{
		"entries": []map[string]any{{"athlete_id": ath.ID, "athlete_name": "Luca Bianchi", "status": "present"}},
	}, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("save attendance = %d, %s", rec.Code, rec.Body.String())
	}
	var attSave struct {
		CreditsDeducted     int      `json:"credits_deducted"`
		CreditsRefunded     int      `json:"credits_refunded"`
		InsufficientCredits []string `json:"insufficient_credits"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &attSave)
	if attSave.CreditsDeducted != 3 || len(attSave.InsufficientCredits) != 0 {
		t.Fatalf("unexpected attendance save: %+v", attSave)
	}

	// Save again -> idempotent
	rec = doJSON(t, h, "PUT", "/api/events/"+ev1.ID+"/attendance", map[string]any{
		"entries": []map[string]any{{"athlete_id": ath.ID, "athlete_name": "Luca Bianchi", "status": "present"}},
	}, cookies)
	_ = json.Unmarshal(rec.Body.Bytes(), &attSave)
	if attSave.CreditsDeducted != 0 {
		t.Fatalf("second attendance save should deduct 0, got %+v", attSave)
	}

	// 4. Insufficient credits tests (4 credits remaining, Event 2 costs 5)
	// Portal RSVP rejects with 409 Conflict
	rec = doJSON(t, h, "POST", "/api/public/portal/"+magic.Token+"/rsvp", map[string]string{
		"event_id": ev2.ID, "status": "present",
	}, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 on insufficient credits RSVP, got %d: %s", rec.Code, rec.Body.String())
	}

	// QR Check-in on Event 2 records attendance but flags yellow + credits_insufficient
	rec = doJSON(t, h, "POST", "/api/checkin/scan", map[string]string{
		"token":    portal.QRToken,
		"event_id": ev2.ID,
	}, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("qr scan = %d, %s", rec.Code, rec.Body.String())
	}
	var qrRes struct {
		AttendanceRecorded  bool `json:"attendance_recorded"`
		CreditsDeducted     int  `json:"credits_deducted"`
		CreditsRemaining    int  `json:"credits_remaining"`
		CreditsInsufficient bool `json:"credits_insufficient"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &qrRes)
	if !qrRes.AttendanceRecorded || !qrRes.CreditsInsufficient || qrRes.CreditsDeducted != 0 || qrRes.CreditsRemaining != 4 {
		t.Fatalf("unexpected qr scan with insufficient credits: %+v", qrRes)
	}

	// Verify ledger endpoint on apA
	rec = doJSON(t, h, "GET", "/api/athlete-packages/"+apA.ID+"/ledger", nil, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("ledger = %d, %s", rec.Code, rec.Body.String())
	}
	var ledger []struct {
		Delta  int    `json:"delta"`
		Reason string `json:"reason"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &ledger)
	if len(ledger) < 3 {
		t.Fatalf("expected at least 3 ledger entries on apA (deduct, refund, deduct), got %+v", ledger)
	}
}
