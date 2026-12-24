package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

func (s *Store) ListCompanies(ctx context.Context) ([]domain.Company, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT
	c.id,
	c.name,
	c.logo_text,
	c.logo_image,
	c.time_zone,
	c.default_theme,
	EXISTS (
		SELECT 1
		FROM company_memberships m
		WHERE m.company_id = c.id
		  AND m.role = 'company_admin'
		  AND m.status = 'active'
	) AS has_admin
FROM companies c
ORDER BY c.name
`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var companies []domain.Company

	for rows.Next() {
		var c domain.Company

		if err := rows.Scan(
			&c.ID,
			&c.Name,
			&c.LogoText,
			&c.LogoImage,
			&c.TimeZone,
			&c.DefaultTheme,
			&c.HasAdmin,
		); err != nil {
			return nil, err
		}

		companies = append(companies, c)
	}

	return companies, rows.Err()
}

func (s *Store) GetCompany(ctx context.Context, id int) (domain.Company, error) {
	var c domain.Company

	err := s.db.QueryRowContext(ctx, `
SELECT
	c.id,
	c.name,
	c.logo_text,
	c.logo_image,
	c.time_zone,
	c.default_theme,
	EXISTS (
		SELECT 1
		FROM company_memberships m
		WHERE m.company_id = c.id
		  AND m.role = 'company_admin'
		  AND m.status = 'active'
	) AS has_admin
FROM companies c
WHERE c.id = ?
`, id).Scan(
		&c.ID,
		&c.Name,
		&c.LogoText,
		&c.LogoImage,
		&c.TimeZone,
		&c.DefaultTheme,
		&c.HasAdmin,
	)
	if err != nil {
		return domain.Company{}, err
	}

	return c, nil
}

// UpdateCompanyLogo stores the relative path of the organization logo. The
// path itself is managed by the HTTP layer, which also owns the uploaded file.
func (s *Store) UpdateCompanyLogo(
	ctx context.Context,
	companyID int,
	logoImage string,
) error {
	result, err := s.db.ExecContext(ctx, `
UPDATE companies SET logo_image = ? WHERE id = ?
`, logoImage, companyID)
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

func (s *Store) CreateCompany(
	ctx context.Context,
	creatorUserID int,
	c domain.Company,
) (domain.Company, error) {
	if c.LogoText == "" && c.Name != "" {
		c.LogoText = strings.ToUpper(string([]rune(c.Name)[0:1]))
	}

	if c.TimeZone == "" {
		c.TimeZone = "UTC"
	}

	if c.DefaultTheme == "" {
		c.DefaultTheme = domain.DefaultThemeCode
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Company{}, err
	}
	defer func() { _ = tx.Rollback() }()

	result, err := tx.ExecContext(ctx, `
INSERT INTO companies (name, logo_text, time_zone, default_theme)
VALUES (?, ?, ?, ?)
`, c.Name, c.LogoText, c.TimeZone, c.DefaultTheme)
	if err != nil {
		return domain.Company{}, err
	}

	id, err := result.LastInsertId()
	if err != nil {
		return domain.Company{}, err
	}

	if creatorUserID > 0 {
		if _, err = tx.ExecContext(ctx, `
INSERT INTO company_memberships (user_id, company_id, role, status)
VALUES (?, ?, ?, ?)
`, creatorUserID, id, string(domain.RoleCompanyAdmin), "active"); err != nil {
			return domain.Company{}, err
		}
	}

	if err := tx.Commit(); err != nil {
		return domain.Company{}, err
	}

	c.ID = int(id)
	return c, nil
}

func (s *Store) UpdateCompany(ctx context.Context, c domain.Company) error {
	result, err := s.db.ExecContext(ctx, `
UPDATE companies
SET name = ?, logo_text = ?, time_zone = ?, default_theme = ?
WHERE id = ?
`, c.Name, c.LogoText, c.TimeZone, c.DefaultTheme, c.ID)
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

func (s *Store) IsInitialized(ctx context.Context) (bool, error) {
	var userCount, companyCount int

	err := s.db.QueryRowContext(ctx, `
SELECT
	(SELECT count(*) FROM users),
	(SELECT count(*) FROM companies)
`).Scan(&userCount, &companyCount)
	if err != nil {
		return false, err
	}

	return userCount > 0 || companyCount > 0, nil
}

func (s *Store) InitializeWorkspace(
	ctx context.Context,
	input domain.WorkspaceInitInput,
	passwordHash string,
) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	companyLogo := strings.TrimSpace(input.CompanyLogo)
	if companyLogo == "" && strings.TrimSpace(input.CompanyName) != "" {
		companyLogo = strings.ToUpper(string([]rune(strings.TrimSpace(input.CompanyName))[0:1]))
	}

	timeZone := strings.TrimSpace(input.TimeZone)
	if timeZone == "" {
		timeZone = "UTC"
	}

	result, err := tx.ExecContext(ctx, `
INSERT INTO companies (name, logo_text, time_zone, default_theme)
VALUES (?, ?, ?, ?)
`, strings.TrimSpace(input.CompanyName), companyLogo, timeZone, domain.DefaultThemeCode)
	if err != nil {
		return 0, err
	}

	companyID64, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	companyID := int(companyID64)

	var departmentID int

	departmentName := strings.TrimSpace(input.DepartmentName)
	if departmentName != "" {
		result, err = tx.ExecContext(ctx, `
INSERT INTO departments (company_id, name, sort_order)
VALUES (?, ?, 1)
`, companyID, departmentName)
		if err != nil {
			return 0, err
		}

		departmentID64, err := result.LastInsertId()
		if err != nil {
			return 0, err
		}
		departmentID = int(departmentID64)
	}

	fullName := joinName(input.AdminLastName, input.AdminFirstName, "")

	result, err = tx.ExecContext(ctx, `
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
	'',
	'',
	'',
	'',
	''
)
`,
		strings.ToLower(strings.TrimSpace(input.AdminEmail)),
		passwordHash,
		fullName,
		input.AdminFirstName,
		input.AdminLastName,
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
VALUES (?, ?, ?, 'active')
`, userID, companyID, string(domain.RoleCompanyAdmin)); err != nil {
		return 0, err
	}

	result, err = tx.ExecContext(ctx, `
INSERT INTO employees (
	user_id,
	company_id,
	work_email,
	internal_phone,
	mattermost_username,
	show_personal_email,
	show_in_directory,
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
	'',
	'',
	0,
	1,
	?,
	?,
	'active',
	date('now'),
	1
)
`,
		userID,
		companyID,
		strings.ToLower(strings.TrimSpace(input.AdminEmail)),
		departmentID,
		string(domain.RoleCompanyAdmin),
	)
	if err != nil {
		return 0, err
	}

	if _, err = tx.ExecContext(ctx, `
INSERT INTO audit_logs (
	actor_user_id, company_id, action, entity_type, entity_id, details
)
VALUES (?, ?, 'workspace.initialized', 'company', ?, 'first-run initialization')
`, userID, companyID, companyID); err != nil {
		return 0, err
	}

	if err = tx.Commit(); err != nil {
		return 0, err
	}

	return companyID, nil
}

func (s *Store) AssignCompanyAdmin(
	ctx context.Context,
	actorUserID, companyID, userID int,
) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var companyCount int

	if err = tx.QueryRowContext(ctx, `
SELECT count(*)
FROM companies
WHERE id = ?
`, companyID).Scan(&companyCount); err != nil {
		return err
	}

	if companyCount != 1 {
		return sql.ErrNoRows
	}

	var userCount int

	if err = tx.QueryRowContext(ctx, `
SELECT count(*)
FROM users
WHERE id = ? AND status = 'active'
`, userID).Scan(&userCount); err != nil {
		return err
	}

	if userCount != 1 {
		return repository.ErrUserNotFound
	}

	var membershipCount int

	if err = tx.QueryRowContext(ctx, `
SELECT count(*)
FROM company_memberships
WHERE company_id = ? AND user_id = ?
`, companyID, userID).Scan(&membershipCount); err != nil {
		return err
	}

	if membershipCount == 0 {
		if _, err = tx.ExecContext(ctx, `
INSERT INTO company_memberships (user_id, company_id, role, status)
VALUES (?, ?, ?, 'active')
`, userID, companyID, string(domain.RoleCompanyAdmin)); err != nil {
			return err
		}
	} else {
		if _, err = tx.ExecContext(ctx, `
UPDATE company_memberships
SET role = ?, status = 'active'
WHERE company_id = ? AND user_id = ?
`, string(domain.RoleCompanyAdmin), companyID, userID); err != nil {
			return err
		}
	}

	var employeeCount int

	if err = tx.QueryRowContext(ctx, `
SELECT count(*)
FROM employees
WHERE company_id = ? AND user_id = ?
`, companyID, userID).Scan(&employeeCount); err != nil {
		return err
	}

	if employeeCount == 0 {
		result, err := tx.ExecContext(ctx, `
INSERT INTO employees (
	user_id,
	company_id,
	work_email,
	internal_phone,
	mattermost_username,
	show_personal_email,
	show_in_directory,
	primary_department_id,
	role,
	status,
	date_hired,
	version
)
VALUES (
	?,
	?,
	'',
	'',
	'',
	0,
	1,
	0,
	?,
	'active',
	date('now'),
	1
)
`,
			userID,
			companyID,
			string(domain.RoleCompanyAdmin),
		)
		if err != nil {
			return err
		}

		employeeID64, err := result.LastInsertId()
		if err != nil {
			return err
		}
		employeeID := int(employeeID64)

		_ = employeeID
	}

	if _, err = tx.ExecContext(ctx, `
INSERT INTO audit_logs (
	actor_user_id, company_id, action, entity_type, entity_id, details
)
VALUES (?, ?, 'company_admin.assigned', 'user', ?, 'system administrator assigned company admin')
`, actorUserID, companyID, userID); err != nil {
		return err
	}

	return tx.Commit()
}

func (s *Store) AssignCompanyAdminByEmail(
	ctx context.Context,
	actorUserID, companyID int,
	email string,
) error {
	email = strings.ToLower(strings.TrimSpace(email))

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var companyCount int

	if err = tx.QueryRowContext(ctx, `
SELECT count(*)
FROM companies
WHERE id = ?
`, companyID).Scan(&companyCount); err != nil {
		return err
	}

	if companyCount != 1 {
		return sql.ErrNoRows
	}

	var userID int

	err = tx.QueryRowContext(ctx, `
SELECT id
FROM users
WHERE lower(email) = ? AND status = 'active'
`, email).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return repository.ErrUserNotFound
	}
	if err != nil {
		return err
	}

	var membershipCount int

	if err = tx.QueryRowContext(ctx, `
SELECT count(*)
FROM company_memberships
WHERE company_id = ? AND user_id = ?
`, companyID, userID).Scan(&membershipCount); err != nil {
		return err
	}

	if membershipCount == 0 {
		if _, err = tx.ExecContext(ctx, `
INSERT INTO company_memberships (user_id, company_id, role, status)
VALUES (?, ?, ?, 'active')
`, userID, companyID, string(domain.RoleCompanyAdmin)); err != nil {
			return err
		}
	} else {
		if _, err = tx.ExecContext(ctx, `
UPDATE company_memberships
SET role = ?, status = 'active'
WHERE company_id = ? AND user_id = ?
`, string(domain.RoleCompanyAdmin), companyID, userID); err != nil {
			return err
		}
	}

	var employeeCount int

	if err = tx.QueryRowContext(ctx, `
SELECT count(*)
FROM employees
WHERE company_id = ? AND user_id = ?
`, companyID, userID).Scan(&employeeCount); err != nil {
		return err
	}

	if employeeCount == 0 {
		if _, err = tx.ExecContext(ctx, `
INSERT INTO employees (
user_id,
company_id,
work_email,
internal_phone,
mattermost_username,
show_personal_email,
show_in_directory,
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
'',
'',
0,
1,
0,
?,
'active',
date('now'),
1
)
`,
			userID,
			companyID,
			email,
			string(domain.RoleCompanyAdmin),
		); err != nil {
			return err
		}
	} else {
		if _, err = tx.ExecContext(ctx, `
UPDATE employees
SET role = ?
WHERE company_id = ? AND user_id = ?
`, string(domain.RoleCompanyAdmin), companyID, userID); err != nil {
			return err
		}
	}

	var actor any
	details := "super administrator assigned company admin"
	if actorUserID > 0 {
		actor = actorUserID
		details = "system administrator assigned company admin"
	}

	if _, err = tx.ExecContext(ctx, `
INSERT INTO audit_logs (
actor_user_id, company_id, action, entity_type, entity_id, details
)
VALUES (?, ?, 'company_admin.assigned', 'user', ?, ?)
`, actor, companyID, userID, details); err != nil {
		return err
	}

	return tx.Commit()
}

func (s *Store) CompanyAdmins(ctx context.Context, companyID int) ([]domain.User, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT u.id, u.email, u.first_name, u.last_name, u.middle_name,
       coalesce(u.avatar_image, '')
FROM company_memberships AS m
JOIN users AS u ON u.id = m.user_id
WHERE m.company_id = ?
  AND m.role = 'company_admin'
  AND m.status = 'active'
  AND u.status = 'active'
ORDER BY u.last_name, u.first_name, u.email
`, companyID)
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
			&user.AvatarImage,
		); err != nil {
			return nil, err
		}

		admins = append(admins, user)
	}

	return admins, rows.Err()
}

func (s *Store) RemoveCompanyAdmin(
	ctx context.Context,
	actorUserID, companyID, userID int,
	newRole domain.Role,
) error {
	switch newRole {
	case domain.RoleEmployee, domain.RoleHR, domain.RoleDepartmentManager:
	default:
		return repository.ErrInvalidNewRole
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var isAdmin int
	if err = tx.QueryRowContext(ctx, `
SELECT count(*)
FROM company_memberships
WHERE company_id = ? AND user_id = ? AND role = 'company_admin' AND status = 'active'
`, companyID, userID).Scan(&isAdmin); err != nil {
		return err
	}
	if isAdmin == 0 {
		return repository.ErrNotCompanyAdmin
	}

	var adminCount int
	if err = tx.QueryRowContext(ctx, `
SELECT count(*)
FROM company_memberships
WHERE company_id = ? AND role = 'company_admin' AND status = 'active'
`, companyID).Scan(&adminCount); err != nil {
		return err
	}
	if adminCount <= 1 {
		return repository.ErrLastCompanyAdmin
	}

	if _, err = tx.ExecContext(ctx, `
UPDATE company_memberships
SET role = ?
WHERE company_id = ? AND user_id = ? AND role = 'company_admin'
`, string(newRole), companyID, userID); err != nil {
		return err
	}

	if _, err = tx.ExecContext(ctx, `
UPDATE employees
SET role = ?
WHERE company_id = ? AND user_id = ?
`, string(newRole), companyID, userID); err != nil {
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
VALUES (?, ?, 'company_admin.removed', 'user', ?, ?)
`, actor, companyID, userID, "new role: "+string(newRole)); err != nil {
		return err
	}

	return tx.Commit()
}

func (s *Store) CreateCompanyAdminUser(
	ctx context.Context,
	actorUserID, companyID int,
	email, firstName, lastName, passwordHash string,
) (int, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	firstName = strings.TrimSpace(firstName)
	lastName = strings.TrimSpace(lastName)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	var companyCount int
	if err = tx.QueryRowContext(ctx, `
SELECT count(*) FROM companies WHERE id = ?
`, companyID).Scan(&companyCount); err != nil {
		return 0, err
	}
	if companyCount != 1 {
		return 0, sql.ErrNoRows
	}

	var emailCount int
	if err = tx.QueryRowContext(ctx, `
SELECT count(*) FROM users WHERE lower(email) = ?
`, email).Scan(&emailCount); err != nil {
		return 0, err
	}
	if emailCount > 0 {
		return 0, repository.ErrEmailTaken
	}

	result, err := tx.ExecContext(ctx, `
INSERT INTO users (
email, password_hash, full_name, theme, status,
first_name, last_name, middle_name, city, mobile_phone,
personal_email, telegram_username
)
VALUES (?, ?, ?, '', 'active', ?, ?, '', '', '', '', '')
`, email, passwordHash, joinName(lastName, firstName, ""), firstName, lastName)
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
VALUES (?, ?, ?, 'active')
`, userID, companyID, string(domain.RoleCompanyAdmin)); err != nil {
		return 0, err
	}

	if _, err = tx.ExecContext(ctx, `
INSERT INTO employees (
user_id, company_id, work_email, internal_phone,
mattermost_username, show_personal_email, show_in_directory,
primary_department_id, role, status, date_hired, version
)
VALUES (?, ?, ?, '', '', 0, 1, 0, ?, 'active', date('now'), 1)
`, userID, companyID, email, string(domain.RoleCompanyAdmin)); err != nil {
		return 0, err
	}

	var actor any
	details := "super administrator created company admin"
	if actorUserID > 0 {
		actor = actorUserID
		details = "system administrator created company admin"
	}

	if _, err = tx.ExecContext(ctx, `
INSERT INTO audit_logs (
actor_user_id, company_id, action, entity_type, entity_id, details
)
VALUES (?, ?, 'company_admin.created', 'user', ?, ?)
`, actor, companyID, userID, details); err != nil {
		return 0, err
	}

	if err = tx.Commit(); err != nil {
		return 0, err
	}

	return userID, nil
}

func (s *Store) ResetCompanyAdminPassword(
	ctx context.Context,
	actorUserID, companyID, userID int,
	passwordHash string,
) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var isAdmin int
	if err = tx.QueryRowContext(ctx, `
SELECT count(*)
FROM company_memberships
WHERE company_id = ? AND user_id = ? AND role = 'company_admin' AND status = 'active'
`, companyID, userID).Scan(&isAdmin); err != nil {
		return err
	}
	if isAdmin == 0 {
		return repository.ErrNotCompanyAdmin
	}

	if _, err = tx.ExecContext(ctx, `
UPDATE users SET password_hash = ? WHERE id = ?
`, passwordHash, userID); err != nil {
		return err
	}

	if _, err = tx.ExecContext(ctx, `
DELETE FROM sessions WHERE user_id = ?
`, userID); err != nil {
		return err
	}

	var actor any
	details := "super administrator reset company admin password"
	if actorUserID > 0 {
		actor = actorUserID
		details = "system administrator reset company admin password"
	}

	if _, err = tx.ExecContext(ctx, `
INSERT INTO audit_logs (
actor_user_id, company_id, action, entity_type, entity_id, details
)
VALUES (?, ?, 'company_admin.password_reset', 'user', ?, ?)
`, actor, companyID, userID, details); err != nil {
		return err
	}

	return tx.Commit()
}
