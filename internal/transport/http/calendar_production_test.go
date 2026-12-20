package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"corporate-workspace/internal/domain"
)

func TestCalendarProductionSeedLoadsHolidaysTransfersAndWorkingWeekends(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()

	user, err := h.store.UserByID(ctx, 1)
	if err != nil {
		t.Fatalf("UserByID() = %v", err)
	}

	form := url.Values{"year": {"2025"}}
	req := httptest.NewRequest(
		http.MethodPost,
		"/management/calendar/seed",
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = addTestUser(req, sessionForUser(user), "csrf-token")

	rec := httptest.NewRecorder()
	h.calendarYearSeed(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}

	days, err := h.store.CalendarDays(ctx, 1, "2025-01-01", "2025-12-31")
	if err != nil {
		t.Fatalf("CalendarDays() = %v", err)
	}

	kinds := make(map[string]string, len(days))
	for _, day := range days {
		kinds[day.Date] = day.Kind
	}

	for date, want := range map[string]string{
		"2025-01-01": domain.CalendarDayPublicHoliday,
		"2025-05-02": domain.CalendarDayMandatoryOff,
		"2025-11-01": domain.CalendarDayWorkingDay,
	} {
		if got := kinds[date]; got != want {
			t.Errorf("%s kind = %q, want %q", date, got, want)
		}
	}
	if len(days) != 20 {
		t.Errorf("seeded days = %d, want 20", len(days))
	}
}

func TestCalendarSettingsHasWorkingWeekendFormAndProductionSeedButton(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()

	user, err := h.store.UserByID(ctx, 1)
	if err != nil {
		t.Fatalf("UserByID() = %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/management/calendar?year=2026", nil)
	req = addTestUser(req, sessionForUser(user), "csrf-token")
	rec := httptest.NewRecorder()
	h.calendarSettingsPage(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}

	body := rec.Body.String()
	for _, fragment := range []string{
		"Загрузить производственный календарь за 2026",
		"Добавить государственный рабочий выходной",
		`name="kind" value="working_day"`,
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("settings page does not contain %q", fragment)
		}
	}
}

func TestCalendarAdminCanAddStateWorkingWeekend(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()

	user, err := h.store.UserByID(ctx, 1)
	if err != nil {
		t.Fatalf("UserByID() = %v", err)
	}

	form := url.Values{
		"date": {"2026-12-26"},
		"kind": {domain.CalendarDayWorkingDay},
		"name": {"Рабочая суббота"},
		"year": {"2026"},
	}
	req := httptest.NewRequest(
		http.MethodPost,
		"/management/calendar/days",
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = addTestUser(req, sessionForUser(user), "csrf-token")

	rec := httptest.NewRecorder()
	h.calendarDaySave(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}

	days, err := h.store.CalendarDays(ctx, 1, "2026-12-26", "2026-12-26")
	if err != nil {
		t.Fatalf("CalendarDays() = %v", err)
	}
	if len(days) != 1 {
		t.Fatalf("saved days = %d, want 1", len(days))
	}
	if days[0].Kind != domain.CalendarDayWorkingDay || days[0].Name != "Рабочая суббота" {
		t.Errorf("saved day = %+v, want working day Рабочая суббота", days[0])
	}
}
