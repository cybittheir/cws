package sqlite

import (
	"context"

	"corporate-workspace/internal/repository"
)

// Birthdays returns active members of the company who opted in to show their
// birthday. Only the month and day are returned, never the year.
func (s *Store) Birthdays(ctx context.Context, companyID int) ([]repository.BirthdayRecord, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT u.id,
       coalesce(u.last_name, ''),
       coalesce(u.first_name, ''),
       CAST(substr(u.birthday, 6, 2) AS INTEGER),
       CAST(substr(u.birthday, 9, 2) AS INTEGER)
FROM users AS u
JOIN company_memberships AS m
  ON m.user_id = u.id AND m.company_id = ? AND m.status = 'active'
WHERE u.status = 'active'
  AND u.show_birthday = 1
  AND u.birthday GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]'
`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var records []repository.BirthdayRecord

	for rows.Next() {
		var record repository.BirthdayRecord

		if err := rows.Scan(
			&record.UserID, &record.LastName, &record.FirstName, &record.Month, &record.Day,
		); err != nil {
			return nil, err
		}

		records = append(records, record)
	}

	return records, rows.Err()
}

// BirthdayDigestRecipients returns e-mails of active company members who
// subscribed to the birthday digest.
func (s *Store) BirthdayDigestRecipients(
	ctx context.Context,
	companyID int,
) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT u.email
FROM users AS u
JOIN company_memberships AS m
  ON m.user_id = u.id AND m.company_id = ? AND m.status = 'active'
WHERE u.status = 'active'
  AND u.calendar_digest_birthdays = 1
  AND u.email <> ''
ORDER BY u.id
`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var recipients []string

	for rows.Next() {
		var email string

		if err := rows.Scan(&email); err != nil {
			return nil, err
		}

		recipients = append(recipients, email)
	}

	return recipients, rows.Err()
}
