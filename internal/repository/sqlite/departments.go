package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

const maxDepartmentNameLength = 120

func (s *Store) Departments(ctx context.Context, companyID int) ([]domain.Department, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT dp.id, dp.company_id, coalesce(dp.parent_id, 0), dp.name, dp.path,
       dp.depth, dp.sort_order, coalesce(d.head_employee_id, 0),
       coalesce(d.duty_shift_start, ''), coalesce(d.duty_shift_end, '')
FROM department_paths dp
JOIN departments d ON d.id = dp.id
WHERE dp.company_id = ?
ORDER BY dp.sort_key
`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var departments []domain.Department

	for rows.Next() {
		var d domain.Department

		if err := rows.Scan(
			&d.ID,
			&d.CompanyID,
			&d.ParentID,
			&d.Name,
			&d.Path,
			&d.Depth,
			&d.SortOrder,
			&d.HeadEmployeeID,
			&d.DutyShiftStart,
			&d.DutyShiftEnd,
		); err != nil {
			return nil, err
		}

		departments = append(departments, d)
	}

	return departments, rows.Err()
}

func (s *Store) CreateDepartment(
	ctx context.Context,
	actorUserID, companyID, parentID int,
	name string,
	sortOrder int,
	dutyShiftStart, dutyShiftEnd string,
) (int, error) {
	name, err := normalizeDepartmentName(name)
	if err != nil {
		return 0, err
	}

	shift, err := domain.ParseDutyShift(dutyShiftStart, dutyShiftEnd)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", repository.ErrDepartmentDutyShift, err)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	if parentID > 0 {
		ok, err := departmentInCompanyTx(ctx, tx, companyID, parentID)
		if err != nil {
			return 0, err
		}
		if !ok {
			return 0, repository.ErrDepartmentInvalidParent
		}
	}

	taken, err := departmentNameTakenTx(ctx, tx, companyID, parentID, name, 0)
	if err != nil {
		return 0, err
	}
	if taken {
		return 0, repository.ErrDepartmentNameTaken
	}

	if sortOrder <= 0 {
		if err = tx.QueryRowContext(ctx, `
SELECT coalesce(max(sort_order), 0) + 1
FROM departments
WHERE company_id = ? AND coalesce(parent_id, 0) = ?
`, companyID, parentID).Scan(&sortOrder); err != nil {
			return 0, err
		}
	}

	result, err := tx.ExecContext(ctx, `
INSERT INTO departments (
	company_id, parent_id, name, sort_order, duty_shift_start, duty_shift_end
)
VALUES (?, ?, ?, ?, ?, ?)
`, companyID, departmentParentArg(parentID), name, sortOrder, shift.Start, shift.End)
	if err != nil {
		return 0, err
	}

	id64, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	id := int(id64)

	if err = departmentAuditTx(ctx, tx, actorUserID, companyID, "department.created", id); err != nil {
		return 0, err
	}

	if err = tx.Commit(); err != nil {
		return 0, err
	}

	return id, nil
}

func (s *Store) UpdateDepartment(
	ctx context.Context,
	actorUserID, companyID, departmentID, parentID int,
	name string,
	sortOrder int,
	dutyShiftStart, dutyShiftEnd string,
) error {
	name, err := normalizeDepartmentName(name)
	if err != nil {
		return err
	}

	shift, err := domain.ParseDutyShift(dutyShiftStart, dutyShiftEnd)
	if err != nil {
		return fmt.Errorf("%w: %v", repository.ErrDepartmentDutyShift, err)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var currentSort int

	err = tx.QueryRowContext(ctx, `
SELECT sort_order
FROM departments
WHERE id = ? AND company_id = ?
`, departmentID, companyID).Scan(&currentSort)
	if errors.Is(err, sql.ErrNoRows) {
		return repository.ErrDepartmentNotFound
	}
	if err != nil {
		return err
	}

	if parentID > 0 {
		ok, err := departmentInCompanyTx(ctx, tx, companyID, parentID)
		if err != nil {
			return err
		}
		if !ok {
			return repository.ErrDepartmentInvalidParent
		}

		var inSubtree int

		if err = tx.QueryRowContext(ctx, `
WITH RECURSIVE sub(id) AS (
	SELECT id FROM departments WHERE id = ? AND company_id = ?
	UNION ALL
	SELECT d.id FROM departments AS d JOIN sub ON d.parent_id = sub.id
)
SELECT count(*) FROM sub WHERE id = ?
`, departmentID, companyID, parentID).Scan(&inSubtree); err != nil {
			return err
		}
		if inSubtree > 0 {
			return repository.ErrDepartmentCycle
		}
	}

	taken, err := departmentNameTakenTx(ctx, tx, companyID, parentID, name, departmentID)
	if err != nil {
		return err
	}
	if taken {
		return repository.ErrDepartmentNameTaken
	}

	if sortOrder <= 0 {
		sortOrder = currentSort
	}

	if _, err = tx.ExecContext(ctx, `
UPDATE departments
SET name = ?, parent_id = ?, sort_order = ?,
    duty_shift_start = ?, duty_shift_end = ?
WHERE id = ? AND company_id = ?
`, name, departmentParentArg(parentID), sortOrder,
		shift.Start, shift.End, departmentID, companyID); err != nil {
		return err
	}

	if err = departmentAuditTx(ctx, tx, actorUserID, companyID, "department.updated", departmentID); err != nil {
		return err
	}

	return tx.Commit()
}

func (s *Store) DeleteDepartment(
	ctx context.Context,
	actorUserID, companyID, departmentID int,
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

	var children int

	if err = tx.QueryRowContext(ctx, `
SELECT count(*)
FROM departments
WHERE parent_id = ? AND company_id = ?
`, departmentID, companyID).Scan(&children); err != nil {
		return err
	}
	if children > 0 {
		return repository.ErrDepartmentHasChildren
	}

	var employees int

	if err = tx.QueryRowContext(ctx, `
SELECT count(*)
FROM employees
WHERE primary_department_id = ? AND company_id = ?
`, departmentID, companyID).Scan(&employees); err != nil {
		return err
	}
	if employees > 0 {
		return repository.ErrDepartmentHasEmployees
	}

	if _, err = tx.ExecContext(ctx, `
DELETE FROM departments
WHERE id = ? AND company_id = ?
`, departmentID, companyID); err != nil {
		return err
	}

	if err = departmentAuditTx(ctx, tx, actorUserID, companyID, "department.deleted", departmentID); err != nil {
		return err
	}

	return tx.Commit()
}

func normalizeDepartmentName(name string) (string, error) {
	name = strings.TrimSpace(name)

	if name == "" || utf8.RuneCountInString(name) > maxDepartmentNameLength {
		return "", repository.ErrDepartmentNameInvalid
	}

	return name, nil
}

func departmentParentArg(parentID int) any {
	if parentID > 0 {
		return parentID
	}

	return nil
}

func departmentInCompanyTx(
	ctx context.Context,
	tx *sql.Tx,
	companyID, departmentID int,
) (bool, error) {
	var count int

	err := tx.QueryRowContext(ctx, `
SELECT count(*)
FROM departments
WHERE id = ? AND company_id = ?
`, departmentID, companyID).Scan(&count)

	return count == 1, err
}

func departmentNameTakenTx(
	ctx context.Context,
	tx *sql.Tx,
	companyID, parentID int,
	name string,
	excludeID int,
) (bool, error) {
	var count int

	err := tx.QueryRowContext(ctx, `
SELECT count(*)
FROM departments
WHERE company_id = ?
	AND coalesce(parent_id, 0) = ?
	AND name = ?
	AND id <> ?
`, companyID, parentID, name, excludeID).Scan(&count)

	return count > 0, err
}

func departmentAuditTx(
	ctx context.Context,
	tx *sql.Tx,
	actorUserID, companyID int,
	action string,
	departmentID int,
) error {
	var actor any
	if actorUserID > 0 {
		actor = actorUserID
	}

	_, err := tx.ExecContext(ctx, `
INSERT INTO audit_logs (
actor_user_id, company_id, action, entity_type, entity_id, details
)
VALUES (?, ?, ?, 'department', ?, ?)
`, actor, companyID, action, departmentID, action)

	return err
}
