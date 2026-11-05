package sqlite

import (
	"context"
	"crypto/rand"
	"database/sql"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"

	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

type Store struct {
	db *sql.DB
}

func Open(path string, seedDemoData bool) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}

	db.SetMaxOpenConns(1)

	s := &Store{db: db}
	if _, err := db.Exec("PRAGMA foreign_keys = ON; PRAGMA busy_timeout = 5000;"); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := s.migrate(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	if seedDemoData {
		if err := s.seed(context.Background()); err != nil {
			_ = db.Close()
			return nil, err
		}
	}
	if err := s.DeleteExpiredSessions(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}

	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS schema_migrations (
	version TEXT PRIMARY KEY,
	applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
)`); err != nil {
		return err
	}

	entries, err := fs.ReadDir(migrationFS, "migrations")
	if err != nil {
		return err
	}

	var names []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sql") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)

	for _, name := range names {
		var applied int
		if err := s.db.QueryRowContext(
			ctx,
			"SELECT count(*) FROM schema_migrations WHERE version = ?",
			name,
		).Scan(&applied); err != nil {
			return err
		}
		if applied > 0 {
			continue
		}

		migration, err := migrationFS.ReadFile("migrations/" + name)
		if err != nil {
			return err
		}

		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}

		if _, err = tx.ExecContext(ctx, string(migration)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("apply migration %s: %w", name, err)
		}
		if _, err = tx.ExecContext(
			ctx,
			"INSERT INTO schema_migrations(version) VALUES (?)",
			name,
		); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("record migration %s: %w", name, err)
		}
		if err = tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %s: %w", name, err)
		}
	}

	return nil
}

func (s *Store) seed(ctx context.Context) error {
	var count int
	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM users").Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.ExecContext(ctx, `
INSERT INTO companies (id, name, logo_text, time_zone, default_theme) VALUES
(1, 'ООО «Альфа»', 'A', 'Asia/Vladivostok', 'mist'),
(2, 'ООО «Бета»', 'B', 'Asia/Vladivostok', 'sage');

INSERT INTO departments (id, company_id, path, sort_order) VALUES
(1, 1, 'Дирекция → ИТ-служба', 1),
(2, 1, 'Коммерческий блок → Отдел продаж', 2),
(3, 2, 'Технологии → Разработка', 1);
`)
	if err != nil {
		return err
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte("demo"), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, `
INSERT INTO users (id, email, password_hash, full_name, theme) VALUES
(1, ?, ?, ?, ?),
(2, ?, ?, ?, ?);
`,
		"admin@alpha.example", string(passwordHash), "Анна Петрова", "mist",
		"ivan@alpha.example", string(passwordHash), "Иван Петров", "sage",
	)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, `
INSERT INTO company_memberships (user_id, company_id, role, status) VALUES
(1, 1, 'company_admin', 'active'),
(1, 2, 'department_manager', 'active'),
(2, 1, 'employee', 'active');

INSERT INTO employees (
	id, user_id, company_id, first_name, last_name, middle_name,
	position, city, internal_phone, mobile_phone, work_email,
	primary_department_id, role, status, date_hired, version
) VALUES
(1, 1, 1, 'Анна', 'Петрова', '', 'HR-менеджер', 'Владивосток', '101', '+7 900 000-00-01', 'admin@alpha.example', 1, 'company_admin', 'active', '2021-03-01', 1),
(2, 2, 1, 'Иван', 'Петров', 'Алексеевич', 'Senior Go-разработчик', 'Владивосток', '205', '+7 900 000-00-02', 'ivan@alpha.example', 1, 'employee', 'active', '2021-03-01', 1),
(3, NULL, 1, 'Мария', 'Соколова', '', 'Аналитик', 'Владивосток', '206', '+7 900 000-00-03', 'm.sokolova@alpha.example', 1, 'employee', 'active', '2021-03-01', 1),
(4, NULL, 1, 'Ольга', 'Волкова', '', 'Руководитель отдела продаж', 'Владивосток', '311', '+7 900 000-00-04', 'o.volkova@alpha.example', 2, 'department_manager', 'active', '2021-03-01', 1),
(5, NULL, 1, 'Сергей', 'Ким', '', 'Менеджер по продажам', 'Владивосток', '312', '+7 900 000-00-05', 's.kim@alpha.example', 2, 'employee', 'active', '2021-03-01', 1);

INSERT INTO employee_departments (employee_id, department_id, is_primary) VALUES
(1, 1, 1),
(2, 1, 1),
(3, 1, 1),
(3, 2, 0),
(4, 2, 1),
(5, 2, 1);
`)
	if err != nil {
		return err
	}

	return tx.Commit()
}

func (s *Store) Authenticate(ctx context.Context, email, password string) (domain.User, error) {
	var userID int
	var passwordHash string

	err := s.db.QueryRowContext(ctx, `
SELECT id, password_hash
FROM users
WHERE lower(email) = lower(?) AND status = 'active'
`, strings.TrimSpace(email)).Scan(&userID, &passwordHash)
	if err != nil {
		return domain.User{}, errors.New("invalid credentials")
	}

	if bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(password)) != nil {
		return domain.User{}, errors.New("invalid credentials")
	}

	return s.user(ctx, userID)
}

func (s *Store) UserByID(ctx context.Context, userID int) (domain.User, error) {
	return s.user(ctx, userID)
}

func (s *Store) user(ctx context.Context, userID int) (domain.User, error) {
	var user domain.User

	err := s.db.QueryRowContext(ctx, `
SELECT id, email, full_name, theme
FROM users
WHERE id = ? AND status = 'active'
`, userID).Scan(&user.ID, &user.Email, &user.Name, &user.Theme)
	if err != nil {
		return domain.User{}, err
	}

	rows, err := s.db.QueryContext(ctx, `
SELECT m.company_id, c.name, m.role, m.status
FROM company_memberships AS m
JOIN companies AS c ON c.id = m.company_id
WHERE m.user_id = ?
ORDER BY m.company_id
`, userID)
	if err != nil {
		return domain.User{}, err
	}
	defer rows.Close()

	for rows.Next() {
		var membership domain.Membership
		var status string
		if err := rows.Scan(
			&membership.CompanyID,
			&membership.CompanyName,
			&membership.Role,
			&status,
		); err != nil {
			return domain.User{}, err
		}
		membership.Active = status == "active"
		user.Memberships = append(user.Memberships, membership)
		if user.ActiveCompanyID == 0 && membership.Active {
			user.ActiveCompanyID = membership.CompanyID
		}
	}
	if err := rows.Err(); err != nil {
		return domain.User{}, err
	}

	if user.ActiveCompanyID == 0 {
		return domain.User{}, errors.New("no active company membership")
	}

	return user, nil
}

func (s *Store) SetActiveCompany(ctx context.Context, userID, companyID int) error {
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

func (s *Store) Directory(ctx context.Context, companyID int, query string) ([]domain.Employee, []domain.Department, int, int, error) {
	like := "%" + strings.ToLower(strings.TrimSpace(query)) + "%"

	rows, err := s.db.QueryContext(ctx, `
SELECT
	id, company_id, first_name, last_name, middle_name, position, city,
	coalesce(internal_phone, '') AS internal_phone,
	coalesce(mobile_phone, '') AS mobile_phone,
	coalesce(work_email, '') AS work_email,	
	CASE WHEN show_personal_email = 1 THEN coalesce(personal_email, '') ELSE '' END,
	show_personal_email,
	coalesce(telegram_username, ''), coalesce(mattermost_username, ''),
	primary_department_id, role, version, date_hired
FROM employees
WHERE company_id = ?
	AND status = 'active'
	AND lower(last_name || ' ' || first_name || ' ' || middle_name || ' ' || position) LIKE ?
ORDER BY last_name, first_name
`, companyID, like)
	if err != nil {
		return nil, nil, 0, 0, err
	}
	defer rows.Close()

	var employees []domain.Employee
	for rows.Next() {
		var employee domain.Employee
		var dateHired string
		if err := rows.Scan(
			&employee.ID,
			&employee.CompanyID,
			&employee.FirstName,
			&employee.LastName,
			&employee.MiddleName,
			&employee.Position,
			&employee.City,
			&employee.InternalPhone,
			&employee.MobilePhone,
			&employee.WorkEmail,
			&employee.PersonalEmail,
			&employee.ShowPersonalEmail,
			&employee.TelegramUsername,
			&employee.MattermostUsername,
			&employee.PrimaryDepartmentID,
			&employee.Role,
			&employee.Version,
			&dateHired,
		); err != nil {
			return nil, nil, 0, 0, err
		}
		employee.DateHired, _ = time.Parse("2006-01-02", dateHired)
		employees = append(employees, employee)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, 0, 0, err
	}

	departmentRows, err := s.db.QueryContext(ctx, `
SELECT id, company_id, path, sort_order
FROM departments
WHERE company_id = ?
ORDER BY sort_order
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
			&department.Path,
			&department.SortOrder,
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
SELECT count(DISTINCT city), count(*)
FROM employees
WHERE company_id = ? AND status = 'active'
`, companyID).Scan(&distinctCities, &total)
	if err != nil {
		return nil, nil, 0, 0, err
	}

	return employees, departments, total, distinctCities, nil
}

func (s *Store) Employee(ctx context.Context, companyID, employeeID int) (domain.Employee, error) {
	var employee domain.Employee
	var dateHired string

	err := s.db.QueryRowContext(ctx, `
SELECT
	id, company_id, first_name, last_name, middle_name, position, city,
	coalesce(internal_phone, '') AS internal_phone,
	coalesce(mobile_phone, '') AS mobile_phone,
	coalesce(work_email, '') AS work_email,	
	coalesce(personal_email, ''), show_personal_email,
	coalesce(telegram_username, ''), coalesce(mattermost_username, ''),
	primary_department_id, role, version, date_hired
FROM employees
WHERE id = ? AND company_id = ? AND status = 'active'
`, employeeID, companyID).Scan(
		&employee.ID,
		&employee.CompanyID,
		&employee.FirstName,
		&employee.LastName,
		&employee.MiddleName,
		&employee.Position,
		&employee.City,
		&employee.InternalPhone,
		&employee.MobilePhone,
		&employee.WorkEmail,
		&employee.PersonalEmail,
		&employee.ShowPersonalEmail,
		&employee.TelegramUsername,
		&employee.MattermostUsername,
		&employee.PrimaryDepartmentID,
		&employee.Role,
		&employee.Version,
		&dateHired,
	)
	if err != nil {
		return domain.Employee{}, err
	}

	employee.DateHired, _ = time.Parse("2006-01-02", dateHired)
	return employee, nil
}

func (s *Store) UpdateOwnContacts(
	ctx context.Context,
	userID, companyID, employeeID int,
	update repository.ContactUpdate,
) (domain.Employee, error) {
	result, err := s.db.ExecContext(ctx, `
UPDATE employees
SET
	mobile_phone = ?,
	personal_email = ?,
	show_personal_email = ?,
	telegram_username = ?,
	mattermost_username = ?,
	version = version + 1,
	updated_at = CURRENT_TIMESTAMP
WHERE id = ?
	AND user_id = ?
	AND company_id = ?
	AND version = ?
`,
		update.MobilePhone,
		update.PersonalEmail,
		update.ShowPersonalEmail,
		update.TelegramUsername,
		update.MattermostUsername,
		employeeID,
		userID,
		companyID,
		update.Version,
	)
	if err != nil {
		return domain.Employee{}, err
	}

	changed, err := result.RowsAffected()
	if err != nil {
		return domain.Employee{}, err
	}
	if changed == 0 {
		return domain.Employee{}, errors.New("version conflict or forbidden")
	}

	_, err = s.db.ExecContext(ctx, `
INSERT INTO audit_logs (actor_user_id, company_id, action, entity_type, entity_id, details)
VALUES (?, ?, ?, ?, ?, ?)
`, userID, companyID, "contacts.updated", "employee", employeeID, "self-service update")
	if err != nil {
		return domain.Employee{}, err
	}

	return s.Employee(ctx, companyID, employeeID)
}

// Accounts returns memberships and linked employee data for one company only.
// A user can have a separate role and status in another company.
func (s *Store) Accounts(ctx context.Context, companyID int) ([]domain.Account, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT
	u.id,
	coalesce(e.id, 0),
	m.company_id,
	u.email,
	coalesce(e.first_name, ''),
	coalesce(e.last_name, ''),
	coalesce(e.middle_name, ''),
	coalesce(e.last_name || ' ' || e.first_name || ' ' || e.middle_name, u.full_name),
	coalesce(e.position, ''),
	coalesce(e.city, ''),
	coalesce(e.work_email, ''),
	coalesce(e.internal_phone, ''),
	coalesce(e.mobile_phone, ''),
	coalesce(e.personal_email, ''),
	e.show_personal_email,
	coalesce(e.telegram_username, ''),
	coalesce(e.mattermost_username, ''),
	coalesce(e.primary_department_id, 0),
	coalesce(d.path, ''),
	m.role,
	m.status
FROM company_memberships AS m
JOIN users AS u ON u.id = m.user_id
LEFT JOIN employees AS e ON e.user_id = u.id AND e.company_id = m.company_id
LEFT JOIN departments AS d ON d.id = e.primary_department_id AND d.company_id = m.company_id
WHERE m.company_id = ?
ORDER BY lower(coalesce(e.last_name, u.full_name)), lower(coalesce(e.first_name, '')), u.id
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
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return accounts, nil
}

// Account returns one account only when it has a membership in companyID.
func (s *Store) Account(ctx context.Context, companyID, userID int) (domain.Account, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT
	u.id,
	coalesce(e.id, 0),
	m.company_id,
	u.email,
	coalesce(e.first_name, ''),
	coalesce(e.last_name, ''),
	coalesce(e.middle_name, ''),
	coalesce(e.last_name || ' ' || e.first_name || ' ' || e.middle_name, u.full_name),
	coalesce(e.position, ''),
	coalesce(e.city, ''),
	coalesce(e.work_email, ''),
	coalesce(e.internal_phone, ''),
	coalesce(e.mobile_phone, ''),
	coalesce(e.personal_email, ''),
	e.show_personal_email,
	coalesce(e.telegram_username, ''),
	coalesce(e.mattermost_username, ''),
	coalesce(e.primary_department_id, 0),
	coalesce(d.path, ''),
	m.role,
	m.status
FROM company_memberships AS m
JOIN users AS u ON u.id = m.user_id
LEFT JOIN employees AS e ON e.user_id = u.id AND e.company_id = m.company_id
LEFT JOIN departments AS d ON d.id = e.primary_department_id AND d.company_id = m.company_id
WHERE m.company_id = ? AND m.user_id = ?
`, companyID, userID)

	return scanAccount(row)
}

// CreateAccount atomically creates a user, a company membership, an employee
// record and an optional primary department relation. It accepts bcrypt output
// only; plaintext passwords are generated and handled above the repository layer.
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

	fullName := joinName(input.LastName, input.FirstName, input.MiddleName)
	result, err := tx.ExecContext(ctx, `
INSERT INTO users (email, password_hash, full_name, theme, status)
VALUES (?, ?, ?, ?, 'active')
`, input.Email, passwordHash, fullName, "mist")
	if err != nil {
		return domain.Account{}, err
	}

	userID64, err := result.LastInsertId()
	if err != nil {
		return domain.Account{}, err
	}
	userID := int(userID64)

	status := membershipStatus(input.Active)
	_, err = tx.ExecContext(ctx, `
INSERT INTO company_memberships (user_id, company_id, role, status)
VALUES (?, ?, ?, ?)
`, userID, companyID, input.Role, status)
	if err != nil {
		return domain.Account{}, err
	}

	result, err = tx.ExecContext(ctx, `
INSERT INTO employees (
	user_id, company_id, first_name, last_name, middle_name, position,
	city, work_email, internal_phone, mobile_phone, personal_email,
	show_personal_email, telegram_username, mattermost_username,
	primary_department_id, role, status, date_hired, version
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'active', date('now'), 1)
`,
		userID,
		companyID,
		input.FirstName,
		input.LastName,
		input.MiddleName,
		input.Position,
		input.City,
		input.WorkEmail,
		input.InternalPhone,
		input.MobilePhone,
		input.PersonalEmail,
		input.ShowPersonalEmail,
		input.TelegramUsername,
		input.MattermostUsername,
		input.DepartmentID,
		input.Role,
	)
	if err != nil {
		return domain.Account{}, err
	}

	employeeID64, err := result.LastInsertId()
	if err != nil {
		return domain.Account{}, err
	}
	employeeID := int(employeeID64)

	if input.DepartmentID > 0 {
		_, err = tx.ExecContext(ctx, `
INSERT INTO employee_departments (employee_id, department_id, is_primary)
VALUES (?, ?, 1)
`, employeeID, input.DepartmentID)
		if err != nil {
			return domain.Account{}, err
		}
	}

	if _, err = tx.ExecContext(ctx, `
INSERT INTO audit_logs (actor_user_id, company_id, action, entity_type, entity_id, details)
VALUES (?, ?, 'account.created', 'user', ?, 'created account')
`, actorUserID, companyID, userID); err != nil {
		return domain.Account{}, err
	}

	if err = tx.Commit(); err != nil {
		return domain.Account{}, err
	}

	return s.Account(ctx, companyID, userID)
}

// LinkAccount links an existing user to a company. It creates a membership and,
// if necessary, an employee record. The user's password and global profile are
// never modified.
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
		return domain.Account{}, repository.ErrAccountAlreadyLinked
	}

	status := membershipStatus(input.Active)
	if _, err = tx.ExecContext(ctx, `
INSERT INTO company_memberships (user_id, company_id, role, status)
VALUES (?, ?, ?, ?)
`, userID, companyID, input.Role, status); err != nil {
		return domain.Account{}, err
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
	user_id, company_id, first_name, last_name, middle_name, position,
	city, work_email, internal_phone, mobile_phone, personal_email,
	show_personal_email, telegram_username, mattermost_username,
	primary_department_id, role, status, date_hired, version
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'active', date('now'), 1)
`,
			userID,
			companyID,
			input.FirstName,
			input.LastName,
			input.MiddleName,
			input.Position,
			input.City,
			input.WorkEmail,
			input.InternalPhone,
			input.MobilePhone,
			input.PersonalEmail,
			input.ShowPersonalEmail,
			input.TelegramUsername,
			input.MattermostUsername,
			input.DepartmentID,
			input.Role,
		)
		if insertErr != nil {
			return domain.Account{}, insertErr
		}

		employeeID64, insertErr := result.LastInsertId()
		if insertErr != nil {
			return domain.Account{}, insertErr
		}
		employeeID = int(employeeID64)

		if input.DepartmentID > 0 {
			if _, insertErr = tx.ExecContext(ctx, `
INSERT INTO employee_departments (employee_id, department_id, is_primary)
VALUES (?, ?, 1)
`, employeeID, input.DepartmentID); insertErr != nil {
				return domain.Account{}, insertErr
			}
		}
	case err != nil:
		return domain.Account{}, err
	}

	if _, err = tx.ExecContext(ctx, `
INSERT INTO audit_logs (actor_user_id, company_id, action, entity_type, entity_id, details)
VALUES (?, ?, 'account.linked', 'user', ?, 'linked existing account')
`, actorUserID, companyID, userID); err != nil {
		return domain.Account{}, err
	}

	if err = tx.Commit(); err != nil {
		return domain.Account{}, err
	}

	return s.Account(ctx, companyID, userID)
}

// UpdateAccount changes membership and employee data in one company and writes
// an audit record using actorUserID. Global user email and password are not
// editable through this method.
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
UPDATE employees
SET
	first_name = ?,
	last_name = ?,
	middle_name = ?,
	position = ?,
	city = ?,
	work_email = ?,
	internal_phone = ?,
	mobile_phone = ?,
	personal_email = ?,
	show_personal_email = ?,
	telegram_username = ?,
	mattermost_username = ?,
	primary_department_id = ?,
	role = ?,
	updated_at = CURRENT_TIMESTAMP,
	version = version + 1
WHERE company_id = ? AND user_id = ?
`,
		input.FirstName,
		input.LastName,
		input.MiddleName,
		input.Position,
		input.City,
		input.WorkEmail,
		input.InternalPhone,
		input.MobilePhone,
		input.PersonalEmail,
		input.ShowPersonalEmail,
		input.TelegramUsername,
		input.MattermostUsername,
		input.DepartmentID,
		input.Role,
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
DELETE FROM employee_departments
WHERE employee_id = ?
`, employeeID); err != nil {
		return domain.Account{}, err
	}

	if input.DepartmentID > 0 {
		if _, err = tx.ExecContext(ctx, `
INSERT INTO employee_departments (employee_id, department_id, is_primary)
VALUES (?, ?, 1)
`, employeeID, input.DepartmentID); err != nil {
			return domain.Account{}, err
		}
	}

	if _, err = tx.ExecContext(ctx, `
INSERT INTO audit_logs (actor_user_id, company_id, action, entity_type, entity_id, details)
VALUES (?, ?, 'account.updated', 'user', ?, 'updated account')
`, actorUserID, companyID, userID); err != nil {
		return domain.Account{}, err
	}

	if err = tx.Commit(); err != nil {
		return domain.Account{}, err
	}

	return s.Account(ctx, companyID, userID)
}

// ResetAccountPassword replaces a bcrypt hash and removes every existing session
// for the target user. The temporary plaintext password is never stored here.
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
SET password_hash = ?
WHERE id = ? AND status = 'active'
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
INSERT INTO audit_logs (actor_user_id, company_id, action, entity_type, entity_id, details)
VALUES (?, ?, 'account.password_reset', 'user', ?, 'password reset')
`, actorUserID, companyID, userID); err != nil {
		return err
	}

	return tx.Commit()
}

// DeactivateAccount disables only the membership in companyID. It leaves the
// global user record and other company memberships unchanged.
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

	if _, err = tx.ExecContext(ctx, `
DELETE FROM sessions
WHERE user_id = ? AND active_company_id = ?
`, userID, companyID); err != nil {
		return err
	}

	if _, err = tx.ExecContext(ctx, `
INSERT INTO audit_logs (actor_user_id, company_id, action, entity_type, entity_id, details)
VALUES (?, ?, 'account.deactivated', 'user', ?, 'membership deactivated')
`, actorUserID, companyID, userID); err != nil {
		return err
	}

	return tx.Commit()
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

// CSRFToken returns the session-bound CSRF token. For sessions created before
// the token column existed, it generates and persists a new token on first use.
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

func (s *Store) Session(ctx context.Context, token string) (domain.User, error) {
	var userID int
	var activeCompanyID int

	err := s.db.QueryRowContext(ctx, `
SELECT user_id, active_company_id
FROM sessions
WHERE token = ? AND expires_at > CURRENT_TIMESTAMP
`, token).Scan(&userID, &activeCompanyID)
	if err != nil {
		return domain.User{}, err
	}

	user, err := s.user(ctx, userID)
	if err != nil {
		return domain.User{}, err
	}

	if err := s.SetActiveCompany(ctx, user.ID, activeCompanyID); err != nil {
		return domain.User{}, err
	}

	user.ActiveCompanyID = activeCompanyID
	return user, nil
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

type accountScanner interface {
	Scan(...any) error
}

func scanAccount(scanner accountScanner) (domain.Account, error) {
	var account domain.Account
	var status string

	if err := scanner.Scan(
		&account.UserID,
		&account.EmployeeID,
		&account.CompanyID,
		&account.Email,
		&account.FirstName,
		&account.LastName,
		&account.MiddleName,
		&account.FullName,
		&account.Position,
		&account.City,
		&account.WorkEmail,
		&account.InternalPhone,
		&account.MobilePhone,
		&account.PersonalEmail,
		&account.ShowPersonalEmail,
		&account.TelegramUsername,
		&account.MattermostUsername,
		&account.DepartmentID,
		&account.Department,
		&account.Role,
		&status,
	); err != nil {
		return domain.Account{}, err
	}

	account.Active = status == "active"
	return account, nil
}

func validateDepartmentTx(ctx context.Context, tx *sql.Tx, companyID, departmentID int) error {
	if departmentID == 0 {
		return nil
	}

	var count int
	if err := tx.QueryRowContext(ctx, `
SELECT count(*)
FROM departments
WHERE id = ? AND company_id = ?
`, departmentID, companyID).Scan(&count); err != nil {
		return err
	}
	if count != 1 {
		return errors.New("department does not belong to company")
	}

	return nil
}

func membershipStatus(active bool) string {
	if active {
		return "active"
	}
	return "inactive"
}

func joinName(lastName, firstName, middleName string) string {
	parts := make([]string, 0, 3)
	for _, value := range []string{lastName, firstName, middleName} {
		if value = strings.TrimSpace(value); value != "" {
			parts = append(parts, value)
		}
	}
	return strings.Join(parts, " ")
}

func (s *Store) ListCompanies(ctx context.Context) ([]domain.Company, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, name, logo_text, time_zone, default_theme
FROM companies
ORDER BY name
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
			&c.TimeZone,
			&c.DefaultTheme,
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
SELECT id, name, logo_text, time_zone, default_theme
FROM companies
WHERE id = ?
`, id).Scan(
		&c.ID,
		&c.Name,
		&c.LogoText,
		&c.TimeZone,
		&c.DefaultTheme,
	)
	if err != nil {
		return domain.Company{}, err
	}

	return c, nil
}

func (s *Store) CreateCompany(ctx context.Context, creatorUserID int, c domain.Company) (domain.Company, error) {
	if c.LogoText == "" && c.Name != "" {
		c.LogoText = strings.ToUpper(string([]rune(c.Name)[0:1]))
	}
	if c.TimeZone == "" {
		c.TimeZone = "UTC"
	}
	if c.DefaultTheme == "" {
		c.DefaultTheme = "mist"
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

	_, err = tx.ExecContext(ctx, `
INSERT INTO company_memberships (user_id, company_id, role, status)
VALUES (?, ?, ?, ?)
`, creatorUserID, id, string(domain.RoleCompanyAdmin), "active")
	if err != nil {
		return domain.Company{}, err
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
