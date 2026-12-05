package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

const invitationTimeLayout = "2006-01-02 15:04:05"

func (s *Store) CreateInvitedAccount(
	ctx context.Context,
	actorUserID, companyID int,
	input domain.AccountInput,
	tokenHash string,
	expiresAt time.Time,
) (domain.Account, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Account{}, err
	}
	defer func() { _ = tx.Rollback() }()

	userID, err := insertInvitedAccountTx(
		ctx, tx, actorUserID, companyID, input, tokenHash, expiresAt,
	)
	if err != nil {
		return domain.Account{}, err
	}

	if err = tx.Commit(); err != nil {
		return domain.Account{}, err
	}

	return s.Account(ctx, companyID, userID)
}

// insertInvitedAccountTx is shared with the future batch import so that many
// accounts can be created in one transaction.
func insertInvitedAccountTx(
	ctx context.Context,
	tx *sql.Tx,
	actorUserID, companyID int,
	input domain.AccountInput,
	tokenHash string,
	expiresAt time.Time,
) (int, error) {
	if err := validateDepartmentTx(ctx, tx, companyID, input.DepartmentID); err != nil {
		return 0, err
	}

	email := strings.ToLower(strings.TrimSpace(input.Email))

	var taken int

	if err := tx.QueryRowContext(ctx, `
SELECT count(*) FROM users WHERE lower(email) = ?
`, email).Scan(&taken); err != nil {
		return 0, err
	}
	if taken > 0 {
		return 0, repository.ErrLoginEmailTaken
	}

	fullName := joinName(input.LastName, input.FirstName, input.MiddleName)

	result, err := tx.ExecContext(ctx, `
INSERT INTO users (
	email, password_hash, full_name, theme, status,
	first_name, last_name, middle_name, city, mobile_phone,
	personal_email, telegram_username
)
VALUES (?, '', ?, 'mist', 'invited', ?, ?, ?, ?, ?, ?, ?)
`,
		email,
		fullName,
		input.FirstName,
		input.LastName,
		input.MiddleName,
		input.City,
		input.MobilePhone,
		input.PersonalEmail,
		input.TelegramUsername,
	)
	if err != nil {
		return 0, err
	}

	userID64, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	userID := int(userID64)

	if _, err = tx.ExecContext(ctx, `
INSERT INTO company_memberships (user_id, company_id, role, status)
VALUES (?, ?, 'employee', 'inactive')
`, userID, companyID); err != nil {
		return 0, err
	}

	if _, err = tx.ExecContext(ctx, `
INSERT INTO employees (
	user_id, company_id, position_id, work_email, internal_phone,
	mattermost_username, show_personal_email, show_in_directory,
	primary_department_id, role, status, date_hired, version
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, NULLIF(?, 0), 'employee', 'inactive', date('now'), 1)
`,
		userID,
		companyID,
		input.PositionID,
		input.WorkEmail,
		input.InternalPhone,
		input.MattermostUsername,
		input.ShowPersonalEmail,
		input.ShowInDirectory,
		input.DepartmentID,
	); err != nil {
		return 0, err
	}

	var actor any
	if actorUserID > 0 {
		actor = actorUserID
	}

	if _, err = tx.ExecContext(ctx, `
INSERT INTO invitations (user_id, company_id, token_hash, expires_at, created_by)
VALUES (?, ?, ?, ?, ?)
`, userID, companyID, tokenHash, expiresAt.UTC().Format(invitationTimeLayout), actor); err != nil {
		return 0, err
	}

	if _, err = tx.ExecContext(ctx, `
INSERT INTO audit_logs (
	actor_user_id, company_id, action, entity_type, entity_id, details
)
VALUES (?, ?, 'account.invited', 'user', ?, 'created passwordless account with invitation')
`, actor, companyID, userID); err != nil {
		return 0, err
	}

	return userID, nil
}

func (s *Store) ActivateInvitedAccount(
	ctx context.Context,
	actorUserID, companyID, userID int,
) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	result, err := tx.ExecContext(ctx, `
UPDATE company_memberships
SET status = 'active'
WHERE company_id = ? AND user_id = ? AND status = 'inactive'
	AND EXISTS (SELECT 1 FROM users WHERE id = ? AND status = 'invited')
`, companyID, userID, userID)
	if err != nil {
		return err
	}

	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed != 1 {
		return repository.ErrAccountNotInvited
	}

	if _, err = tx.ExecContext(ctx, `
UPDATE employees
SET status = 'active', updated_at = CURRENT_TIMESTAMP, version = version + 1
WHERE company_id = ? AND user_id = ?
`, companyID, userID); err != nil {
		return err
	}

	var actor any
	if actorUserID > 0 {
		actor = actorUserID
	}

	if _, err = tx.ExecContext(ctx, `
INSERT INTO audit_logs (
	actor_user_id, company_id, action, entity_type, entity_id, details
)
VALUES (?, ?, 'account.invitation_delivered', 'user', ?, 'activated after invitation delivery')
`, actor, companyID, userID); err != nil {
		return err
	}

	return tx.Commit()
}

func (s *Store) ReactivateAccount(
	ctx context.Context,
	actorUserID, companyID, userID int,
) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	result, err := tx.ExecContext(ctx, `
UPDATE company_memberships
SET status = 'active'
WHERE company_id = ? AND user_id = ? AND status = 'inactive'
  AND EXISTS (SELECT 1 FROM users WHERE id = ? AND status = 'active')
`, companyID, userID, userID)
	if err != nil {
		return err
	}

	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if changed != 1 {
		return errors.New("account is not an inactive existing user")
	}

	if _, err = tx.ExecContext(ctx, `
UPDATE employees
SET status = 'active', updated_at = CURRENT_TIMESTAMP, version = version + 1
WHERE company_id = ? AND user_id = ?
`, companyID, userID); err != nil {
		return err
	}

	var actor any
	if actorUserID > 0 {
		actor = actorUserID
	}

	if _, err = tx.ExecContext(ctx, `
INSERT INTO audit_logs (
	actor_user_id, company_id, action, entity_type, entity_id, details
)
VALUES (?, ?, 'account.reactivated', 'user', ?, 'reactivated with a login link')
`, actor, companyID, userID); err != nil {
		return err
	}

	return tx.Commit()
}

func nullInt(value int) any {
	if value == 0 {
		return nil
	}

	return value
}
