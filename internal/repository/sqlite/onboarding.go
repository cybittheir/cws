package sqlite

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

const onboardingRequestSelect = `
SELECT
	r.id,
	r.company_id,
	r.employee_id,
	coalesce(e.user_id, 0),
	coalesce(r.created_by_user_id, 0),
	trim(coalesce(cu.last_name, '') || ' ' || coalesce(cu.first_name, '')),
	r.last_name,
	r.first_name,
	r.middle_name,
	coalesce(e.primary_department_id, 0),
	coalesce(d.name, ''),
	coalesce(d.parent_id, 0),
	r.start_date,
	coalesce(e.position_id, 0),
	coalesce(p.name, ''),
	r.email,
	r.status,
	r.services_not_required,
	r.wait_for_email,
	r.equipment_required,
	coalesce(r.equipment_executor_user_id, 0),
	trim(coalesce(eu.last_name, '') || ' ' || coalesce(eu.first_name, '')),
	r.equipment_status,
	r.equipment_comment,
	coalesce(r.reminder_sent_at, ''),
	coalesce(r.invitation_sent_at, ''),
	r.created_at,
	r.updated_at,
	coalesce(r.activated_at, ''),
	coalesce(r.cancelled_at, '')
FROM onboarding_requests AS r
JOIN employees AS e ON e.id = r.employee_id AND e.company_id = r.company_id
LEFT JOIN departments AS d ON d.id = e.primary_department_id
LEFT JOIN positions AS p ON p.id = e.position_id
LEFT JOIN users AS cu ON cu.id = r.created_by_user_id
LEFT JOIN users AS eu ON eu.id = r.equipment_executor_user_id
`

func (s *Store) scanOnboardingRequest(scanner rowScanner) (domain.OnboardingRequest, error) {
	var request domain.OnboardingRequest
	var servicesNotRequired, waitForEmail, equipmentRequired int

	err := scanner.Scan(
		&request.ID,
		&request.CompanyID,
		&request.EmployeeID,
		&request.UserID,
		&request.CreatedByUserID,
		&request.CreatorName,
		&request.LastName,
		&request.FirstName,
		&request.MiddleName,
		&request.DepartmentID,
		&request.DepartmentName,
		&request.ParentDepartmentID,
		&request.StartDate,
		&request.PositionID,
		&request.PositionName,
		&request.Email,
		&request.Status,
		&servicesNotRequired,
		&waitForEmail,
		&equipmentRequired,
		&request.EquipmentExecutorUserID,
		&request.EquipmentExecutorName,
		&request.EquipmentStatus,
		&request.EquipmentComment,
		&request.ReminderSentAt,
		&request.InvitationSentAt,
		&request.CreatedAt,
		&request.UpdatedAt,
		&request.ActivatedAt,
		&request.CancelledAt,
	)
	if err != nil {
		return domain.OnboardingRequest{}, err
	}

	request.ServicesNotRequired = servicesNotRequired == 1
	request.WaitForEmail = waitForEmail == 1
	request.EquipmentRequired = equipmentRequired == 1
	return request, nil
}

func (s *Store) OnboardingHasSysadmin(ctx context.Context, companyID int) (bool, error) {
	return s.hasActiveSysadmin(ctx, s.db, companyID)
}

func (s *Store) hasActiveSysadmin(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, companyID int) (bool, error) {
	var count int
	err := q.QueryRowContext(ctx, `
SELECT count(*)
FROM employees AS e
JOIN users AS u ON u.id = e.user_id
WHERE e.company_id = ? AND e.is_sysadmin = 1
  AND e.status = 'active' AND u.status = 'active'
`, companyID).Scan(&count)
	return count > 0, err
}

func (s *Store) CreateOnboardingRequest(
	ctx context.Context,
	actorUserID, companyID int,
	input domain.OnboardingInput,
) (domain.OnboardingRequest, error) {
	input.LastName = strings.TrimSpace(input.LastName)
	input.FirstName = strings.TrimSpace(input.FirstName)
	input.MiddleName = strings.TrimSpace(input.MiddleName)
	input.StartDate = strings.TrimSpace(input.StartDate)
	input.Comment = strings.TrimSpace(input.Comment)

	if input.LastName == "" || input.FirstName == "" || input.StartDate == "" ||
		utf8.RuneCountInString(input.LastName) > 100 ||
		utf8.RuneCountInString(input.FirstName) > 100 ||
		utf8.RuneCountInString(input.MiddleName) > 100 ||
		utf8.RuneCountInString(input.Comment) > 4000 {
		return domain.OnboardingRequest{}, repository.ErrOnboardingInvalid
	}
	if _, err := domain.ParseCalendarDate(input.StartDate); err != nil {
		return domain.OnboardingRequest{}, repository.ErrOnboardingInvalid
	}
	if input.DepartmentID <= 0 || input.PositionID <= 0 {
		return domain.OnboardingRequest{}, repository.ErrOnboardingInvalid
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.OnboardingRequest{}, err
	}
	defer func() { _ = tx.Rollback() }()

	if err := validateDepartmentTx(ctx, tx, companyID, input.DepartmentID); err != nil {
		return domain.OnboardingRequest{}, repository.ErrOnboardingInvalid
	}
	var positionCount int
	if err := tx.QueryRowContext(ctx, `
SELECT count(*) FROM positions WHERE id = ? AND company_id = ?
`, input.PositionID, companyID).Scan(&positionCount); err != nil {
		return domain.OnboardingRequest{}, err
	}
	if positionCount != 1 {
		return domain.OnboardingRequest{}, repository.ErrOnboardingInvalid
	}

	placeholder := "prehire-" + strings.ToLower(trimToken(randToken())) + "@localhost"
	result, err := tx.ExecContext(ctx, `
INSERT INTO employees (
	user_id, company_id, position, work_email, show_personal_email,
	show_in_directory, primary_department_id, role, status, date_hired, version
)
VALUES (NULL, ?, '', ?, 0, 0, ?, 'employee', 'prehire', ?, 1)
`, companyID, placeholder, input.DepartmentID, input.StartDate)
	if err != nil {
		return domain.OnboardingRequest{}, err
	}
	employeeID64, err := result.LastInsertId()
	if err != nil {
		return domain.OnboardingRequest{}, err
	}
	employeeID := int(employeeID64)

	result, err = tx.ExecContext(ctx, `
INSERT INTO onboarding_requests (
	company_id, employee_id, created_by_user_id,
	last_name, first_name, middle_name, start_date,
	status, services_not_required, wait_for_email
)
VALUES (?, ?, ?, ?, ?, ?, ?, 'awaiting_services', 0, 0)
`, companyID, employeeID, actorUserID,
		input.LastName, input.FirstName, input.MiddleName, input.StartDate)
	if err != nil {
		return domain.OnboardingRequest{}, err
	}
	requestID64, err := result.LastInsertId()
	if err != nil {
		return domain.OnboardingRequest{}, err
	}
	requestID := int(requestID64)

	if input.Comment != "" {
		if err := insertOnboardingCommentTx(
			ctx, tx, requestID, companyID, actorUserID, domain.OnboardingStage1, input.Comment,
		); err != nil {
			return domain.OnboardingRequest{}, err
		}
	}

	if err := insertAudit(ctx, tx, actorUserID, companyID,
		"onboarding.created", "onboarding_request", requestID, input.StartDate,
	); err != nil {
		return domain.OnboardingRequest{}, err
	}

	if err := tx.Commit(); err != nil {
		return domain.OnboardingRequest{}, err
	}

	return s.OnboardingRequest(ctx, companyID, requestID)
}

func (s *Store) OnboardingRequests(
	ctx context.Context,
	companyID int,
	archive bool,
) ([]domain.OnboardingRequest, error) {
	where := "r.status = 'cancelled'"
	if !archive {
		where = "r.status <> 'cancelled'"
	}

	rows, err := s.db.QueryContext(ctx, onboardingRequestSelect+`
WHERE r.company_id = ? AND `+where+`
ORDER BY r.start_date, r.id
`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var requests []domain.OnboardingRequest
	for rows.Next() {
		request, err := s.scanOnboardingRequest(rows)
		if err != nil {
			return nil, err
		}
		requests = append(requests, request)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range requests {
		if err := s.fillOnboardingRequest(ctx, &requests[i]); err != nil {
			return nil, err
		}
	}

	return requests, nil
}

func (s *Store) OnboardingRequest(
	ctx context.Context,
	companyID, requestID int,
) (domain.OnboardingRequest, error) {
	row := s.db.QueryRowContext(ctx, onboardingRequestSelect+`
WHERE r.company_id = ? AND r.id = ?
`, companyID, requestID)
	request, err := s.scanOnboardingRequest(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.OnboardingRequest{}, repository.ErrOnboardingNotFound
	}
	if err != nil {
		return domain.OnboardingRequest{}, err
	}
	if err := s.fillOnboardingRequest(ctx, &request); err != nil {
		return domain.OnboardingRequest{}, err
	}
	return request, nil
}

func (s *Store) fillOnboardingRequest(ctx context.Context, request *domain.OnboardingRequest) error {
	hasSysadmin, err := s.OnboardingHasSysadmin(ctx, request.CompanyID)
	if err != nil {
		return err
	}
	request.HasSysadmin = hasSysadmin

	commentRows, err := s.db.QueryContext(ctx, `
SELECT c.id, c.request_id, coalesce(c.author_user_id, 0),
       trim(coalesce(u.last_name, '') || ' ' || coalesce(u.first_name, '')),
       c.stage, c.body, c.created_at
FROM onboarding_comments AS c
LEFT JOIN users AS u ON u.id = c.author_user_id
WHERE c.company_id = ? AND c.request_id = ?
ORDER BY c.id
`, request.CompanyID, request.ID)
	if err != nil {
		return err
	}
	defer commentRows.Close()

	for commentRows.Next() {
		var comment domain.OnboardingComment
		if err := commentRows.Scan(
			&comment.ID, &comment.RequestID, &comment.AuthorUserID,
			&comment.AuthorName, &comment.Stage, &comment.Body, &comment.CreatedAt,
		); err != nil {
			return err
		}
		request.Comments = append(request.Comments, comment)
	}
	if err := commentRows.Err(); err != nil {
		return err
	}

	serviceRows, err := s.db.QueryContext(ctx, `
SELECT sr.id, sr.request_id, sr.service_id, sv.name, sv.is_email_service,
       coalesce(sr.executor_user_id, 0), coalesce(sr.executor_employee_id, 0),
       trim(coalesce(eu.last_name, '') || ' ' || coalesce(eu.first_name, '')),
       coalesce(eu.email, ''),
       sr.status, sr.login, sr.note, coalesce(sr.service_account_id, 0),
       coalesce(sr.completed_at, '')
FROM onboarding_service_requests AS sr
JOIN services AS sv ON sv.id = sr.service_id
LEFT JOIN users AS eu ON eu.id = sr.executor_user_id
WHERE sr.company_id = ? AND sr.request_id = ?
ORDER BY sr.id
`, request.CompanyID, request.ID)
	if err != nil {
		return err
	}
	defer serviceRows.Close()

	for serviceRows.Next() {
		var item domain.OnboardingServiceRequest
		var isEmail int
		if err := serviceRows.Scan(
			&item.ID, &item.RequestID, &item.ServiceID, &item.ServiceName,
			&isEmail, &item.ExecutorUserID, &item.ExecutorEmployeeID,
			&item.ExecutorName, &item.ExecutorEmail,
			&item.Status, &item.Login, &item.Note, &item.ServiceAccountID,
			&item.CompletedAt,
		); err != nil {
			return err
		}
		item.IsEmailService = isEmail == 1
		request.Services = append(request.Services, item)
	}
	return serviceRows.Err()
}

func (s *Store) hasSelectedEmailServiceTx(
	ctx context.Context, tx *sql.Tx, companyID int, serviceIDs []int,
) (bool, error) {
	if len(serviceIDs) == 0 {
		return false, nil
	}
	unique := uniqueVacationIDs(serviceIDs)
	args := make([]any, 0, len(unique)+1)
	args = append(args, companyID)
	for _, id := range unique {
		args = append(args, id)
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(unique)), ",")

	var count int
	query := `SELECT count(*) FROM services WHERE company_id = ? AND is_email_service = 1 AND is_active = 1 AND id IN (` + placeholders + `)`
	if err := tx.QueryRowContext(ctx, query, args...).Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}

func (s *Store) UpdateOnboardingSelection(
	ctx context.Context,
	actorUserID, companyID, requestID int,
	input domain.OnboardingSelectionInput,
) (domain.OnboardingRequest, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.OnboardingRequest{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var status, startDate, email, createdAt string
	var candidateDepartmentID int
	err = tx.QueryRowContext(ctx, `
SELECT r.status, r.start_date, r.email, r.created_at, coalesce(e.primary_department_id, 0)
FROM onboarding_requests AS r
JOIN employees AS e ON e.id = r.employee_id
WHERE r.id = ? AND r.company_id = ?
`, requestID, companyID).Scan(&status, &startDate, &email, &createdAt, &candidateDepartmentID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.OnboardingRequest{}, repository.ErrOnboardingNotFound
	}
	if err != nil {
		return domain.OnboardingRequest{}, err
	}
	if status == domain.OnboardingStatusActive || status == domain.OnboardingStatusCancelled {
		return domain.OnboardingRequest{}, repository.ErrOnboardingTransition
	}

	selected := uniqueVacationIDs(input.ServiceIDs)
	if input.ServicesNotRequired {
		selected = nil
	}
	for _, serviceID := range selected {
		ok, err := serviceInCompanyTx(ctx, tx, companyID, serviceID)
		if err != nil {
			return domain.OnboardingRequest{}, err
		}
		if !ok {
			return domain.OnboardingRequest{}, repository.ErrOnboardingInvalid
		}
		active, err := serviceActiveTx(ctx, tx, companyID, serviceID)
		if err != nil {
			return domain.OnboardingRequest{}, err
		}
		if !active {
			return domain.OnboardingRequest{}, repository.ErrOnboardingInvalid
		}
	}

	hasEmailService, err := s.hasSelectedEmailServiceTx(ctx, tx, companyID, selected)
	if err != nil {
		return domain.OnboardingRequest{}, err
	}
	waitForEmail := input.WaitForEmail && hasEmailService

	equipmentRequired := input.EquipmentRequired
	var equipmentExecutor int
	var oldEquipmentRequired int
	var oldEquipmentStatus string
	if err = tx.QueryRowContext(ctx, `
SELECT equipment_required, coalesce(equipment_executor_user_id, 0), equipment_status
FROM onboarding_requests WHERE id = ? AND company_id = ?
`, requestID, companyID).Scan(&oldEquipmentRequired, &equipmentExecutor, &oldEquipmentStatus); err != nil {
		return domain.OnboardingRequest{}, err
	}
	if equipmentRequired {
		if equipmentExecutor == 0 || oldEquipmentRequired == 0 {
			equipmentExecutor, err = s.assignSysadminTx(ctx, tx, companyID)
			if err != nil {
				return domain.OnboardingRequest{}, err
			}
		}
	} else {
		equipmentExecutor = 0
		oldEquipmentStatus = ""
	}
	equipmentStatus := oldEquipmentStatus
	if equipmentRequired && (oldEquipmentRequired == 0 || oldEquipmentStatus == "") {
		equipmentStatus = domain.OnboardingEquipmentPending
	}
	if !equipmentRequired {
		equipmentStatus = ""
	}

	existingRows, err := tx.QueryContext(ctx, `
SELECT id, service_id, status
FROM onboarding_service_requests
WHERE request_id = ? AND company_id = ?
`, requestID, companyID)
	if err != nil {
		return domain.OnboardingRequest{}, err
	}
	type existingService struct {
		id, serviceID int
		status        string
	}
	var existing []existingService
	existingByService := make(map[int]existingService)
	for existingRows.Next() {
		var item existingService
		if err := existingRows.Scan(&item.id, &item.serviceID, &item.status); err != nil {
			existingRows.Close()
			return domain.OnboardingRequest{}, err
		}
		existing = append(existing, item)
		existingByService[item.serviceID] = item
	}
	if err := existingRows.Close(); err != nil {
		return domain.OnboardingRequest{}, err
	}
	if err := existingRows.Err(); err != nil {
		return domain.OnboardingRequest{}, err
	}

	selectedSet := make(map[int]bool, len(selected))
	for _, id := range selected {
		selectedSet[id] = true
	}

	for _, item := range existing {
		if !selectedSet[item.serviceID] {
			switch item.status {
			case domain.OnboardingServiceDone:
				if _, err := tx.ExecContext(ctx, `
UPDATE onboarding_service_requests
SET status = 'deletion_pending', deletion_notified_at = NULL, updated_at = CURRENT_TIMESTAMP
WHERE id = ?
`, item.id); err != nil {
					return domain.OnboardingRequest{}, err
				}
			case domain.OnboardingServiceDeletion,
				domain.OnboardingServiceDeletionDone,
				domain.OnboardingServiceNotConnected:
				// Already in deletion flow.
			default:
				if _, err := tx.ExecContext(ctx, `
UPDATE onboarding_service_requests
SET status = 'cancelled', updated_at = CURRENT_TIMESTAMP
WHERE id = ?
`, item.id); err != nil {
					return domain.OnboardingRequest{}, err
				}
			}
			continue
		}

		switch item.status {
		case domain.OnboardingServiceCancelled,
			domain.OnboardingServiceDeletionDone,
			domain.OnboardingServiceNotConnected:
			executorEmployeeID, executorUserID, err := s.assignServiceExecutorTx(
				ctx, tx, companyID, item.serviceID, startDate, createdAt, candidateDepartmentID,
			)
			if err != nil {
				return domain.OnboardingRequest{}, err
			}
			nextStatus := domain.OnboardingServicePending
			if waitForEmail && email == "" {
				nextStatus = domain.OnboardingServicePendingEmail
			}
			if _, err := tx.ExecContext(ctx, `
UPDATE onboarding_service_requests
SET executor_user_id = ?, executor_employee_id = ?, status = ?,
    login = '', note = '', service_account_id = NULL,
    notified_at = NULL, deletion_notified_at = NULL, completed_at = NULL,
    updated_at = CURRENT_TIMESTAMP
WHERE id = ?
`, nullableID(executorUserID), nullableID(executorEmployeeID), nextStatus, item.id); err != nil {
				return domain.OnboardingRequest{}, err
			}
		case domain.OnboardingServiceDeletion:
			nextStatus := domain.OnboardingServicePending
			if waitForEmail && email == "" {
				nextStatus = domain.OnboardingServicePendingEmail
			}
			if _, err := tx.ExecContext(ctx, `
UPDATE onboarding_service_requests
SET status = ?, updated_at = CURRENT_TIMESTAMP
WHERE id = ?
`, nextStatus, item.id); err != nil {
				return domain.OnboardingRequest{}, err
			}
		case domain.OnboardingServicePending,
			domain.OnboardingServicePendingEmail:
			nextStatus := domain.OnboardingServicePending
			if waitForEmail && email == "" {
				nextStatus = domain.OnboardingServicePendingEmail
			}
			if item.status != nextStatus {
				if _, err := tx.ExecContext(ctx, `
UPDATE onboarding_service_requests
SET status = ?, notified_at = NULL, updated_at = CURRENT_TIMESTAMP
WHERE id = ?
`, nextStatus, item.id); err != nil {
					return domain.OnboardingRequest{}, err
				}
			}
		}
	}

	for _, serviceID := range selected {
		if _, ok := existingByService[serviceID]; ok {
			continue
		}
		executorEmployeeID, executorUserID, err := s.assignServiceExecutorTx(
			ctx, tx, companyID, serviceID, startDate, createdAt, candidateDepartmentID,
		)
		if err != nil {
			return domain.OnboardingRequest{}, err
		}
		nextStatus := domain.OnboardingServicePending
		if waitForEmail && email == "" {
			nextStatus = domain.OnboardingServicePendingEmail
		}
		if _, err := tx.ExecContext(ctx, `
INSERT INTO onboarding_service_requests (
	request_id, company_id, service_id, executor_user_id, executor_employee_id, status
)
VALUES (?, ?, ?, ?, ?, ?)
`, requestID, companyID, serviceID,
			nullableID(executorUserID), nullableID(executorEmployeeID), nextStatus); err != nil {
			return domain.OnboardingRequest{}, err
		}
	}

	nextRequestStatus := status
	if status == domain.OnboardingStatusAwaitingServices {
		nextRequestStatus = domain.OnboardingStatusWaitingStart
	}

	if _, err := tx.ExecContext(ctx, `
UPDATE onboarding_requests
SET services_not_required = ?, wait_for_email = ?,
    equipment_required = ?, equipment_executor_user_id = ?,
    equipment_status = ?, equipment_notified_at = NULL,
    equipment_deletion_notified_at = NULL,
    status = ?, updated_at = CURRENT_TIMESTAMP
WHERE id = ? AND company_id = ?
`, boolToInt(input.ServicesNotRequired), boolToInt(waitForEmail),
		boolToInt(equipmentRequired), nullableID(equipmentExecutor),
		equipmentStatus, nextRequestStatus, requestID, companyID); err != nil {
		return domain.OnboardingRequest{}, err
	}

	comment := strings.TrimSpace(input.AdditionalComment)
	if comment != "" {
		if utf8.RuneCountInString(comment) > 4000 {
			return domain.OnboardingRequest{}, repository.ErrOnboardingInvalid
		}
		if err := insertOnboardingCommentTx(
			ctx, tx, requestID, companyID, actorUserID, domain.OnboardingStage2, comment,
		); err != nil {
			return domain.OnboardingRequest{}, err
		}
	}

	if err := insertAudit(ctx, tx, actorUserID, companyID,
		"onboarding.selection_updated", "onboarding_request", requestID, nextRequestStatus,
	); err != nil {
		return domain.OnboardingRequest{}, err
	}

	if err := tx.Commit(); err != nil {
		return domain.OnboardingRequest{}, err
	}

	return s.OnboardingRequest(ctx, companyID, requestID)
}

func serviceActiveTx(ctx context.Context, tx *sql.Tx, companyID, serviceID int) (bool, error) {
	var active int
	err := tx.QueryRowContext(ctx, `
SELECT is_active FROM services WHERE id = ? AND company_id = ?
`, serviceID, companyID).Scan(&active)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return active == 1, err
}

func nullableID(id int) any {
	if id <= 0 {
		return nil
	}
	return id
}

func (s *Store) assignSysadminTx(ctx context.Context, tx *sql.Tx, companyID int) (int, error) {
	var userID int
	err := tx.QueryRowContext(ctx, `
SELECT e.user_id
FROM employees AS e
JOIN users AS u ON u.id = e.user_id
WHERE e.company_id = ? AND e.is_sysadmin = 1
  AND e.status = 'active' AND u.status = 'active'
ORDER BY e.id
LIMIT 1
`, companyID).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, repository.ErrOnboardingNoSysadmin
	}
	return userID, err
}

func (s *Store) assignServiceExecutorTx(
	ctx context.Context,
	tx *sql.Tx,
	companyID, serviceID int,
	startDate, createdAt string,
	candidateDepartmentID int,
) (employeeID, userID int, err error) {
	requestDate := createdAt
	if len(requestDate) >= 10 {
		requestDate = requestDate[:10]
	}
	if requestDate == "" {
		requestDate = time.Now().UTC().Format("2006-01-02")
	}

	rows, err := tx.QueryContext(ctx, `
SELECT e.id, e.user_id, e.primary_department_id
FROM service_signers AS ss
JOIN employees AS e ON e.position_id = ss.position_id AND e.company_id = ?
JOIN users AS u ON u.id = e.user_id
WHERE ss.service_id = ?
  AND e.status = 'active' AND u.status = 'active'
ORDER BY ss.priority, e.id
`, companyID, serviceID)
	if err != nil {
		return 0, 0, err
	}
	type candidate struct {
		employeeID, userID, departmentID int
	}
	var candidates []candidate
	for rows.Next() {
		var item candidate
		if err := rows.Scan(&item.employeeID, &item.userID, &item.departmentID); err != nil {
			rows.Close()
			return 0, 0, err
		}
		candidates = append(candidates, item)
	}
	if err := rows.Close(); err != nil {
		return 0, 0, err
	}
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}

	var fallbackDepartmentID int
	for _, item := range candidates {
		onVacation, err := s.onVacationWholePeriodTx(
			ctx, tx, companyID, item.employeeID, requestDate, startDate,
		)
		if err != nil {
			return 0, 0, err
		}
		if !onVacation {
			return item.employeeID, item.userID, nil
		}
		if fallbackDepartmentID == 0 {
			fallbackDepartmentID = item.departmentID
		}
	}

	// Escalate to department managers: responsible's department (if any),
	// then the candidate's department and its parents.
	if fallbackDepartmentID == 0 {
		fallbackDepartmentID = candidateDepartmentID
	}

	departmentID := fallbackDepartmentID
	for departmentID > 0 {
		var headEmployeeID, headUserID int
		err := tx.QueryRowContext(ctx, `
SELECT coalesce(d.head_employee_id, 0), coalesce(e.user_id, 0)
FROM departments AS d
LEFT JOIN employees AS e ON e.id = d.head_employee_id AND e.company_id = d.company_id
LEFT JOIN users AS u ON u.id = e.user_id
LEFT JOIN company_memberships AS m ON m.user_id = u.id AND m.company_id = d.company_id
WHERE d.id = ? AND d.company_id = ?
  AND e.status = 'active' AND u.status = 'active' AND m.status = 'active'
LIMIT 1
`, departmentID, companyID).Scan(&headEmployeeID, &headUserID)
		if err == nil && headEmployeeID > 0 && headUserID > 0 {
			return headEmployeeID, headUserID, nil
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return 0, 0, err
		}
		var parentID int
		if err := tx.QueryRowContext(ctx, `
SELECT coalesce(parent_id, 0) FROM departments WHERE id = ? AND company_id = ?
`, departmentID, companyID).Scan(&parentID); err != nil {
			return 0, 0, err
		}
		if parentID == departmentID {
			break
		}
		departmentID = parentID
	}

	// Pool task for HR/company administrators: no specific executor.
	return 0, 0, nil
}

func (s *Store) onVacationWholePeriodTx(
	ctx context.Context,
	tx *sql.Tx,
	companyID, employeeID int,
	fromDate, toDate string,
) (bool, error) {
	var count int
	err := tx.QueryRowContext(ctx, `
SELECT count(*)
FROM vacation_periods
WHERE company_id = ? AND employee_id = ?
  AND status IN ('approved', 'needs_clarification', 'change_requested', 'cancel_requested')
  AND coalesce(actual_start, planned_start) <= ?
  AND coalesce(actual_end, planned_end) >= ?
`, companyID, employeeID, fromDate, toDate).Scan(&count)
	return count > 0, err
}

func insertOnboardingCommentTx(
	ctx context.Context,
	tx *sql.Tx,
	requestID, companyID, authorUserID int,
	stage, body string,
) error {
	if strings.TrimSpace(body) == "" {
		return nil
	}
	_, err := tx.ExecContext(ctx, `
INSERT INTO onboarding_comments (request_id, company_id, author_user_id, stage, body)
VALUES (?, ?, ?, ?, ?)
`, requestID, companyID, nullableID(authorUserID), stage, strings.TrimSpace(body))
	return err
}

func (s *Store) AddOnboardingComment(
	ctx context.Context,
	actorUserID, companyID, requestID int,
	stage, body string,
) error {
	body = strings.TrimSpace(body)
	if body == "" || utf8.RuneCountInString(body) > 4000 {
		return repository.ErrOnboardingInvalid
	}
	if stage != domain.OnboardingStage2 && stage != domain.OnboardingStageServices &&
		stage != domain.OnboardingStageEquipment {
		stage = domain.OnboardingStage2
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var count int
	if err := tx.QueryRowContext(ctx, `
SELECT count(*) FROM onboarding_requests WHERE id = ? AND company_id = ?
`, requestID, companyID).Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		return repository.ErrOnboardingNotFound
	}
	if err := insertOnboardingCommentTx(ctx, tx, requestID, companyID, actorUserID, stage, body); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) SetOnboardingEmail(
	ctx context.Context,
	actorUserID, companyID, requestID int,
	email string,
) (domain.OnboardingRequest, error) {
	email = strings.TrimSpace(email)
	if email != "" {
		parsed, err := mail.ParseAddress(email)
		if err != nil || !strings.EqualFold(parsed.Address, email) || strings.ContainsAny(email, "\r\n\t ") {
			return domain.OnboardingRequest{}, repository.ErrOnboardingInvalid
		}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.OnboardingRequest{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var employeeID, userID int
	var status, lastName, firstName, middleName string
	err = tx.QueryRowContext(ctx, `
SELECT r.employee_id, coalesce(e.user_id, 0), r.status,
       r.last_name, r.first_name, r.middle_name
FROM onboarding_requests AS r
JOIN employees AS e ON e.id = r.employee_id
WHERE r.id = ? AND r.company_id = ?
`, requestID, companyID).Scan(
		&employeeID, &userID, &status, &lastName, &firstName, &middleName,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.OnboardingRequest{}, repository.ErrOnboardingNotFound
	}
	if err != nil {
		return domain.OnboardingRequest{}, err
	}
	if status == domain.OnboardingStatusCancelled {
		return domain.OnboardingRequest{}, repository.ErrOnboardingTransition
	}

	if email == "" {
		if userID > 0 {
			return domain.OnboardingRequest{}, repository.ErrOnboardingInvalid
		}
		if _, err := tx.ExecContext(ctx, `
UPDATE onboarding_requests SET email = '', updated_at = CURRENT_TIMESTAMP
WHERE id = ? AND company_id = ?
`, requestID, companyID); err != nil {
			return domain.OnboardingRequest{}, err
		}
		_ = tx.Commit()
		return s.OnboardingRequest(ctx, companyID, requestID)
	}

	var taken int
	if err := tx.QueryRowContext(ctx, `
SELECT count(*) FROM users WHERE lower(email) = lower(?) AND id <> ?
`, email, userID).Scan(&taken); err != nil {
		return domain.OnboardingRequest{}, err
	}
	if taken > 0 {
		return domain.OnboardingRequest{}, repository.ErrOnboardingEmailTaken
	}
	if err := tx.QueryRowContext(ctx, `
SELECT count(*) FROM employees
WHERE company_id = ? AND lower(work_email) = lower(?) AND id <> ?
`, companyID, email, employeeID).Scan(&taken); err != nil {
		return domain.OnboardingRequest{}, err
	}
	if taken > 0 {
		return domain.OnboardingRequest{}, repository.ErrOnboardingEmailTaken
	}

	if userID == 0 {
		result, err := tx.ExecContext(ctx, `
INSERT INTO users (
	email, password_hash, full_name, theme, status,
	first_name, last_name, middle_name
)
VALUES (?, '', ?, '', 'inactive', ?, ?, ?)
`, email, joinName(lastName, firstName, middleName), firstName, lastName, middleName)
		if err != nil {
			if strings.Contains(err.Error(), "UNIQUE constraint failed: users.email") {
				return domain.OnboardingRequest{}, repository.ErrOnboardingEmailTaken
			}
			return domain.OnboardingRequest{}, err
		}
		id64, err := result.LastInsertId()
		if err != nil {
			return domain.OnboardingRequest{}, err
		}
		userID = int(id64)
		if _, err := tx.ExecContext(ctx, `
UPDATE employees SET user_id = ?, work_email = ?, updated_at = CURRENT_TIMESTAMP
WHERE id = ? AND company_id = ?
`, userID, email, employeeID, companyID); err != nil {
			return domain.OnboardingRequest{}, err
		}
	} else {
		if _, err := tx.ExecContext(ctx, `
UPDATE users SET email = ? WHERE id = ?
`, email, userID); err != nil {
			if strings.Contains(err.Error(), "UNIQUE constraint failed: users.email") {
				return domain.OnboardingRequest{}, repository.ErrOnboardingEmailTaken
			}
			return domain.OnboardingRequest{}, err
		}
		if _, err := tx.ExecContext(ctx, `
UPDATE employees SET work_email = ?, updated_at = CURRENT_TIMESTAMP
WHERE id = ? AND company_id = ?
`, email, employeeID, companyID); err != nil {
			return domain.OnboardingRequest{}, err
		}
	}

	if _, err := tx.ExecContext(ctx, `
UPDATE onboarding_requests
SET email = ?, invitation_sent_at = NULL, updated_at = CURRENT_TIMESTAMP
WHERE id = ? AND company_id = ?
`, email, requestID, companyID); err != nil {
		return domain.OnboardingRequest{}, err
	}

	if _, err := tx.ExecContext(ctx, `
UPDATE onboarding_service_requests
SET status = 'pending', notified_at = NULL, updated_at = CURRENT_TIMESTAMP
WHERE request_id = ? AND company_id = ? AND status = 'pending_email'
`, requestID, companyID); err != nil {
		return domain.OnboardingRequest{}, err
	}

	if err := insertAudit(ctx, tx, actorUserID, companyID,
		"onboarding.email_updated", "onboarding_request", requestID, email,
	); err != nil {
		return domain.OnboardingRequest{}, err
	}

	if err := tx.Commit(); err != nil {
		return domain.OnboardingRequest{}, err
	}
	return s.OnboardingRequest(ctx, companyID, requestID)
}

func (s *Store) OnboardingManagerRecipients(
	ctx context.Context,
	companyID, requestID int,
) ([]domain.OnboardingRecipient, error) {
	var departmentID, createdBy int
	err := s.db.QueryRowContext(ctx, `
SELECT coalesce(e.primary_department_id, 0), coalesce(r.created_by_user_id, 0)
FROM onboarding_requests AS r
JOIN employees AS e ON e.id = r.employee_id
WHERE r.id = ? AND r.company_id = ?
`, requestID, companyID).Scan(&departmentID, &createdBy)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, repository.ErrOnboardingNotFound
	}
	if err != nil {
		return nil, err
	}

	var departmentIDs []int
	if departmentID > 0 {
		departmentIDs = append(departmentIDs, departmentID)
		var parentID int
		if err := s.db.QueryRowContext(ctx, `
SELECT coalesce(parent_id, 0) FROM departments WHERE id = ? AND company_id = ?
`, departmentID, companyID).Scan(&parentID); err == nil && parentID > 0 && parentID != departmentID {
			departmentIDs = append(departmentIDs, parentID)
		}
	}

	var recipients []domain.OnboardingRecipient
	seen := make(map[int]bool)
	for _, deptID := range departmentIDs {
		var userID int
		var email, firstName, lastName, fullName string
		err := s.db.QueryRowContext(ctx, `
SELECT u.id, u.email, coalesce(u.first_name, ''), coalesce(u.last_name, ''), coalesce(u.full_name, '')
FROM departments AS d
JOIN employees AS e ON e.id = d.head_employee_id AND e.company_id = d.company_id
JOIN users AS u ON u.id = e.user_id
JOIN company_memberships AS m ON m.user_id = u.id AND m.company_id = d.company_id
WHERE d.id = ? AND d.company_id = ?
  AND e.status = 'active' AND u.status = 'active' AND m.status = 'active'
LIMIT 1
`, deptID, companyID).Scan(&userID, &email, &firstName, &lastName, &fullName)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if seen[userID] {
			continue
		}
		seen[userID] = true
		recipients = append(recipients, domain.OnboardingRecipient{
			UserID: userID, Email: email, FirstName: firstName,
			LastName: lastName, FullName: fullName,
		})
	}

	if len(recipients) == 0 && createdBy > 0 {
		var recipient domain.OnboardingRecipient
		recipient.IsCreator = true
		err := s.db.QueryRowContext(ctx, `
SELECT id, email, coalesce(first_name, ''), coalesce(last_name, ''), coalesce(full_name, '')
FROM users WHERE id = ? AND status = 'active'
`, createdBy).Scan(
			&recipient.UserID, &recipient.Email, &recipient.FirstName,
			&recipient.LastName, &recipient.FullName,
		)
		if err == nil {
			recipients = append(recipients, recipient)
		} else if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
	}

	return recipients, nil
}

func (s *Store) OnboardingHRRecipients(
	ctx context.Context,
	companyID int,
) ([]domain.OnboardingRecipient, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT u.id, u.email, coalesce(u.first_name, ''), coalesce(u.last_name, ''), coalesce(u.full_name, '')
FROM company_memberships AS m
JOIN users AS u ON u.id = m.user_id
WHERE m.company_id = ? AND m.status = 'active' AND u.status = 'active'
  AND m.role IN ('company_admin', 'hr')
ORDER BY u.id
`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var recipients []domain.OnboardingRecipient
	for rows.Next() {
		var recipient domain.OnboardingRecipient
		if err := rows.Scan(
			&recipient.UserID, &recipient.Email, &recipient.FirstName,
			&recipient.LastName, &recipient.FullName,
		); err != nil {
			return nil, err
		}
		recipients = append(recipients, recipient)
	}
	return recipients, rows.Err()
}

func (s *Store) ReplaceOnboardingTokens(
	ctx context.Context,
	actorUserID, companyID, requestID int,
	tokens []domain.OnboardingTokenInput,
) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var count int
	if err := tx.QueryRowContext(ctx, `
SELECT count(*) FROM onboarding_requests WHERE id = ? AND company_id = ?
`, requestID, companyID).Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		return repository.ErrOnboardingNotFound
	}

	if _, err := tx.ExecContext(ctx, `
UPDATE onboarding_tokens
SET revoked_at = CURRENT_TIMESTAMP
WHERE request_id = ? AND company_id = ? AND revoked_at IS NULL
`, requestID, companyID); err != nil {
		return err
	}

	for _, token := range tokens {
		expires := token.ExpiresAt.UTC().Format("2006-01-02 15:04:05")
		if _, err := tx.ExecContext(ctx, `
INSERT INTO onboarding_tokens (
	request_id, company_id, recipient_user_id, email, token_hash, expires_at
)
VALUES (?, ?, ?, ?, ?, ?)
`, requestID, companyID, token.RecipientUserID, token.Email, token.TokenHash, expires); err != nil {
			return err
		}
	}

	if err := insertAudit(ctx, tx, actorUserID, companyID,
		"onboarding.links_reissued", "onboarding_request", requestID,
		fmt.Sprintf("links=%d", len(tokens)),
	); err != nil {
		return err
	}

	return tx.Commit()
}

func (s *Store) ConsumeOnboardingToken(
	ctx context.Context,
	tokenHash string,
	now time.Time,
) (domain.OnboardingTokenResult, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.OnboardingTokenResult{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var id, requestID, companyID, userID int
	var expiresAt string
	var usedAt, revokedAt sql.NullString
	err = tx.QueryRowContext(ctx, `
SELECT id, request_id, company_id, recipient_user_id, expires_at, used_at, revoked_at
FROM onboarding_tokens
WHERE token_hash = ?
`, tokenHash).Scan(&id, &requestID, &companyID, &userID, &expiresAt, &usedAt, &revokedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.OnboardingTokenResult{}, repository.ErrOnboardingTokenInvalid
	}
	if err != nil {
		return domain.OnboardingTokenResult{}, err
	}
	if usedAt.Valid || revokedAt.Valid {
		return domain.OnboardingTokenResult{}, repository.ErrOnboardingTokenInvalid
	}
	expires, err := time.ParseInLocation("2006-01-02 15:04:05", expiresAt, time.UTC)
	if err != nil || !now.UTC().Before(expires) {
		return domain.OnboardingTokenResult{}, repository.ErrOnboardingTokenInvalid
	}

	if _, err := tx.ExecContext(ctx, `
UPDATE onboarding_tokens SET used_at = CURRENT_TIMESTAMP WHERE id = ?
`, id); err != nil {
		return domain.OnboardingTokenResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.OnboardingTokenResult{}, err
	}
	return domain.OnboardingTokenResult{
		RequestID: requestID, CompanyID: companyID, UserID: userID,
	}, nil
}

func (s *Store) OnboardingIsParticipant(
	ctx context.Context,
	companyID, requestID, userID int,
) (bool, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `
SELECT count(*) FROM onboarding_requests AS r
WHERE r.id = ? AND r.company_id = ? AND (
	r.created_by_user_id = ?
	OR r.equipment_executor_user_id = ?
	OR EXISTS (
		SELECT 1 FROM onboarding_tokens AS t
		WHERE t.request_id = r.id AND t.company_id = r.company_id
		  AND t.recipient_user_id = ?
	)
	OR EXISTS (
		SELECT 1 FROM onboarding_service_requests AS sr
		WHERE sr.request_id = r.id AND sr.company_id = r.company_id
		  AND sr.executor_user_id = ?
	)
)
`, requestID, companyID, userID, userID, userID, userID).Scan(&count)
	return count > 0, err
}

func (s *Store) OnboardingIsManagerRecipient(
	ctx context.Context,
	companyID, requestID, userID int,
) (bool, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `
SELECT count(*) FROM onboarding_tokens
WHERE request_id = ? AND company_id = ? AND recipient_user_id = ?
`, requestID, companyID, userID).Scan(&count)
	return count > 0, err
}

func (s *Store) CompleteOnboardingService(
	ctx context.Context,
	actorUserID, companyID, requestServiceID int,
	action, login, note string,
) error {
	login = strings.TrimSpace(login)
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(login) > 200 || utf8.RuneCountInString(note) > 500 {
		return repository.ErrOnboardingInvalid
	}
	if action == domain.OnboardingActionDone && login == "" {
		return repository.ErrOnboardingInvalid
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var requestID, serviceID, employeeID, accountID int
	var status string
	err = tx.QueryRowContext(ctx, `
SELECT sr.request_id, sr.service_id, r.employee_id,
       coalesce(sr.service_account_id, 0), sr.status
FROM onboarding_service_requests AS sr
JOIN onboarding_requests AS r ON r.id = sr.request_id
WHERE sr.id = ? AND sr.company_id = ?
`, requestServiceID, companyID).Scan(
		&requestID, &serviceID, &employeeID, &accountID, &status,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return repository.ErrOnboardingNotFound
	}
	if err != nil {
		return err
	}

	switch action {
	case domain.OnboardingActionDone:
		if status != domain.OnboardingServicePending {
			return repository.ErrOnboardingTransition
		}
		if accountID == 0 {
			result, err := tx.ExecContext(ctx, `
INSERT INTO service_accounts (
	company_id, service_id, employee_id, login, note, created_by_user_id
)
VALUES (?, ?, ?, ?, ?, ?)
`, companyID, serviceID, employeeID, login, note, nullableID(actorUserID))
			if err != nil {
				if strings.Contains(err.Error(), "UNIQUE constraint failed") {
					return repository.ErrOnboardingInvalid
				}
				return err
			}
			id64, err := result.LastInsertId()
			if err != nil {
				return err
			}
			accountID = int(id64)
		} else {
			if _, err := tx.ExecContext(ctx, `
UPDATE service_accounts SET login = ?, note = ?, status = 'active', closed_at = NULL
WHERE id = ? AND company_id = ?
`, login, note, accountID, companyID); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `
UPDATE onboarding_service_requests
SET status = 'done', login = ?, note = ?, service_account_id = ?,
    completed_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP
WHERE id = ?
`, login, note, accountID, requestServiceID); err != nil {
			return err
		}
		if err := insertAudit(ctx, tx, actorUserID, companyID,
			"onboarding.service_done", "onboarding_service_request", requestServiceID, login,
		); err != nil {
			return err
		}
	case domain.OnboardingActionDeletionDone, domain.OnboardingActionNotConnected:
		if status != domain.OnboardingServiceDeletion {
			return repository.ErrOnboardingTransition
		}
		if accountID > 0 {
			if _, err := tx.ExecContext(ctx, `
UPDATE service_accounts SET status = 'closed', closed_at = CURRENT_TIMESTAMP
WHERE id = ? AND company_id = ? AND status = 'active'
`, accountID, companyID); err != nil {
				return err
			}
		}
		nextStatus := domain.OnboardingServiceDeletionDone
		if action == domain.OnboardingActionNotConnected {
			nextStatus = domain.OnboardingServiceNotConnected
		}
		if _, err := tx.ExecContext(ctx, `
UPDATE onboarding_service_requests
SET status = ?, login = ?, note = ?, updated_at = CURRENT_TIMESTAMP, completed_at = CURRENT_TIMESTAMP
WHERE id = ?
`, nextStatus, login, note, requestServiceID); err != nil {
			return err
		}
		if err := insertAudit(ctx, tx, actorUserID, companyID,
			"onboarding.service_"+nextStatus, "onboarding_service_request", requestServiceID, nextStatus,
		); err != nil {
			return err
		}
	default:
		return repository.ErrOnboardingInvalid
	}

	return tx.Commit()
}

func (s *Store) UpdateOnboardingEquipment(
	ctx context.Context,
	actorUserID, companyID, requestID int,
	status, comment string,
) error {
	comment = strings.TrimSpace(comment)
	if utf8.RuneCountInString(comment) > 1000 {
		return repository.ErrOnboardingInvalid
	}
	switch status {
	case domain.OnboardingEquipmentDone, domain.OnboardingEquipmentNotRequired,
		domain.OnboardingEquipmentDeleted, domain.OnboardingEquipmentNotInstalled:
	default:
		return repository.ErrOnboardingInvalid
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var required int
	var current string
	err = tx.QueryRowContext(ctx, `
SELECT equipment_required, equipment_status FROM onboarding_requests
WHERE id = ? AND company_id = ?
`, requestID, companyID).Scan(&required, &current)
	if errors.Is(err, sql.ErrNoRows) {
		return repository.ErrOnboardingNotFound
	}
	if err != nil {
		return err
	}
	if required == 0 {
		return repository.ErrOnboardingTransition
	}

	switch status {
	case domain.OnboardingEquipmentDone, domain.OnboardingEquipmentNotRequired:
		if current != domain.OnboardingEquipmentPending {
			return repository.ErrOnboardingTransition
		}
	case domain.OnboardingEquipmentDeleted, domain.OnboardingEquipmentNotInstalled:
		if current != domain.OnboardingEquipmentDeletion {
			return repository.ErrOnboardingTransition
		}
	}

	if _, err := tx.ExecContext(ctx, `
UPDATE onboarding_requests
SET equipment_status = ?, equipment_comment = ?, updated_at = CURRENT_TIMESTAMP
WHERE id = ? AND company_id = ?
`, status, comment, requestID, companyID); err != nil {
		return err
	}
	if err := insertAudit(ctx, tx, actorUserID, companyID,
		"onboarding.equipment_"+status, "onboarding_request", requestID, comment,
	); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ActivateOnboardingRequest(
	ctx context.Context,
	actorUserID, companyID, requestID int,
) (domain.OnboardingRequest, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.OnboardingRequest{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var employeeID, userID int
	var status, startDate, email, lastName, firstName, middleName string
	err = tx.QueryRowContext(ctx, `
SELECT r.employee_id, coalesce(e.user_id, 0), r.status, r.start_date, r.email,
       r.last_name, r.first_name, r.middle_name
FROM onboarding_requests AS r
JOIN employees AS e ON e.id = r.employee_id
WHERE r.id = ? AND r.company_id = ?
`, requestID, companyID).Scan(
		&employeeID, &userID, &status, &startDate, &email,
		&lastName, &firstName, &middleName,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.OnboardingRequest{}, repository.ErrOnboardingNotFound
	}
	if err != nil {
		return domain.OnboardingRequest{}, err
	}
	if status == domain.OnboardingStatusActive {
		_ = tx.Commit()
		return s.OnboardingRequest(ctx, companyID, requestID)
	}
	if status == domain.OnboardingStatusCancelled {
		return domain.OnboardingRequest{}, repository.ErrOnboardingTransition
	}

	loginEmail := email
	placeholder := false
	if loginEmail == "" {
		loginEmail = s.placeholderOnboardingEmailTx(ctx, tx, companyID, employeeID)
		placeholder = true
	}

	if userID == 0 {
		result, err := tx.ExecContext(ctx, `
INSERT INTO users (
	email, password_hash, full_name, theme, status,
	first_name, last_name, middle_name
)
VALUES (?, '', ?, '', 'active', ?, ?, ?)
`, loginEmail, joinName(lastName, firstName, middleName), firstName, lastName, middleName)
		if err != nil {
			return domain.OnboardingRequest{}, err
		}
		id64, err := result.LastInsertId()
		if err != nil {
			return domain.OnboardingRequest{}, err
		}
		userID = int(id64)
	} else {
		if _, err := tx.ExecContext(ctx, `
UPDATE users
SET email = CASE WHEN ? = '' THEN email ELSE ? END,
    status = 'active'
WHERE id = ?
`, email, loginEmail, userID); err != nil {
			return domain.OnboardingRequest{}, err
		}
	}

	if _, err := tx.ExecContext(ctx, `
INSERT INTO company_memberships (user_id, company_id, role, status)
VALUES (?, ?, 'employee', 'active')
ON CONFLICT(user_id, company_id) DO UPDATE SET role = 'employee', status = 'active'
`, userID, companyID); err != nil {
		return domain.OnboardingRequest{}, err
	}

	if _, err := tx.ExecContext(ctx, `
UPDATE employees
SET user_id = ?, work_email = ?, role = 'employee', status = 'active',
    show_in_directory = 1, date_hired = ?, updated_at = CURRENT_TIMESTAMP,
    version = version + 1
WHERE id = ? AND company_id = ?
`, userID, loginEmail, startDate, employeeID, companyID); err != nil {
		return domain.OnboardingRequest{}, err
	}

	if _, err := tx.ExecContext(ctx, `
UPDATE onboarding_requests
SET email = CASE WHEN email = '' THEN ? ELSE email END,
    status = 'active', activated_at = CURRENT_TIMESTAMP,
    updated_at = CURRENT_TIMESTAMP
WHERE id = ? AND company_id = ?
`, loginEmail, requestID, companyID); err != nil {
		return domain.OnboardingRequest{}, err
	}

	if placeholder {
		if _, err := tx.ExecContext(ctx, `
UPDATE onboarding_requests SET invitation_sent_at = CURRENT_TIMESTAMP
WHERE id = ? AND company_id = ?
`, requestID, companyID); err != nil {
			return domain.OnboardingRequest{}, err
		}
	}

	if _, err := tx.ExecContext(ctx, `
UPDATE onboarding_service_requests
SET notified_at = CASE WHEN status = 'pending' THEN NULL ELSE notified_at END,
    updated_at = CURRENT_TIMESTAMP
WHERE request_id = ? AND company_id = ?
`, requestID, companyID); err != nil {
		return domain.OnboardingRequest{}, err
	}
	if _, err := tx.ExecContext(ctx, `
UPDATE onboarding_requests
SET equipment_notified_at = CASE WHEN equipment_status = 'pending' THEN NULL ELSE equipment_notified_at END
WHERE id = ? AND company_id = ?
`, requestID, companyID); err != nil {
		return domain.OnboardingRequest{}, err
	}

	if err := insertAudit(ctx, tx, actorUserID, companyID,
		"onboarding.activated", "onboarding_request", requestID, startDate,
	); err != nil {
		return domain.OnboardingRequest{}, err
	}

	if err := tx.Commit(); err != nil {
		return domain.OnboardingRequest{}, err
	}
	return s.OnboardingRequest(ctx, companyID, requestID)
}

func (s *Store) placeholderOnboardingEmailTx(
	ctx context.Context,
	tx *sql.Tx,
	companyID, employeeID int,
) string {
	var fromAddress string
	_ = tx.QueryRowContext(ctx, `
SELECT coalesce(smtp_from_address, '') FROM company_settings WHERE company_id = ?
`, companyID).Scan(&fromAddress)
	baseLocal, domainPart := "candidate", "localhost"
	if parsed, err := mail.ParseAddress(strings.TrimSpace(fromAddress)); err == nil && parsed.Address != "" {
		at := strings.LastIndex(parsed.Address, "@")
		if at > 0 && at < len(parsed.Address)-1 {
			baseLocal = parsed.Address[:at]
			domainPart = parsed.Address[at+1:]
		}
	}
	if baseLocal == "" {
		baseLocal = "candidate"
	}

	for attempt := 0; attempt < 20; attempt++ {
		n, err := rand.Int(rand.Reader, big.NewInt(10000))
		digits := "0000"
		if err == nil {
			digits = fmt.Sprintf("%04d", n.Int64())
		}
		candidate := baseLocal + "+" + digits + "@" + domainPart
		var count int
		if err := tx.QueryRowContext(ctx, `
SELECT count(*) FROM users WHERE lower(email) = lower(?)
`, candidate).Scan(&count); err != nil || count == 0 {
			var empCount int
			_ = tx.QueryRowContext(ctx, `
SELECT count(*) FROM employees WHERE company_id = ? AND lower(work_email) = lower(?) AND id <> ?
`, companyID, candidate, employeeID).Scan(&empCount)
			if empCount == 0 {
				return candidate
			}
		}
	}
	return fmt.Sprintf("candidate+%d@localhost", time.Now().UTC().UnixNano()%10000)
}

func (s *Store) CancelOnboardingRequest(
	ctx context.Context,
	actorUserID, companyID, requestID int,
) (domain.OnboardingRequest, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.OnboardingRequest{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var employeeID, userID int
	var status string
	err = tx.QueryRowContext(ctx, `
SELECT r.employee_id, coalesce(e.user_id, 0), r.status
FROM onboarding_requests AS r
JOIN employees AS e ON e.id = r.employee_id
WHERE r.id = ? AND r.company_id = ?
`, requestID, companyID).Scan(&employeeID, &userID, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.OnboardingRequest{}, repository.ErrOnboardingNotFound
	}
	if err != nil {
		return domain.OnboardingRequest{}, err
	}
	if status == domain.OnboardingStatusCancelled {
		_ = tx.Commit()
		return s.OnboardingRequest(ctx, companyID, requestID)
	}
	if status == domain.OnboardingStatusActive {
		return domain.OnboardingRequest{}, repository.ErrOnboardingTransition
	}

	if userID > 0 {
		if _, err := tx.ExecContext(ctx, `
UPDATE users SET status = 'inactive' WHERE id = ?
`, userID); err != nil {
			return domain.OnboardingRequest{}, err
		}
		if _, err := tx.ExecContext(ctx, `
UPDATE company_memberships SET status = 'inactive'
WHERE user_id = ? AND company_id = ?
`, userID, companyID); err != nil {
			return domain.OnboardingRequest{}, err
		}
	}
	if _, err := tx.ExecContext(ctx, `
UPDATE employees
SET status = 'cancelled', show_in_directory = 0,
    updated_at = CURRENT_TIMESTAMP, version = version + 1
WHERE id = ? AND company_id = ?
`, employeeID, companyID); err != nil {
		return domain.OnboardingRequest{}, err
	}
	if _, err := tx.ExecContext(ctx, `
UPDATE onboarding_requests
SET status = 'cancelled', cancelled_at = CURRENT_TIMESTAMP,
    updated_at = CURRENT_TIMESTAMP
WHERE id = ? AND company_id = ?
`, requestID, companyID); err != nil {
		return domain.OnboardingRequest{}, err
	}
	if _, err := tx.ExecContext(ctx, `
UPDATE onboarding_service_requests
SET status = 'deletion_pending', deletion_notified_at = NULL,
    updated_at = CURRENT_TIMESTAMP
WHERE request_id = ? AND company_id = ?
  AND status NOT IN ('deletion_done', 'not_connected', 'cancelled')
`, requestID, companyID); err != nil {
		return domain.OnboardingRequest{}, err
	}
	if _, err := tx.ExecContext(ctx, `
UPDATE onboarding_requests
SET equipment_status = CASE
        WHEN equipment_required = 1 AND equipment_status IN ('pending', 'done', 'not_required')
        THEN 'deletion_pending' ELSE equipment_status END,
    equipment_deletion_notified_at = NULL
WHERE id = ? AND company_id = ?
`, requestID, companyID); err != nil {
		return domain.OnboardingRequest{}, err
	}
	if _, err := tx.ExecContext(ctx, `
UPDATE onboarding_tokens SET revoked_at = CURRENT_TIMESTAMP
WHERE request_id = ? AND company_id = ? AND revoked_at IS NULL
`, requestID, companyID); err != nil {
		return domain.OnboardingRequest{}, err
	}

	if err := insertAudit(ctx, tx, actorUserID, companyID,
		"onboarding.cancelled", "onboarding_request", requestID, "",
	); err != nil {
		return domain.OnboardingRequest{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.OnboardingRequest{}, err
	}
	return s.OnboardingRequest(ctx, companyID, requestID)
}

func (s *Store) OnboardingNotificationPlan(
	ctx context.Context,
	companyID, requestID int,
) (domain.OnboardingNotificationPlan, error) {
	request, err := s.OnboardingRequest(ctx, companyID, requestID)
	if err != nil {
		return domain.OnboardingNotificationPlan{}, err
	}
	plan := domain.OnboardingNotificationPlan{Request: request}

	rows, err := s.db.QueryContext(ctx, `
SELECT sr.id, sr.service_id, sv.name, coalesce(sr.executor_user_id, 0),
       sr.status
FROM onboarding_service_requests AS sr
JOIN services AS sv ON sv.id = sr.service_id
WHERE sr.request_id = ? AND sr.company_id = ?
  AND (
      (sr.status = 'pending' AND sr.notified_at IS NULL)
      OR (sr.status = 'deletion_pending' AND sr.deletion_notified_at IS NULL)
  )
ORDER BY sr.id
`, requestID, companyID)
	if err != nil {
		return domain.OnboardingNotificationPlan{}, err
	}
	defer rows.Close()

	byExecutor := make(map[int]*domain.OnboardingNotificationTask)
	var order []int
	for rows.Next() {
		var id, serviceID, executorUserID int
		var name, status string
		if err := rows.Scan(&id, &serviceID, &name, &executorUserID, &status); err != nil {
			return domain.OnboardingNotificationPlan{}, err
		}
		key := executorUserID
		task := byExecutor[key]
		if task == nil {
			task = &domain.OnboardingNotificationTask{
				ExecutorUserID: executorUserID,
				Pool:           executorUserID == 0,
			}
			byExecutor[key] = task
			order = append(order, key)
		}
		task.Services = append(task.Services, domain.OnboardingNotificationService{
			RequestServiceID: id,
			ServiceName:      name,
			Deletion:         status == domain.OnboardingServiceDeletion,
		})
		if status == domain.OnboardingServiceDeletion {
			plan.DeletionIDs = append(plan.DeletionIDs, id)
		} else {
			plan.ServiceIDs = append(plan.ServiceIDs, id)
		}
	}
	if err := rows.Err(); err != nil {
		return domain.OnboardingNotificationPlan{}, err
	}
	// Reset rows.Err check after Close.
	for _, key := range order {
		plan.ServiceTasks = append(plan.ServiceTasks, *byExecutor[key])
	}

	var equipmentRequired int
	var equipmentStatus string
	var equipmentExecutor int
	var equipmentNotified, equipmentDeletionNotified sql.NullString
	if err := s.db.QueryRowContext(ctx, `
SELECT equipment_required, equipment_status,
       coalesce(equipment_executor_user_id, 0),
       equipment_notified_at, equipment_deletion_notified_at
FROM onboarding_requests WHERE id = ? AND company_id = ?
`, requestID, companyID).Scan(
		&equipmentRequired, &equipmentStatus, &equipmentExecutor,
		&equipmentNotified, &equipmentDeletionNotified,
	); err != nil {
		return domain.OnboardingNotificationPlan{}, err
	}
	if equipmentRequired == 1 && equipmentStatus == domain.OnboardingEquipmentPending && !equipmentNotified.Valid {
		task := &domain.OnboardingEquipmentTask{ExecutorUserID: equipmentExecutor, Pool: equipmentExecutor == 0}
		if equipmentExecutor > 0 {
			_ = s.db.QueryRowContext(ctx, `
SELECT trim(coalesce(last_name, '') || ' ' || coalesce(first_name, '')), email
FROM users WHERE id = ?
`, equipmentExecutor).Scan(&task.ExecutorName, &task.ExecutorEmail)
		}
		plan.EquipmentTask = task
	}
	if equipmentRequired == 1 && equipmentStatus == domain.OnboardingEquipmentDeletion && !equipmentDeletionNotified.Valid {
		plan.EquipmentDeletion = true
		if plan.EquipmentTask == nil {
			task := &domain.OnboardingEquipmentTask{ExecutorUserID: equipmentExecutor, Pool: equipmentExecutor == 0}
			if equipmentExecutor > 0 {
				_ = s.db.QueryRowContext(ctx, `
SELECT trim(coalesce(last_name, '') || ' ' || coalesce(first_name, '')), email
FROM users WHERE id = ?
`, equipmentExecutor).Scan(&task.ExecutorName, &task.ExecutorEmail)
			}
			plan.EquipmentTask = task
		}
	}

	return plan, nil
}

func (s *Store) MarkOnboardingNotificationsSent(
	ctx context.Context,
	companyID, requestID int,
	serviceIDs, deletionIDs []int,
	equipment bool,
) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	for _, id := range serviceIDs {
		if _, err := tx.ExecContext(ctx, `
UPDATE onboarding_service_requests
SET notified_at = CURRENT_TIMESTAMP
WHERE id = ? AND company_id = ? AND request_id = ?
`, id, companyID, requestID); err != nil {
			return err
		}
	}
	for _, id := range deletionIDs {
		if _, err := tx.ExecContext(ctx, `
UPDATE onboarding_service_requests
SET deletion_notified_at = CURRENT_TIMESTAMP
WHERE id = ? AND company_id = ? AND request_id = ?
`, id, companyID, requestID); err != nil {
			return err
		}
	}
	if equipment {
		if _, err := tx.ExecContext(ctx, `
UPDATE onboarding_requests
SET equipment_notified_at = CASE WHEN equipment_status = 'pending' THEN CURRENT_TIMESTAMP ELSE equipment_notified_at END,
    equipment_deletion_notified_at = CASE WHEN equipment_status = 'deletion_pending' THEN CURRENT_TIMESTAMP ELSE equipment_deletion_notified_at END
WHERE id = ? AND company_id = ?
`, requestID, companyID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) MarkOnboardingInvitationSent(ctx context.Context, companyID, requestID int) error {
	_, err := s.db.ExecContext(ctx, `
UPDATE onboarding_requests SET invitation_sent_at = CURRENT_TIMESTAMP
WHERE id = ? AND company_id = ?
`, requestID, companyID)
	return err
}

func (s *Store) MarkOnboardingReminderSent(ctx context.Context, companyID, requestID int) error {
	_, err := s.db.ExecContext(ctx, `
UPDATE onboarding_requests SET reminder_sent_at = CURRENT_TIMESTAMP
WHERE id = ? AND company_id = ?
`, requestID, companyID)
	return err
}

func (s *Store) OnboardingDueReminderRequests(
	ctx context.Context,
	companyID int,
	targetDate string,
) ([]domain.OnboardingRequest, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id FROM onboarding_requests
WHERE company_id = ? AND start_date = ?
  AND status IN ('awaiting_services', 'waiting_start')
  AND reminder_sent_at IS NULL
ORDER BY id
`, companyID, targetDate)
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
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var result []domain.OnboardingRequest
	for _, id := range ids {
		request, err := s.OnboardingRequest(ctx, companyID, id)
		if err != nil {
			return nil, err
		}
		result = append(result, request)
	}
	return result, nil
}

func randToken() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%x", b)
}

func trimToken(value string) string {
	if len(value) > 16 {
		return value[:16]
	}
	return value
}
