package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

func (s *Store) Accounts(ctx context.Context, companyID int) ([]domain.Account, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT
	u.id,
	coalesce(e.id, 0),
	m.company_id,
	u.email,
	coalesce(u.avatar_image, ''),
	coalesce(u.first_name, ''),
	coalesce(u.last_name, ''),
	coalesce(u.middle_name, ''),
	coalesce(
		u.last_name || ' ' || u.first_name || ' ' || u.middle_name,
		u.full_name
	),
	coalesce(p.name, ''),
	coalesce(e.position_id, 0),
	coalesce(u.city, ''),
	coalesce(e.work_email, ''),
	coalesce(e.internal_phone, ''),
	coalesce(u.mobile_phone, ''),
	coalesce(u.personal_email, ''),
	coalesce(e.show_personal_email, 0),
	coalesce(e.show_in_directory, 1),
	coalesce(e.is_sysadmin, 0),
	coalesce(u.telegram_username, ''),
	coalesce(e.mattermost_username, ''),
	coalesce(e.primary_department_id, 0),
	coalesce(d.path, ''),
	m.role,
	m.status
FROM company_memberships AS m
JOIN users AS u ON u.id = m.user_id
LEFT JOIN employees AS e
	ON e.user_id = u.id AND e.company_id = m.company_id
LEFT JOIN department_paths AS d
	ON d.id = e.primary_department_id AND d.company_id = m.company_id
LEFT JOIN positions AS p
	ON p.id = e.position_id
WHERE m.company_id = ?
ORDER BY
	lower(coalesce(u.last_name, u.full_name)),
	lower(coalesce(u.first_name, '')),
	u.id
`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var accounts []domain.Account

	for rows.Next() {
		account, err := scanAccount(rows)
		if err != nil {
			return nil, err
		}
		accounts = append(accounts, account)
	}

	return accounts, rows.Err()
}

func (s *Store) Account(
	ctx context.Context,
	companyID, userID int,
) (domain.Account, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT
	u.id,
	coalesce(e.id, 0),
	m.company_id,
	u.email,
	coalesce(u.avatar_image, ''),
	coalesce(u.first_name, ''),
	coalesce(u.last_name, ''),
	coalesce(u.middle_name, ''),
	coalesce(
		u.last_name || ' ' || u.first_name || ' ' || u.middle_name,
		u.full_name
	),
	coalesce(p.name, ''),
	coalesce(e.position_id, 0),
	coalesce(u.city, ''),
	coalesce(e.work_email, ''),
	coalesce(e.internal_phone, ''),
	coalesce(u.mobile_phone, ''),
	coalesce(u.personal_email, ''),
	coalesce(e.show_personal_email, 0),
	coalesce(e.show_in_directory, 1),
	coalesce(e.is_sysadmin, 0),
	coalesce(u.telegram_username, ''),
	coalesce(e.mattermost_username, ''),
	coalesce(e.primary_department_id, 0),
	coalesce(d.path, ''),
	m.role,
	m.status
FROM company_memberships AS m
JOIN users AS u ON u.id = m.user_id
LEFT JOIN employees AS e
	ON e.user_id = u.id AND e.company_id = m.company_id
LEFT JOIN department_paths AS d
	ON d.id = e.primary_department_id AND d.company_id = m.company_id
LEFT JOIN positions AS p
	ON p.id = e.position_id
WHERE m.company_id = ? AND m.user_id = ?
`, companyID, userID)

	return scanAccount(row)
}

func (s *Store) CreateAccount(
	ctx context.Context,
	actorUserID, companyID int,
	input domain.AccountInput,
	passwordHash string,
) (domain.Account, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Account{}, err
	}
	defer func() { _ = tx.Rollback() }()

	if err := validateDepartmentTx(ctx, tx, companyID, input.DepartmentID); err != nil {
		return domain.Account{}, err
	}

	if err := validatePositionTx(ctx, tx, input.PositionID); err != nil {
		return domain.Account{}, err
	}

	fullName := joinName(input.LastName, input.FirstName, input.MiddleName)

	result, err := tx.ExecContext(ctx, `
INSERT INTO users (
	email,
	password_hash,
	full_name,
	theme,
	status,
	first_name,
	last_name,
	middle_name,
	city,
	mobile_phone,
	personal_email,
	telegram_username
)
VALUES (
	?,
	?,
	?,
	'',
	'active',
	?,
	?,
	?,
	?,
	?,
	?,
	?
)
`,
		input.Email,
		passwordHash,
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
		return domain.Account{}, err
	}

	userID64, err := result.LastInsertId()
	if err != nil {
		return domain.Account{}, err
	}
	userID := int(userID64)

	status := membershipStatus(input.Active)

	if _, err = tx.ExecContext(ctx, `
INSERT INTO company_memberships (user_id, company_id, role, status)
VALUES (?, ?, ?, ?)
`, userID, companyID, input.Role, status); err != nil {
		return domain.Account{}, err
	}

	result, err = tx.ExecContext(ctx, `
INSERT INTO employees (
	user_id,
	company_id,
	position_id,
	work_email,
	internal_phone,
	mattermost_username,
	show_personal_email,
	show_in_directory,
	is_sysadmin,
	primary_department_id,
	role,
	status,
	date_hired,
	version
)
VALUES (
	?,
	?,
	?,
	?,
	?,
	?,
	?,
	?,
	?,
	?,
	?,
	?,
	date('now'),
	1
)
`,
		userID,
		companyID,
		input.PositionID,
		input.WorkEmail,
		input.InternalPhone,
		input.MattermostUsername,
		input.ShowPersonalEmail,
		input.ShowInDirectory,
		boolToInt(input.IsSysadmin),
		input.DepartmentID,
		input.Role,
		status,
	)
	if err != nil {
		return domain.Account{}, err
	}

	if _, err = tx.ExecContext(ctx, `
INSERT INTO audit_logs (
	actor_user_id, company_id, action, entity_type, entity_id, details
)
VALUES (?, ?, 'account.created', 'user', ?, 'created account')
`, actorUserID, companyID, userID); err != nil {
		return domain.Account{}, err
	}

	if err = tx.Commit(); err != nil {
		return domain.Account{}, err
	}

	return s.Account(ctx, companyID, userID)
}

// LinkAccount links an existing user to a company. It creates a membership
// and, if necessary, an employee record. The user's password and global
// profile are never modified.
func (s *Store) LinkAccount(
	ctx context.Context,
	actorUserID, companyID int,
	input domain.AccountInput,
) (domain.Account, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Account{}, err
	}
	defer func() { _ = tx.Rollback() }()

	if err := validateDepartmentTx(ctx, tx, companyID, input.DepartmentID); err != nil {
		return domain.Account{}, err
	}

	if err := validatePositionTx(ctx, tx, input.PositionID); err != nil {
		return domain.Account{}, err
	}

	var userID int

	err = tx.QueryRowContext(ctx, `
SELECT id
FROM users
WHERE email = ?
`, strings.ToLower(strings.TrimSpace(input.Email))).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Account{}, repository.ErrUserNotFound
	}
	if err != nil {
		return domain.Account{}, err
	}

	var membershipCount int

	err = tx.QueryRowContext(ctx, `
SELECT count(*)
FROM company_memberships
WHERE user_id = ? AND company_id = ?
`, userID, companyID).Scan(&membershipCount)
	if err != nil {
		return domain.Account{}, err
	}

	if membershipCount > 0 {
		var existingEmployeeID int

		err = tx.QueryRowContext(ctx, `
SELECT id
FROM employees
WHERE user_id = ? AND company_id = ?
`, userID, companyID).Scan(&existingEmployeeID)

		switch {
		case errors.Is(err, sql.ErrNoRows):
			// Membership exists, but employee card is missing.

		case err != nil:
			return domain.Account{}, err

		default:
			return domain.Account{}, repository.ErrAccountAlreadyLinked
		}
	} else {
		status := membershipStatus(input.Active)

		if _, err = tx.ExecContext(ctx, `
INSERT INTO company_memberships (user_id, company_id, role, status)
VALUES (?, ?, ?, ?)
`, userID, companyID, input.Role, status); err != nil {
			return domain.Account{}, err
		}
	}

	var employeeID int

	err = tx.QueryRowContext(ctx, `
SELECT id
FROM employees
WHERE user_id = ? AND company_id = ?
`, userID, companyID).Scan(&employeeID)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		result, insertErr := tx.ExecContext(ctx, `
INSERT INTO employees (
	user_id,
	company_id,
	position_id,
	work_email,
	internal_phone,
	mattermost_username,
	show_personal_email,
	show_in_directory,
	is_sysadmin,
	primary_department_id,
	role,
	status,
	date_hired,
	version
)
VALUES (
	?,
	?,
	?,
	?,
	?,
	?,
	?,
	?,
	?,
	?,
	?,
	?,
	date('now'),
	1
)
`,
			userID,
			companyID,
			input.PositionID,
			input.WorkEmail,
			input.InternalPhone,
			input.MattermostUsername,
			input.ShowPersonalEmail,
			input.ShowInDirectory,
			boolToInt(input.IsSysadmin),
			input.DepartmentID,
			input.Role,
			membershipStatus(input.Active),
		)
		if insertErr != nil {
			return domain.Account{}, insertErr
		}

		employeeID64, insertErr := result.LastInsertId()
		if insertErr != nil {
			return domain.Account{}, insertErr
		}
		employeeID = int(employeeID64)

	case err != nil:
		return domain.Account{}, err
	}

	if _, err = tx.ExecContext(ctx, `
INSERT INTO audit_logs (
	actor_user_id, company_id, action, entity_type, entity_id, details
)
VALUES (?, ?, 'account.linked', 'user', ?, 'linked existing account')
`, actorUserID, companyID, userID); err != nil {
		return domain.Account{}, err
	}

	if err = tx.Commit(); err != nil {
		return domain.Account{}, err
	}

	return s.Account(ctx, companyID, userID)
}

func (s *Store) UpdateAccount(
	ctx context.Context,
	actorUserID, companyID, userID int,
	input domain.AccountInput,
) (domain.Account, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Account{}, err
	}
	defer func() { _ = tx.Rollback() }()

	if err := validateDepartmentTx(ctx, tx, companyID, input.DepartmentID); err != nil {
		return domain.Account{}, err
	}

	result, err := tx.ExecContext(ctx, `
UPDATE company_memberships
SET role = ?, status = ?
WHERE company_id = ? AND user_id = ?
`, input.Role, membershipStatus(input.Active), companyID, userID)
	if err != nil {
		return domain.Account{}, err
	}

	changed, err := result.RowsAffected()
	if err != nil {
		return domain.Account{}, err
	}

	if changed != 1 {
		return domain.Account{}, errors.New("account membership not found")
	}

	result, err = tx.ExecContext(ctx, `
UPDATE users
SET
	email = coalesce(nullif(?, ''), email),
	first_name = ?,
	last_name = ?,
	middle_name = ?,
	full_name = ?,
	city = ?
WHERE id = ?
`,
		strings.TrimSpace(input.Email),
		input.FirstName,
		input.LastName,
		input.MiddleName,
		joinName(input.LastName, input.FirstName, input.MiddleName),
		input.City,
		userID,
	)
	if err != nil {
		return domain.Account{}, err
	}

	changed, err = result.RowsAffected()
	if err != nil {
		return domain.Account{}, err
	}

	if changed != 1 {
		return domain.Account{}, errors.New("account user not found")
	}

	result, err = tx.ExecContext(ctx, `
UPDATE employees
SET
	position_id = ?,
	work_email = ?,
	internal_phone = ?,
	mattermost_username = ?,
	show_in_directory = ?,
	is_sysadmin = ?,
	primary_department_id = ?,
	role = ?,
	status = ?,
	updated_at = CURRENT_TIMESTAMP,
	version = version + 1
WHERE company_id = ? AND user_id = ?
`,
		input.PositionID,
		input.WorkEmail,
		input.InternalPhone,
		input.MattermostUsername,
		input.ShowInDirectory,
		boolToInt(input.IsSysadmin),
		input.DepartmentID,
		input.Role,
		membershipStatus(input.Active),
		companyID,
		userID,
	)
	if err != nil {
		return domain.Account{}, err
	}

	changed, err = result.RowsAffected()
	if err != nil {
		return domain.Account{}, err
	}

	if changed != 1 {
		return domain.Account{}, errors.New("account employee not found")
	}

	var employeeID int

	if err = tx.QueryRowContext(ctx, `
SELECT id
FROM employees
WHERE company_id = ? AND user_id = ?
`, companyID, userID).Scan(&employeeID); err != nil {
		return domain.Account{}, err
	}

	if _, err = tx.ExecContext(ctx, `
INSERT INTO audit_logs (
	actor_user_id, company_id, action, entity_type, entity_id, details
)
VALUES (?, ?, 'account.updated', 'user', ?, 'updated account')
`, actorUserID, companyID, userID); err != nil {
		return domain.Account{}, err
	}

	if err = tx.Commit(); err != nil {
		return domain.Account{}, err
	}

	return s.Account(ctx, companyID, userID)
}

func (s *Store) ResetAccountPassword(
	ctx context.Context,
	actorUserID, companyID, userID int,
	passwordHash string,
) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var membershipCount int

	if err = tx.QueryRowContext(ctx, `
SELECT count(*)
FROM company_memberships
WHERE company_id = ? AND user_id = ?
`, companyID, userID).Scan(&membershipCount); err != nil {
		return err
	}

	if membershipCount != 1 {
		return errors.New("account membership not found")
	}

	result, err := tx.ExecContext(ctx, `
UPDATE users
SET password_hash = ?, status = 'active'
WHERE id = ? AND status IN ('active', 'invited')
`, passwordHash, userID)
	if err != nil {
		return err
	}

	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if changed != 1 {
		return errors.New("account not found or inactive")
	}

	if _, err = tx.ExecContext(ctx, `
DELETE FROM sessions
WHERE user_id = ?
`, userID); err != nil {
		return err
	}

	if _, err = tx.ExecContext(ctx, `
INSERT INTO audit_logs (
	actor_user_id, company_id, action, entity_type, entity_id, details
)
VALUES (?, ?, 'account.password_reset', 'user', ?, 'password reset')
`, actorUserID, companyID, userID); err != nil {
		return err
	}

	return tx.Commit()
}

func (s *Store) DeactivateAccount(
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
SET status = 'inactive'
WHERE company_id = ? AND user_id = ? AND status = 'active'
`, companyID, userID)
	if err != nil {
		return err
	}

	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if changed != 1 {
		return errors.New("account membership not found or already inactive")
	}

	result, err = tx.ExecContext(ctx, `
UPDATE employees
SET
	status = 'inactive',
	updated_at = CURRENT_TIMESTAMP,
	version = version + 1
WHERE company_id = ? AND user_id = ? AND status = 'active'
`, companyID, userID)
	if err != nil {
		return err
	}

	changed, err = result.RowsAffected()
	if err != nil {
		return err
	}

	if changed != 1 {
		return errors.New("account employee not found or already inactive")
	}

	if _, err = tx.ExecContext(ctx, `
DELETE FROM sessions
WHERE user_id = ? AND active_company_id = ?
`, userID, companyID); err != nil {
		return err
	}

	if _, err = tx.ExecContext(ctx, `
INSERT INTO audit_logs (
	actor_user_id, company_id, action, entity_type, entity_id, details
)
VALUES (?, ?, 'account.deactivated', 'user', ?, 'membership deactivated')
`, actorUserID, companyID, userID); err != nil {
		return err
	}

	return tx.Commit()
}

func validatePositionTx(
	ctx context.Context,
	tx *sql.Tx,
	positionID int,
) error {
	if positionID == 0 {
		return errors.New("position is required")
	}

	var count int

	if err := tx.QueryRowContext(ctx, `
		SELECT count(*)
		FROM positions
		WHERE id = ?
	`, positionID).Scan(&count); err != nil {
		return err
	}

	if count != 1 {
		return repository.ErrPositionNotFound
	}

	return nil
}
