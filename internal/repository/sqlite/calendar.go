package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

func (s *Store) CalendarSettings(
	ctx context.Context,
	companyID int,
) (domain.CalendarSettings, bool, error) {
	var (
		weekStart     int
		showWeekends  int
		showHolidays  int
		showBirthdays int
		showEvents    int
	)

	err := s.db.QueryRowContext(ctx, `
SELECT week_start, show_weekends, show_holidays, show_birthdays, show_events
FROM calendar_settings
WHERE company_id = ?
`, companyID).Scan(
		&weekStart,
		&showWeekends,
		&showHolidays,
		&showBirthdays,
		&showEvents,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.DefaultCalendarSettings(companyID), false, nil
	}
	if err != nil {
		return domain.CalendarSettings{}, false, err
	}

	return domain.CalendarSettings{
		CompanyID:     companyID,
		WeekStart:     normalizeWeekStart(weekStart),
		ShowWeekends:  showWeekends != 0,
		ShowHolidays:  showHolidays != 0,
		ShowBirthdays: showBirthdays != 0,
		ShowEvents:    showEvents != 0,
	}, true, nil
}

func (s *Store) SaveCalendarSettings(
	ctx context.Context,
	actorUserID int,
	settings domain.CalendarSettings,
) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO calendar_settings (
	company_id, week_start, show_weekends, show_holidays, show_birthdays,
	show_events, updated_at, updated_by_user_id
)
VALUES (?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP, ?)
ON CONFLICT(company_id) DO UPDATE SET
	week_start = excluded.week_start,
	show_weekends = excluded.show_weekends,
	show_holidays = excluded.show_holidays,
	show_birthdays = excluded.show_birthdays,
	show_events = excluded.show_events,
	updated_at = CURRENT_TIMESTAMP,
	updated_by_user_id = excluded.updated_by_user_id
`, settings.CompanyID, normalizeWeekStart(settings.WeekStart),
		boolInt(settings.ShowWeekends), boolInt(settings.ShowHolidays),
		boolInt(settings.ShowBirthdays), boolInt(settings.ShowEvents),
		actorUserID,
	)
	if err != nil {
		return err
	}

	return s.auditCalendar(
		ctx, actorUserID, settings.CompanyID, "calendar.settings_saved",
		"company", settings.CompanyID, "calendar settings updated",
	)
}

func (s *Store) CalendarDays(
	ctx context.Context,
	companyID int,
	from, to string,
) ([]domain.CalendarDay, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, company_id, date, kind, name
FROM calendar_days
WHERE company_id = ? AND date >= ? AND date <= ?
ORDER BY date
`, companyID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var days []domain.CalendarDay

	for rows.Next() {
		var day domain.CalendarDay

		if err := rows.Scan(
			&day.ID, &day.CompanyID, &day.Date, &day.Kind, &day.Name,
		); err != nil {
			return nil, err
		}

		days = append(days, day)
	}

	return days, rows.Err()
}

func (s *Store) CalendarDay(
	ctx context.Context,
	companyID, dayID int,
) (domain.CalendarDay, error) {
	var day domain.CalendarDay

	err := s.db.QueryRowContext(ctx, `
SELECT id, company_id, date, kind, name
FROM calendar_days
WHERE id = ? AND company_id = ?
`, dayID, companyID).Scan(
		&day.ID, &day.CompanyID, &day.Date, &day.Kind, &day.Name,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.CalendarDay{}, repository.ErrCalendarDayNotFound
	}
	if err != nil {
		return domain.CalendarDay{}, err
	}

	return day, nil
}

func (s *Store) SaveCalendarDay(
	ctx context.Context,
	actorUserID, companyID int,
	input domain.CalendarDayInput,
) (domain.CalendarDay, error) {
	input.Date = strings.TrimSpace(input.Date)
	input.Kind = strings.TrimSpace(input.Kind)
	input.Name = strings.TrimSpace(input.Name)

	if err := domain.ValidateCalendarDayInput(input); err != nil {
		return domain.CalendarDay{}, fmt.Errorf("%w: %v", repository.ErrCalendarDayInvalid, err)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.CalendarDay{}, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err = tx.ExecContext(ctx, `
INSERT INTO calendar_days (company_id, date, kind, name)
VALUES (?, ?, ?, ?)
ON CONFLICT(company_id, date) DO UPDATE SET
	kind = excluded.kind,
	name = excluded.name
`, companyID, input.Date, input.Kind, input.Name); err != nil {
		return domain.CalendarDay{}, err
	}

	var day domain.CalendarDay

	if err = tx.QueryRowContext(ctx, `
SELECT id, company_id, date, kind, name
FROM calendar_days
WHERE company_id = ? AND date = ?
`, companyID, input.Date).Scan(
		&day.ID, &day.CompanyID, &day.Date, &day.Kind, &day.Name,
	); err != nil {
		return domain.CalendarDay{}, err
	}

	if err = insertAudit(ctx, tx, actorUserID, companyID,
		"calendar.day_saved", "calendar_day", day.ID, day.Date+" "+day.Kind,
	); err != nil {
		return domain.CalendarDay{}, err
	}

	if err = tx.Commit(); err != nil {
		return domain.CalendarDay{}, err
	}

	return day, nil
}

func (s *Store) DeleteCalendarDay(
	ctx context.Context,
	actorUserID, companyID, dayID int,
) error {
	var date string

	err := s.db.QueryRowContext(ctx, `
SELECT date FROM calendar_days WHERE id = ? AND company_id = ?
`, dayID, companyID).Scan(&date)
	if errors.Is(err, sql.ErrNoRows) {
		return repository.ErrCalendarDayNotFound
	}
	if err != nil {
		return err
	}

	result, err := s.db.ExecContext(ctx, `
DELETE FROM calendar_days WHERE id = ? AND company_id = ?
`, dayID, companyID)
	if err != nil {
		return err
	}

	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed == 0 {
		return repository.ErrCalendarDayNotFound
	}

	return s.auditCalendar(
		ctx, actorUserID, companyID, "calendar.day_deleted",
		"calendar_day", dayID, date,
	)
}

const calendarEventSelect = `
SELECT
	id, company_id, coalesce(user_id, 0), title, description,
	date_start, date_end, all_day, start_time, end_time, hide_details, kind,
	recurrence_kind, recurrence_month, recurrence_weekday, recurrence_nth,
	remind_days_before,
	coalesce(created_by_user_id, 0), created_at, updated_at
FROM calendar_events
`

type calendarEventScanner interface {
	Scan(dest ...any) error
}

func scanCalendarEvent(scanner calendarEventScanner) (domain.CalendarEvent, error) {
	var (
		event       domain.CalendarEvent
		allDay      int
		hideDetails int
	)

	err := scanner.Scan(
		&event.ID,
		&event.CompanyID,
		&event.UserID,
		&event.Title,
		&event.Description,
		&event.DateStart,
		&event.DateEnd,
		&allDay,
		&event.StartTime,
		&event.EndTime,
		&hideDetails,
		&event.Kind,
		&event.Recurrence,
		&event.RecurrenceMonth,
		&event.RecurrenceWeekday,
		&event.RecurrenceNth,
		&event.RemindDaysBefore,
		&event.CreatedByUserID,
		&event.CreatedAt,
		&event.UpdatedAt,
	)
	if err != nil {
		return domain.CalendarEvent{}, err
	}

	event.AllDay = allDay != 0
	event.HideDetails = hideDetails != 0

	return event, nil
}

// CalendarEvents returns every event of the company in the range, including
// colleagues' personal events so their busy time is visible to everyone. The
// service masks hidden personal details before rendering them.
func (s *Store) CalendarEvents(
	ctx context.Context,
	companyID int,
	_ int,
	from, to string,
) ([]domain.CalendarEvent, error) {
	rows, err := s.db.QueryContext(ctx, calendarEventSelect+`
WHERE company_id = ?
  AND (recurrence_kind <> 'none' OR (date_start <= ? AND date_end >= ?))
ORDER BY date_start, id
`, companyID, to, from)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []domain.CalendarEvent

	for rows.Next() {
		event, err := scanCalendarEvent(rows)
		if err != nil {
			return nil, err
		}

		events = append(events, event)
	}

	return events, rows.Err()
}

func (s *Store) CalendarEvent(
	ctx context.Context,
	companyID, userID, eventID int,
) (domain.CalendarEvent, error) {
	row := s.db.QueryRowContext(ctx, calendarEventSelect+`
WHERE id = ? AND company_id = ? AND (user_id IS NULL OR user_id = ?)
`, eventID, companyID, userID)

	event, err := scanCalendarEvent(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.CalendarEvent{}, repository.ErrCalendarEventNotFound
	}
	if err != nil {
		return domain.CalendarEvent{}, err
	}

	return event, nil
}

func (s *Store) calendarEventByID(
	ctx context.Context,
	companyID, eventID int,
) (domain.CalendarEvent, error) {
	row := s.db.QueryRowContext(ctx, calendarEventSelect+`
WHERE id = ? AND company_id = ?
`, eventID, companyID)

	event, err := scanCalendarEvent(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.CalendarEvent{}, repository.ErrCalendarEventNotFound
	}
	if err != nil {
		return domain.CalendarEvent{}, err
	}

	return event, nil
}

func (s *Store) CreateCalendarEvent(
	ctx context.Context,
	actorUserID, companyID int,
	input domain.CalendarEventInput,
) (domain.CalendarEvent, error) {
	normalizeEventInput(&input)

	if err := domain.ValidateCalendarEventInput(input); err != nil {
		return domain.CalendarEvent{}, fmt.Errorf("%w: %v", repository.ErrCalendarEventInvalid, err)
	}

	owner := eventOwner(input.Kind, actorUserID)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.CalendarEvent{}, err
	}
	defer func() { _ = tx.Rollback() }()

	result, err := tx.ExecContext(ctx, `
INSERT INTO calendar_events (
	company_id, user_id, title, description, date_start, date_end,
	all_day, start_time, end_time, hide_details, kind,
	recurrence_kind, recurrence_month, recurrence_weekday, recurrence_nth,
	remind_days_before, created_by_user_id, created_at, updated_at
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
`, companyID, owner, input.Title, input.Description,
		input.DateStart, input.DateEnd,
		boolInt(input.AllDay), input.StartTime, input.EndTime,
		boolInt(input.HideDetails), input.Kind,
		normalizeRecurrenceKind(input.Recurrence),
		input.RecurrenceMonth, input.RecurrenceWeekday, input.RecurrenceNth,
		input.RemindDaysBefore, actorUserID,
	)
	if err != nil {
		return domain.CalendarEvent{}, err
	}

	eventID, err := result.LastInsertId()
	if err != nil {
		return domain.CalendarEvent{}, err
	}

	if err = insertAudit(ctx, tx, actorUserID, companyID,
		"calendar.event_created", "calendar_event", int(eventID), input.Kind,
	); err != nil {
		return domain.CalendarEvent{}, err
	}

	if err = tx.Commit(); err != nil {
		return domain.CalendarEvent{}, err
	}

	return s.calendarEventByID(ctx, companyID, int(eventID))
}

func (s *Store) UpdateCalendarEvent(
	ctx context.Context,
	actorUserID, companyID, currentOwnerUserID, eventID int,
	input domain.CalendarEventInput,
) (domain.CalendarEvent, error) {
	normalizeEventInput(&input)

	if err := domain.ValidateCalendarEventInput(input); err != nil {
		return domain.CalendarEvent{}, fmt.Errorf("%w: %v", repository.ErrCalendarEventInvalid, err)
	}

	owner := eventOwner(input.Kind, actorUserID)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.CalendarEvent{}, err
	}
	defer func() { _ = tx.Rollback() }()

	result, err := tx.ExecContext(ctx, `
UPDATE calendar_events
SET user_id = ?, title = ?, description = ?, date_start = ?, date_end = ?,
    all_day = ?, start_time = ?, end_time = ?, hide_details = ?,
    kind = ?, recurrence_kind = ?, recurrence_month = ?,
    recurrence_weekday = ?, recurrence_nth = ?, remind_days_before = ?,
    updated_at = CURRENT_TIMESTAMP
WHERE id = ? AND company_id = ? AND coalesce(user_id, 0) = ?
`, owner, input.Title, input.Description, input.DateStart, input.DateEnd,
		boolInt(input.AllDay), input.StartTime, input.EndTime,
		boolInt(input.HideDetails), input.Kind,
		normalizeRecurrenceKind(input.Recurrence),
		input.RecurrenceMonth, input.RecurrenceWeekday, input.RecurrenceNth,
		input.RemindDaysBefore, eventID, companyID, currentOwnerUserID,
	)
	if err != nil {
		return domain.CalendarEvent{}, err
	}

	changed, err := result.RowsAffected()
	if err != nil {
		return domain.CalendarEvent{}, err
	}
	if changed == 0 {
		return domain.CalendarEvent{}, repository.ErrCalendarEventNotFound
	}

	if err = insertAudit(ctx, tx, actorUserID, companyID,
		"calendar.event_updated", "calendar_event", eventID, input.Kind,
	); err != nil {
		return domain.CalendarEvent{}, err
	}

	if err = tx.Commit(); err != nil {
		return domain.CalendarEvent{}, err
	}

	return s.calendarEventByID(ctx, companyID, eventID)
}

func (s *Store) DeleteCalendarEvent(
	ctx context.Context,
	actorUserID, companyID, userID, eventID int,
) error {
	var title string

	err := s.db.QueryRowContext(ctx, `
SELECT title
FROM calendar_events
WHERE id = ? AND company_id = ? AND (user_id IS NULL OR user_id = ?)
`, eventID, companyID, userID).Scan(&title)
	if errors.Is(err, sql.ErrNoRows) {
		return repository.ErrCalendarEventNotFound
	}
	if err != nil {
		return err
	}

	result, err := s.db.ExecContext(ctx, `
DELETE FROM calendar_events
WHERE id = ? AND company_id = ? AND (user_id IS NULL OR user_id = ?)
`, eventID, companyID, userID)
	if err != nil {
		return err
	}

	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed == 0 {
		return repository.ErrCalendarEventNotFound
	}

	return s.auditCalendar(
		ctx, actorUserID, companyID, "calendar.event_deleted",
		"calendar_event", eventID, title,
	)
}

func (s *Store) auditCalendar(
	ctx context.Context,
	actorUserID, companyID int,
	action, entityType string,
	entityID int,
	details string,
) error {
	return insertAudit(ctx, s.db, actorUserID, companyID, action, entityType, entityID, details)
}

type execer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func insertAudit(
	ctx context.Context,
	db execer,
	actorUserID, companyID int,
	action, entityType string,
	entityID int,
	details string,
) error {
	_, err := db.ExecContext(ctx, `
INSERT INTO audit_logs (
	actor_user_id, company_id, action, entity_type, entity_id, details
)
VALUES (?, ?, ?, ?, ?, ?)
`, actorUserID, companyID, action, entityType, entityID, details)

	return err
}

func normalizeEventInput(input *domain.CalendarEventInput) {
	input.Title = strings.TrimSpace(input.Title)
	input.Description = strings.TrimSpace(input.Description)
	input.DateStart = strings.TrimSpace(input.DateStart)
	input.DateEnd = strings.TrimSpace(input.DateEnd)
	input.StartTime = strings.TrimSpace(input.StartTime)
	input.EndTime = strings.TrimSpace(input.EndTime)
	input.Kind = strings.TrimSpace(input.Kind)
	input.Recurrence = normalizeRecurrenceKind(input.Recurrence)

	if input.Kind == "" {
		input.Kind = domain.CalendarEventPersonal
	}

	// Only personal events can hide details from colleagues.
	if input.Kind != domain.CalendarEventPersonal {
		input.HideDetails = false
	}

	// Older callers and existing records use all-day events. A missing time
	// range keeps the zero value backwards compatible with all-day events.
	if input.AllDay || (input.StartTime == "" && input.EndTime == "") {
		input.AllDay = true
		input.StartTime = ""
		input.EndTime = ""
	} else {
		input.AllDay = false
	}

	if input.DateEnd == "" {
		input.DateEnd = input.DateStart
	}
}

func normalizeRecurrenceKind(kind string) string {
	switch kind {
	case domain.CalendarRecurrenceYearlyDate,
		domain.CalendarRecurrenceNthWeekday,
		domain.CalendarRecurrenceLastWeekday:
		return kind
	default:
		return domain.CalendarRecurrenceNone
	}
}

// eventOwner returns the user_id column value for an event kind. Company-wide
// layers have no owner; personal events always belong to their creator.
func eventOwner(kind string, userID int) any {
	if kind == domain.CalendarEventPersonal {
		return userID
	}

	return nil
}

func normalizeWeekStart(value int) int {
	if value == domain.CalendarWeekStartSunday {
		return domain.CalendarWeekStartSunday
	}

	return domain.CalendarWeekStartMonday
}

func boolInt(value bool) int {
	if value {
		return 1
	}

	return 0
}
