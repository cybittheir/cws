package sqlite

import (
	"context"
	"database/sql"
	"strings"
	"unicode/utf8"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

const (
	maxServiceNameLength  = 120
	maxServiceLoginLength = 200
)

func (s *Store) Services(ctx context.Context, companyID int) ([]domain.Service, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, company_id, name, description, kind, is_active, is_email_service
FROM services
WHERE company_id = ?
ORDER BY name
`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var services []domain.Service
	index := make(map[int]int)

	for rows.Next() {
		var (
			service   domain.Service
			active    int
			emailFlag int
		)

		if err := rows.Scan(
			&service.ID,
			&service.CompanyID,
			&service.Name,
			&service.Description,
			&service.Kind,
			&active,
			&emailFlag,
		); err != nil {
			return nil, err
		}

		service.Active = active == 1
		service.IsEmailService = emailFlag == 1
		index[service.ID] = len(services)
		services = append(services, service)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	signerRows, err := s.db.QueryContext(ctx, `
SELECT ss.service_id, ss.position_id, p.name, ss.priority
FROM service_signers AS ss
JOIN services AS sv ON sv.id = ss.service_id
JOIN positions AS p ON p.id = ss.position_id
WHERE sv.company_id = ?
ORDER BY ss.service_id, ss.priority
`, companyID)
	if err != nil {
		return nil, err
	}
	defer signerRows.Close()

	for signerRows.Next() {
		var signer domain.ServiceSigner

		if err := signerRows.Scan(
			&signer.ServiceID,
			&signer.PositionID,
			&signer.PositionName,
			&signer.Priority,
		); err != nil {
			return nil, err
		}

		if i, ok := index[signer.ServiceID]; ok {
			services[i].Signers = append(services[i].Signers, signer)
		}
	}

	return services, signerRows.Err()
}

func (s *Store) CreateService(
	ctx context.Context,
	actorUserID, companyID int,
	name, description, kind string,
) (int, error) {
	name, kind, err := normalizeService(name, kind)
	if err != nil {
		return 0, err
	}
	description = strings.TrimSpace(description)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	taken, err := serviceNameTakenTx(ctx, tx, companyID, name, 0)
	if err != nil {
		return 0, err
	}
	if taken {
		return 0, repository.ErrServiceNameTaken
	}

	result, err := tx.ExecContext(ctx, `
INSERT INTO services (company_id, name, description, kind)
VALUES (?, ?, ?, ?)
`, companyID, name, description, kind)
	if err != nil {
		return 0, err
	}

	id64, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	id := int(id64)

	if err = serviceAuditTx(ctx, tx, actorUserID, companyID, "service.created", "service", id); err != nil {
		return 0, err
	}

	if err = tx.Commit(); err != nil {
		return 0, err
	}

	return id, nil
}

func (s *Store) UpdateService(
	ctx context.Context,
	actorUserID, companyID, serviceID int,
	name, description, kind string,
	active bool,
) error {
	name, kind, err := normalizeService(name, kind)
	if err != nil {
		return err
	}
	description = strings.TrimSpace(description)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	ok, err := serviceInCompanyTx(ctx, tx, companyID, serviceID)
	if err != nil {
		return err
	}
	if !ok {
		return repository.ErrServiceNotFound
	}

	taken, err := serviceNameTakenTx(ctx, tx, companyID, name, serviceID)
	if err != nil {
		return err
	}
	if taken {
		return repository.ErrServiceNameTaken
	}

	activeValue := 0
	if active {
		activeValue = 1
	}

	if _, err = tx.ExecContext(ctx, `
UPDATE services
SET name = ?, description = ?, kind = ?, is_active = ?
WHERE id = ? AND company_id = ?
`, name, description, kind, activeValue, serviceID, companyID); err != nil {
		return err
	}

	if err = serviceAuditTx(ctx, tx, actorUserID, companyID, "service.updated", "service", serviceID); err != nil {
		return err
	}

	return tx.Commit()
}

// SetServiceEmailFlag sets the single corporate-email service of a company.
// Marking another service clears the flag from the previous one.
func (s *Store) SetServiceEmailFlag(
	ctx context.Context,
	actorUserID, companyID, serviceID int,
	isEmail bool,
) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	ok, err := serviceInCompanyTx(ctx, tx, companyID, serviceID)
	if err != nil {
		return err
	}
	if !ok {
		return repository.ErrServiceNotFound
	}

	if isEmail {
		if _, err = tx.ExecContext(ctx, `
UPDATE services
SET is_email_service = CASE WHEN id = ? THEN 1 ELSE 0 END
WHERE company_id = ?
`, serviceID, companyID); err != nil {
			return err
		}
	} else {
		if _, err = tx.ExecContext(ctx, `
UPDATE services SET is_email_service = 0
WHERE id = ? AND company_id = ?
`, serviceID, companyID); err != nil {
			return err
		}
	}

	if err = serviceAuditTx(ctx, tx, actorUserID, companyID, "service.email_flag_set", "service", serviceID); err != nil {
		return err
	}

	return tx.Commit()
}

// SetServiceSigners replaces all signer positions of a service at once.
// An empty list clears them.
func (s *Store) SetServiceSigners(
	ctx context.Context,
	actorUserID, companyID, serviceID int,
	signers []domain.ServiceSigner,
) error {
	positions := make(map[int]bool, len(signers))
	priorities := make(map[int]bool, len(signers))

	for _, signer := range signers {
		if signer.PositionID <= 0 || signer.Priority <= 0 ||
			positions[signer.PositionID] || priorities[signer.Priority] {
			return repository.ErrServiceSignersInvalid
		}

		positions[signer.PositionID] = true
		priorities[signer.Priority] = true
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	ok, err := serviceInCompanyTx(ctx, tx, companyID, serviceID)
	if err != nil {
		return err
	}
	if !ok {
		return repository.ErrServiceNotFound
	}

	for _, signer := range signers {
		var count int

		if err = tx.QueryRowContext(ctx, `
SELECT count(*) FROM positions WHERE id = ? AND company_id = ?
`, signer.PositionID, companyID).Scan(&count); err != nil {
			return err
		}
		if count != 1 {
			return repository.ErrServiceSignersInvalid
		}
	}

	if _, err = tx.ExecContext(ctx, `
DELETE FROM service_signers WHERE service_id = ?
`, serviceID); err != nil {
		return err
	}

	for _, signer := range signers {
		if _, err = tx.ExecContext(ctx, `
INSERT INTO service_signers (service_id, position_id, priority)
VALUES (?, ?, ?)
`, serviceID, signer.PositionID, signer.Priority); err != nil {
			return err
		}
	}

	if err = serviceAuditTx(ctx, tx, actorUserID, companyID, "service.signers_set", "service", serviceID); err != nil {
		return err
	}

	return tx.Commit()
}

func (s *Store) AddServiceAccount(
	ctx context.Context,
	actorUserID, companyID, serviceID, employeeID int,
	login, note string,
) (int, error) {
	login = strings.TrimSpace(login)
	note = strings.TrimSpace(note)

	if login == "" || utf8.RuneCountInString(login) > maxServiceLoginLength {
		return 0, repository.ErrServiceAccountInvalid
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	ok, err := serviceInCompanyTx(ctx, tx, companyID, serviceID)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, repository.ErrServiceNotFound
	}

	var employees int
	if err = tx.QueryRowContext(ctx, `
SELECT count(*)
FROM employees
WHERE id = ? AND company_id = ? AND status = 'active'
`, employeeID, companyID).Scan(&employees); err != nil {
		return 0, err
	}
	if employees != 1 {
		return 0, repository.ErrServiceAccountInvalid
	}

	var duplicates int
	if err = tx.QueryRowContext(ctx, `
SELECT count(*)
FROM service_accounts
WHERE service_id = ? AND employee_id = ? AND login = ? AND status = 'active'
`, serviceID, employeeID, login).Scan(&duplicates); err != nil {
		return 0, err
	}
	if duplicates > 0 {
		return 0, repository.ErrServiceAccountDuplicate
	}

	var actor any
	if actorUserID > 0 {
		actor = actorUserID
	}

	result, err := tx.ExecContext(ctx, `
INSERT INTO service_accounts (
company_id, service_id, employee_id, login, note, created_by_user_id
)
VALUES (?, ?, ?, ?, ?, ?)
`, companyID, serviceID, employeeID, login, note, actor)
	if err != nil {
		return 0, err
	}

	id64, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	id := int(id64)

	if err = serviceAuditTx(ctx, tx, actorUserID, companyID, "service_account.created", "service_account", id); err != nil {
		return 0, err
	}

	if err = tx.Commit(); err != nil {
		return 0, err
	}

	return id, nil
}

func (s *Store) CloseServiceAccount(
	ctx context.Context,
	actorUserID, companyID, serviceID, accountID int,
) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	result, err := tx.ExecContext(ctx, `
UPDATE service_accounts
SET status = 'closed', closed_at = CURRENT_TIMESTAMP
WHERE id = ? AND company_id = ? AND service_id = ? AND status = 'active'
`, accountID, companyID, serviceID)
	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return repository.ErrServiceAccountNotFound
	}

	if err = serviceAuditTx(ctx, tx, actorUserID, companyID, "service_account.closed", "service_account", accountID); err != nil {
		return err
	}

	return tx.Commit()
}

func (s *Store) ServiceAccountsByEmployee(
	ctx context.Context,
	companyID, employeeID int,
) ([]domain.ServiceAccount, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT a.id, a.company_id, a.service_id, sv.name, a.employee_id, a.login,
       a.note, a.status, coalesce(a.created_by_user_id, 0), a.created_at,
       coalesce(a.closed_at, '')
FROM service_accounts AS a
JOIN services AS sv ON sv.id = a.service_id
WHERE a.company_id = ? AND a.employee_id = ?
ORDER BY sv.name, a.id
`, companyID, employeeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var accounts []domain.ServiceAccount

	for rows.Next() {
		var account domain.ServiceAccount

		if err := rows.Scan(
			&account.ID,
			&account.CompanyID,
			&account.ServiceID,
			&account.ServiceName,
			&account.EmployeeID,
			&account.Login,
			&account.Note,
			&account.Status,
			&account.CreatedByUserID,
			&account.CreatedAt,
			&account.ClosedAt,
		); err != nil {
			return nil, err
		}

		accounts = append(accounts, account)
	}

	return accounts, rows.Err()
}

func normalizeService(name, kind string) (string, string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxServiceNameLength {
		return "", "", repository.ErrServiceNameInvalid
	}

	if kind != domain.ServiceKindExternal && kind != domain.ServiceKindInternal {
		return "", "", repository.ErrServiceKindInvalid
	}

	return name, kind, nil
}

func serviceInCompanyTx(
	ctx context.Context,
	tx *sql.Tx,
	companyID, serviceID int,
) (bool, error) {
	var count int

	err := tx.QueryRowContext(ctx, `
SELECT count(*) FROM services WHERE id = ? AND company_id = ?
`, serviceID, companyID).Scan(&count)

	return count == 1, err
}

func serviceNameTakenTx(
	ctx context.Context,
	tx *sql.Tx,
	companyID int,
	name string,
	excludeID int,
) (bool, error) {
	var count int

	err := tx.QueryRowContext(ctx, `
SELECT count(*)
FROM services
WHERE company_id = ? AND name = ? AND id <> ?
`, companyID, name, excludeID).Scan(&count)

	return count > 0, err
}

func serviceAuditTx(
	ctx context.Context,
	tx *sql.Tx,
	actorUserID, companyID int,
	action, entityType string,
	entityID int,
) error {
	var actor any
	if actorUserID > 0 {
		actor = actorUserID
	}

	_, err := tx.ExecContext(ctx, `
INSERT INTO audit_logs (
actor_user_id, company_id, action, entity_type, entity_id, details
)
VALUES (?, ?, ?, ?, ?, ?)
`, actor, companyID, action, entityType, entityID, action)

	return err
}

// ResponsibleServiceIDs returns active services whose signer positions include
// the position of the user's active employee record in the company.
func (s *Store) ResponsibleServiceIDs(
	ctx context.Context,
	companyID, userID int,
) ([]int, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT DISTINCT ss.service_id
FROM service_signers AS ss
JOIN services AS sv ON sv.id = ss.service_id
JOIN employees AS e ON e.position_id = ss.position_id
WHERE sv.company_id = ?
	AND sv.is_active = 1
	AND e.company_id = sv.company_id
	AND e.user_id = ?
	AND e.status = 'active'
`, companyID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []int

	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}

		ids = append(ids, id)
	}

	return ids, rows.Err()
}

func (s *Store) ServiceAccounts(
	ctx context.Context,
	companyID, serviceID int,
) ([]domain.ServiceAccount, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT a.id, a.company_id, a.service_id, sv.name, a.employee_id,
       trim(coalesce(u.last_name, '') || ' ' || coalesce(u.first_name, '')),
       coalesce(e.primary_department_id, 0),
       coalesce(d.name, ''),
       a.login, a.note, a.status,
       coalesce(a.created_by_user_id, 0),
       trim(coalesce(cu.last_name, '') || ' ' || coalesce(cu.first_name, '')),
       a.created_at, coalesce(a.closed_at, '')
FROM service_accounts AS a
JOIN services AS sv ON sv.id = a.service_id
JOIN employees AS e ON e.id = a.employee_id
LEFT JOIN users AS u ON u.id = e.user_id
LEFT JOIN departments AS d ON d.id = e.primary_department_id
LEFT JOIN users AS cu ON cu.id = a.created_by_user_id
WHERE a.company_id = ? AND a.service_id = ?
  AND e.status <> 'prehire'
ORDER BY (a.status = 'active') DESC, u.last_name, a.id
`, companyID, serviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var accounts []domain.ServiceAccount

	for rows.Next() {
		var account domain.ServiceAccount

		if err := rows.Scan(
			&account.ID,
			&account.CompanyID,
			&account.ServiceID,
			&account.ServiceName,
			&account.EmployeeID,
			&account.EmployeeName,
			&account.DepartmentID,
			&account.DepartmentName,
			&account.Login,
			&account.Note,
			&account.Status,
			&account.CreatedByUserID,
			&account.CreatedByName,
			&account.CreatedAt,
			&account.ClosedAt,
		); err != nil {
			return nil, err
		}

		accounts = append(accounts, account)
	}

	return accounts, rows.Err()
}

// ServiceSummaries returns, per service ID, the number of active accounts and
// the position with the highest signing priority (lowest priority number).
func (s *Store) ServiceSummaries(
	ctx context.Context,
	companyID int,
) (map[int]domain.ServiceSummary, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT sv.id,
       (SELECT count(*) FROM service_accounts AS a
        JOIN employees AS ae ON ae.id = a.employee_id
        WHERE a.service_id = sv.id AND a.status = 'active'
          AND ae.status = 'active'),
       coalesce((
           SELECT p.name
           FROM service_signers AS ss
           JOIN positions AS p ON p.id = ss.position_id
           WHERE ss.service_id = sv.id
           ORDER BY ss.priority, ss.position_id
           LIMIT 1
       ), ''),
       coalesce((
           SELECT group_concat(
               trim(coalesce(u.last_name, '') || ' ' || coalesce(u.first_name, '')),
               ', '
           )
           FROM employees AS e
           JOIN users AS u ON u.id = e.user_id
           WHERE e.company_id = sv.company_id
             AND e.status = 'active'
             AND e.position_id = (
                 SELECT ss.position_id
                 FROM service_signers AS ss
                 WHERE ss.service_id = sv.id
                   AND EXISTS (
                       SELECT 1 FROM employees AS x
                       WHERE x.position_id = ss.position_id
                         AND x.company_id = sv.company_id
                         AND x.status = 'active'
                   )
                 ORDER BY ss.priority, ss.position_id
                 LIMIT 1
             )
       ), '')
FROM services AS sv
WHERE sv.company_id = ?
`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	summaries := make(map[int]domain.ServiceSummary)

	for rows.Next() {
		var (
			id      int
			summary domain.ServiceSummary
		)

		if err := rows.Scan(
			&id,
			&summary.ActiveAccounts,
			&summary.PrimaryPosition,
			&summary.PrimarySigner,
		); err != nil {
			return nil, err
		}

		summaries[id] = summary
	}

	return summaries, rows.Err()
}
