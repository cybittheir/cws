package sqlite

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"time"

	"corporate-workspace/internal/domain"
)

func (s *Store) SetActiveCompany(ctx context.Context, userID, companyID int) error {
	isSystemAdmin, err := s.IsSystemAdmin(ctx, userID)
	if err != nil {
		return err
	}

	if !isSystemAdmin {
		var count int

		err := s.db.QueryRowContext(ctx, `
SELECT count(*)
FROM company_memberships
WHERE user_id = ? AND company_id = ? AND status = 'active'
`, userID, companyID).Scan(&count)
		if err != nil {
			return err
		}

		if count == 0 {
			return errors.New("company access denied")
		}
	}

	return nil
}

func (s *Store) UpdateSessionCompany(ctx context.Context, token string, companyID int) error {
	result, err := s.db.ExecContext(ctx, `
UPDATE sessions
SET active_company_id = ?
WHERE token = ? AND expires_at > CURRENT_TIMESTAMP
`, companyID, token)
	if err != nil {
		return err
	}

	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if changed != 1 {
		return errors.New("session not found or expired")
	}

	return nil
}

func (s *Store) DeleteExpiredSessions(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at <= CURRENT_TIMESTAMP")
	return err
}

func (s *Store) CreateSession(
	ctx context.Context,
	userID, companyID int,
	token, csrfToken string,
	ttl time.Duration,
) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO sessions (token, user_id, active_company_id, csrf_token, expires_at)
VALUES (?, ?, ?, ?, ?)
`, token, userID, companyID, csrfToken, time.Now().UTC().Add(ttl))
	return err
}

func (s *Store) CSRFToken(ctx context.Context, sessionToken string) (string, error) {
	var csrfToken string

	err := s.db.QueryRowContext(ctx, `
SELECT csrf_token
FROM sessions
WHERE token = ? AND expires_at > CURRENT_TIMESTAMP
`, sessionToken).Scan(&csrfToken)
	if err != nil {
		return "", err
	}

	if csrfToken != "" {
		return csrfToken, nil
	}

	csrfToken, err = NewToken()
	if err != nil {
		return "", err
	}

	result, err := s.db.ExecContext(ctx, `
UPDATE sessions
SET csrf_token = ?
WHERE token = ? AND expires_at > CURRENT_TIMESTAMP AND csrf_token = ''
`, csrfToken, sessionToken)
	if err != nil {
		return "", err
	}

	changed, err := result.RowsAffected()
	if err != nil {
		return "", err
	}

	if changed != 1 {
		return "", errors.New("session not found or csrf token already set")
	}

	return csrfToken, nil
}

func (s *Store) Session(ctx context.Context, token string) (domain.SessionContext, error) {
	var userID, activeCompanyID int

	err := s.db.QueryRowContext(ctx, `
SELECT user_id, active_company_id
FROM sessions
WHERE token = ? AND expires_at > CURRENT_TIMESTAMP
`, token).Scan(&userID, &activeCompanyID)
	if err != nil {
		return domain.SessionContext{}, err
	}

	user, err := s.user(ctx, userID)
	if err != nil {
		return domain.SessionContext{}, err
	}

	if err := s.SetActiveCompany(ctx, user.ID, activeCompanyID); err != nil {
		return domain.SessionContext{}, err
	}

	company, err := s.GetCompany(ctx, activeCompanyID)
	if err != nil {
		return domain.SessionContext{}, err
	}

	membership, err := s.activeMembership(ctx, user.ID, activeCompanyID)
	if err != nil {
		return domain.SessionContext{}, err
	}

	isSystemAdmin, err := s.IsSystemAdmin(ctx, user.ID)
	if err != nil {
		return domain.SessionContext{}, err
	}

	return domain.SessionContext{
		User:            user,
		ActiveCompanyID: activeCompanyID,
		Company:         &company,
		Membership:      &membership,
		IsSystemAdmin:   isSystemAdmin,
	}, nil
}

func (s *Store) SystemAdmins(ctx context.Context) ([]domain.User, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT u.id, u.email, u.first_name, u.last_name, u.middle_name
		FROM system_admins sa
		JOIN users u ON u.id = sa.user_id
		ORDER BY u.last_name, u.first_name
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var admins []domain.User

	for rows.Next() {
		var user domain.User

		if err := rows.Scan(
			&user.ID,
			&user.Email,
			&user.FirstName,
			&user.LastName,
			&user.MiddleName,
		); err != nil {
			return nil, err
		}

		admins = append(admins, user)
	}

	return admins, rows.Err()
}

func (s *Store) AddSystemAdmin(ctx context.Context, userID int) (bool, error) {
	result, err := s.db.ExecContext(ctx, `
		INSERT OR IGNORE INTO system_admins (user_id)
		VALUES (?)
	`, userID)
	if err != nil {
		return false, err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}

	return affected > 0, nil
}

func (s *Store) RemoveSystemAdmin(ctx context.Context, userID int) error {
	result, err := s.db.ExecContext(ctx, `
		DELETE FROM system_admins
		WHERE user_id = ?
	`, userID)
	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if affected == 0 {
		return sql.ErrNoRows
	}

	return nil
}

func (s *Store) activeMembership(
	ctx context.Context,
	userID, companyID int,
) (domain.Membership, error) {
	var membership domain.Membership
	var status string

	err := s.db.QueryRowContext(ctx, `
SELECT m.company_id, c.name, m.role, m.status
FROM company_memberships AS m
JOIN companies AS c ON c.id = m.company_id
WHERE m.user_id = ? AND m.company_id = ? AND m.status = 'active'
`, userID, companyID).Scan(
		&membership.CompanyID,
		&membership.CompanyName,
		&membership.Role,
		&status,
	)
	if err != nil {
		return domain.Membership{}, err
	}

	membership.Active = status == "active"
	return membership, nil
}

func (s *Store) DeleteSession(ctx context.Context, token string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE token = ?", token)
	return err
}

func NewToken() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}

	return hex.EncodeToString(bytes), nil
}
