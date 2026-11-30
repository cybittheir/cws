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
