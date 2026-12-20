package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"corporate-workspace/internal/domain"
)

type rowQuerier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (s *Store) LoginPolicy(ctx context.Context, companyID int) (domain.LoginPolicy, error) {
	policy := domain.DefaultLoginPolicy(companyID)

	err := s.db.QueryRowContext(ctx, `
SELECT max_failed_attempts, lockout_minutes
FROM company_login_policies
WHERE company_id = ?
`, companyID).Scan(&policy.MaxFailedAttempts, &policy.LockoutMinutes)
	if errors.Is(err, sql.ErrNoRows) {
		return policy, nil
	}
	if err != nil {
		return domain.LoginPolicy{}, err
	}

	return policy.Normalize(), nil
}

func (s *Store) SaveLoginPolicy(
	ctx context.Context,
	companyID int,
	updatedBy string,
	policy domain.LoginPolicy,
) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO company_login_policies (
	company_id, max_failed_attempts, lockout_minutes, updated_by, updated_at
)
VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP)
ON CONFLICT(company_id) DO UPDATE SET
	max_failed_attempts = excluded.max_failed_attempts,
	lockout_minutes = excluded.lockout_minutes,
	updated_by = excluded.updated_by,
	updated_at = CURRENT_TIMESTAMP
`, companyID, policy.MaxFailedAttempts, policy.LockoutMinutes, updatedBy)

	return err
}

func loginUserID(
	ctx context.Context,
	query rowQuerier,
	companyID int,
	email string,
) (int, error) {
	var userID int

	err := query.QueryRowContext(ctx, `
SELECT u.id
FROM users AS u
JOIN company_memberships AS m ON m.user_id = u.id
WHERE lower(u.email) = lower(?)
  AND u.status = 'active'
  AND m.company_id = ?
  AND m.status = 'active'
`, strings.TrimSpace(email), companyID).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}

	return userID, nil
}

func (s *Store) PasswordLoginStatus(
	ctx context.Context,
	companyID int,
	email string,
	now time.Time,
) (domain.PasswordLoginStatus, error) {
	userID, err := loginUserID(ctx, s.db, companyID, email)
	if err != nil || userID == 0 {
		return domain.PasswordLoginStatus{}, err
	}

	status := domain.PasswordLoginStatus{UserID: userID}

	var attempts int
	var lockedUntil int64

	err = s.db.QueryRowContext(ctx, `
SELECT failed_attempts, locked_until
FROM password_login_attempts
WHERE company_id = ? AND user_id = ?
`, companyID, userID).Scan(&attempts, &lockedUntil)
	if errors.Is(err, sql.ErrNoRows) {
		return status, nil
	}
	if err != nil {
		return domain.PasswordLoginStatus{}, err
	}

	if lockedUntil > now.Unix() {
		status.FailedAttempts = attempts
		status.LockedUntil = time.Unix(lockedUntil, 0).UTC()

		return status, nil
	}

	// An expired lock starts a fresh series of attempts.
	if lockedUntil > 0 {
		if _, err := s.db.ExecContext(ctx, `
DELETE FROM password_login_attempts
WHERE company_id = ? AND user_id = ? AND locked_until <= ?
`, companyID, userID, now.Unix()); err != nil {
			return domain.PasswordLoginStatus{}, err
		}

		return status, nil
	}

	status.FailedAttempts = attempts

	return status, nil
}

func (s *Store) RegisterPasswordLoginFailure(
	ctx context.Context,
	companyID int,
	email string,
	maxAttempts int,
	lockout time.Duration,
	now time.Time,
) (domain.PasswordLoginStatus, error) {
	if maxAttempts < domain.LoginMaxFailedAttemptsMin {
		maxAttempts = domain.LoginMaxFailedAttemptsDefault
	}
	if lockout <= 0 {
		lockout = domain.LoginLockoutMinutesDefault * time.Minute
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.PasswordLoginStatus{}, err
	}
	defer func() { _ = tx.Rollback() }()

	userID, err := loginUserID(ctx, tx, companyID, email)
	if err != nil {
		return domain.PasswordLoginStatus{}, err
	}
	if userID == 0 {
		return domain.PasswordLoginStatus{}, tx.Commit()
	}

	status := domain.PasswordLoginStatus{UserID: userID}

	var attempts int
	var lockedUntil int64

	err = tx.QueryRowContext(ctx, `
SELECT failed_attempts, locked_until
FROM password_login_attempts
WHERE company_id = ? AND user_id = ?
`, companyID, userID).Scan(&attempts, &lockedUntil)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return domain.PasswordLoginStatus{}, err
	}

	if lockedUntil > now.Unix() {
		status.FailedAttempts = attempts
		status.LockedUntil = time.Unix(lockedUntil, 0).UTC()

		if err := tx.Commit(); err != nil {
			return domain.PasswordLoginStatus{}, err
		}

		return status, nil
	}

	if lockedUntil > 0 {
		attempts = 0
		lockedUntil = 0
	}

	attempts++
	if attempts >= maxAttempts {
		lockedUntil = now.Add(lockout).Unix()
		if lockedUntil <= now.Unix() {
			lockedUntil = now.Unix() + 1
		}
	}

	if _, err := tx.ExecContext(ctx, `
INSERT INTO password_login_attempts (
	company_id, user_id, failed_attempts, locked_until, updated_at
)
VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP)
ON CONFLICT(company_id, user_id) DO UPDATE SET
	failed_attempts = excluded.failed_attempts,
	locked_until = excluded.locked_until,
	updated_at = CURRENT_TIMESTAMP
`, companyID, userID, attempts, lockedUntil); err != nil {
		return domain.PasswordLoginStatus{}, err
	}

	if err := tx.Commit(); err != nil {
		return domain.PasswordLoginStatus{}, err
	}

	status.FailedAttempts = attempts
	if lockedUntil > 0 {
		status.LockedUntil = time.Unix(lockedUntil, 0).UTC()
	}

	return status, nil
}

func (s *Store) ClearPasswordLoginFailures(
	ctx context.Context,
	companyID, userID int,
) error {
	if companyID <= 0 || userID <= 0 {
		return nil
	}

	_, err := s.db.ExecContext(ctx, `
DELETE FROM password_login_attempts
WHERE company_id = ? AND user_id = ?
`, companyID, userID)

	return err
}
