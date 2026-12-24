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

const vacationPeriodSelect = `
SELECT
	vp.id, vp.company_id, vp.employee_id, coalesce(e.user_id, 0),
	coalesce(nullif(u.email, ''), e.work_email),
	coalesce(u.last_name, ''), coalesce(u.first_name, ''), coalesce(u.middle_name, ''),
	coalesce(e.primary_department_id, 0), coalesce(d.name, ''), coalesce(e.position, ''),
	vp.year, vp.planned_start, vp.planned_end,
	coalesce(vp.actual_start, ''), coalesce(vp.actual_end, ''),
	coalesce(vp.requested_start, ''), coalesce(vp.requested_end, ''),
	vp.status, vp.comment, vp.request_comment, vp.manager_comment,
	coalesce(vp.requested_at, ''), coalesce(vp.confirmed_at, ''),
	coalesce(vp.fixed_by_user_id, 0), coalesce(vp.fixed_at, ''),
	coalesce(vp.created_by_user_id, 0), vp.created_at, vp.updated_at
FROM vacation_periods AS vp
JOIN employees AS e ON e.id = vp.employee_id AND e.company_id = vp.company_id
LEFT JOIN users AS u ON u.id = e.user_id
LEFT JOIN departments AS d
	ON d.id = e.primary_department_id AND d.company_id = vp.company_id
`

const vacationEmployeeSelect = `
SELECT
	e.id, coalesce(e.user_id, 0),
	coalesce(u.last_name, ''), coalesce(u.first_name, ''), coalesce(u.middle_name, ''),
	coalesce(e.primary_department_id, 0), coalesce(d.name, ''), coalesce(e.position, ''),
	coalesce(nullif(u.email, ''), e.work_email)
FROM employees AS e
LEFT JOIN users AS u ON u.id = e.user_id
LEFT JOIN departments AS d
	ON d.id = e.primary_department_id AND d.company_id = e.company_id
WHERE e.company_id = ? AND e.status = 'active'
`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanVacationPeriod(row rowScanner) (domain.VacationPeriod, error) {
	var period domain.VacationPeriod

	err := row.Scan(
		&period.ID, &period.CompanyID, &period.EmployeeID, &period.UserID,
		&period.Email,
		&period.LastName, &period.FirstName, &period.MiddleName,
		&period.DepartmentID, &period.DepartmentName, &period.Position,
		&period.Year, &period.PlannedStart, &period.PlannedEnd,
		&period.ActualStart, &period.ActualEnd,
		&period.RequestedStart, &period.RequestedEnd,
		&period.Status, &period.Comment, &period.RequestComment,
		&period.ManagerComment, &period.RequestedAt, &period.ConfirmedAt,
		&period.FixedByUserID, &period.FixedAt,
		&period.CreatedByUserID, &period.CreatedAt, &period.UpdatedAt,
	)
	if err != nil {
		return domain.VacationPeriod{}, err
	}

	return period, nil
}

func scanVacationEmployee(row rowScanner) (domain.VacationEmployee, error) {
	var employee domain.VacationEmployee

	err := row.Scan(
		&employee.EmployeeID, &employee.UserID,
		&employee.LastName, &employee.FirstName, &employee.MiddleName,
		&employee.DepartmentID, &employee.DepartmentName, &employee.Position,
		&employee.Email,
	)
	if err != nil {
		return domain.VacationEmployee{}, err
	}

	return employee, nil
}

func (s *Store) VacationSettings(
	ctx context.Context,
	companyID int,
) (domain.VacationSettings, bool, error) {
	var settings domain.VacationSettings

	err := s.db.QueryRowContext(ctx, `
SELECT planning_open_month, planning_deadline_month, planning_deadline_day,
       max_shift_days, confirm_days_before
FROM vacation_settings
WHERE company_id = ?
`, companyID).Scan(
		&settings.PlanningOpenMonth,
		&settings.PlanningDeadlineMonth,
		&settings.PlanningDeadlineDay,
		&settings.MaxShiftDays,
		&settings.ConfirmDaysBefore,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.DefaultVacationSettings(companyID), false, nil
	}
	if err != nil {
		return domain.VacationSettings{}, false, err
	}

	settings.CompanyID = companyID
	settings = settings.Normalize()

	return settings, true, nil
}

// vacationSettingsTx reads settings through an existing transaction. The
// store uses a single SQLite connection, so calling VacationSettings while a
// transaction is open would deadlock.
func (s *Store) vacationSettingsTx(
	ctx context.Context,
	tx *sql.Tx,
	companyID int,
) (domain.VacationSettings, error) {
	var settings domain.VacationSettings

	err := tx.QueryRowContext(ctx, `
SELECT planning_open_month, planning_deadline_month, planning_deadline_day,
       max_shift_days, confirm_days_before
FROM vacation_settings
WHERE company_id = ?
`, companyID).Scan(
		&settings.PlanningOpenMonth,
		&settings.PlanningDeadlineMonth,
		&settings.PlanningDeadlineDay,
		&settings.MaxShiftDays,
		&settings.ConfirmDaysBefore,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.DefaultVacationSettings(companyID), nil
	}
	if err != nil {
		return domain.VacationSettings{}, err
	}

	settings.CompanyID = companyID
	settings = settings.Normalize()

	return settings, nil
}

func (s *Store) SaveVacationSettings(
	ctx context.Context,
	actorUserID int,
	settings domain.VacationSettings,
) error {
	settings = settings.Normalize()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err = tx.ExecContext(ctx, `
INSERT INTO vacation_settings (
	company_id, planning_open_month, planning_deadline_month,
	planning_deadline_day, max_shift_days, confirm_days_before,
	updated_at, updated_by_user_id
)
VALUES (?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP, ?)
ON CONFLICT(company_id) DO UPDATE SET
	planning_open_month = excluded.planning_open_month,
	planning_deadline_month = excluded.planning_deadline_month,
	planning_deadline_day = excluded.planning_deadline_day,
	max_shift_days = excluded.max_shift_days,
	confirm_days_before = excluded.confirm_days_before,
	updated_at = CURRENT_TIMESTAMP,
	updated_by_user_id = excluded.updated_by_user_id
`, settings.CompanyID, settings.PlanningOpenMonth, settings.PlanningDeadlineMonth,
		settings.PlanningDeadlineDay, settings.MaxShiftDays,
		settings.ConfirmDaysBefore, actorUserID,
	); err != nil {
		return err
	}

	if err = insertAudit(ctx, tx, actorUserID, settings.CompanyID,
		"vacation.settings_saved", "vacation_settings", settings.CompanyID,
		"vacation planning settings updated",
	); err != nil {
		return err
	}

	return tx.Commit()
}

func (s *Store) VacationEmployees(
	ctx context.Context,
	companyID int,
) ([]domain.VacationEmployee, error) {
	rows, err := s.db.QueryContext(ctx, vacationEmployeeSelect+`
ORDER BY u.last_name, u.first_name, e.id
`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var employees []domain.VacationEmployee

	for rows.Next() {
		employee, err := scanVacationEmployee(rows)
		if err != nil {
			return nil, err
		}

		employees = append(employees, employee)
	}

	return employees, rows.Err()
}

func (s *Store) VacationEmployeeByUser(
	ctx context.Context,
	companyID, userID int,
) (domain.VacationEmployee, error) {
	row := s.db.QueryRowContext(ctx, vacationEmployeeSelect+`
AND e.user_id = ?
ORDER BY e.id
LIMIT 1
`, companyID, userID)

	employee, err := scanVacationEmployee(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.VacationEmployee{}, repository.ErrVacationEmployee
	}
	if err != nil {
		return domain.VacationEmployee{}, err
	}

	return employee, nil
}

func (s *Store) VacationPeriods(
	ctx context.Context,
	companyID, year, employeeID int,
) ([]domain.VacationPeriod, error) {
	query := vacationPeriodSelect + `
WHERE vp.company_id = ?`
	args := []any{companyID}

	if year > 0 {
		query += ` AND vp.year = ?`
		args = append(args, year)
	}
	if employeeID > 0 {
		query += ` AND vp.employee_id = ?`
		args = append(args, employeeID)
	}

	query += ` ORDER BY vp.planned_start, vp.id`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var periods []domain.VacationPeriod

	for rows.Next() {
		period, err := scanVacationPeriod(rows)
		if err != nil {
			return nil, err
		}

		periods = append(periods, period)
	}

	return periods, rows.Err()
}

func (s *Store) VacationPeriod(
	ctx context.Context,
	companyID, periodID int,
) (domain.VacationPeriod, error) {
	row := s.db.QueryRowContext(ctx, vacationPeriodSelect+`
WHERE vp.company_id = ? AND vp.id = ?
`, companyID, periodID)

	period, err := scanVacationPeriod(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.VacationPeriod{}, repository.ErrVacationNotFound
	}
	if err != nil {
		return domain.VacationPeriod{}, err
	}

	return period, nil
}

func (s *Store) vacationPeriodTx(
	ctx context.Context,
	tx *sql.Tx,
	companyID, periodID int,
) (domain.VacationPeriod, error) {
	row := tx.QueryRowContext(ctx, vacationPeriodSelect+`
WHERE vp.company_id = ? AND vp.id = ?
`, companyID, periodID)

	period, err := scanVacationPeriod(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.VacationPeriod{}, repository.ErrVacationNotFound
	}
	if err != nil {
		return domain.VacationPeriod{}, err
	}

	return period, nil
}

func (s *Store) CreateVacationPeriod(
	ctx context.Context,
	actorUserID, companyID, employeeID int,
	input domain.VacationPeriodInput,
) (domain.VacationPeriod, error) {
	input.PlannedStart = strings.TrimSpace(input.PlannedStart)
	input.PlannedEnd = strings.TrimSpace(input.PlannedEnd)
	input.Comment = strings.TrimSpace(input.Comment)

	if err := domain.ValidateVacationPeriodInput(input); err != nil {
		return domain.VacationPeriod{}, fmt.Errorf("%w: %v", repository.ErrVacationInvalid, err)
	}

	start, _ := domain.ParseCalendarDate(input.PlannedStart)
	year := start.Year()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.VacationPeriod{}, err
	}
	defer func() { _ = tx.Rollback() }()

	if err = s.requireVacationEmployee(ctx, tx, companyID, employeeID); err != nil {
		return domain.VacationPeriod{}, err
	}

	overlap, err := vacationOverlapExists(
		ctx, tx, companyID, employeeID, 0,
		input.PlannedStart, input.PlannedEnd,
	)
	if err != nil {
		return domain.VacationPeriod{}, err
	}
	if overlap {
		return domain.VacationPeriod{}, repository.ErrVacationOverlap
	}

	result, err := tx.ExecContext(ctx, `
INSERT INTO vacation_periods (
	company_id, employee_id, year, planned_start, planned_end,
	status, comment, created_by_user_id, updated_by_user_id,
	created_at, updated_at
)
VALUES (?, ?, ?, ?, ?, 'planning', ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
`, companyID, employeeID, year, input.PlannedStart, input.PlannedEnd,
		input.Comment, actorUserID, actorUserID,
	)
	if err != nil {
		return domain.VacationPeriod{}, err
	}

	periodID, err := result.LastInsertId()
	if err != nil {
		return domain.VacationPeriod{}, err
	}

	if err = insertVacationHistory(
		ctx, tx, int(periodID), companyID, actorUserID,
		domain.VacationActionCreated, "", domain.VacationStatusPlanning,
		input.PlannedStart+" – "+input.PlannedEnd,
	); err != nil {
		return domain.VacationPeriod{}, err
	}

	if err = insertAudit(ctx, tx, actorUserID, companyID,
		"vacation.created", "vacation_period", int(periodID), input.PlannedStart,
	); err != nil {
		return domain.VacationPeriod{}, err
	}

	if err = tx.Commit(); err != nil {
		return domain.VacationPeriod{}, err
	}

	return s.VacationPeriod(ctx, companyID, int(periodID))
}

func (s *Store) UpdateVacationPeriod(
	ctx context.Context,
	actorUserID, companyID, employeeID, periodID int,
	input domain.VacationPeriodInput,
) (domain.VacationPeriod, error) {
	input.PlannedStart = strings.TrimSpace(input.PlannedStart)
	input.PlannedEnd = strings.TrimSpace(input.PlannedEnd)
	input.Comment = strings.TrimSpace(input.Comment)

	if err := domain.ValidateVacationPeriodInput(input); err != nil {
		return domain.VacationPeriod{}, fmt.Errorf("%w: %v", repository.ErrVacationInvalid, err)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.VacationPeriod{}, err
	}
	defer func() { _ = tx.Rollback() }()

	current, err := s.vacationPeriodTx(ctx, tx, companyID, periodID)
	if err != nil {
		return domain.VacationPeriod{}, err
	}
	if current.EmployeeID != employeeID {
		return domain.VacationPeriod{}, repository.ErrVacationNotFound
	}
	if current.Status != domain.VacationStatusPlanning {
		return domain.VacationPeriod{}, repository.ErrVacationTransition
	}

	overlap, err := vacationOverlapExists(
		ctx, tx, companyID, employeeID, periodID,
		input.PlannedStart, input.PlannedEnd,
	)
	if err != nil {
		return domain.VacationPeriod{}, err
	}
	if overlap {
		return domain.VacationPeriod{}, repository.ErrVacationOverlap
	}

	start, _ := domain.ParseCalendarDate(input.PlannedStart)

	if _, err = tx.ExecContext(ctx, `
UPDATE vacation_periods
SET year = ?, planned_start = ?, planned_end = ?, comment = ?,
    updated_by_user_id = ?, updated_at = CURRENT_TIMESTAMP
WHERE id = ? AND company_id = ? AND employee_id = ?
`, start.Year(), input.PlannedStart, input.PlannedEnd, input.Comment,
		actorUserID, periodID, companyID, employeeID,
	); err != nil {
		return domain.VacationPeriod{}, err
	}

	if err = insertVacationHistory(
		ctx, tx, periodID, companyID, actorUserID,
		domain.VacationActionUpdated, current.Status, current.Status,
		current.PlannedStart+" – "+current.PlannedEnd+" → "+
			input.PlannedStart+" – "+input.PlannedEnd,
	); err != nil {
		return domain.VacationPeriod{}, err
	}

	if err = insertAudit(ctx, tx, actorUserID, companyID,
		"vacation.updated", "vacation_period", periodID, input.PlannedStart,
	); err != nil {
		return domain.VacationPeriod{}, err
	}

	if err = tx.Commit(); err != nil {
		return domain.VacationPeriod{}, err
	}

	return s.VacationPeriod(ctx, companyID, periodID)
}

// DeleteVacationPeriod cancels a plan before it is fixed. The row is kept as a
// cancelled period so the history and audit trail remain available.
func (s *Store) DeleteVacationPeriod(
	ctx context.Context,
	actorUserID, companyID, employeeID, periodID int,
) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	current, err := s.vacationPeriodTx(ctx, tx, companyID, periodID)
	if err != nil {
		return err
	}
	if current.EmployeeID != employeeID {
		return repository.ErrVacationNotFound
	}
	if current.Status != domain.VacationStatusPlanning {
		return repository.ErrVacationTransition
	}

	if _, err = tx.ExecContext(ctx, `
UPDATE vacation_periods
SET status = 'cancelled', cancelled_at = CURRENT_TIMESTAMP,
    updated_by_user_id = ?, updated_at = CURRENT_TIMESTAMP
WHERE id = ? AND company_id = ?
`, actorUserID, periodID, companyID,
	); err != nil {
		return err
	}

	if err = insertVacationHistory(
		ctx, tx, periodID, companyID, actorUserID,
		domain.VacationActionDeleted, current.Status,
		domain.VacationStatusCancelled, "plan cancelled by employee",
	); err != nil {
		return err
	}

	if err = insertAudit(ctx, tx, actorUserID, companyID,
		"vacation.deleted", "vacation_period", periodID, current.PlannedStart,
	); err != nil {
		return err
	}

	return tx.Commit()
}

// DeleteVacationPeriodByAdmin cancels any non-cancelled period of the company.
// Unlike DeleteVacationPeriod it ignores the employee, planning window and
// current status so an administrator can remove erroneous imported periods,
// including approved and confirmed ones from the current year. The row remains
// in history as cancelled and the action is written to audit_logs.
func (s *Store) DeleteVacationPeriodByAdmin(
	ctx context.Context,
	actorUserID, companyID, periodID int,
) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	current, err := s.vacationPeriodTx(ctx, tx, companyID, periodID)
	if err != nil {
		return err
	}
	if current.Status == domain.VacationStatusCancelled {
		return repository.ErrVacationTransition
	}

	if _, err = tx.ExecContext(ctx, `
UPDATE vacation_periods
SET status = 'cancelled', cancelled_at = CURRENT_TIMESTAMP,
    updated_by_user_id = ?, updated_at = CURRENT_TIMESTAMP
WHERE id = ? AND company_id = ?
`, actorUserID, periodID, companyID,
	); err != nil {
		return err
	}

	if err = insertVacationHistory(
		ctx, tx, periodID, companyID, actorUserID,
		domain.VacationActionDeleted, current.Status,
		domain.VacationStatusCancelled, "deleted by administrator",
	); err != nil {
		return err
	}

	if err = insertAudit(ctx, tx, actorUserID, companyID,
		"vacation.deleted_by_admin", "vacation_period", periodID,
		current.PlannedStart,
	); err != nil {
		return err
	}

	return tx.Commit()
}

func (s *Store) FixVacationPeriods(
	ctx context.Context,
	actorUserID, companyID int,
	periodIDs []int,
) (int, error) {
	ids := uniqueVacationIDs(periodIDs)
	if len(ids) == 0 {
		return 0, nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	fixed := 0

	for _, periodID := range ids {
		current, err := s.vacationPeriodTx(ctx, tx, companyID, periodID)
		if err != nil {
			return 0, err
		}
		if !domain.CanFixVacation(current.Status) {
			return 0, repository.ErrVacationTransition
		}

		if _, err = tx.ExecContext(ctx, `
UPDATE vacation_periods
SET status = 'approved', fixed_by_user_id = ?, fixed_at = CURRENT_TIMESTAMP,
    updated_by_user_id = ?, updated_at = CURRENT_TIMESTAMP
WHERE id = ? AND company_id = ?
`, actorUserID, actorUserID, periodID, companyID,
		); err != nil {
			return 0, err
		}

		if err = insertVacationHistory(
			ctx, tx, periodID, companyID, actorUserID,
			domain.VacationActionFixed, current.Status,
			domain.VacationStatusApproved, "",
		); err != nil {
			return 0, err
		}

		if err = insertAudit(ctx, tx, actorUserID, companyID,
			"vacation.fixed", "vacation_period", periodID, current.PlannedStart,
		); err != nil {
			return 0, err
		}

		fixed++
	}

	if err = tx.Commit(); err != nil {
		return 0, err
	}

	return fixed, nil
}

func (s *Store) RequestVacationChange(
	ctx context.Context,
	actorUserID, companyID, employeeID, periodID int,
	input domain.VacationChangeInput,
) error {
	input.ActualStart = strings.TrimSpace(input.ActualStart)
	input.ActualEnd = strings.TrimSpace(input.ActualEnd)
	input.Comment = strings.TrimSpace(input.Comment)

	if err := domain.ValidateVacationChangeInput(input); err != nil {
		return fmt.Errorf("%w: %v", repository.ErrVacationInvalid, err)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	current, err := s.vacationPeriodTx(ctx, tx, companyID, periodID)
	if err != nil {
		return err
	}
	if current.EmployeeID != employeeID {
		return repository.ErrVacationNotFound
	}
	if !domain.CanRequestVacationChange(current.Status) {
		return repository.ErrVacationTransition
	}

	settings, err := s.vacationSettingsTx(ctx, tx, companyID)
	if err != nil {
		return err
	}
	limit := settings.MaxShiftDays
	if domain.ShiftExceedsLimit(
		current.PlannedStart, current.PlannedEnd,
		input.ActualStart, input.ActualEnd, limit,
	) {
		return fmt.Errorf("%w: shift exceeds %d days", repository.ErrVacationInvalid, limit)
	}

	overlap, err := vacationOverlapExists(
		ctx, tx, companyID, employeeID, periodID,
		input.ActualStart, input.ActualEnd,
	)
	if err != nil {
		return err
	}
	if overlap {
		return repository.ErrVacationOverlap
	}

	if _, err = tx.ExecContext(ctx, `
UPDATE vacation_periods
SET status = 'change_requested', requested_start = ?, requested_end = ?,
    request_comment = ?, requested_at = CURRENT_TIMESTAMP,
    manager_comment = '', updated_by_user_id = ?, updated_at = CURRENT_TIMESTAMP
WHERE id = ? AND company_id = ?
`, input.ActualStart, input.ActualEnd, input.Comment,
		actorUserID, periodID, companyID,
	); err != nil {
		return err
	}

	if err = insertVacationHistory(
		ctx, tx, periodID, companyID, actorUserID,
		domain.VacationActionChangeRequested, current.Status,
		domain.VacationStatusChangeRequested,
		input.ActualStart+" – "+input.ActualEnd,
	); err != nil {
		return err
	}

	if err = insertAudit(ctx, tx, actorUserID, companyID,
		"vacation.change_requested", "vacation_period", periodID,
		input.ActualStart+" – "+input.ActualEnd,
	); err != nil {
		return err
	}

	return tx.Commit()
}

func (s *Store) RequestVacationCancel(
	ctx context.Context,
	actorUserID, companyID, employeeID, periodID int,
	comment string,
) error {
	comment = strings.TrimSpace(comment)

	if len([]rune(comment)) > 1000 {
		return fmt.Errorf("%w: comment is too long", repository.ErrVacationInvalid)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	current, err := s.vacationPeriodTx(ctx, tx, companyID, periodID)
	if err != nil {
		return err
	}
	if current.EmployeeID != employeeID {
		return repository.ErrVacationNotFound
	}
	if !domain.CanRequestVacationCancel(current.Status) {
		return repository.ErrVacationTransition
	}

	if _, err = tx.ExecContext(ctx, `
UPDATE vacation_periods
SET status = 'cancel_requested', requested_start = NULL, requested_end = NULL,
    request_comment = ?, requested_at = CURRENT_TIMESTAMP,
    manager_comment = '', updated_by_user_id = ?, updated_at = CURRENT_TIMESTAMP
WHERE id = ? AND company_id = ?
`, comment, actorUserID, periodID, companyID,
	); err != nil {
		return err
	}

	if err = insertVacationHistory(
		ctx, tx, periodID, companyID, actorUserID,
		domain.VacationActionCancelRequested, current.Status,
		domain.VacationStatusCancelRequested, comment,
	); err != nil {
		return err
	}

	if err = insertAudit(ctx, tx, actorUserID, companyID,
		"vacation.cancel_requested", "vacation_period", periodID, current.PlannedStart,
	); err != nil {
		return err
	}

	return tx.Commit()
}

func (s *Store) ResolveVacationRequest(
	ctx context.Context,
	actorUserID, companyID, periodID int,
	approve bool,
	comment string,
) error {
	comment = strings.TrimSpace(comment)

	if len([]rune(comment)) > 1000 {
		return fmt.Errorf("%w: comment is too long", repository.ErrVacationInvalid)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	current, err := s.vacationPeriodTx(ctx, tx, companyID, periodID)
	if err != nil {
		return err
	}
	if !domain.CanResolveVacationRequest(current.Status) {
		return repository.ErrVacationTransition
	}

	action := ""
	nextStatus := domain.VacationStatusApproved

	switch current.Status {
	case domain.VacationStatusChangeRequested:
		if approve {
			overlap, err := vacationOverlapExists(
				ctx, tx, companyID, current.EmployeeID, periodID,
				current.RequestedStart, current.RequestedEnd,
			)
			if err != nil {
				return err
			}
			if overlap {
				return repository.ErrVacationOverlap
			}

			action = domain.VacationActionChangeApproved
			nextStatus = domain.VacationStatusApproved

			if _, err = tx.ExecContext(ctx, `
UPDATE vacation_periods
SET status = 'approved', actual_start = ?, actual_end = ?,
    requested_start = NULL, requested_end = NULL,
    manager_comment = ?, confirmed_at = NULL,
    updated_by_user_id = ?, updated_at = CURRENT_TIMESTAMP
WHERE id = ? AND company_id = ?
`, current.RequestedStart, current.RequestedEnd, comment,
				actorUserID, periodID, companyID,
			); err != nil {
				return err
			}
		} else {
			action = domain.VacationActionChangeRejected
			nextStatus = domain.VacationStatusNeedsClarification

			if _, err = tx.ExecContext(ctx, `
UPDATE vacation_periods
SET status = 'needs_clarification', requested_start = NULL,
    requested_end = NULL, manager_comment = ?,
    updated_by_user_id = ?, updated_at = CURRENT_TIMESTAMP
WHERE id = ? AND company_id = ?
`, comment, actorUserID, periodID, companyID,
			); err != nil {
				return err
			}
		}
	case domain.VacationStatusCancelRequested:
		if approve {
			action = domain.VacationActionCancelApproved
			nextStatus = domain.VacationStatusCancelled

			if _, err = tx.ExecContext(ctx, `
UPDATE vacation_periods
SET status = 'cancelled', cancelled_at = CURRENT_TIMESTAMP,
    manager_comment = ?, updated_by_user_id = ?, updated_at = CURRENT_TIMESTAMP
WHERE id = ? AND company_id = ?
`, comment, actorUserID, periodID, companyID,
			); err != nil {
				return err
			}
		} else {
			action = domain.VacationActionCancelRejected
			nextStatus = domain.VacationStatusApproved

			if _, err = tx.ExecContext(ctx, `
UPDATE vacation_periods
SET status = 'approved', manager_comment = ?,
    updated_by_user_id = ?, updated_at = CURRENT_TIMESTAMP
WHERE id = ? AND company_id = ?
`, comment, actorUserID, periodID, companyID,
			); err != nil {
				return err
			}
		}
	}

	if err = insertVacationHistory(
		ctx, tx, periodID, companyID, actorUserID,
		action, current.Status, nextStatus, comment,
	); err != nil {
		return err
	}

	if err = insertAudit(ctx, tx, actorUserID, companyID,
		"vacation."+action, "vacation_period", periodID, comment,
	); err != nil {
		return err
	}

	return tx.Commit()
}

func (s *Store) ConfirmVacationPeriod(
	ctx context.Context,
	actorUserID, companyID, employeeID, periodID int,
) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	current, err := s.vacationPeriodTx(ctx, tx, companyID, periodID)
	if err != nil {
		return err
	}
	if current.EmployeeID != employeeID {
		return repository.ErrVacationNotFound
	}
	if !domain.CanConfirmVacation(current.Status) {
		return repository.ErrVacationTransition
	}
	if current.ConfirmedAt != "" {
		return nil
	}

	actualStart := current.ActualStart
	actualEnd := current.ActualEnd
	if actualStart == "" || actualEnd == "" {
		actualStart = current.PlannedStart
		actualEnd = current.PlannedEnd
	}

	if _, err = tx.ExecContext(ctx, `
UPDATE vacation_periods
SET actual_start = ?, actual_end = ?, confirmed_at = CURRENT_TIMESTAMP,
    updated_by_user_id = ?, updated_at = CURRENT_TIMESTAMP
WHERE id = ? AND company_id = ?
`, actualStart, actualEnd, actorUserID, periodID, companyID,
	); err != nil {
		return err
	}

	if err = insertVacationHistory(
		ctx, tx, periodID, companyID, actorUserID,
		domain.VacationActionConfirmed, current.Status, current.Status,
		actualStart+" – "+actualEnd,
	); err != nil {
		return err
	}

	if err = insertAudit(ctx, tx, actorUserID, companyID,
		"vacation.confirmed", "vacation_period", periodID, actualStart,
	); err != nil {
		return err
	}

	return tx.Commit()
}

func (s *Store) VacationHistory(
	ctx context.Context,
	companyID, periodID int,
) ([]domain.VacationHistoryEntry, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT h.id, h.period_id, h.company_id, coalesce(h.actor_user_id, 0),
       coalesce(u.last_name, ''), coalesce(u.first_name, ''), coalesce(u.middle_name, ''),
       h.action, h.from_status, h.to_status, h.details, h.created_at
FROM vacation_history AS h
LEFT JOIN users AS u ON u.id = h.actor_user_id
WHERE h.company_id = ? AND h.period_id = ?
ORDER BY h.id
`, companyID, periodID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var history []domain.VacationHistoryEntry

	for rows.Next() {
		var entry domain.VacationHistoryEntry
		var lastName, firstName, middleName string

		if err := rows.Scan(
			&entry.ID, &entry.PeriodID, &entry.CompanyID, &entry.ActorUserID,
			&lastName, &firstName, &middleName,
			&entry.Action, &entry.FromStatus, &entry.ToStatus,
			&entry.Details, &entry.CreatedAt,
		); err != nil {
			return nil, err
		}

		entry.ActorName = domain.VacationEmployee{
			LastName: lastName, FirstName: firstName, MiddleName: middleName,
		}.FullName()

		history = append(history, entry)
	}

	return history, rows.Err()
}

func (s *Store) VacationEmployeeRefsByEmail(
	ctx context.Context,
	companyID int,
	emails []string,
) (map[string]domain.VacationEmployee, error) {
	result := make(map[string]domain.VacationEmployee)
	if len(emails) == 0 {
		return result, nil
	}

	normalized := make([]string, 0, len(emails))
	seen := make(map[string]bool)

	for _, email := range emails {
		email = strings.ToLower(strings.TrimSpace(email))
		if email == "" || seen[email] {
			continue
		}

		seen[email] = true
		normalized = append(normalized, email)
	}

	for start := 0; start < len(normalized); start += importLookupChunk {
		end := start + importLookupChunk
		if end > len(normalized) {
			end = len(normalized)
		}

		chunk := normalized[start:end]
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(chunk)), ",")
		args := make([]any, 0, len(chunk)+1)
		args = append(args, companyID)
		for _, email := range chunk {
			args = append(args, email)
		}

		if err := s.scanVacationEmployeesByEmail(
			ctx, `lower(u.email)`, placeholders, args, result,
		); err != nil {
			return nil, err
		}

		if err := s.scanVacationEmployeesByEmail(
			ctx, `lower(e.work_email)`, placeholders, args, result,
		); err != nil {
			return nil, err
		}
	}

	return result, nil
}

func (s *Store) scanVacationEmployeesByEmail(
	ctx context.Context,
	emailColumn, placeholders string,
	args []any,
	into map[string]domain.VacationEmployee,
) error {
	rows, err := s.db.QueryContext(ctx, `
SELECT
	e.id, coalesce(e.user_id, 0),
	coalesce(u.last_name, ''), coalesce(u.first_name, ''), coalesce(u.middle_name, ''),
	coalesce(e.primary_department_id, 0), coalesce(d.name, ''), coalesce(e.position, ''),
	coalesce(nullif(u.email, ''), e.work_email),
	`+emailColumn+`
FROM employees AS e
LEFT JOIN users AS u ON u.id = e.user_id
LEFT JOIN departments AS d
	ON d.id = e.primary_department_id AND d.company_id = e.company_id
WHERE e.company_id = ? AND e.status = 'active'
  AND `+emailColumn+` IN (`+placeholders+`)
`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var employee domain.VacationEmployee
		var email string

		if err := rows.Scan(
			&employee.EmployeeID, &employee.UserID,
			&employee.LastName, &employee.FirstName, &employee.MiddleName,
			&employee.DepartmentID, &employee.DepartmentName, &employee.Position,
			&employee.Email, &email,
		); err != nil {
			return err
		}

		into[strings.ToLower(email)] = employee
	}

	return rows.Err()
}

func (s *Store) requireVacationEmployee(
	ctx context.Context,
	tx *sql.Tx,
	companyID, employeeID int,
) error {
	var count int

	if err := tx.QueryRowContext(ctx, `
SELECT count(*) FROM employees
WHERE id = ? AND company_id = ? AND status = 'active'
`, employeeID, companyID).Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		return repository.ErrVacationEmployee
	}

	return nil
}

func vacationOverlapExists(
	ctx context.Context,
	tx *sql.Tx,
	companyID, employeeID, excludeID int,
	start, end string,
) (bool, error) {
	var count int

	err := tx.QueryRowContext(ctx, `
SELECT count(*)
FROM vacation_periods
WHERE company_id = ? AND employee_id = ? AND status <> 'cancelled' AND id <> ?
  AND coalesce(actual_start, planned_start) <= ?
  AND coalesce(actual_end, planned_end) >= ?
`, companyID, employeeID, excludeID, end, start).Scan(&count)
	if err != nil {
		return false, err
	}

	return count > 0, nil
}

func insertVacationHistory(
	ctx context.Context,
	db execer,
	periodID, companyID, actorUserID int,
	action, fromStatus, toStatus, details string,
) error {
	_, err := db.ExecContext(ctx, `
INSERT INTO vacation_history (
	period_id, company_id, actor_user_id, action, from_status, to_status, details
)
VALUES (?, ?, ?, ?, ?, ?, ?)
`, periodID, companyID, actorUserID, action, fromStatus, toStatus, details)

	return err
}

func uniqueVacationIDs(ids []int) []int {
	seen := make(map[int]bool, len(ids))
	result := make([]int, 0, len(ids))

	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}

		seen[id] = true
		result = append(result, id)
	}

	return result
}
