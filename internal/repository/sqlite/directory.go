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

func (s *Store) Directory(
	ctx context.Context,
	companyID int,
	query string,
) ([]domain.DirectoryEntry, []domain.Department, int, int, error) {
	like := "%" + strings.ToLower(strings.TrimSpace(query)) + "%"

	rows, err := s.db.QueryContext(ctx, `
SELECT
e.id,
coalesce(e.user_id, 0) AS user_id,
e.company_id,
coalesce(p.name, '') AS position,
coalesce(p.id, 0) AS position_id,
coalesce(p.rank, 100) AS position_rank,
coalesce(e.work_email, '') AS work_email,
coalesce(e.internal_phone, '') AS internal_phone,
coalesce(e.mattermost_username, '') AS mattermost_username,
e.show_personal_email,
e.show_in_directory,
coalesce(e.primary_department_id, 0) AS primary_department_id,
e.role,
e.version,
e.date_hired,
coalesce(u.id, 0) AS joined_user_id,
coalesce(u.email, '') AS email,
coalesce(u.avatar_image, '') AS avatar_image,
coalesce(u.first_name, '') AS first_name,
coalesce(u.last_name, '') AS last_name,
coalesce(u.middle_name, '') AS middle_name,
coalesce(u.city, '') AS city,
coalesce(u.mobile_phone, '') AS mobile_phone,
CASE
WHEN e.show_personal_email = 1 THEN coalesce(u.personal_email, '')
ELSE ''
END AS personal_email,
coalesce(u.telegram_username, '') AS telegram_username
FROM employees AS e
LEFT JOIN users AS u ON u.id = e.user_id
LEFT JOIN positions AS p ON p.id = e.position_id
WHERE e.company_id = ?
AND e.status = 'active'
AND e.show_in_directory = 1
AND lower(
coalesce(u.last_name, '') || ' ' ||
coalesce(u.first_name, '') || ' ' ||
coalesce(u.middle_name, '') || ' ' ||
coalesce(p.name, '')
) LIKE ?
ORDER BY coalesce(p.rank, 100), coalesce(u.last_name, ''), coalesce(u.first_name, ''), e.id
`, companyID, like)
	if err != nil {
		return nil, nil, 0, 0, err
	}
	defer rows.Close()

	var entries []domain.DirectoryEntry

	for rows.Next() {
		entry, err := scanDirectoryEntry(rows)
		if err != nil {
			return nil, nil, 0, 0, err
		}

		entries = append(entries, entry)
	}

	if err := rows.Err(); err != nil {
		return nil, nil, 0, 0, err
	}

	departmentRows, err := s.db.QueryContext(ctx, `
SELECT dp.id, dp.company_id, coalesce(dp.parent_id, 0), dp.name, dp.path,
       dp.depth, dp.sort_order, coalesce(d.head_employee_id, 0)
FROM department_paths dp
JOIN departments d ON d.id = dp.id
WHERE dp.company_id = ?
ORDER BY dp.sort_key
`, companyID)
	if err != nil {
		return nil, nil, 0, 0, err
	}
	defer departmentRows.Close()

	var departments []domain.Department

	for departmentRows.Next() {
		var department domain.Department

		if err := departmentRows.Scan(
			&department.ID,
			&department.CompanyID,
			&department.ParentID,
			&department.Name,
			&department.Path,
			&department.Depth,
			&department.SortOrder,
			&department.HeadEmployeeID,
		); err != nil {
			return nil, nil, 0, 0, err
		}

		departments = append(departments, department)
	}

	if err := departmentRows.Err(); err != nil {
		return nil, nil, 0, 0, err
	}

	var distinctCities int
	var total int

	err = s.db.QueryRowContext(ctx, `
SELECT count(DISTINCT coalesce(u.city, '')), count(*)
FROM employees AS e
LEFT JOIN users AS u ON u.id = e.user_id
WHERE e.company_id = ?
	AND e.status = 'active'
	AND e.show_in_directory = 1
`, companyID).Scan(&distinctCities, &total)
	if err != nil {
		return nil, nil, 0, 0, err
	}

	return entries, departments, total, distinctCities, nil
}

func (s *Store) Employee(
	ctx context.Context,
	companyID, employeeID int,
) (domain.DirectoryEntry, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT
e.id,
coalesce(e.user_id, 0) AS user_id,
e.company_id,
coalesce(p.name, '') AS position,
coalesce(p.id, 0) AS position_id,
coalesce(p.rank, 100) AS position_rank,
coalesce(e.work_email, '') AS work_email,
coalesce(e.internal_phone, '') AS internal_phone,
coalesce(e.mattermost_username, '') AS mattermost_username,
e.show_personal_email,
e.show_in_directory,
coalesce(e.primary_department_id, 0) AS primary_department_id,
e.role,
e.version,
e.date_hired,
coalesce(u.id, 0) AS joined_user_id,
coalesce(u.email, '') AS email,
coalesce(u.avatar_image, '') AS avatar_image,
coalesce(u.first_name, '') AS first_name,
coalesce(u.last_name, '') AS last_name,
coalesce(u.middle_name, '') AS middle_name,
coalesce(u.city, '') AS city,
coalesce(u.mobile_phone, '') AS mobile_phone,
CASE
WHEN e.show_personal_email = 1 THEN coalesce(u.personal_email, '')
ELSE ''
END AS personal_email,
coalesce(u.telegram_username, '') AS telegram_username
FROM employees AS e
LEFT JOIN users AS u ON u.id = e.user_id
LEFT JOIN positions AS p ON p.id = e.position_id
WHERE e.id = ? AND e.company_id = ? AND e.status = 'active'
`, employeeID, companyID)
	return scanDirectoryEntry(row)
}

func (s *Store) EmployeeByUser(
	ctx context.Context,
	companyID, userID int,
) (domain.DirectoryEntry, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT
e.id,
e.user_id,
e.company_id,
coalesce(p.name, '') AS position,
coalesce(p.id, 0) AS position_id,
coalesce(p.rank, 100) AS position_rank,
coalesce(e.work_email, '') AS work_email,
coalesce(e.internal_phone, '') AS internal_phone,
coalesce(e.mattermost_username, '') AS mattermost_username,
e.show_personal_email,
e.show_in_directory,
coalesce(e.primary_department_id, 0) AS primary_department_id,
e.role,
e.version,
e.date_hired,
u.id,
u.email,
coalesce(u.avatar_image, ''),
coalesce(u.first_name, ''),
coalesce(u.last_name, ''),
coalesce(u.middle_name, ''),
coalesce(u.city, ''),
coalesce(u.mobile_phone, ''),
coalesce(u.personal_email, '') AS personal_email,
coalesce(u.telegram_username, '')
FROM employees AS e
JOIN users AS u ON u.id = e.user_id
LEFT JOIN positions AS p ON p.id = e.position_id
WHERE e.user_id = ? AND e.company_id = ? AND e.status = 'active'
`, userID, companyID)

	return scanDirectoryEntry(row)
}

func (s *Store) UpdateOwnContacts(
	ctx context.Context,
	userID, companyID, _ int,
	update repository.ContactUpdate,
) (domain.DirectoryEntry, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.DirectoryEntry{}, err
	}
	defer func() { _ = tx.Rollback() }()

	firstName := strings.TrimSpace(update.FirstName)
	lastName := strings.TrimSpace(update.LastName)
	middleName := strings.TrimSpace(update.MiddleName)
	updateNames := update.UpdateName || firstName != "" || lastName != "" || middleName != ""

	query := `
UPDATE users
SET
    mobile_phone = ?,
    personal_email = ?,
    telegram_username = ?,
    birthday = NULLIF(?, ''),
    show_birthday = ?`
	args := []any{
		update.MobilePhone,
		update.PersonalEmail,
		update.TelegramUsername,
		update.Birthday,
		update.ShowBirthday,
	}
	if updateNames {
		query += `,
    first_name = ?,
    last_name = ?,
    middle_name = ?,
    full_name = ?`
		args = append(args, firstName, lastName, middleName,
			joinName(lastName, firstName, middleName))
	}
	query += `
WHERE id = ?
`
	args = append(args, userID)

	result, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return domain.DirectoryEntry{}, err
	}

	changed, err := result.RowsAffected()
	if err != nil {
		return domain.DirectoryEntry{}, err
	}

	if changed != 1 {
		return domain.DirectoryEntry{}, errors.New("user not found")
	}

	var employeeID int

	err = tx.QueryRowContext(ctx, `
SELECT id FROM employees WHERE user_id = ? AND company_id = ?
`, userID, companyID).Scan(&employeeID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.DirectoryEntry{}, errors.New("version conflict or forbidden")
	}

	if err != nil {
		return domain.DirectoryEntry{}, err
	}

	result, err = tx.ExecContext(ctx, `
UPDATE employees
SET
	show_personal_email = ?,
	mattermost_username = ?,
	version = version + 1,
	updated_at = CURRENT_TIMESTAMP
WHERE id = ?
	AND user_id = ?
	AND company_id = ?
	AND version = ?
`,
		update.ShowPersonalEmail,
		update.MattermostUsername,
		employeeID,
		userID,
		companyID,
		update.Version,
	)
	if err != nil {
		return domain.DirectoryEntry{}, err
	}

	changed, err = result.RowsAffected()
	if err != nil {
		return domain.DirectoryEntry{}, err
	}

	if changed == 0 {
		return domain.DirectoryEntry{}, errors.New("version conflict or forbidden")
	}

	if _, err = tx.ExecContext(ctx, `
INSERT INTO audit_logs (
	actor_user_id, company_id, action, entity_type, entity_id, details
)
VALUES (?, ?, 'contacts.updated', 'employee', ?, 'self-service update')
`, userID, companyID, employeeID); err != nil {
		return domain.DirectoryEntry{}, err
	}

	if err = tx.Commit(); err != nil {
		return domain.DirectoryEntry{}, err
	}

	return s.EmployeeByUser(ctx, companyID, userID)
}

type directoryScanner interface {
	Scan(...any) error
}

func scanDirectoryEntry(scanner directoryScanner) (domain.DirectoryEntry, error) {
	var entry domain.DirectoryEntry
	var dateHired string
	var userID int

	if err := scanner.Scan(
		&entry.Employee.ID,
		&userID,
		&entry.Employee.CompanyID,
		&entry.Employee.Position,
		&entry.Employee.PositionID,
		&entry.Employee.PositionRank,
		&entry.Employee.WorkEmail,
		&entry.Employee.InternalPhone,
		&entry.Employee.MattermostUsername,
		&entry.Employee.ShowPersonalEmail,
		&entry.Employee.ShowInDirectory,
		&entry.Employee.PrimaryDepartmentID,
		&entry.Employee.Role,
		&entry.Employee.Version,
		&dateHired,
		&userID,
		&entry.User.Email,
		&entry.User.AvatarImage,
		&entry.User.FirstName,
		&entry.User.LastName,
		&entry.User.MiddleName,
		&entry.User.City,
		&entry.User.MobilePhone,
		&entry.User.PersonalEmail,
		&entry.User.TelegramUsername,
	); err != nil {
		return domain.DirectoryEntry{}, err
	}

	entry.User.ID = userID
	entry.Employee.UserID = userID
	entry.Employee.DateHired, _ = time.Parse("2006-01-02", dateHired)

	return entry, nil
}
