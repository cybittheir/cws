package sqlite

import (
	"context"
	"errors"
	"testing"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

func TestCalendarSettingsDefaultsAndRoundTrip(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	settings, found, err := store.CalendarSettings(ctx, 1)
	if err != nil {
		t.Fatalf("CalendarSettings() = %v, want nil", err)
	}
	if found {
		t.Fatal("settings found before saving, want default")
	}
	if settings.WeekStart != domain.CalendarWeekStartMonday {
		t.Errorf("default WeekStart = %d, want Monday", settings.WeekStart)
	}
	if !settings.ShowBirthdays || !settings.ShowEvents {
		t.Error("default layers must be enabled")
	}

	settings.WeekStart = domain.CalendarWeekStartSunday
	settings.ShowWeekends = false
	settings.ShowHolidays = false

	if err = store.SaveCalendarSettings(ctx, 1, settings); err != nil {
		t.Fatalf("SaveCalendarSettings() = %v, want nil", err)
	}

	saved, found, err := store.CalendarSettings(ctx, 1)
	if err != nil {
		t.Fatalf("CalendarSettings() after save = %v, want nil", err)
	}
	if !found {
		t.Fatal("settings not found after save")
	}
	if saved.WeekStart != domain.CalendarWeekStartSunday {
		t.Errorf("WeekStart = %d, want Sunday", saved.WeekStart)
	}
	if saved.ShowWeekends || saved.ShowHolidays {
		t.Error("disabled layers came back enabled")
	}
}

func TestCalendarDaysAreScopedToCompany(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	alpha := domain.CalendarDayInput{
		Date: "2026-01-01",
		Kind: domain.CalendarDayPublicHoliday,
		Name: "Новый год",
	}
	beta := domain.CalendarDayInput{
		Date: "2026-01-01",
		Kind: domain.CalendarDayMandatoryOff,
		Name: "Выходной",
	}

	if _, err := store.SaveCalendarDay(ctx, 1, 1, alpha); err != nil {
		t.Fatalf("SaveCalendarDay(alpha) = %v, want nil", err)
	}
	if _, err := store.SaveCalendarDay(ctx, 1, 2, beta); err != nil {
		t.Fatalf("SaveCalendarDay(beta) = %v, want nil", err)
	}

	alphaDays, err := store.CalendarDays(ctx, 1, "2026-01-01", "2026-12-31")
	if err != nil {
		t.Fatalf("CalendarDays(alpha) = %v, want nil", err)
	}
	if len(alphaDays) != 1 || alphaDays[0].Name != "Новый год" {
		t.Fatalf("alpha days = %+v, want only Новый год", alphaDays)
	}

	betaDays, err := store.CalendarDays(ctx, 2, "2026-01-01", "2026-12-31")
	if err != nil {
		t.Fatalf("CalendarDays(beta) = %v, want nil", err)
	}
	if len(betaDays) != 1 || betaDays[0].Name != "Выходной" {
		t.Fatalf("beta days = %+v, want only Выходной", betaDays)
	}

	if err = store.DeleteCalendarDay(ctx, 1, 2, alphaDays[0].ID); !errors.Is(err, repository.ErrCalendarDayNotFound) {
		t.Errorf("cross-company delete error = %v, want ErrCalendarDayNotFound", err)
	}
}

func TestCalendarEventsRespectCompanyAndOwner(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	personal, err := store.CreateCalendarEvent(ctx, 1, 1, domain.CalendarEventInput{
		Title:     "Личное",
		DateStart: "2026-12-16",
		DateEnd:   "2026-12-16",
		Kind:      domain.CalendarEventPersonal,
	})
	if err != nil {
		t.Fatalf("create personal event: %v", err)
	}

	company, err := store.CreateCalendarEvent(ctx, 1, 1, domain.CalendarEventInput{
		Title:     "Корпоратив",
		DateStart: "2026-12-20",
		DateEnd:   "2026-12-21",
		Kind:      domain.CalendarEventCompany,
	})
	if err != nil {
		t.Fatalf("create company event: %v", err)
	}

	other, err := store.CreateCalendarEvent(ctx, 2, 1, domain.CalendarEventInput{
		Title:     "Чужое",
		DateStart: "2026-12-18",
		DateEnd:   "2026-12-18",
		Kind:      domain.CalendarEventPersonal,
	})
	if err != nil {
		t.Fatalf("create second user event: %v", err)
	}

	events, err := store.CalendarEvents(ctx, 1, 1, "2026-12-01", "2026-12-31")
	if err != nil {
		t.Fatalf("CalendarEvents(user 1) = %v, want nil", err)
	}
	if len(events) != 3 {
		t.Fatalf("user 1 sees %d events, want 3: %+v", len(events), events)
	}

	seen := map[int]bool{}
	for _, event := range events {
		seen[event.ID] = true
	}
	if !seen[personal.ID] || !seen[company.ID] {
		t.Errorf("user 1 events = %+v, want personal %d and company %d", events, personal.ID, company.ID)
	}
	if !seen[other.ID] {
		t.Errorf("user 1 must see colleague's personal event %d for presence", other.ID)
	}

	// The owner can still load and update their event; the colleague cannot
	// load it through the per-user accessor used for editing.
	if _, err = store.CalendarEvent(ctx, 1, 1, other.ID); !errors.Is(err, repository.ErrCalendarEventNotFound) {
		t.Errorf("user 1 loading colleague's personal event error = %v, want ErrCalendarEventNotFound", err)
	}

	empty, err := store.CalendarEvents(ctx, 2, 2, "2026-12-01", "2026-12-31")
	if err != nil {
		t.Fatalf("CalendarEvents(other company) = %v, want nil", err)
	}
	if len(empty) != 0 {
		t.Errorf("company 2 sees %d events, want 0: %+v", len(empty), empty)
	}

	if _, err = store.UpdateCalendarEvent(ctx, 2, 1, 2, personal.ID, domain.CalendarEventInput{
		Title:     "Подмена",
		DateStart: "2026-12-16",
		DateEnd:   "2026-12-16",
		Kind:      domain.CalendarEventPersonal,
	}); !errors.Is(err, repository.ErrCalendarEventNotFound) {
		t.Errorf("cross-owner update error = %v, want ErrCalendarEventNotFound", err)
	}

	if err = store.DeleteCalendarEvent(ctx, 2, 1, 2, personal.ID); !errors.Is(err, repository.ErrCalendarEventNotFound) {
		t.Errorf("cross-owner delete error = %v, want ErrCalendarEventNotFound", err)
	}
}

func TestCalendarEventKindChangeMovesOwnership(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	personal, err := store.CreateCalendarEvent(ctx, 1, 1, domain.CalendarEventInput{
		Title:     "Событие",
		DateStart: "2026-12-16",
		DateEnd:   "2026-12-16",
		Kind:      domain.CalendarEventPersonal,
	})
	if err != nil {
		t.Fatalf("create personal event: %v", err)
	}

	company, err := store.UpdateCalendarEvent(ctx, 1, 1, personal.UserID, personal.ID,
		domain.CalendarEventInput{
			Title:     "Корпоратив",
			DateStart: "2026-12-16",
			DateEnd:   "2026-12-16",
			Kind:      domain.CalendarEventCompany,
		})
	if err != nil {
		t.Fatalf("personal -> company: %v", err)
	}
	if company.UserID != 0 || company.Kind != domain.CalendarEventCompany {
		t.Errorf("event after conversion = %+v, want company-wide", company)
	}

	// A company-wide event can be loaded by any user, and an admin may move it
	// back to a personal event owned by the actor.
	if _, err = store.CalendarEvent(ctx, 1, 2, company.ID); err != nil {
		t.Errorf("other user cannot load company event: %v", err)
	}

	back, err := store.UpdateCalendarEvent(ctx, 1, 1, 0, company.ID,
		domain.CalendarEventInput{
			Title:     "Личное",
			DateStart: "2026-12-16",
			DateEnd:   "2026-12-16",
			Kind:      domain.CalendarEventPersonal,
		})
	if err != nil {
		t.Fatalf("company -> personal: %v", err)
	}
	if back.UserID != 1 {
		t.Errorf("event owner after second conversion = %d, want 1", back.UserID)
	}
}

func TestCalendarRejectsInvalidInput(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if _, err := store.SaveCalendarDay(ctx, 1, 1, domain.CalendarDayInput{
		Date: "16.12.2026",
		Kind: domain.CalendarDayPublicHoliday,
	}); !errors.Is(err, repository.ErrCalendarDayInvalid) {
		t.Errorf("invalid day error = %v, want ErrCalendarDayInvalid", err)
	}

	if _, err := store.CreateCalendarEvent(ctx, 1, 1, domain.CalendarEventInput{
		Title:     "Событие",
		DateStart: "2026-12-20",
		DateEnd:   "2026-12-19",
		Kind:      domain.CalendarEventPersonal,
	}); !errors.Is(err, repository.ErrCalendarEventInvalid) {
		t.Errorf("invalid event dates error = %v, want ErrCalendarEventInvalid", err)
	}
}

func TestCalendarRecurrenceRoundTrip(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	event, err := store.CreateCalendarEvent(ctx, 1, 1, domain.CalendarEventInput{
		Title:             "День компании",
		DateStart:         "2020-12-16",
		DateEnd:           "2020-12-16",
		Kind:              domain.CalendarEventCompany,
		Recurrence:        domain.CalendarRecurrenceYearlyDate,
		RecurrenceMonth:   12,
		RecurrenceWeekday: 3,
		RecurrenceNth:     2,
		RemindDaysBefore:  7,
	})
	if err != nil {
		t.Fatalf("CreateCalendarEvent() = %v, want nil", err)
	}
	if event.Recurrence != domain.CalendarRecurrenceYearlyDate ||
		event.RemindDaysBefore != 7 {
		t.Errorf("created event = %+v, want recurrence and reminder saved", event)
	}

	events, err := store.CalendarEvents(ctx, 1, 1, "2026-12-01", "2026-12-31")
	if err != nil {
		t.Fatalf("CalendarEvents() = %v, want nil", err)
	}
	if len(events) != 1 || events[0].ID != event.ID {
		t.Errorf("recurring event outside range = %+v, want the anchor event", events)
	}

	updated, err := store.UpdateCalendarEvent(ctx, 1, 1, 0, event.ID,
		domain.CalendarEventInput{
			Title:      "Без повтора",
			DateStart:  "2026-12-16",
			DateEnd:    "2026-12-16",
			Kind:       domain.CalendarEventCompany,
			Recurrence: domain.CalendarRecurrenceNone,
		})
	if err != nil {
		t.Fatalf("UpdateCalendarEvent() = %v, want nil", err)
	}
	if updated.Recurrence != domain.CalendarRecurrenceNone || updated.RemindDaysBefore != 0 {
		t.Errorf("updated event = %+v, want recurrence and reminder cleared", updated)
	}
}

func TestCalendarTimedEventAndHiddenDetailsRoundTrip(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	event, err := store.CreateCalendarEvent(ctx, 1, 1, domain.CalendarEventInput{
		Title:       "Приём",
		Description: "Описание",
		DateStart:   "2026-12-16",
		DateEnd:     "2026-12-16",
		AllDay:      false,
		StartTime:   "09:30",
		EndTime:     "11:00",
		HideDetails: true,
		Kind:        domain.CalendarEventPersonal,
	})
	if err != nil {
		t.Fatalf("CreateCalendarEvent(timed) = %v, want nil", err)
	}
	if event.AllDay || event.StartTime != "09:30" || event.EndTime != "11:00" || !event.HideDetails {
		t.Errorf("created timed event = %+v", event)
	}

	loaded, err := store.CalendarEvent(ctx, 1, 1, event.ID)
	if err != nil {
		t.Fatalf("CalendarEvent() = %v, want nil", err)
	}
	if loaded.AllDay || loaded.StartTime != "09:30" || loaded.EndTime != "11:00" || !loaded.HideDetails {
		t.Errorf("loaded timed event = %+v", loaded)
	}

	// Company-wide events never hide details.
	company, err := store.CreateCalendarEvent(ctx, 1, 1, domain.CalendarEventInput{
		Title:       "Корпоратив",
		DateStart:   "2026-12-20",
		DateEnd:     "2026-12-20",
		AllDay:      false,
		StartTime:   "18:00",
		EndTime:     "20:00",
		HideDetails: true,
		Kind:        domain.CalendarEventCompany,
	})
	if err != nil {
		t.Fatalf("CreateCalendarEvent(company) = %v, want nil", err)
	}
	if company.HideDetails {
		t.Error("company-wide event must not hide details")
	}

	updated, err := store.UpdateCalendarEvent(ctx, 1, 1, event.UserID, event.ID,
		domain.CalendarEventInput{
			Title:     "Снова весь день",
			DateStart: "2026-12-17",
			DateEnd:   "2026-12-17",
			AllDay:    true,
			Kind:      domain.CalendarEventPersonal,
		})
	if err != nil {
		t.Fatalf("UpdateCalendarEvent(all-day) = %v, want nil", err)
	}
	if !updated.AllDay || updated.StartTime != "" || updated.EndTime != "" || updated.HideDetails {
		t.Errorf("updated all-day event = %+v", updated)
	}

	for _, input := range []domain.CalendarEventInput{
		{
			Title: "Без времени", DateStart: "2026-12-16", DateEnd: "2026-12-16",
			AllDay: false, StartTime: "09:00", Kind: domain.CalendarEventPersonal,
		},
		{
			Title: "Конец раньше", DateStart: "2026-12-16", DateEnd: "2026-12-16",
			AllDay: false, StartTime: "10:00", EndTime: "09:00",
			Kind: domain.CalendarEventPersonal,
		},
		{
			Title: "Несколько дней", DateStart: "2026-12-16", DateEnd: "2026-12-17",
			AllDay: false, StartTime: "10:00", EndTime: "11:00",
			Kind: domain.CalendarEventPersonal,
		},
	} {
		if _, err = store.CreateCalendarEvent(ctx, 1, 1, input); !errors.Is(err, repository.ErrCalendarEventInvalid) {
			t.Errorf("invalid timed event %+v error = %v, want ErrCalendarEventInvalid", input, err)
		}
	}
}

func TestCalendarRejectsInvalidRecurrence(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	_, err := store.CreateCalendarEvent(ctx, 1, 1, domain.CalendarEventInput{
		Title:      "Событие",
		DateStart:  "2026-12-16",
		DateEnd:    "2026-12-17",
		Kind:       domain.CalendarEventPersonal,
		Recurrence: domain.CalendarRecurrenceYearlyDate,
	})
	if !errors.Is(err, repository.ErrCalendarEventInvalid) {
		t.Errorf("multi-day recurring event error = %v, want ErrCalendarEventInvalid", err)
	}
}

func TestUserCalendarLayersRoundTrip(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.UpdateUserCalendarLayers(ctx, 1, "birthdays,memorable"); err != nil {
		t.Fatalf("UpdateUserCalendarLayers() = %v, want nil", err)
	}

	user, err := store.UserByID(ctx, 1)
	if err != nil {
		t.Fatalf("UserByID() = %v, want nil", err)
	}
	if user.CalendarHiddenLayers != "birthdays,memorable" {
		t.Errorf("CalendarHiddenLayers = %q, want saved layers", user.CalendarHiddenLayers)
	}
}

func TestMigrationsSkipDownFiles(t *testing.T) {
	store := openTestStore(t)

	var downCount int
	if err := store.db.QueryRow(`
SELECT count(*) FROM schema_migrations WHERE version LIKE '%.down.sql'
`).Scan(&downCount); err != nil {
		t.Fatalf("query schema_migrations: %v", err)
	}
	if downCount != 0 {
		t.Errorf("down migrations applied = %d, want 0", downCount)
	}

	var calendarTables int
	if err := store.db.QueryRow(`
SELECT count(*) FROM sqlite_master
WHERE type = 'table'
AND name IN ('calendar_settings', 'calendar_days', 'calendar_events')
`).Scan(&calendarTables); err != nil {
		t.Fatalf("query calendar tables: %v", err)
	}
	if calendarTables != 3 {
		t.Errorf("calendar tables = %d, want 3", calendarTables)
	}
}

func TestIsUpMigration(t *testing.T) {
	cases := map[string]bool{
		"000001_init.sql":                       true,
		"000023_offboarding_templates.up.sql":   true,
		"000023_offboarding_templates.down.sql": false,
		"notes.txt":                             false,
	}

	for name, want := range cases {
		if got := isUpMigration(name); got != want {
			t.Errorf("isUpMigration(%q) = %v, want %v", name, got, want)
		}
	}
}
