package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"corporate-workspace/internal/repository"
)

// SaveTelegramRegistrationCode replaces the pending Telegram registration code
// of a user. Only the hash of the code is stored.
func (s *Store) SaveTelegramRegistrationCode(
	ctx context.Context,
	userID, companyID int,
	codeHash string,
	expiresAt time.Time,
) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err = tx.ExecContext(ctx, `
INSERT INTO telegram_registration_codes (
	user_id, company_id, code_hash, expires_at, created_at
)
VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP)
ON CONFLICT(user_id) DO UPDATE SET
	company_id = excluded.company_id,
	code_hash = excluded.code_hash,
	expires_at = excluded.expires_at,
	created_at = CURRENT_TIMESTAMP
`, userID, companyID, codeHash, expiresAt.UTC().Unix()); err != nil {
		return err
	}

	return tx.Commit()
}

// CompleteTelegramRegistration consumes a valid registration code, stores the
// chat id for the employee and returns the binding details. A code can be used
// only once and only while the user and their company membership are active.
func (s *Store) CompleteTelegramRegistration(
	ctx context.Context,
	codeHash, chatID string,
	now time.Time,
) (repository.TelegramRegistration, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return repository.TelegramRegistration{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var registration repository.TelegramRegistration
	var expiresAt int64

	err = tx.QueryRowContext(ctx, `
SELECT r.user_id, r.company_id, r.expires_at,
       coalesce(u.first_name, ''), coalesce(u.last_name, ''),
       coalesce(u.middle_name, ''), coalesce(u.full_name, ''),
       coalesce(u.telegram_username, '')
FROM telegram_registration_codes AS r
JOIN users AS u ON u.id = r.user_id AND u.status = 'active'
JOIN company_memberships AS m
  ON m.user_id = u.id AND m.company_id = r.company_id AND m.status = 'active'
WHERE r.code_hash = ?
`, codeHash).Scan(
		&registration.UserID,
		&registration.CompanyID,
		&expiresAt,
		&registration.FirstName,
		&registration.LastName,
		&registration.MiddleName,
		&registration.FullName,
		&registration.TelegramUsername,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return repository.TelegramRegistration{}, repository.ErrTelegramCodeInvalid
	}
	if err != nil {
		return repository.TelegramRegistration{}, err
	}
	if expiresAt < now.UTC().Unix() {
		return repository.TelegramRegistration{}, repository.ErrTelegramCodeInvalid
	}

	if _, err = tx.ExecContext(ctx, `
UPDATE users
SET telegram_chat_id = ?,
    telegram_registered_at = CURRENT_TIMESTAMP,
    calendar_digest_telegram = 1
WHERE id = ?
`, chatID, registration.UserID); err != nil {
		return repository.TelegramRegistration{}, err
	}

	if _, err = tx.ExecContext(ctx, `
DELETE FROM telegram_registration_codes WHERE user_id = ?
`, registration.UserID); err != nil {
		return repository.TelegramRegistration{}, err
	}

	if err = tx.Commit(); err != nil {
		return repository.TelegramRegistration{}, err
	}

	registration.ChatID = chatID

	return registration, nil
}

// SaveUserTelegramChatID stores a manually entered chat id of a send-only
// deployment. It behaves like a completed bot registration: the connection
// timestamp is set and the Telegram digest channel is enabled.
func (s *Store) SaveUserTelegramChatID(ctx context.Context, userID int, chatID string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err = tx.ExecContext(ctx, `
DELETE FROM telegram_registration_codes WHERE user_id = ?
`, userID); err != nil {
		return err
	}

	if _, err = tx.ExecContext(ctx, `
UPDATE users
SET telegram_chat_id = ?,
    telegram_registered_at = CURRENT_TIMESTAMP,
    calendar_digest_telegram = 1
WHERE id = ?
`, chatID, userID); err != nil {
		return err
	}

	return tx.Commit()
}

// ClearUserTelegramChatID removes the Telegram chat id and any pending
// registration code of a user.
func (s *Store) ClearUserTelegramChatID(ctx context.Context, userID int) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err = tx.ExecContext(ctx, `
DELETE FROM telegram_registration_codes WHERE user_id = ?
`, userID); err != nil {
		return err
	}

	if _, err = tx.ExecContext(ctx, `
UPDATE users
SET telegram_chat_id = '',
    telegram_registered_at = '',
    calendar_digest_telegram = 0
WHERE id = ?
`, userID); err != nil {
		return err
	}

	return tx.Commit()
}
