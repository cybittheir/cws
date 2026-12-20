package http

import (
	"bytes"
	"context"
	"mime/multipart"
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
		t.Errorf("all-day company event must be in the top week section; indices allday=%d company=%d week=%d; context: %s", allday, company, week, body[start:end])
	}
	if !(allday < personal && personal < week) {
		t.Errorf("all-day personal event must be in the top week section; indices allday=%d personal=%d week=%d", allday, personal, week)
	}
	if !strings.Contains(body, `08:00`) || !strings.Contains(body, "cal-week-track") {
		t.Error("week view does not render the hour grid")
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

func calendarEventRequest(
	t *testing.T,
	h *Handler,
	method, path string,
	form url.Values,
	user domain.User,
) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = addTestUser(req, sessionForUser(user), "csrf-token")

	rec := httptest.NewRecorder()
	switch {
	case path == "/calendar/events/new":
		h.calendarEventCreate(rec, req)
	case strings.HasPrefix(path, "/calendar/events/"):
		id := strings.TrimSuffix(strings.TrimPrefix(path, "/calendar/events/"), "/edit")
		req.SetPathValue("id", id)
		h.calendarEventUpdate(rec, req)
	case path == "/calendar/import":
		h.calendarImport(rec, req)
	default:
		t.Fatalf("unsupported path %s", path)
	}

	return rec
}

func TestCalendarTimedEventFormAndHiddenDetails(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()

	admin, err := h.store.UserByID(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	employee, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}

	form := url.Values{
		"title":        {"Приём у врача"},
		"description":  {"Секретное описание"},
		"date_start":   {"2026-12-16"},
		"date_end":     {"2026-12-16"},
		"all_day_form": {"1"},
		"start_time":   {"09:30"},
		"end_time":     {"11:15"},
		"kind":         {"personal"},
		"hide_details": {"1"},
	}
	rec := calendarEventRequest(t, h, http.MethodPost, "/calendar/events/new", form, employee)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}

	if _, err = h.store.CreateCalendarEvent(ctx, employee.ID, 1, domain.CalendarEventInput{
		Title:       "Открытая встреча",
		Description: "Можно всем",
		DateStart:   "2026-12-17",
		DateEnd:     "2026-12-17",
		AllDay:      true,
		Kind:        domain.CalendarEventPersonal,
	}); err != nil {
		t.Fatal(err)
	}

	events, err := h.store.CalendarEvents(ctx, 1, employee.ID, "2026-12-16", "2026-12-17")
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 {
		t.Fatalf("events = %+v, want 2", events)
	}

	var timed domain.CalendarEvent
	for _, event := range events {
		if event.Title == "Приём у врача" {
			timed = event
		}
	}
	if timed.ID == 0 || timed.AllDay || timed.StartTime != "09:30" ||
		timed.EndTime != "11:15" || !timed.HideDetails {
		t.Fatalf("timed event = %+v, want timed hidden personal event", timed)
	}

	week := func(user domain.User) string {
		req := httptest.NewRequest(http.MethodGet, "/calendar?view=week&date=2026-12-16", nil)
		req = addTestUser(req, sessionForUser(user), "csrf-token")
		rec := httptest.NewRecorder()
		h.calendarPage(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("week status = %d", rec.Code)
		}
		return rec.Body.String()
	}

	ownBody := week(employee)
	for _, fragment := range []string{
		"Приём у врача", "09:30–11:15", "cal-timed", "calendar-week-view",
		"Открытая встреча",
	} {
		if !strings.Contains(ownBody, fragment) {
			t.Errorf("owner week page does not contain %q", fragment)
		}
	}

	adminBody := week(admin)
	if !strings.Contains(adminBody, "Занято") {
		t.Error("colleague does not see the busy placeholder")
	}
	if !strings.Contains(adminBody, "09:30–11:15") {
		t.Error("colleague does not see the busy time range")
	}
	if strings.Contains(adminBody, "Приём у врача") {
		t.Error("colleague sees the hidden personal event title")
	}
	if strings.Contains(adminBody, "Секретное описание") {
		t.Error("colleague sees the hidden personal event description")
	}
	if !strings.Contains(adminBody, "Открытая встреча") {
		t.Error("colleague does not see a personal event without hidden details")
	}
}

func TestCalendarTimedEventRequiresValidTimes(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	employee, err := h.store.UserByID(context.Background(), 2)
	if err != nil {
		t.Fatal(err)
	}

	missingEnd := url.Values{
		"title":        {"Событие"},
		"date_start":   {"2026-12-16"},
		"date_end":     {"2026-12-16"},
		"all_day_form": {"1"},
		"start_time":   {"09:00"},
		"kind":         {"personal"},
	}
	rec := calendarEventRequest(t, h, http.MethodPost, "/calendar/events/new", missingEnd, employee)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing end status = %d, want 400", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), msgCalendarEventTimeInvalid) {
		t.Error("missing end response does not show the time validation message")
	}

	reversed := url.Values{
		"title":        {"Событие"},
		"date_start":   {"2026-12-16"},
		"date_end":     {"2026-12-16"},
		"all_day_form": {"1"},
		"start_time":   {"11:00"},
		"end_time":     {"10:00"},
		"kind":         {"personal"},
	}
	rec = calendarEventRequest(t, h, http.MethodPost, "/calendar/events/new", reversed, employee)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("reversed times status = %d, want 400", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), msgCalendarEventTimeInvalid) {
		t.Error("reversed times response does not show the time validation message")
	}

	multiDay := url.Values{
		"title":        {"Событие"},
		"date_start":   {"2026-12-16"},
		"date_end":     {"2026-12-17"},
		"all_day_form": {"1"},
		"start_time":   {"09:00"},
		"end_time":     {"10:00"},
		"kind":         {"personal"},
	}
	rec = calendarEventRequest(t, h, http.MethodPost, "/calendar/events/new", multiDay, employee)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("multi-day timed status = %d, want 400", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), msgCalendarTimedOneDay) {
		t.Error("multi-day timed response does not show the one-day message")
	}
}

func TestCalendarWeekSplitsAllDayAndTimedEvents(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()
	employee, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}

	if _, err = h.store.CreateCalendarEvent(ctx, employee.ID, 1, domain.CalendarEventInput{
		Title: "Весь день событие", DateStart: "2026-12-16", DateEnd: "2026-12-16",
		AllDay: true, Kind: domain.CalendarEventPersonal,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err = h.store.CreateCalendarEvent(ctx, employee.ID, 1, domain.CalendarEventInput{
		Title: "Короткая встреча", DateStart: "2026-12-16", DateEnd: "2026-12-16",
		AllDay: false, StartTime: "14:00", EndTime: "15:00",
		Kind: domain.CalendarEventPersonal,
	}); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/calendar?view=week&date=2026-12-16", nil)
	req = addTestUser(req, sessionForUser(employee), "csrf-token")
	rec := httptest.NewRecorder()
	h.calendarPage(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}

	body := rec.Body.String()
	allday := strings.Index(body, "calendar-week-allday")
	allDayEvent := strings.Index(body, "Весь день событие")
	week := strings.Index(body, "calendar-week-view")
	timed := strings.Index(body, "Короткая встреча")
	if allday < 0 || allDayEvent < 0 || week < 0 || timed < 0 {
		t.Fatalf("week fragments missing: allday=%d alldayEvent=%d week=%d timed=%d",
			allday, allDayEvent, week, timed)
	}
	if !(allday < allDayEvent && allDayEvent < week) {
		t.Error("all-day event must be in the top week area")
	}
	if timed < week {
		t.Error("timed event must be in the hour grid")
	}
	if !strings.Contains(body, "14:00–15:00") {
		t.Error("timed event time range is not rendered")
	}
	for _, hour := range []string{"08:00", "12:00", "19:00"} {
		if !strings.Contains(body, hour) {
			t.Errorf("hour grid does not contain %s", hour)
		}
	}
}

func TestCalendarExportsICSWithTimesRecurrenceAndPrivacy(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()
	admin, err := h.store.UserByID(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	employee, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}

	if _, err = h.store.CreateCalendarEvent(ctx, admin.ID, 1, domain.CalendarEventInput{
		Title: "Корпоратив", DateStart: "2026-12-20", DateEnd: "2026-12-21",
		AllDay: true, Kind: domain.CalendarEventCompany,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err = h.store.CreateCalendarEvent(ctx, admin.ID, 1, domain.CalendarEventInput{
		Title: "День компании", DateStart: "2020-12-25", DateEnd: "2020-12-25",
		AllDay: true, Kind: domain.CalendarEventCompany,
		Recurrence: domain.CalendarRecurrenceYearlyDate,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err = h.store.CreateCalendarEvent(ctx, employee.ID, 1, domain.CalendarEventInput{
		Title: "Секрет сотрудника", Description: "Личное дело",
		DateStart: "2026-12-16", DateEnd: "2026-12-16",
		AllDay: false, StartTime: "09:30", EndTime: "10:30",
		HideDetails: true, Kind: domain.CalendarEventPersonal,
	}); err != nil {
		t.Fatal(err)
	}

	fetch := func(user domain.User) (int, http.Header, string) {
		req := httptest.NewRequest(http.MethodGet, "/calendar/export.ics", nil)
		req = addTestUser(req, sessionForUser(user), "csrf-token")
		rec := httptest.NewRecorder()
		h.calendarExportICS(rec, req)
		return rec.Code, rec.Header(), rec.Body.String()
	}

	status, header, body := fetch(employee)
	if status != http.StatusOK {
		t.Fatalf("export status = %d, want 200", status)
	}
	if !strings.Contains(header.Get("Content-Type"), "text/calendar") {
		t.Errorf("Content-Type = %q, want text/calendar", header.Get("Content-Type"))
	}
	if !strings.Contains(header.Get("Content-Disposition"), "calendar.ics") {
		t.Errorf("Content-Disposition = %q, want attachment", header.Get("Content-Disposition"))
	}
	for _, fragment := range []string{
		"BEGIN:VCALENDAR",
		"END:VCALENDAR",
		"BEGIN:VEVENT",
		"SUMMARY:Секрет сотрудника",
		"DTSTART:20261216T093000",
		"DTEND:20261216T103000",
		"SUMMARY:Корпоратив",
		"DTSTART;VALUE=DATE:20261220",
		"DTEND;VALUE=DATE:20261222",
		"RRULE:FREQ=YEARLY",
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("employee export does not contain %q; body:\n%s", fragment, body)
		}
	}
	if strings.Contains(body, "DESCRIPTION:Личное дело") {
		// Own description is allowed in the owner's export.
	} else {
		t.Error("owner export lost the event description")
	}

	status, _, body = fetch(admin)
	if status != http.StatusOK {
		t.Fatalf("admin export status = %d, want 200", status)
	}
	if strings.Contains(body, "Секрет сотрудника") || strings.Contains(body, "Личное дело") {
		t.Error("colleague export leaks hidden personal event details")
	}
	if !strings.Contains(body, "SUMMARY:Занято") {
		t.Error("colleague export does not contain the busy placeholder")
	}
	if !strings.Contains(body, "DTSTART:20261216T093000") {
		t.Error("colleague export does not contain the busy time")
	}
}

func TestCalendarImportsICS(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()
	admin, err := h.store.UserByID(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	employee, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}

	ics := strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//Google Inc//Google Calendar 70.9054//EN",
		"BEGIN:VEVENT",
		"UID:one@example.com",
		"DTSTART;VALUE=DATE:20261220",
		"DTEND;VALUE=DATE:20261222",
		"SUMMARY:Конференция",
		"DESCRIPTION:Доклад\\, обед",
		"END:VEVENT",
		"BEGIN:VEVENT",
		"UID:two@example.com",
		"DTSTART:20261221T090000",
		"DTEND:20261221T103000",
		"SUMMARY:Созвон",
		"RRULE:FREQ=YEARLY",
		"END:VEVENT",
		"BEGIN:VEVENT",
		"UID:three@example.com",
		"DTSTART:bad-date",
		"SUMMARY:Сломанное",
		"END:VEVENT",
		"END:VCALENDAR",
	}, "\r\n")

	rec := calendarEventRequest(t, h, http.MethodPost, "/calendar/import", url.Values{
		"content": {ics},
		"scope":   {"personal"},
	}, employee)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("import status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}
	location := rec.Header().Get("Location")
	if !strings.Contains(location, "imported=2") || !strings.Contains(location, "skipped=1") {
		t.Errorf("Location = %q, want imported=2 and skipped=1", location)
	}

	events, err := h.store.CalendarEvents(ctx, 1, employee.ID, "2026-12-01", "2026-12-31")
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 {
		t.Fatalf("imported events = %+v, want 2", events)
	}

	var allDay, timed *domain.CalendarEvent
	for i := range events {
		event := &events[i]
		if event.Kind != domain.CalendarEventPersonal || event.UserID != employee.ID {
			t.Errorf("imported event = %+v, want personal event of employee", event)
		}
		switch event.Title {
		case "Конференция":
			allDay = event
		case "Созвон":
			timed = event
		}
	}
	if allDay == nil {
		t.Fatal("all-day event was not imported")
	}
	if !allDay.AllDay || allDay.DateStart != "2026-12-20" || allDay.DateEnd != "2026-12-21" {
		t.Errorf("all-day event = %+v, want 2026-12-20..2026-12-21", allDay)
	}
	if allDay.Description != "Доклад, обед" {
		t.Errorf("description = %q, want unescaped text", allDay.Description)
	}
	if timed == nil {
		t.Fatal("timed event was not imported")
	}
	if timed.AllDay || timed.StartTime != "09:00" || timed.EndTime != "10:30" ||
		timed.Recurrence != domain.CalendarRecurrenceYearlyDate {
		t.Errorf("timed event = %+v, want 09:00–10:30 yearly", timed)
	}

	// The admin can import into the company-wide calendar.
	companyICS := strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"BEGIN:VEVENT",
		"DTSTART;VALUE=DATE:20261231",
		"SUMMARY:Общий праздник",
		"END:VEVENT",
		"END:VCALENDAR",
	}, "\r\n")
	rec = calendarEventRequest(t, h, http.MethodPost, "/calendar/import", url.Values{
		"content": {companyICS},
		"scope":   {"company"},
	}, admin)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("company import status = %d, want 303", rec.Code)
	}
	companyEvents, err := h.store.CalendarEvents(ctx, 1, admin.ID, "2026-12-31", "2026-12-31")
	if err != nil {
		t.Fatal(err)
	}
	foundCompany := false
	for _, event := range companyEvents {
		if event.Title == "Общий праздник" {
			foundCompany = true
			if event.Kind != domain.CalendarEventCompany || event.UserID != 0 {
				t.Errorf("company import event = %+v, want company-wide", event)
			}
		}
	}
	if !foundCompany {
		t.Error("company-wide event was not imported")
	}

	// An employee cannot force the company scope.
	rec = calendarEventRequest(t, h, http.MethodPost, "/calendar/import", url.Values{
		"content": {companyICS},
		"scope":   {"company"},
	}, employee)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("employee company-scope import status = %d, want 303", rec.Code)
	}
	events, err = h.store.CalendarEvents(ctx, 1, employee.ID, "2026-12-31", "2026-12-31")
	if err != nil {
		t.Fatal(err)
	}
	employeePersonal := 0
	for _, event := range events {
		if event.Title == "Общий праздник" && event.UserID == employee.ID &&
			event.Kind == domain.CalendarEventPersonal {
			employeePersonal++
		}
		if event.Title == "Общий праздник" && event.UserID == 0 &&
			event.Kind == domain.CalendarEventCompany {
			continue
		}
	}
	if employeePersonal != 1 {
		t.Errorf("employee import created %d personal events, want 1", employeePersonal)
	}
}

func TestCalendarImportUploadAndErrors(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()
	employee, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}

	ics := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\n" +
		"DTSTART;VALUE=DATE:20261224\r\nSUMMARY:Из файла\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "calendar.ics")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = part.Write([]byte(ics)); err != nil {
		t.Fatal(err)
	}
	if err = writer.WriteField("scope", "personal"); err != nil {
		t.Fatal(err)
	}
	if err = writer.Close(); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/calendar/import", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req = addTestUser(req, sessionForUser(employee), "csrf-token")
	rec := httptest.NewRecorder()
	h.calendarImport(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("upload status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); !strings.Contains(location, "imported=1") {
		t.Errorf("upload Location = %q, want imported=1", location)
	}

	events, err := h.store.CalendarEvents(ctx, 1, employee.ID, "2026-12-24", "2026-12-24")
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Title != "Из файла" {
		t.Fatalf("uploaded events = %+v, want one event", events)
	}

	rec = calendarEventRequest(t, h, http.MethodPost, "/calendar/import", url.Values{
		"content": {""},
	}, employee)
	if rec.Code != http.StatusSeeOther ||
		!strings.Contains(rec.Header().Get("Location"), "import_error=no_file") {
		t.Errorf("empty import = %d %q, want redirect no_file", rec.Code, rec.Header().Get("Location"))
	}

	rec = calendarEventRequest(t, h, http.MethodPost, "/calendar/import", url.Values{
		"content": {"просто текст"},
	}, employee)
	if rec.Code != http.StatusSeeOther ||
		!strings.Contains(rec.Header().Get("Location"), "import_error=bad_file") {
		t.Errorf("bad import = %d %q, want redirect bad_file", rec.Code, rec.Header().Get("Location"))
	}
}

func TestCalendarPageShowsICSControls(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	employee, err := h.store.UserByID(context.Background(), 2)
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/calendar?view=week&date=2026-12-16", nil)
	req = addTestUser(req, sessionForUser(employee), "csrf-token")
	rec := httptest.NewRecorder()
	h.calendarPage(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}

	body := rec.Body.String()
	for _, fragment := range []string{
		`href="/calendar/export.ics"`,
		`action="/calendar/import"`,
		`enctype="multipart/form-data"`,
		"Экспорт .ics",
		"Импорт из Google Календаря",
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("calendar page does not contain %q", fragment)
		}
	}
}
