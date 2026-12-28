package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

const dutyAssignmentSelect = `
SELECT
	da.id, da.company_id, da.employee_id,
	coalesce(
		nullif(trim(coalesce(u.last_name, '') || ' ' || coalesce(u.first_name, '') || ' ' || coalesce(u.middle_name, '')), ''),
		nullif(trim(u.full_name), ''),
		coalesce(u.email, e.work_email, ''),
		''
	),
	coalesce(nullif(u.email, ''), e.work_email, ''),
	coalesce(e.primary_department_id, 0), coalesce(d.name, ''), coalesce(e.position, ''),
	coalesce(d.duty_shift_start, ''), coalesce(d.duty_shift_end, ''),
	da.date_start, da.date_end, da.note,
	coalesce(da.created_by_user_id, 0), coalesce(da.updated_by_user_id, 0),
	da.created_at, da.updated_at
FROM duty_assignments AS da
JOIN employees AS e ON e.id = da.employee_id AND e.company_id = da.company_id
LEFT JOIN users AS u ON u.id = e.user_id
LEFT JOIN departments AS d
	ON d.id = e.primary_department_id AND d.company_id = da.company_id
`

func (s *Store) DutyAssignments(
	ctx context.Context,
	companyID int,
	from, to string,
) ([]domain.DutyAssignment, error) {
	if strings.TrimSpace(from) == "" {
		from = "0000-01-01"
	}
	if strings.TrimSpace(to) == "" {
		to = "9999-12-31"
	}

	rows, err := s.db.QueryContext(ctx, dutyAssignmentSelect+`
WHERE da.company_id = ?
  AND da.date_start <= ?
  AND da.date_end >= ?
ORDER BY da.date_start, da.date_end, da.id
`, companyID, to, from)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanDutyAssignments(rows)
}

func (s *Store) DutyAssignmentsManagement(
	ctx context.Context,
	companyID int,
) ([]domain.DutyAssignment, error) {
	rows, err := s.db.QueryContext(ctx, dutyAssignmentSelect+`
WHERE da.company_id = ?
ORDER BY da.date_start, da.date_end, da.id
`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanDutyAssignments(rows)
}

func scanDutyAssignments(rows *sql.Rows) ([]domain.DutyAssignment, error) {
	var assignments []domain.DutyAssignment

	for rows.Next() {
		assignment, err := scanDutyAssignment(rows)
		if err != nil {
			return nil, err
		}

		assignments = append(assignments, assignment)
	}

	return assignments, rows.Err()
}

func scanDutyAssignment(scanner bookingScanner) (domain.DutyAssignment, error) {
	var assignment domain.DutyAssignment

	err := scanner.Scan(
		&assignment.ID,
		&assignment.CompanyID,
		&assignment.EmployeeID,
		&assignment.EmployeeName,
		&assignment.EmployeeEmail,
		&assignment.DepartmentID,
		&assignment.DepartmentName,
		&assignment.Position,
		&assignment.DutyShiftStart,
		&assignment.DutyShiftEnd,
		&assignment.DateStart,
		&assignment.DateEnd,
		&assignment.Note,
		&assignment.CreatedByUserID,
		&assignment.UpdatedByUserID,
		&assignment.CreatedAt,
		&assignment.UpdatedAt,
	)
	if err != nil {
		return domain.DutyAssignment{}, err
	}

	return assignment, nil
}

func (s *Store) DutyAssignment(
	ctx context.Context,
	companyID, assignmentID int,
) (domain.DutyAssignment, error) {
	row := s.db.QueryRowContext(ctx, dutyAssignmentSelect+`
WHERE da.id = ? AND da.company_id = ?
`, assignmentID, companyID)

	assignment, err := scanDutyAssignment(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.DutyAssignment{}, repository.ErrDutyAssignmentNotFound
	}
	if err != nil {
		return domain.DutyAssignment{}, err
	}

	return assignment, nil
}

func (s *Store) CreateDutyAssignment(
	ctx context.Context,
	actorUserID, companyID int,
	input domain.DutyAssignmentInput,
) (domain.DutyAssignment, error) {
	input = normalizeDutyInput(input)
	if err := domain.ValidateDutyAssignmentInput(input); err != nil {
		return domain.DutyAssignment{}, fmt.Errorf("%w: %v", repository.ErrDutyAssignmentInvalid, err)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.DutyAssignment{}, err
	}
	defer func() { _ = tx.Rollback() }()

	if err := ensureActiveDutyEmployeeTx(ctx, tx, companyID, input.EmployeeID); err != nil {
		return domain.DutyAssignment{}, err
	}

	employeeName, err := dutyEmployeeNameTx(ctx, tx, companyID, input.EmployeeID)
	if err != nil {
		return domain.DutyAssignment{}, err
	}

	result, err := tx.ExecContext(ctx, `
INSERT INTO duty_assignments (
	company_id, employee_id, date_start, date_end, note,
	created_by_user_id, updated_by_user_id, created_at, updated_at
)
VALUES (?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
`, companyID, input.EmployeeID, input.DateStart, input.DateEnd, input.Note,
		actorUserID, actorUserID,
	)
	if err != nil {
		return domain.DutyAssignment{}, err
	}

	assignmentID, err := result.LastInsertId()
	if err != nil {
		return domain.DutyAssignment{}, err
	}

	details := dutyHistorySummary(employeeName, input)
	if err := insertDutyHistory(
		ctx, tx, int(assignmentID), companyID, input.EmployeeID,
		actorUserID, "created", details,
	); err != nil {
		return domain.DutyAssignment{}, err
	}

	if err := insertAudit(
		ctx, tx, actorUserID, companyID,
		"duty.assignment_created", "duty_assignment", int(assignmentID), details,
	); err != nil {
		return domain.DutyAssignment{}, err
	}

	if err := tx.Commit(); err != nil {
		return domain.DutyAssignment{}, err
	}

	return s.DutyAssignment(ctx, companyID, int(assignmentID))
}

func (s *Store) UpdateDutyAssignment(
	ctx context.Context,
	actorUserID, companyID, assignmentID int,
	input domain.DutyAssignmentInput,
) (domain.DutyAssignment, error) {
	input = normalizeDutyInput(input)
	if err := domain.ValidateDutyAssignmentInput(input); err != nil {
		return domain.DutyAssignment{}, fmt.Errorf("%w: %v", repository.ErrDutyAssignmentInvalid, err)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.DutyAssignment{}, err
	}
	defer func() { _ = tx.Rollback() }()

	current, err := dutyAssignmentTx(ctx, tx, companyID, assignmentID)
	if err != nil {
		return domain.DutyAssignment{}, err
	}

	if err := ensureActiveDutyEmployeeTx(ctx, tx, companyID, input.EmployeeID); err != nil {
		return domain.DutyAssignment{}, err
	}

	newEmployeeName, err := dutyEmployeeNameTx(ctx, tx, companyID, input.EmployeeID)
	if err != nil {
		return domain.DutyAssignment{}, err
	}

	result, err := tx.ExecContext(ctx, `
UPDATE duty_assignments
SET employee_id = ?, date_start = ?, date_end = ?, note = ?,
    updated_by_user_id = ?, updated_at = CURRENT_TIMESTAMP
WHERE id = ? AND company_id = ?
`, input.EmployeeID, input.DateStart, input.DateEnd, input.Note,
		actorUserID, assignmentID, companyID,
	)
	if err != nil {
		return domain.DutyAssignment{}, err
	}

	changed, err := result.RowsAffected()
	if err != nil {
		return domain.DutyAssignment{}, err
	}
	if changed == 0 {
		return domain.DutyAssignment{}, repository.ErrDutyAssignmentNotFound
	}

	details := dutyHistorySummary(current.EmployeeName, domain.DutyAssignmentInput{
		EmployeeID: current.EmployeeID,
		DateStart:  current.DateStart,
		DateEnd:    current.DateEnd,
		Note:       current.Note,
	}) + " → " + dutyHistorySummary(newEmployeeName, input)

	if err := insertDutyHistory(
		ctx, tx, assignmentID, companyID, input.EmployeeID,
		actorUserID, "updated", details,
	); err != nil {
		return domain.DutyAssignment{}, err
	}

	if err := insertAudit(
		ctx, tx, actorUserID, companyID,
		"duty.assignment_updated", "duty_assignment", assignmentID, details,
	); err != nil {
		return domain.DutyAssignment{}, err
	}

	if err := tx.Commit(); err != nil {
		return domain.DutyAssignment{}, err
	}

	return s.DutyAssignment(ctx, companyID, assignmentID)
}

func (s *Store) DeleteDutyAssignment(
	ctx context.Context,
	actorUserID, companyID, assignmentID int,
) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	current, err := dutyAssignmentTx(ctx, tx, companyID, assignmentID)
	if err != nil {
		return err
	}

	result, err := tx.ExecContext(ctx, `
DELETE FROM duty_assignments WHERE id = ? AND company_id = ?
`, assignmentID, companyID)
	if err != nil {
		return err
	}

	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed == 0 {
		return repository.ErrDutyAssignmentNotFound
	}

	details := dutyHistorySummary(current.EmployeeName, domain.DutyAssignmentInput{
		EmployeeID: current.EmployeeID,
		DateStart:  current.DateStart,
		DateEnd:    current.DateEnd,
		Note:       current.Note,
	})
	if err := insertDutyHistory(
		ctx, tx, assignmentID, companyID, current.EmployeeID,
		actorUserID, "deleted", details,
	); err != nil {
		return err
	}

	if err := insertAudit(
		ctx, tx, actorUserID, companyID,
		"duty.assignment_deleted", "duty_assignment", assignmentID, details,
	); err != nil {
		return err
	}

	return tx.Commit()
}

func (s *Store) DutyHistory(
	ctx context.Context,
	companyID int,
) ([]domain.DutyHistoryEntry, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT
	h.id, h.assignment_id, h.company_id, h.employee_id,
	coalesce(
		nullif(trim(coalesce(eu.last_name, '') || ' ' || coalesce(eu.first_name, '') || ' ' || coalesce(eu.middle_name, '')), ''),
		nullif(trim(eu.full_name), ''),
		coalesce(eu.email, e.work_email, ''),
		''
	),
	coalesce(h.actor_user_id, 0),
	coalesce(
		nullif(trim(coalesce(au.last_name, '') || ' ' || coalesce(au.first_name, '') || ' ' || coalesce(au.middle_name, '')), ''),
		nullif(trim(au.full_name), ''),
		coalesce(au.email, ''),
		''
	),
	h.action, h.details, h.created_at
FROM duty_history AS h
LEFT JOIN employees AS e ON e.id = h.employee_id AND e.company_id = h.company_id
LEFT JOIN users AS eu ON eu.id = e.user_id
LEFT JOIN users AS au ON au.id = h.actor_user_id
WHERE h.company_id = ?
ORDER BY h.id DESC
`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var entries []domain.DutyHistoryEntry

	for rows.Next() {
		var entry domain.DutyHistoryEntry

		if err := rows.Scan(
			&entry.ID,
			&entry.AssignmentID,
			&entry.CompanyID,
			&entry.EmployeeID,
			&entry.EmployeeName,
			&entry.ActorUserID,
			&entry.ActorName,
			&entry.Action,
			&entry.Details,
			&entry.CreatedAt,
		); err != nil {
			return nil, err
		}

		entries = append(entries, entry)
	}

	return entries, rows.Err()
}

func dutyAssignmentTx(
	ctx context.Context,
	tx *sql.Tx,
	companyID, assignmentID int,
) (domain.DutyAssignment, error) {
	row := tx.QueryRowContext(ctx, dutyAssignmentSelect+`
WHERE da.id = ? AND da.company_id = ?
`, assignmentID, companyID)

	assignment, err := scanDutyAssignment(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.DutyAssignment{}, repository.ErrDutyAssignmentNotFound
	}
	if err != nil {
		return domain.DutyAssignment{}, err
	}

	return assignment, nil
}

func ensureActiveDutyEmployeeTx(
	ctx context.Context,
	tx *sql.Tx,
	companyID, employeeID int,
) error {
	var count int
	if err := tx.QueryRowContext(ctx, `
SELECT count(*)
FROM employees
WHERE id = ? AND company_id = ? AND status = 'active'
`, employeeID, companyID).Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		return fmt.Errorf("%w: employee is not an active employee of the company",
			repository.ErrDutyAssignmentInvalid)
	}

	return nil
}

func dutyEmployeeNameTx(
	ctx context.Context,
	tx *sql.Tx,
	companyID, employeeID int,
) (string, error) {
	var name string

	err := tx.QueryRowContext(ctx, `
SELECT coalesce(
	nullif(trim(coalesce(u.last_name, '') || ' ' || coalesce(u.first_name, '') || ' ' || coalesce(u.middle_name, '')), ''),
	nullif(trim(u.full_name), ''),
	coalesce(u.email, e.work_email, ''),
	''
)
FROM employees AS e
LEFT JOIN users AS u ON u.id = e.user_id
WHERE e.id = ? AND e.company_id = ?
`, employeeID, companyID).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("%w: employee not found", repository.ErrDutyAssignmentInvalid)
	}
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(name), nil
}

func insertDutyHistory(
	ctx context.Context,
	db execer,
	assignmentID, companyID, employeeID, actorUserID int,
	action, details string,
) error {
	_, err := db.ExecContext(ctx, `
INSERT INTO duty_history (
	assignment_id, company_id, employee_id, actor_user_id, action, details
)
VALUES (?, ?, ?, ?, ?, ?)
`, assignmentID, companyID, employeeID, actorUserID, action, details)

	return err
}

func normalizeDutyInput(input domain.DutyAssignmentInput) domain.DutyAssignmentInput {
	input.DateStart = strings.TrimSpace(input.DateStart)
	input.DateEnd = strings.TrimSpace(input.DateEnd)
	if input.DateEnd == "" {
		input.DateEnd = input.DateStart
	}
	input.Note = strings.TrimSpace(input.Note)

	return input
}

func dutyHistorySummary(employeeName string, input domain.DutyAssignmentInput) string {
	dateRange := input.DateStart
	if input.DateEnd != "" && input.DateEnd != input.DateStart {
		dateRange += " — " + input.DateEnd
	}

	summary := dateRange
	if input.Note != "" {
		summary += "; " + input.Note
	}
	if name := strings.TrimSpace(employeeName); name != "" {
		summary = name + ": " + summary
	}

	return summary
}
