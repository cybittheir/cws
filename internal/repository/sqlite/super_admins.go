package sqlite

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"corporate-workspace/internal/domain"

	"golang.org/x/crypto/bcrypt"
)

const minSuperAdminPasswordLength = 12

var superAdminUsernameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{2,63}$`)

var ErrSuperAdminInvalid = errors.New("invalid super admin data")

func normalizeSuperAdminUsername(username string) string {
	return strings.ToLower(strings.TrimSpace(username))
}

func (s *Store) CreateSuperAdmin(ctx context.Context, username, password string) error {
	username = normalizeSuperAdminUsername(username)
	if !superAdminUsernameRE.MatchString(username) {
		return ErrSuperAdminInvalid
	}
	if len(password) < minSuperAdminPasswordLength {
		return ErrSuperAdminInvalid
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	_, err = s.db.ExecContext(ctx, `
INSERT INTO super_admins (username, password_hash)
VALUES (?, ?)
`, username, string(hash))
	return err
}

func (s *Store) SetSuperAdminPassword(ctx context.Context, username, password string) error {
	username = normalizeSuperAdminUsername(username)
	if len(password) < minSuperAdminPasswordLength {
		return ErrSuperAdminInvalid
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var id int
	if err := tx.QueryRowContext(ctx, `
SELECT id FROM super_admins WHERE username = ?
`, username).Scan(&id); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, `
UPDATE super_admins
SET password_hash = ?, updated_at = CURRENT_TIMESTAMP
WHERE id = ?
`, string(hash), id); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, `
DELETE FROM super_admin_sessions WHERE super_admin_id = ?
`, id); err != nil {
		return err
	}

	return tx.Commit()
}

func (s *Store) AuthenticateSuperAdmin(
	ctx context.Context,
	username, password string,
) (domain.SuperAdmin, error) {
	var admin domain.SuperAdmin
	var hash string

	err := s.db.QueryRowContext(ctx, `
SELECT id, username, password_hash
FROM super_admins
WHERE username = ? AND status = 'active'
`, normalizeSuperAdminUsername(username)).Scan(&admin.ID, &admin.Username, &hash)
	if err != nil {
		return domain.SuperAdmin{}, errors.New("invalid credentials")
	}

	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return domain.SuperAdmin{}, errors.New("invalid credentials")
	}

	return admin, nil
}

func (s *Store) CreateSuperAdminSession(
	ctx context.Context,
	adminID int,
	token, csrfToken string,
	ttl time.Duration,
) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO super_admin_sessions (token, super_admin_id, csrf_token, expires_at)
VALUES (?, ?, ?, ?)
`, token, adminID, csrfToken, time.Now().UTC().Add(ttl))
	return err
}

func (s *Store) SuperAdminSession(
	ctx context.Context,
	token string,
) (domain.SuperAdminSession, error) {
	var result domain.SuperAdminSession

	err := s.db.QueryRowContext(ctx, `
SELECT a.id, a.username, ss.csrf_token
FROM super_admin_sessions AS ss
JOIN super_admins AS a ON a.id = ss.super_admin_id
WHERE ss.token = ? AND ss.expires_at > CURRENT_TIMESTAMP AND a.status = 'active'
`, token).Scan(&result.Admin.ID, &result.Admin.Username, &result.CSRFToken)

	return result, err
}

func (s *Store) DeleteSuperAdminSession(ctx context.Context, token string) error {
	_, err := s.db.ExecContext(ctx, `
DELETE FROM super_admin_sessions WHERE token = ?
`, token)
	return err
}

func (s *Store) DeleteExpiredSuperAdminSessions(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `
DELETE FROM super_admin_sessions WHERE expires_at <= CURRENT_TIMESTAMP
`)
	return err
}

func (s *Store) SuperAdminCount(ctx context.Context) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `
SELECT count(*) FROM super_admins WHERE status = 'active'
`).Scan(&count)
	return count, err
}
