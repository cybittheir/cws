package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

func sidebarTestSession(t *testing.T, h *Handler, userID int) domain.SessionContext {
	t.Helper()

	ctx := context.Background()
	user, err := h.store.UserByID(ctx, userID)
	if err != nil {
		t.Fatalf("UserByID(%d) = %v", userID, err)
	}

	company, err := h.store.GetCompany(ctx, 1)
	if err != nil {
		t.Fatalf("GetCompany() = %v", err)
	}

	session := sessionForUser(user)
	session.Company = &company

	return session
}

func setSidebarBirthday(t *testing.T, h *Handler, userID int, birthday string, show bool) {
	t.Helper()

	ctx := context.Background()
	entry, err := h.store.EmployeeByUser(ctx, 1, userID)
	if err != nil {
		t.Fatalf("EmployeeByUser() = %v", err)
	}

	if _, err := h.store.UpdateOwnContacts(ctx, userID, 1, 1, repository.ContactUpdate{
		Birthday:     birthday,
		ShowBirthday: show,
		Version:      entry.Employee.Version,
	}); err != nil {
		t.Fatalf("UpdateOwnContacts() = %v", err)
	}
}

func sidebarWidgetByTitle(widgets []SidebarWidget, title string) (SidebarWidget, bool) {
	for _, widget := range widgets {
		if widget.Title == title {
			return widget, true
		}
	}

	return SidebarWidget{}, false
}

func saveSidebarNotificationRules(
	t *testing.T,
	h *Handler,
	mutate func(*domain.CompanySettings),
) {
	t.Helper()

	ctx := context.Background()
	settings, err := h.store.CompanySettings(ctx, 1)
	if err != nil {
		t.Fatalf("CompanySettings() = %v", err)
	}

	mutate(&settings)

	if err := h.store.SaveCompanySettings(ctx, "test", settings); err != nil {
		t.Fatalf("SaveCompanySettings() = %v", err)
	}
}

func TestSidebarBirthdayWidgetUsesCompanyTimeZoneAndLayers(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	// 20:00 UTC on 14 December is already 15 December in Vladivostok (UTC+10).
	h.now = func() time.Time {
		return time.Date(2026, 12, 14, 20, 0, 0, 0, time.UTC)
	}

	setSidebarBirthday(t, h, 2, "1990-12-15", true)
	session := sidebarTestSession(t, h, 2)

	// A birthday tomorrow must not show today.
	setSidebarBirthday(t, h, 2, "1990-12-16", true)
	session = sidebarTestSession(t, h, 2)
	if _, ok := sidebarWidgetByTitle(h.sidebarWidgets(context.Background(), session), "Дни рождения"); ok {
		t.Fatal("a birthday tomorrow must not be shown")
	}

	setSidebarBirthday(t, h, 2, "1990-12-15", true)
	session = sidebarTestSession(t, h, 2)

	widgets := h.sidebarWidgets(context.Background(), session)
	birthday, ok := sidebarWidgetByTitle(widgets, "Дни рождения")
	if !ok {
		t.Fatalf("birthday widget missing: %+v", widgets)
	}
	if len(birthday.Items) != 1 || birthday.Items[0] != "15 декабря — Петров И." {
		t.Fatalf("birthday items = %v", birthday.Items)
	}

	// Hiding the birthday calendar layer must not hide the sidebar widget.
	if err := h.store.UpdateUserCalendarLayers(context.Background(), 2, domain.CalendarLayerBirthdays); err != nil {
		t.Fatal(err)
	}
	session = sidebarTestSession(t, h, 2)
	if _, ok := sidebarWidgetByTitle(h.sidebarWidgets(context.Background(), session), "Дни рождения"); !ok {
		t.Fatal("hidden birthday layer must not hide the widget")
	}

	// The company calendar switch must not hide the widget either.
	settings := domain.DefaultCalendarSettings(1)
	settings.ShowBirthdays = false
	if err := h.store.SaveCalendarSettings(context.Background(), 1, settings); err != nil {
		t.Fatal(err)
	}
	session = sidebarTestSession(t, h, 2)
	if _, ok := sidebarWidgetByTitle(h.sidebarWidgets(context.Background(), session), "Дни рождения"); !ok {
		t.Fatal("ShowBirthdays=false must not hide the widget")
	}

	// The separate personal widget toggle hides all sidebar widgets.
	if err := h.store.UpdateUserCalendarLayers(context.Background(), 2, ""); err != nil {
		t.Fatal(err)
	}
	if err := h.store.UpdateUserSettings(
		context.Background(), 2, "", false, false, false, false, false, false, false,
		false, false, false,
	); err != nil {
		t.Fatal(err)
	}
	session = sidebarTestSession(t, h, 2)
	if widgets := h.sidebarWidgets(context.Background(), session); len(widgets) != 0 {
		t.Fatalf("disabled sidebar widgets = %+v, want none", widgets)
	}
}

func TestSidebarBirthdayWidgetHiddenWhenEmpty(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	h.now = func() time.Time {
		return time.Date(2026, 12, 15, 1, 0, 0, 0, time.UTC)
	}

	session := sidebarTestSession(t, h, 2)
	widgets := h.sidebarWidgets(context.Background(), session)
	if len(widgets) != 0 {
		t.Fatalf("empty sidebar widgets = %+v, want none", widgets)
	}

	// A hidden birthday must not show even on the birthday date.
	setSidebarBirthday(t, h, 2, "1990-12-15", false)
	session = sidebarTestSession(t, h, 2)
	if len(h.sidebarWidgets(context.Background(), session)) != 0 {
		t.Fatal("private birthday must not appear in the sidebar")
	}
}

func TestSidebarVacationWidgetRespectsLayersAndHorizon(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	h.now = func() time.Time {
		return time.Date(2026, 12, 14, 1, 0, 0, 0, time.UTC)
	}
	ctx := context.Background()
	saveSidebarNotificationRules(t, h, func(settings *domain.CompanySettings) {
		settings.VacationReminderDays = 30
	})

	if _, err := h.store.CreateVacationPeriod(ctx, 2, 1, 2, domain.VacationPeriodInput{
		PlannedStart: "2026-12-20",
		PlannedEnd:   "2026-12-27",
		Comment:      "own",
	}); err != nil {
		t.Fatalf("CreateVacationPeriod(own) = %v", err)
	}
	if _, err := h.store.CreateVacationPeriod(ctx, 1, 1, 1, domain.VacationPeriodInput{
		PlannedStart: "2026-12-16",
		PlannedEnd:   "2026-12-18",
		Comment:      "colleague",
	}); err != nil {
		t.Fatalf("CreateVacationPeriod(colleague) = %v", err)
	}
	// Outside the 30-day horizon: starts on 1 February 2027.
	if _, err := h.store.CreateVacationPeriod(ctx, 2, 1, 2, domain.VacationPeriodInput{
		PlannedStart: "2027-02-01",
		PlannedEnd:   "2027-02-05",
		Comment:      "far future",
	}); err != nil {
		t.Fatalf("CreateVacationPeriod(far) = %v", err)
	}

	// Both layers visible: colleague first (16 Dec), then own (20 Dec).
	session := sidebarTestSession(t, h, 2)
	vacation, ok := sidebarWidgetByTitle(
		h.sidebarWidgets(ctx, session), "Отпуска",
	)
	if !ok {
		t.Fatal("vacation widget missing")
	}
	wantAll := []string{
		"16 декабря — 18 декабря — Петрова А.",
		"20 декабря — 27 декабря — Мой отпуск",
	}
	if len(vacation.Items) != len(wantAll) {
		t.Fatalf("vacation items = %v, want %v", vacation.Items, wantAll)
	}
	for i, want := range wantAll {
		if vacation.Items[i] != want {
			t.Errorf("vacation item %d = %q, want %q", i, vacation.Items[i], want)
		}
	}

	// Hiding the vacation or personal calendar layers must not affect the
	// vacation sidebar widget: it always shows all upcoming published periods.
	if err := h.store.UpdateUserCalendarLayers(ctx, 2, domain.CalendarLayerVacations); err != nil {
		t.Fatal(err)
	}
	session = sidebarTestSession(t, h, 2)
	vacation, ok = sidebarWidgetByTitle(h.sidebarWidgets(ctx, session), "Отпуска")
	if !ok || len(vacation.Items) != 2 {
		t.Fatalf("vacation layer hidden items = %v, want both periods", vacation.Items)
	}

	if err := h.store.UpdateUserCalendarLayers(ctx, 2, domain.CalendarLayerPersonal); err != nil {
		t.Fatal(err)
	}
	session = sidebarTestSession(t, h, 2)
	vacation, ok = sidebarWidgetByTitle(h.sidebarWidgets(ctx, session), "Отпуска")
	if !ok || len(vacation.Items) != 2 {
		t.Fatalf("personal layer hidden items = %v, want both periods", vacation.Items)
	}

	if err := h.store.UpdateUserCalendarLayers(
		ctx, 2, domain.CalendarLayerPersonal+","+domain.CalendarLayerVacations,
	); err != nil {
		t.Fatal(err)
	}
	session = sidebarTestSession(t, h, 2)
	vacation, ok = sidebarWidgetByTitle(h.sidebarWidgets(ctx, session), "Отпуска")
	if !ok || len(vacation.Items) != 2 {
		t.Fatal("both calendar layers hidden must not hide the vacation widget")
	}
}

func TestSidebarBirthdayWidgetUsesNotificationAdvanceWindow(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	// 20:00 UTC on 14 December is 15 December in Vladivostok (UTC+10).
	h.now = func() time.Time {
		return time.Date(2026, 12, 14, 20, 0, 0, 0, time.UTC)
	}
	setSidebarBirthday(t, h, 2, "1990-12-17", true)
	ctx := context.Background()

	// Advance notifications are off by default: only today's birthdays show.
	session := sidebarTestSession(t, h, 2)
	if _, ok := sidebarWidgetByTitle(h.sidebarWidgets(ctx, session), "Дни рождения"); ok {
		t.Fatal("a birthday in 2 days must be hidden without the advance rule")
	}

	// The widget repeats the organization's advance window even when e-mail
	// delivery is disabled and regardless of the once/every-day notification mode.
	saveSidebarNotificationRules(t, h, func(settings *domain.CompanySettings) {
		settings.SMTPEnabled = false
		settings.BirthdayAdvanceEnabled = true
		settings.BirthdayAdvanceDays = 2
		settings.BirthdayAdvanceEveryDay = false
	})

	session = sidebarTestSession(t, h, 2)
	birthday, ok := sidebarWidgetByTitle(h.sidebarWidgets(ctx, session), "Дни рождения")
	if !ok {
		t.Fatal("birthday widget must show birthdays within the advance window")
	}
	if len(birthday.Items) != 1 || birthday.Items[0] != "17 декабря — Петров И." {
		t.Fatalf("birthday items = %v", birthday.Items)
	}

	saveSidebarNotificationRules(t, h, func(settings *domain.CompanySettings) {
		settings.BirthdayAdvanceDays = 1
	})
	if _, ok := sidebarWidgetByTitle(h.sidebarWidgets(ctx, session), "Дни рождения"); ok {
		t.Fatal("a birthday beyond the advance window must be hidden")
	}
}

func TestSidebarVacationWidgetUsesNotificationReminderWindow(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	h.now = func() time.Time {
		return time.Date(2026, 12, 14, 1, 0, 0, 0, time.UTC)
	}
	ctx := context.Background()

	// An ongoing vacation and one starting 6 days ahead.
	if _, err := h.store.CreateVacationPeriod(ctx, 2, 1, 2, domain.VacationPeriodInput{
		PlannedStart: "2026-12-12",
		PlannedEnd:   "2026-12-16",
		Comment:      "ongoing",
	}); err != nil {
		t.Fatalf("CreateVacationPeriod(ongoing) = %v", err)
	}
	if _, err := h.store.CreateVacationPeriod(ctx, 2, 1, 2, domain.VacationPeriodInput{
		PlannedStart: "2026-12-20",
		PlannedEnd:   "2026-12-27",
		Comment:      "future",
	}); err != nil {
		t.Fatalf("CreateVacationPeriod(future) = %v", err)
	}

	// Vacation reminders are off (0) and mailing is disabled: the widget still
	// shows vacations that are ongoing today.
	session := sidebarTestSession(t, h, 2)
	vacation, ok := sidebarWidgetByTitle(h.sidebarWidgets(ctx, session), "Отпуска")
	if !ok {
		t.Fatal("ongoing vacation must be shown even when notifications are disabled")
	}
	if len(vacation.Items) != 1 || vacation.Items[0] != "12 декабря — 16 декабря — Мой отпуск" {
		t.Fatalf("ongoing vacation items = %v", vacation.Items)
	}

	// A 3-day window still does not cover the vacation starting in 6 days.
	saveSidebarNotificationRules(t, h, func(settings *domain.CompanySettings) {
		settings.SMTPEnabled = false
		settings.VacationReminderDays = 3
		settings.VacationReminderEveryDay = true
	})
	vacation, ok = sidebarWidgetByTitle(h.sidebarWidgets(ctx, session), "Отпуска")
	if !ok || len(vacation.Items) != 1 {
		t.Fatalf("3-day window items = %v", vacation.Items)
	}

	// A 6-day window includes both the ongoing and the upcoming vacation.
	saveSidebarNotificationRules(t, h, func(settings *domain.CompanySettings) {
		settings.VacationReminderDays = 6
	})
	vacation, ok = sidebarWidgetByTitle(h.sidebarWidgets(ctx, session), "Отпуска")
	if !ok || len(vacation.Items) != 2 {
		t.Fatalf("6-day window items = %v", vacation.Items)
	}
	if vacation.Items[0] != "12 декабря — 16 декабря — Мой отпуск" ||
		vacation.Items[1] != "20 декабря — 27 декабря — Мой отпуск" {
		t.Fatalf("6-day window items = %v", vacation.Items)
	}
}

func TestSidebarWidgetsShowCurrentItemsWhenNotificationsDisabled(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	// 20:00 UTC on 14 December is 15 December in Vladivostok (UTC+10).
	h.now = func() time.Time {
		return time.Date(2026, 12, 14, 20, 0, 0, 0, time.UTC)
	}
	ctx := context.Background()

	// No SMTP, no Mattermost, no advance/reminder windows configured.
	saveSidebarNotificationRules(t, h, func(settings *domain.CompanySettings) {
		settings.SMTPEnabled = false
		settings.MattermostURL = ""
		settings.MattermostTokenEnc = ""
		settings.BirthdayAdvanceEnabled = false
		settings.VacationReminderDays = 0
	})

	setSidebarBirthday(t, h, 2, "1990-12-15", true)
	if _, err := h.store.CreateVacationPeriod(ctx, 2, 1, 2, domain.VacationPeriodInput{
		PlannedStart: "2026-12-14",
		PlannedEnd:   "2026-12-18",
	}); err != nil {
		t.Fatalf("CreateVacationPeriod() = %v", err)
	}

	session := sidebarTestSession(t, h, 2)
	widgets := h.sidebarWidgets(ctx, session)

	birthday, ok := sidebarWidgetByTitle(widgets, "Дни рождения")
	if !ok || len(birthday.Items) != 1 || birthday.Items[0] != "15 декабря — Петров И." {
		t.Fatalf("birthday widget when notifications disabled = %+v", birthday)
	}

	vacation, ok := sidebarWidgetByTitle(widgets, "Отпуска")
	if !ok || len(vacation.Items) != 1 ||
		vacation.Items[0] != "14 декабря — 18 декабря — Мой отпуск" {
		t.Fatalf("vacation widget when notifications disabled = %+v", vacation)
	}
}

func TestSidebarWidgetsRenderOnDirectoryPage(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	h.now = func() time.Time {
		return time.Date(2026, 12, 14, 20, 0, 0, 0, time.UTC)
	}
	ctx := context.Background()
	saveSidebarNotificationRules(t, h, func(settings *domain.CompanySettings) {
		settings.VacationReminderDays = 30
	})

	setSidebarBirthday(t, h, 2, "1990-12-15", true)
	if _, err := h.store.CreateVacationPeriod(ctx, 2, 1, 2, domain.VacationPeriodInput{
		PlannedStart: "2026-12-20",
		PlannedEnd:   "2026-12-27",
	}); err != nil {
		t.Fatal(err)
	}

	session := sidebarTestSession(t, h, 2)
	req := httptest.NewRequest(http.MethodGet, "/directory", nil)
	req = addTestUser(req, session, "csrf-token")
	rec := httptest.NewRecorder()
	h.directory(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("directory status = %d, want 200; body:\n%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, fragment := range []string{
		`class="widget widget-birthdays"`,
		`class="widget widget-vacations"`,
		`<small>Дни рождения</small>`,
		`<li>15 декабря — Петров И.</li>`,
		`<small>Отпуска</small>`,
		`<li>20 декабря — 27 декабря — Мой отпуск</li>`,
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("directory page does not contain %q", fragment)
		}
	}

	// A page without any data must not render an empty widget block.
	empty := newFormTestHandler(t, testConfig(t, nil))
	empty.now = h.now
	emptySession := sidebarTestSession(t, empty, 2)
	req = httptest.NewRequest(http.MethodGet, "/directory", nil)
	req = addTestUser(req, emptySession, "csrf-token")
	rec = httptest.NewRecorder()
	empty.directory(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("empty directory status = %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), `class="widget `) {
		t.Error("sidebar with no widgets must not render the widget block")
	}
}
