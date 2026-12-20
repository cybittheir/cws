package sqlite

import (
	"context"
	"fmt"

	"corporate-workspace/internal/repository"
)

// VacationDigestRecipients returns active company members who subscribed to
// the vacation digest.
func (s *Store) VacationDigestRecipients(
	ctx context.Context,
	companyID int,
) ([]repository.DigestRecipient, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT u.email,
       coalesce(u.first_name, ''), coalesce(u.last_name, ''),
       coalesce(u.middle_name, ''), coalesce(u.full_name, '')
FROM users AS u
JOIN company_memberships AS m
  ON m.user_id = u.id AND m.company_id = ? AND m.status = 'active'
WHERE u.status = 'active'
  AND u.calendar_digest_vacations = 1
  AND u.calendar_digest_email = 1
  AND u.email <> ''
ORDER BY u.id
`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var recipients []repository.DigestRecipient

	for rows.Next() {
		var recipient repository.DigestRecipient

		if err := rows.Scan(
			&recipient.Email,
			&recipient.FirstName, &recipient.LastName,
			&recipient.MiddleName, &recipient.FullName,
		); err != nil {
			return nil, err
		}

		recipients = append(recipients, recipient)
	}

	return recipients, rows.Err()
}

// TelegramDigestRecipients returns active company members subscribed to the
// given digest layer who have a Telegram chat id in their profile.
func (s *Store) TelegramDigestRecipients(
	ctx context.Context,
	companyID int,
	layer string,
) ([]repository.TelegramRecipient, error) {
	var column string

	switch layer {
	case "birthdays":
		column = "u.calendar_digest_birthdays"
	case "vacations":
		column = "u.calendar_digest_vacations"
	default:
		return nil, fmt.Errorf("unknown digest layer %q", layer)
	}

	rows, err := s.db.QueryContext(ctx, `
SELECT u.id, coalesce(u.telegram_chat_id, ''), coalesce(u.telegram_username, ''),
       coalesce(u.first_name, ''), coalesce(u.last_name, ''),
       coalesce(u.middle_name, ''), coalesce(u.full_name, '')
FROM users AS u
JOIN company_memberships AS m
  ON m.user_id = u.id AND m.company_id = ? AND m.status = 'active'
WHERE u.status = 'active'
  AND `+column+` = 1
  AND u.calendar_digest_telegram = 1
  AND coalesce(u.telegram_chat_id, '') <> ''
  AND coalesce(u.telegram_registered_at, '') <> ''
ORDER BY u.id
`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var recipients []repository.TelegramRecipient

	for rows.Next() {
		var recipient repository.TelegramRecipient
		if err := rows.Scan(
			&recipient.UserID, &recipient.ChatID, &recipient.Username,
			&recipient.FirstName, &recipient.LastName,
			&recipient.MiddleName, &recipient.FullName,
		); err != nil {
			return nil, err
		}

		recipients = append(recipients, recipient)
	}

	return recipients, rows.Err()
}

// MattermostDigestRecipients returns Mattermost usernames of active company
// members subscribed to the given digest layer.
func (s *Store) MattermostDigestRecipients(
	ctx context.Context,
	companyID int,
	layer string,
) ([]repository.MattermostRecipient, error) {
	var column string

	switch layer {
	case "birthdays":
		column = "u.calendar_digest_birthdays"
	case "vacations":
		column = "u.calendar_digest_vacations"
	default:
		return nil, fmt.Errorf("unknown digest layer %q", layer)
	}

	rows, err := s.db.QueryContext(ctx, `
SELECT u.id, coalesce(e.mattermost_username, ''),
       coalesce(u.first_name, ''), coalesce(u.last_name, ''),
       coalesce(u.middle_name, ''), coalesce(u.full_name, '')
FROM users AS u
JOIN company_memberships AS m
  ON m.user_id = u.id AND m.company_id = ? AND m.status = 'active'
LEFT JOIN employees AS e
  ON e.user_id = u.id AND e.company_id = m.company_id
WHERE u.status = 'active'
  AND `+column+` = 1
  AND u.calendar_digest_mattermost = 1
  AND coalesce(e.mattermost_username, '') <> ''
ORDER BY u.id
`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var recipients []repository.MattermostRecipient

	for rows.Next() {
		var recipient repository.MattermostRecipient
		if err := rows.Scan(
			&recipient.UserID, &recipient.Username,
			&recipient.FirstName, &recipient.LastName,
			&recipient.MiddleName, &recipient.FullName,
		); err != nil {
			return nil, err
		}

		recipients = append(recipients, recipient)
	}

	return recipients, rows.Err()
}
