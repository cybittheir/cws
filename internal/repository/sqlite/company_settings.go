package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"corporate-workspace/internal/domain"
)

func (s *Store) CompanySettings(ctx context.Context, companyID int) (domain.CompanySettings, error) {
	settings := domain.DefaultCompanySettings(companyID)

	var enabled int
	var weekends int

	err := s.db.QueryRowContext(ctx, `
SELECT
	smtp_enabled, smtp_host, smtp_port, smtp_security, smtp_username,
	smtp_password_enc, smtp_from_address, smtp_from_name, import_max_new,
	birthday_digest_weekends, daily_digest_time, last_birthday_digest_date,
	car_booking_start_time, car_booking_end_time, car_booking_step_minutes,
	car_booking_default_duration_minutes,
	meeting_room_booking_start_time, meeting_room_booking_end_time,
	meeting_room_booking_step_minutes,
	meeting_room_booking_default_duration_minutes
FROM company_settings
WHERE company_id = ?
`, companyID).Scan(
		&enabled,
		&settings.SMTPHost,
		&settings.SMTPPort,
		&settings.SMTPSecurity,
		&settings.SMTPUsername,
		&settings.SMTPPasswordEnc,
		&settings.SMTPFromAddress,
		&settings.SMTPFromName,
		&settings.ImportMaxNew,
		&weekends,
		&settings.DailyDigestTime,
		&settings.LastBirthdayDigestDate,
		&settings.CarBookingStartTime,
		&settings.CarBookingEndTime,
		&settings.CarBookingStepMinutes,
		&settings.CarBookingDefaultDurationMinutes,
		&settings.MeetingRoomBookingStartTime,
		&settings.MeetingRoomBookingEndTime,
		&settings.MeetingRoomBookingStepMinutes,
		&settings.MeetingRoomBookingDefaultDurationMinutes,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return settings, nil
	}

	if err != nil {
		return domain.CompanySettings{}, err
	}

	settings.SMTPEnabled = enabled != 0
	settings.BirthdayDigestWeekends = weekends != 0

	return settings, nil
}

func (s *Store) SaveCompanySettings(
	ctx context.Context,
	updatedBy string,
	settings domain.CompanySettings,
) error {
	enabled := 0
	if settings.SMTPEnabled {
		enabled = 1
	}

	weekends := 0
	if settings.BirthdayDigestWeekends {
		weekends = 1
	}

	_, err := s.db.ExecContext(ctx, `
INSERT INTO company_settings (
	company_id, smtp_enabled, smtp_host, smtp_port, smtp_security,
	smtp_username, smtp_password_enc, smtp_from_address, smtp_from_name,
	import_max_new, birthday_digest_weekends, daily_digest_time,
	last_birthday_digest_date,
	car_booking_start_time, car_booking_end_time, car_booking_step_minutes,
	car_booking_default_duration_minutes,
	meeting_room_booking_start_time, meeting_room_booking_end_time,
	meeting_room_booking_step_minutes,
	meeting_room_booking_default_duration_minutes,
	updated_by
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(company_id) DO UPDATE SET
	smtp_enabled = excluded.smtp_enabled,
	smtp_host = excluded.smtp_host,
	smtp_port = excluded.smtp_port,
	smtp_security = excluded.smtp_security,
	smtp_username = excluded.smtp_username,
	smtp_password_enc = excluded.smtp_password_enc,
	smtp_from_address = excluded.smtp_from_address,
	smtp_from_name = excluded.smtp_from_name,
	import_max_new = excluded.import_max_new,
	birthday_digest_weekends = excluded.birthday_digest_weekends,
	daily_digest_time = excluded.daily_digest_time,
	last_birthday_digest_date = excluded.last_birthday_digest_date,
	car_booking_start_time = excluded.car_booking_start_time,
	car_booking_end_time = excluded.car_booking_end_time,
	car_booking_step_minutes = excluded.car_booking_step_minutes,
	car_booking_default_duration_minutes = excluded.car_booking_default_duration_minutes,
	meeting_room_booking_start_time = excluded.meeting_room_booking_start_time,
	meeting_room_booking_end_time = excluded.meeting_room_booking_end_time,
	meeting_room_booking_step_minutes = excluded.meeting_room_booking_step_minutes,
	meeting_room_booking_default_duration_minutes = excluded.meeting_room_booking_default_duration_minutes,
	updated_at = CURRENT_TIMESTAMP,
	updated_by = excluded.updated_by
`,
		settings.CompanyID,
		enabled,
		settings.SMTPHost,
		settings.SMTPPort,
		settings.SMTPSecurity,
		settings.SMTPUsername,
		settings.SMTPPasswordEnc,
		settings.SMTPFromAddress,
		settings.SMTPFromName,
		settings.ImportMaxNew,
		weekends,
		settings.DailyDigestTime,
		settings.LastBirthdayDigestDate,
		settings.CarBookingStartTime,
		settings.CarBookingEndTime,
		settings.CarBookingStepMinutes,
		settings.CarBookingDefaultDurationMinutes,
		settings.MeetingRoomBookingStartTime,
		settings.MeetingRoomBookingEndTime,
		settings.MeetingRoomBookingStepMinutes,
		settings.MeetingRoomBookingDefaultDurationMinutes,
		updatedBy,
	)

	return err
}

func (s *Store) MarkBirthdayDigestSent(
	ctx context.Context,
	companyID int,
	date string,
) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO company_settings (company_id, last_birthday_digest_date)
VALUES (?, ?)
ON CONFLICT(company_id) DO UPDATE SET
	last_birthday_digest_date = excluded.last_birthday_digest_date
`, companyID, date)

	return err
}

func (s *Store) CompanyHostByName(ctx context.Context, host string) (domain.CompanyHost, bool, error) {
	var found domain.CompanyHost

	err := s.db.QueryRowContext(ctx,
		`SELECT host, company_id, kind FROM company_hosts WHERE host = ?`, host,
	).Scan(&found.Host, &found.CompanyID, &found.Kind)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.CompanyHost{}, false, nil
	}

	if err != nil {
		return domain.CompanyHost{}, false, err
	}

	return found, true, nil
}

func (s *Store) CompanyHosts(ctx context.Context, companyID int) ([]domain.CompanyHost, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT host, company_id, kind FROM company_hosts WHERE company_id = ? ORDER BY kind, host`,
		companyID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var hosts []domain.CompanyHost

	for rows.Next() {
		var host domain.CompanyHost

		if err := rows.Scan(&host.Host, &host.CompanyID, &host.Kind); err != nil {
			return nil, err
		}

		hosts = append(hosts, host)
	}

	return hosts, rows.Err()
}

func (s *Store) SetCompanyHost(ctx context.Context, companyID int, kind, host string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err = tx.ExecContext(ctx,
		`DELETE FROM company_hosts WHERE company_id = ? AND kind = ?`, companyID, kind,
	); err != nil {
		return err
	}

	if host != "" {
		_, err = tx.ExecContext(ctx,
			`INSERT INTO company_hosts (host, company_id, kind) VALUES (?, ?, ?)`,
			host, companyID, kind,
		)
		if err != nil {
			if strings.Contains(err.Error(), "UNIQUE constraint failed") {
				return domain.ErrHostTaken
			}

			return err
		}
	}

	return tx.Commit()
}
