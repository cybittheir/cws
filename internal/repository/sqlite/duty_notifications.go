package sqlite

import "context"

// DutyNotificationSent reports whether a duty notification of the given kind
// and reference was already processed for the user.
func (s *Store) DutyNotificationSent(
	ctx context.Context,
	companyID, userID int,
	kind, reference string,
) (bool, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `
SELECT count(*)
FROM duty_notification_deliveries
WHERE company_id = ? AND user_id = ? AND kind = ? AND reference = ?
`, companyID, userID, kind, reference).Scan(&count)

	return count > 0, err
}

// MarkDutyNotificationSent records a processed duty notification. Repeating
// the same marker is a no-op.
func (s *Store) MarkDutyNotificationSent(
	ctx context.Context,
	companyID, userID int,
	kind, reference string,
) error {
	_, err := s.db.ExecContext(ctx, `
INSERT OR IGNORE INTO duty_notification_deliveries (
	company_id, user_id, kind, reference
)
VALUES (?, ?, ?, ?)
`, companyID, userID, kind, reference)

	return err
}
