package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"corporate-workspace/internal/repository"
)

// SetDepartmentHead assigns an active employee of the same company as the
// department head. A non-positive employeeID clears the head.
func (s *Store) SetDepartmentHead(
	ctx context.Context,
	actorUserID, companyID, departmentID, employeeID int,
) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	ok, err := departmentInCompanyTx(ctx, tx, companyID, departmentID)
	if err != nil {
		return err
	}
	if !ok {
		return repository.ErrDepartmentNotFound
	}

	var head any

	if employeeID > 0 {
		var count int

		if err = tx.QueryRowContext(ctx, `
SELECT count(*)
FROM employees
WHERE id = ? AND company_id = ? AND status = 'active'
`, employeeID, companyID).Scan(&count); err != nil {
			return err
		}
		if count != 1 {
			return repository.ErrDepartmentHeadInvalid
		}

		head = employeeID
	}

	if _, err = tx.ExecContext(ctx, `
UPDATE departments
SET head_employee_id = ?
WHERE id = ? AND company_id = ?
`, head, departmentID, companyID); err != nil {
		return err
	}

	if err = departmentAuditTx(ctx, tx, actorUserID, companyID, "department.head_set", departmentID); err != nil {
		return err
	}

	return tx.Commit()
}

// IsSupervisorOf reports whether viewerID heads the target employee's primary
// department or any department above it. An employee is never their own supervisor.
func (s *Store) IsSupervisorOf(
	ctx context.Context,
	companyID, viewerID, targetID int,
) (bool, error) {
	if viewerID <= 0 || viewerID == targetID {
		return false, nil
	}

	var count int

	err := s.db.QueryRowContext(ctx, `
WITH RECURSIVE up(id, parent_id) AS (
	SELECT d.id, d.parent_id
	FROM employees AS e
	JOIN departments AS d
		ON d.id = e.primary_department_id AND d.company_id = e.company_id
	WHERE e.id = ? AND e.company_id = ?
	UNION ALL
	SELECT p.id, p.parent_id
	FROM departments AS p
	JOIN up ON p.id = up.parent_id
)
SELECT count(*)
FROM up
JOIN departments AS d ON d.id = up.id
WHERE d.head_employee_id = ?
`, targetID, companyID, viewerID).Scan(&count)

	return count > 0, err
}

// DepartmentHeadID returns the head employee ID, or 0 when none is set.
func (s *Store) DepartmentHeadID(
	ctx context.Context,
	companyID, departmentID int,
) (int, error) {
	var head sql.NullInt64

	err := s.db.QueryRowContext(ctx, `
SELECT head_employee_id
FROM departments
WHERE id = ? AND company_id = ?
`, departmentID, companyID).Scan(&head)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, repository.ErrDepartmentNotFound
	}
	if err != nil {
		return 0, err
	}

	return int(head.Int64), nil
}
