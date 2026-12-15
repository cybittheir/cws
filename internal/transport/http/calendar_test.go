package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"corporate-workspace/internal/domain"
)

func TestCalendarPageRendersForEmployee(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	user, err := h.store.UserByID(context.Background(), 2)
	if err != nil {
		t.Fatalf("UserByID() = %v, want nil", err)
	}

	req := httptest.NewRequest(
		http.MethodGet,
		"/calendar?view=month&date=2026-12-16",
		nil,
	)
	req = addTestUser(req, sessionForUser(user), "csrf-token")

	rec := httptest.NewRecorder()
	h.calendarPage(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "Календарь") {
		t.Error("calendar page does not contain the title")
	}
}

func TestCalendarSettingsForbiddenForEmployee(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	user, err := h.store.UserByID(context.Background(), 2)
	if err != nil {
		t.Fatalf("UserByID() = %v, want nil", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/management/calendar", nil)
	req = addTestUser(req, sessionForUser(user), "csrf-token")

	rec := httptest.NewRecorder()
	h.calendarSettingsPage(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
}

func TestCalendarAdminCanSaveSettings(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	user, err := h.store.UserByID(context.Background(), 1)
	if err != nil {
		t.Fatalf("UserByID() = %v, want nil", err)
	}

	form := url.Values{
		"week_start":     {"0"},
		"show_weekends":  {"1"},
		"show_holidays":  {"1"},
		"show_birthdays": {"1"},
		"show_events":    {"1"},
		"year":           {"2026"},
	}
	req := httptest.NewRequest(
		http.MethodPost,
		"/management/calendar/settings",
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = addTestUser(req, sessionForUser(user), "csrf-token")

	rec := httptest.NewRecorder()
	h.calendarSettingsSave(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}

	settings, found, err := h.store.CalendarSettings(context.Background(), 1)
	if err != nil {
		t.Fatalf("CalendarSettings() = %v, want nil", err)
	}
	if !found {
		t.Fatal("settings not found after save")
	}
	if settings.WeekStart != 0 {
		t.Errorf("WeekStart = %d, want Sunday", settings.WeekStart)
	}
}

func TestEmployeeCannotCreateCompanyWideEvent(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	user, err := h.store.UserByID(context.Background(), 2)
	if err != nil {
		t.Fatalf("UserByID() = %v, want nil", err)
	}

	form := url.Values{
		"title":      {"Проверка"},
		"date_start": {"2026-12-20"},
		"date_end":   {"2026-12-20"},
		"kind":       {"company"},
	}
	req := httptest.NewRequest(
		http.MethodPost,
		"/calendar/events/new",
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = addTestUser(req, sessionForUser(user), "csrf-token")

	rec := httptest.NewRecorder()
	h.calendarEventCreate(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}

	events, err := h.store.CalendarEvents(
		context.Background(), 1, user.ID, "2026-12-20", "2026-12-20",
	)
	if err != nil {
		t.Fatalf("CalendarEvents() = %v, want nil", err)
	}
	if len(events) != 1 {
		t.Fatalf("events = %+v, want one event", events)
	}
	if events[0].Kind != "personal" || events[0].UserID != user.ID {
		t.Errorf(
			"event = %+v, want a personal event owned by user %d",
			events[0], user.ID,
		)
	}
}

func TestAdminCanMovePersonalEventToCompanyWide(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	user, err := h.store.UserByID(context.Background(), 1)
	if err != nil {
		t.Fatalf("UserByID() = %v, want nil", err)
	}

	event, err := h.store.CreateCalendarEvent(context.Background(), user.ID, 1,
		domain.CalendarEventInput{
			Title:     "Личное",
			DateStart: "2026-12-20",
			DateEnd:   "2026-12-20",
			Kind:      domain.CalendarEventPersonal,
		})
	if err != nil {
		t.Fatalf("CreateCalendarEvent() = %v, want nil", err)
	}

	form := url.Values{
		"title":      {"Корпоратив"},
		"date_start": {"2026-12-20"},
		"date_end":   {"2026-12-21"},
		"kind":       {"company"},
	}
	req := httptest.NewRequest(
		http.MethodPost,
		"/calendar/events/"+strconv.Itoa(event.ID)+"/edit",
		strings.NewReader(form.Encode()),
	)
	req.SetPathValue("id", strconv.Itoa(event.ID))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = addTestUser(req, sessionForUser(user), "csrf-token")

	rec := httptest.NewRecorder()
	h.calendarEventUpdate(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}

	updated, err := h.store.CalendarEvent(context.Background(), 1, user.ID, event.ID)
	if err != nil {
		t.Fatalf("CalendarEvent() = %v, want nil", err)
	}
	if updated.Kind != domain.CalendarEventCompany || updated.UserID != 0 {
		t.Errorf("event = %+v, want a company-wide event", updated)
	}
	if updated.DateEnd != "2026-12-21" {
		t.Errorf("DateEnd = %s, want 2026-12-21", updated.DateEnd)
	}
}

func TestCalendarWeekShowsSharedLayersSeparately(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	admin, err := h.store.UserByID(context.Background(), 1)
	if err != nil {
		t.Fatalf("UserByID() = %v, want nil", err)
	}
	employee, err := h.store.UserByID(context.Background(), 2)
	if err != nil {
		t.Fatalf("UserByID() = %v, want nil", err)
	}

	if _, err = h.store.CreateCalendarEvent(context.Background(), admin.ID, 1,
		domain.CalendarEventInput{
			Title:     "Общий созвон",
			DateStart: "2026-12-16",
			DateEnd:   "2026-12-16",
			Kind:      domain.CalendarEventCompany,
		}); err != nil {
		t.Fatalf("create company event: %v", err)
	}
	if _, err = h.store.CreateCalendarEvent(context.Background(), employee.ID, 1,
		domain.CalendarEventInput{
			Title:     "Личная встреча",
			DateStart: "2026-12-16",
			DateEnd:   "2026-12-16",
			Kind:      domain.CalendarEventPersonal,
		}); err != nil {
		t.Fatalf("create personal event: %v", err)
	}

	req := httptest.NewRequest(
		http.MethodGet,
		"/calendar?view=week&date=2026-12-16",
		nil,
	)
	req = addTestUser(req, sessionForUser(employee), "csrf-token")

	rec := httptest.NewRecorder()
	h.calendarPage(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}

	body := rec.Body.String()
	allday := strings.Index(body, "calendar-week-allday")
	company := strings.Index(body, "Общий созвон")
	week := strings.Index(body, "calendar-week-view")
	personal := strings.Index(body, "Личная встреча")

	if allday < 0 || week < 0 || company < 0 || personal < 0 {
		t.Fatalf("week sections missing: allday=%d company=%d week=%d personal=%d", allday, company, week, personal)
	}
	if !(allday < company && company < week) {
		start := company - 300
		if start < 0 {
			start = 0
		}
		end := company + 300
		if end > len(body) {
			end = len(body)
		}
		t.Errorf("company event must be in the all-day section; indices allday=%d company=%d week=%d; context: %s", allday, company, week, body[start:end])
	}
	if personal < week {
		t.Errorf("personal event must be in the personal week section")
	}
}

func TestCalendarLayersSaveHidesSelectedLayers(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	admin, err := h.store.UserByID(context.Background(), 1)
	if err != nil {
		t.Fatalf("UserByID() = %v, want nil", err)
	}
	employee, err := h.store.UserByID(context.Background(), 2)
	if err != nil {
		t.Fatalf("UserByID() = %v, want nil", err)
	}

	if _, err = h.store.CreateCalendarEvent(context.Background(), admin.ID, 1,
		domain.CalendarEventInput{
			Title:     "Общий созвон",
			DateStart: "2026-12-16",
			DateEnd:   "2026-12-16",
			Kind:      domain.CalendarEventCompany,
		}); err != nil {
		t.Fatalf("create company event: %v", err)
	}
	if _, err = h.store.CreateCalendarEvent(context.Background(), employee.ID, 1,
		domain.CalendarEventInput{
			Title:     "Личная встреча",
			DateStart: "2026-12-16",
			DateEnd:   "2026-12-16",
			Kind:      domain.CalendarEventPersonal,
		}); err != nil {
		t.Fatalf("create personal event: %v", err)
	}

	form := url.Values{
		"layers": {domain.CalendarLayerPersonal},
		"return": {"/calendar?view=week&date=2026-12-16"},
	}
	req := httptest.NewRequest(
		http.MethodPost,
		"/calendar/layers",
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = addTestUser(req, sessionForUser(employee), "csrf-token")

	rec := httptest.NewRecorder()
	h.calendarLayersSave(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); location != "/calendar?view=week&date=2026-12-16&saved=1" {
		t.Errorf("Location = %q, want calendar return path", location)
	}

	updated, err := h.store.UserByID(context.Background(), employee.ID)
	if err != nil {
		t.Fatalf("UserByID() after save = %v, want nil", err)
	}
	hidden := domain.ParseHiddenCalendarLayers(updated.CalendarHiddenLayers)
	if !hidden[domain.CalendarLayerCompany] || hidden[domain.CalendarLayerPersonal] {
		t.Errorf("hidden layers = %v, want company hidden and personal visible", hidden)
	}

	req = httptest.NewRequest(
		http.MethodGet,
		"/calendar?view=week&date=2026-12-16",
		nil,
	)
	req = addTestUser(req, sessionForUser(updated), "csrf-token")

	rec = httptest.NewRecorder()
	h.calendarPage(rec, req)

	body := rec.Body.String()
	if strings.Contains(body, "Общий созвон") {
		t.Error("hidden company layer is still rendered")
	}
	if !strings.Contains(body, "Личная встреча") {
		t.Error("visible personal layer is not rendered")
	}
	if !strings.Contains(body, "Слои календаря") {
		t.Error("calendar layers panel is not rendered")
	}
}

func TestCalendarReturnPathRejectsExternalURL(t *testing.T) {
	for _, raw := range []string{
		"https://example.com/calendar",
		"//example.com/calendar",
		"/directory",
		"/calendar/extra",
	} {
		if got := calendarReturnPath(raw); got != "/calendar" {
			t.Errorf("calendarReturnPath(%q) = %q, want /calendar", raw, got)
		}
	}

	if got := calendarReturnPath("/calendar?view=month&date=2026-12-16"); got !=
		"/calendar?view=month&date=2026-12-16" {
		t.Errorf("valid return path = %q", got)
	}
}

func TestAdminCanCreateCompanyWideEvent(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	user, err := h.store.UserByID(context.Background(), 1)
	if err != nil {
		t.Fatalf("UserByID() = %v, want nil", err)
	}

	form := url.Values{
		"title":      {"Корпоратив"},
		"date_start": {"2026-12-20"},
		"date_end":   {"2026-12-20"},
		"kind":       {"company"},
	}
	req := httptest.NewRequest(
		http.MethodPost,
		"/calendar/events/new",
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = addTestUser(req, sessionForUser(user), "csrf-token")

	rec := httptest.NewRecorder()
	h.calendarEventCreate(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}

	events, err := h.store.CalendarEvents(
		context.Background(), 1, user.ID, "2026-12-20", "2026-12-20",
	)
	if err != nil {
		t.Fatalf("CalendarEvents() = %v, want nil", err)
	}
	if len(events) != 1 {
		t.Fatalf("events = %+v, want one event", events)
	}
	if events[0].Kind != "company" || events[0].UserID != 0 {
		t.Errorf(
			"event = %+v, want a company-wide event",
			events[0],
		)
	}
}
