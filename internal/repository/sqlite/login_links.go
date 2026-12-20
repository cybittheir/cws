package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"corporate-workspace/internal/repository"
)

const timestampLayout = "2006-01-02 15:04:05"

func stamp(t time.Time) string {
	return t.UTC().Format(timestampLayout)
}

func (s *Store) LoginTarget(
	ctx context.Context,
	email string,
	companyID int,
) (repository.LoginTarget, error) {
	var target repository.LoginTarget
	var membership string

	err := s.db.QueryRowContext(ctx, `
SELECT u.id, u.email, u.full_name, u.status, m.status,
       coalesce(u.first_name, ''), coalesce(u.last_name, ''), coalesce(u.middle_name, '')
FROM users AS u
JOIN company_memberships AS m ON m.user_id = u.id
WHERE lower(u.email) = lower(?) AND m.company_id = ?
`, strings.TrimSpace(email), companyID).Scan(
		&target.UserID, &target.Email, &target.FullName, &target.UserStatus, &membership,
		&target.FirstName, &target.LastName, &target.MiddleName,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return repository.LoginTarget{}, repository.ErrLoginTargetNotFound
	}

	if err != nil {
		return repository.LoginTarget{}, err
	}

	target.MembershipActive = membership == "active"

	return target, nil
}

// CreateLoginLink voids the user's unused links and stores a new one.
func (s *Store) CreateLoginLink(
	ctx context.Context,
	userID, companyID int,
	tokenHash string,
	now, expiresAt time.Time,
	cooldown time.Duration,
) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var recent int

	if err = tx.QueryRowContext(ctx, `
SELECT count(*) FROM login_links
WHERE user_id = ? AND company_id = ? AND created_at > ?
`, userID, companyID, stamp(now.Add(-cooldown))).Scan(&recent); err != nil {
		return err
	}

	if recent > 0 {
		return repository.ErrLinkTooSoon
	}

	if _, err = tx.ExecContext(ctx, `
UPDATE login_links SET used_at = ?
WHERE user_id = ? AND company_id = ? AND used_at IS NULL
`, stamp(now), userID, companyID); err != nil {
		return err
	}

	if _, err = tx.ExecContext(ctx, `
INSERT INTO login_links (user_id, company_id, token_hash, expires_at, created_at)
VALUES (?, ?, ?, ?, ?)
`, userID, companyID, tokenHash, stamp(expiresAt), stamp(now)); err != nil {
		return err
	}

	return tx.Commit()
}

func (s *Store) LoginLinkValid(ctx context.Context, tokenHash string, now time.Time) error {
	var count int

	err := s.db.QueryRowContext(ctx, `
SELECT count(*) FROM login_links
WHERE token_hash = ? AND used_at IS NULL AND expires_at > ?
`, tokenHash, stamp(now)).Scan(&count)
	if err != nil {
		return err
	}

	if count == 0 {
		return repository.ErrLinkInvalid
	}

	return nil
}

// ConsumeLoginLink is one atomic statement: two concurrent requests cannot
// both use the same link.
func (s *Store) ConsumeLoginLink(
	ctx context.Context,
	tokenHash string,
	now time.Time,
) (userID, companyID int, err error) {
	err = s.db.QueryRowContext(ctx, `
UPDATE login_links SET used_at = ?
WHERE token_hash = ? AND used_at IS NULL AND expires_at > ?
  AND EXISTS (
        SELECT 1 FROM users AS u
        WHERE u.id = login_links.user_id AND u.status = 'active')
  AND EXISTS (
        SELECT 1 FROM company_memberships AS m
        WHERE m.user_id = login_links.user_id
          AND m.company_id = login_links.company_id
          AND m.status = 'active')
RETURNING user_id, company_id
`, stamp(now), tokenHash, stamp(now)).Scan(&userID, &companyID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, repository.ErrLinkInvalid
	}

	return userID, companyID, err
}

// ReissueInvitation voids unused invitations of a still-invited user and
// stores a fresh one. Voided invitations are marked as used.
func (s *Store) ReissueInvitation(
	ctx context.Context,
	companyID, userID int,
	tokenHash string,
	now, expiresAt time.Time,
	cooldown time.Duration,
) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var invited int

	if err = tx.QueryRowContext(ctx, `
SELECT count(*)
FROM users AS u
JOIN company_memberships AS m ON m.user_id = u.id
WHERE u.id = ? AND m.company_id = ? AND u.status = 'invited'
`, userID, companyID).Scan(&invited); err != nil {
		return err
	}

	if invited == 0 {
		return repository.ErrAccountNotInvited
	}

	var recent int

	if err = tx.QueryRowContext(ctx, `
SELECT count(*) FROM invitations
WHERE user_id = ? AND company_id = ? AND created_at > ?
`, userID, companyID, stamp(now.Add(-cooldown))).Scan(&recent); err != nil {
		return err
	}

	if recent > 0 {
		return repository.ErrLinkTooSoon
	}

	if _, err = tx.ExecContext(ctx, `
UPDATE invitations SET used_at = ?
WHERE user_id = ? AND company_id = ? AND used_at IS NULL
`, stamp(now), userID, companyID); err != nil {
		return err
	}

	if _, err = tx.ExecContext(ctx, `
INSERT INTO invitations (user_id, company_id, token_hash, expires_at, created_at)
VALUES (?, ?, ?, ?, ?)
`, userID, companyID, tokenHash, stamp(expiresAt), stamp(now)); err != nil {
		return err
	}

	return tx.Commit()
}

func (s *Store) PeekInvitation(
	ctx context.Context,
	tokenHash string,
	now time.Time,
) (repository.InvitationInfo, error) {
	var info repository.InvitationInfo

	err := s.db.QueryRowContext(ctx, `
SELECT i.user_id, i.company_id, u.email, u.full_name
FROM invitations AS i
JOIN users AS u ON u.id = i.user_id
WHERE i.token_hash = ? AND i.used_at IS NULL AND i.expires_at > ?
  AND u.status = 'invited'
`, tokenHash, stamp(now)).Scan(&info.UserID, &info.CompanyID, &info.Email, &info.FullName)
	if errors.Is(err, sql.ErrNoRows) {
		return repository.InvitationInfo{}, repository.ErrLinkInvalid
	}

	return info, err
}

// AcceptInvitation spends the token, sets the password and activates the
// user, membership and employee card in one transaction.
func (s *Store) AcceptInvitation(
	ctx context.Context,
	tokenHash, passwordHash string,
	now time.Time,
) (userID, companyID int, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = tx.Rollback() }()

	err = tx.QueryRowContext(ctx, `
UPDATE invitations SET used_at = ?
WHERE token_hash = ? AND used_at IS NULL AND expires_at > ?
RETURNING user_id, company_id
`, stamp(now), tokenHash, stamp(now)).Scan(&userID, &companyID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, repository.ErrLinkInvalid
	}

	if err != nil {
		return 0, 0, err
	}

	result, err := tx.ExecContext(ctx, `
UPDATE users SET password_hash = ?, status = 'active'
WHERE id = ? AND status = 'invited'
`, passwordHash, userID)
	if err != nil {
		return 0, 0, err
	}

	changed, err := result.RowsAffected()
	if err != nil {
		return 0, 0, err
	}

	if changed != 1 {
		return 0, 0, repository.ErrLinkInvalid
	}

	if _, err = tx.ExecContext(ctx, `
UPDATE company_memberships SET status = 'active'
WHERE company_id = ? AND user_id = ?
`, companyID, userID); err != nil {
		return 0, 0, err
	}

	if _, err = tx.ExecContext(ctx, `
UPDATE employees
SET status = 'active', updated_at = CURRENT_TIMESTAMP, version = version + 1
WHERE company_id = ? AND user_id = ?
`, companyID, userID); err != nil {
		return 0, 0, err
	}

	if _, err = tx.ExecContext(ctx, `
INSERT INTO audit_logs (
	actor_user_id, company_id, action, entity_type, entity_id, details
)
VALUES (?, ?, 'account.invitation_accepted', 'user', ?, 'password set from invitation')
`, userID, companyID, userID); err != nil {
		return 0, 0, err
	}

	if err = tx.Commit(); err != nil {
		return 0, 0, err
	}

	return userID, companyID, nil
}

func (s *Store) MarkSessionViaLink(ctx context.Context, sessionToken string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE sessions SET via_link = 1 WHERE token = ?`, sessionToken)

	return err
}

func (s *Store) SessionViaLink(ctx context.Context, sessionToken string) (bool, error) {
	var flag int

	err := s.db.QueryRowContext(ctx, `
SELECT via_link FROM sessions
WHERE token = ? AND expires_at > CURRENT_TIMESTAMP
`, sessionToken).Scan(&flag)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}

	return flag == 1, err
}

// SetOwnPassword changes the password, ends all other sessions of the user
// and clears the "signed in by link" mark on the current one.
func (s *Store) SetOwnPassword(
	ctx context.Context,
	userID int,
	sessionToken, passwordHash string,
) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	result, err := tx.ExecContext(ctx, `
UPDATE users SET password_hash = ? WHERE id = ? AND status = 'active'
`, passwordHash, userID)
	if err != nil {
		return err
	}

	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if changed != 1 {
		return errors.New("user not found")
	}

	if _, err = tx.ExecContext(ctx, `
DELETE FROM sessions WHERE user_id = ? AND token != ?
`, userID, sessionToken); err != nil {
		return err
	}

	if _, err = tx.ExecContext(ctx, `
UPDATE sessions SET via_link = 0 WHERE token = ? AND user_id = ?
`, sessionToken, userID); err != nil {
		return err
	}

	return tx.Commit()
}
