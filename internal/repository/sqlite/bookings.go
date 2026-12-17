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

const calendarBookingSelect = `
SELECT
	cb.id,
	cb.company_id,
	cb.resource,
	cb.booking_date,
	cb.start_time,
	cb.end_time,
	cb.user_id,
	coalesce(
		nullif(trim(coalesce(u.last_name, '') || ' ' || coalesce(u.first_name, '') || ' ' || coalesce(u.middle_name, '')), ''),
		nullif(trim(u.full_name), ''),
		u.email,
		''
	),
	coalesce(nullif(u.email, ''), e.work_email, ''),
	coalesce(nullif(e.internal_phone, ''), nullif(u.mobile_phone, ''), ''),
	cb.with_companion,
	cb.goal,
	cb.created_at,
	cb.updated_at
FROM calendar_bookings AS cb
LEFT JOIN users AS u ON u.id = cb.user_id
LEFT JOIN employees AS e
	ON e.user_id = cb.user_id AND e.company_id = cb.company_id
`

func (s *Store) CalendarBookings(
	ctx context.Context,
	companyID int,
	from, to string,
) ([]domain.CalendarBooking, error) {
	rows, err := s.db.QueryContext(ctx, calendarBookingSelect+`
WHERE cb.company_id = ?
  AND cb.booking_date >= ?
  AND cb.booking_date <= ?
ORDER BY cb.booking_date, cb.start_time, cb.resource, cb.id
`, companyID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var bookings []domain.CalendarBooking

	for rows.Next() {
		booking, err := scanCalendarBooking(rows)
		if err != nil {
			return nil, err
		}

		bookings = append(bookings, booking)
	}

	return bookings, rows.Err()
}

func (s *Store) CalendarBooking(
	ctx context.Context,
	companyID, bookingID int,
) (domain.CalendarBooking, error) {
	return s.calendarBookingByID(ctx, companyID, bookingID)
}

func (s *Store) calendarBookingByID(
	ctx context.Context,
	companyID, bookingID int,
) (domain.CalendarBooking, error) {
	row := s.db.QueryRowContext(ctx, calendarBookingSelect+`
WHERE cb.id = ? AND cb.company_id = ?
`, bookingID, companyID)

	booking, err := scanCalendarBooking(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.CalendarBooking{}, repository.ErrCalendarBookingNotFound
	}
	if err != nil {
		return domain.CalendarBooking{}, err
	}

	return booking, nil
}

type bookingScanner interface {
	Scan(dest ...any) error
}

func scanCalendarBooking(scanner bookingScanner) (domain.CalendarBooking, error) {
	var (
		booking       domain.CalendarBooking
		withCompanion int
	)

	err := scanner.Scan(
		&booking.ID,
		&booking.CompanyID,
		&booking.Resource,
		&booking.Date,
		&booking.StartTime,
		&booking.EndTime,
		&booking.UserID,
		&booking.BookerName,
		&booking.BookerEmail,
		&booking.BookerPhone,
		&withCompanion,
		&booking.Goal,
		&booking.CreatedAt,
		&booking.UpdatedAt,
	)
	if err != nil {
		return domain.CalendarBooking{}, err
	}

	booking.WithCompanion = withCompanion != 0

	return booking, nil
}

func (s *Store) CreateCalendarBooking(
	ctx context.Context,
	actorUserID, companyID int,
	input domain.CalendarBookingInput,
) (domain.CalendarBooking, error) {
	normalizeBookingInput(&input)

	scale, err := s.bookingScale(ctx, companyID, input.Resource)
	if err != nil {
		return domain.CalendarBooking{}, err
	}
	if err := domain.ValidateCalendarBookingInputForScale(input, scale); err != nil {
		return domain.CalendarBooking{}, fmt.Errorf("%w: %v", repository.ErrCalendarBookingInvalid, err)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.CalendarBooking{}, err
	}
	defer func() { _ = tx.Rollback() }()

	result, err := tx.ExecContext(ctx, `
INSERT INTO calendar_bookings (
	company_id, resource, booking_date, start_time, end_time, user_id,
	with_companion, goal, created_at, updated_at
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
`, companyID, input.Resource, input.Date, input.StartTime, input.EndTime,
		actorUserID, boolInt(input.WithCompanion), input.Goal,
	)
	if err != nil {
		return domain.CalendarBooking{}, err
	}

	bookingID, err := result.LastInsertId()
	if err != nil {
		return domain.CalendarBooking{}, err
	}

	if err = insertAudit(ctx, tx, actorUserID, companyID,
		"calendar.booking_created", "calendar_booking", int(bookingID),
		input.Resource+" "+input.Date+" "+input.StartTime+"-"+input.EndTime,
	); err != nil {
		return domain.CalendarBooking{}, err
	}

	if err = tx.Commit(); err != nil {
		return domain.CalendarBooking{}, err
	}

	return s.calendarBookingByID(ctx, companyID, int(bookingID))
}

func (s *Store) UpdateCalendarBooking(
	ctx context.Context,
	actorUserID, companyID, bookingID int,
	input domain.CalendarBookingInput,
) (domain.CalendarBooking, error) {
	normalizeBookingInput(&input)

	scale, err := s.bookingScale(ctx, companyID, input.Resource)
	if err != nil {
		return domain.CalendarBooking{}, err
	}
	if err := domain.ValidateCalendarBookingInputForScale(input, scale); err != nil {
		return domain.CalendarBooking{}, fmt.Errorf("%w: %v", repository.ErrCalendarBookingInvalid, err)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.CalendarBooking{}, err
	}
	defer func() { _ = tx.Rollback() }()

	result, err := tx.ExecContext(ctx, `
UPDATE calendar_bookings
SET resource = ?, booking_date = ?, start_time = ?, end_time = ?,
    with_companion = ?, goal = ?, updated_at = CURRENT_TIMESTAMP
WHERE id = ? AND company_id = ?
`, input.Resource, input.Date, input.StartTime, input.EndTime,
		boolInt(input.WithCompanion), input.Goal, bookingID, companyID,
	)
	if err != nil {
		return domain.CalendarBooking{}, err
	}

	changed, err := result.RowsAffected()
	if err != nil {
		return domain.CalendarBooking{}, err
	}
	if changed == 0 {
		return domain.CalendarBooking{}, repository.ErrCalendarBookingNotFound
	}

	if err = insertAudit(ctx, tx, actorUserID, companyID,
		"calendar.booking_updated", "calendar_booking", bookingID,
		input.Resource+" "+input.Date+" "+input.StartTime+"-"+input.EndTime,
	); err != nil {
		return domain.CalendarBooking{}, err
	}

	if err = tx.Commit(); err != nil {
		return domain.CalendarBooking{}, err
	}

	return s.calendarBookingByID(ctx, companyID, bookingID)
}

func (s *Store) DeleteCalendarBooking(
	ctx context.Context,
	actorUserID, companyID, bookingID int,
) error {
	var details string

	err := s.db.QueryRowContext(ctx, `
SELECT resource || ' ' || booking_date || ' ' || start_time || '-' || end_time
FROM calendar_bookings
WHERE id = ? AND company_id = ?
`, bookingID, companyID).Scan(&details)
	if errors.Is(err, sql.ErrNoRows) {
		return repository.ErrCalendarBookingNotFound
	}
	if err != nil {
		return err
	}

	result, err := s.db.ExecContext(ctx, `
DELETE FROM calendar_bookings WHERE id = ? AND company_id = ?
`, bookingID, companyID)
	if err != nil {
		return err
	}

	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed == 0 {
		return repository.ErrCalendarBookingNotFound
	}

	return s.auditCalendar(
		ctx, actorUserID, companyID, "calendar.booking_deleted",
		"calendar_booking", bookingID, details,
	)
}

func (s *Store) bookingScale(
	ctx context.Context,
	companyID int,
	resource string,
) (domain.BookingScale, error) {
	settings, err := s.CompanySettings(ctx, companyID)
	if err != nil {
		return domain.BookingScale{}, err
	}

	return settings.BookingScaleFor(resource), nil
}

func normalizeBookingInput(input *domain.CalendarBookingInput) {
	input.Resource = strings.TrimSpace(input.Resource)
	input.Date = strings.TrimSpace(input.Date)
	input.StartTime = strings.TrimSpace(input.StartTime)
	input.EndTime = strings.TrimSpace(input.EndTime)
	input.Goal = strings.Join(strings.Fields(input.Goal), " ")
}
