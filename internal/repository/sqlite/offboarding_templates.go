package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"corporate-workspace/internal/domain"
)

func (s *Store) OffboardingTemplates(ctx context.Context, companyID int) ([]domain.OffboardingTemplate, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, company_id, template_name, comment,
		       created_by_user_id, updated_by_user_id, created_at, updated_at
		FROM offboarding_templates
		WHERE company_id = ?
		ORDER BY lower(template_name), id
	`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	templates := make([]domain.OffboardingTemplate, 0)
	byID := make(map[int]int)

	for rows.Next() {
		var template domain.OffboardingTemplate
		var createdAt, updatedAt string

		if err := rows.Scan(
			&template.ID,
			&template.CompanyID,
			&template.TemplateName,
			&template.Comment,
			&template.CreatedByUserID,
			&template.UpdatedByUserID,
			&createdAt,
			&updatedAt,
		); err != nil {
			return nil, err
		}

		template.CreatedAt = parseSQLiteTime(createdAt)
		template.UpdatedAt = parseSQLiteTime(updatedAt)

		byID[template.ID] = len(templates)
		templates = append(templates, template)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(templates) == 0 {
		return templates, nil
	}

	signers, err := s.offboardingTemplateSigners(ctx, companyID)
	if err != nil {
		return nil, err
	}

	for _, signer := range signers {
		index, ok := byID[signer.TemplateID]
		if !ok {
			continue
		}
		templates[index].Signers = append(templates[index].Signers, signer)
	}

	return templates, nil
}

func (s *Store) OffboardingTemplate(ctx context.Context, companyID, templateID int) (domain.OffboardingTemplate, error) {
	var template domain.OffboardingTemplate
	var createdAt, updatedAt string

	err := s.db.QueryRowContext(ctx, `
		SELECT id, company_id, template_name, comment,
		       created_by_user_id, updated_by_user_id, created_at, updated_at
		FROM offboarding_templates
		WHERE id = ? AND company_id = ?
	`, templateID, companyID).Scan(
		&template.ID,
		&template.CompanyID,
		&template.TemplateName,
		&template.Comment,
		&template.CreatedByUserID,
		&template.UpdatedByUserID,
		&createdAt,
		&updatedAt,
	)
	if err != nil {
		return domain.OffboardingTemplate{}, err
	}

	template.CreatedAt = parseSQLiteTime(createdAt)
	template.UpdatedAt = parseSQLiteTime(updatedAt)

	signers, err := s.offboardingTemplateSignersForTemplate(ctx, templateID)
	if err != nil {
		return domain.OffboardingTemplate{}, err
	}
	template.Signers = signers

	return template, nil
}

func (s *Store) CreateOffboardingTemplate(
	ctx context.Context,
	actorUserID, companyID int,
	input domain.OffboardingTemplateInput,
) (domain.OffboardingTemplate, error) {
	templateName := strings.TrimSpace(input.TemplateName)
	if templateName == "" {
		return domain.OffboardingTemplate{}, errors.New("template name is required")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.OffboardingTemplate{}, err
	}
	defer func() { _ = tx.Rollback() }()

	result, err := tx.ExecContext(ctx, `
		INSERT INTO offboarding_templates (
			company_id, template_name, comment,
			created_by_user_id, updated_by_user_id, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`, companyID, templateName, strings.TrimSpace(input.Comment), actorUserID, actorUserID)
	if err != nil {
		return domain.OffboardingTemplate{}, err
	}

	templateID64, err := result.LastInsertId()
	if err != nil {
		return domain.OffboardingTemplate{}, err
	}
	templateID := int(templateID64)

	if err := insertOffboardingTemplateSigners(ctx, tx, companyID, templateID, input.PositionIDs); err != nil {
		return domain.OffboardingTemplate{}, err
	}

	if err := tx.Commit(); err != nil {
		return domain.OffboardingTemplate{}, err
	}

	return s.OffboardingTemplate(ctx, companyID, templateID)
}

func (s *Store) UpdateOffboardingTemplate(
	ctx context.Context,
	actorUserID, companyID, templateID int,
	input domain.OffboardingTemplateUpdate,
) (domain.OffboardingTemplate, error) {
	templateName := strings.TrimSpace(input.TemplateName)
	if templateName == "" {
		return domain.OffboardingTemplate{}, errors.New("template name is required")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.OffboardingTemplate{}, err
	}
	defer func() { _ = tx.Rollback() }()

	result, err := tx.ExecContext(ctx, `
		UPDATE offboarding_templates
		SET template_name = ?, comment = ?, updated_by_user_id = ?,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = ? AND company_id = ?
	`, templateName, strings.TrimSpace(input.Comment), actorUserID, templateID, companyID)
	if err != nil {
		return domain.OffboardingTemplate{}, err
	}

	changed, err := result.RowsAffected()
	if err != nil {
		return domain.OffboardingTemplate{}, err
	}
	if changed == 0 {
		return domain.OffboardingTemplate{}, sql.ErrNoRows
	}

	/*
		if _, err := tx.ExecContext(ctx, `
			DELETE FROM offboarding_template_signers
			WHERE template_id = ?
		`, templateID); err != nil {
			return domain.OffboardingTemplate{}, err
		}

		if err := insertOffboardingTemplateSigners(ctx, tx, companyID, templateID, input.PositionIDs); err != nil {
			return domain.OffboardingTemplate{}, err
		}
	*/

	if err := syncOffboardingTemplateSigners(
		ctx,
		tx,
		companyID,
		templateID,
		input.PositionIDs,
	); err != nil {
		return domain.OffboardingTemplate{}, err
	}

	if err := tx.Commit(); err != nil {
		return domain.OffboardingTemplate{}, err
	}

	return s.OffboardingTemplate(ctx, companyID, templateID)
}

func (s *Store) DeleteOffboardingTemplate(ctx context.Context, companyID, templateID int) error {
	result, err := s.db.ExecContext(ctx, `
		DELETE FROM offboarding_templates
		WHERE id = ? AND company_id = ?
	`, templateID, companyID)
	if err != nil {
		return err
	}

	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed == 0 {
		return sql.ErrNoRows
	}

	return nil
}

func (s *Store) offboardingTemplateSigners(ctx context.Context, companyID int) ([]domain.OffboardingTemplateSigner, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT i.id, i.template_id, i.position_id, i.sort_order
		FROM offboarding_template_signers AS i
		JOIN offboarding_templates AS t ON t.id = i.template_id
		WHERE t.company_id = ?
		ORDER BY i.template_id, i.sort_order, i.id
	`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanOffboardingTemplateSigners(rows)
}

func (s *Store) offboardingTemplateSignersForTemplate(ctx context.Context, templateID int) ([]domain.OffboardingTemplateSigner, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, template_id, position_id, sort_order
		FROM offboarding_template_signers
		WHERE template_id = ?
		ORDER BY sort_order, id
	`, templateID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanOffboardingTemplateSigners(rows)
}

func scanOffboardingTemplateSigners(rows *sql.Rows) ([]domain.OffboardingTemplateSigner, error) {
	signers := make([]domain.OffboardingTemplateSigner, 0)

	for rows.Next() {
		var signer domain.OffboardingTemplateSigner
		if err := rows.Scan(
			&signer.ID,
			&signer.TemplateID,
			&signer.PositionID,
			&signer.SortOrder,
		); err != nil {
			return nil, err
		}
		signers = append(signers, signer)
	}

	return signers, rows.Err()
}

func insertOffboardingTemplateSigners(
	ctx context.Context,
	tx *sql.Tx,
	companyID, templateID int,
	positionIDs []int,
) error {
	seen := make(map[int]bool)

	for order, positionID := range positionIDs {
		if positionID <= 0 {
			return fmt.Errorf("invalid position id")
		}
		if seen[positionID] {
			return fmt.Errorf("position %d is listed more than once", positionID)
		}
		seen[positionID] = true

		var positionCount int
		if err := tx.QueryRowContext(ctx, `
			SELECT COUNT(*)
			FROM positions
			WHERE id = ? AND company_id = ?
		`, positionID, companyID).Scan(&positionCount); err != nil {
			return err
		}
		if positionCount == 0 {
			return fmt.Errorf("position %d does not exist in this company", positionID)
		}

		if _, err := tx.ExecContext(ctx, `
			INSERT INTO offboarding_template_signers (
				template_id, position_id, sort_order
			) VALUES (?, ?, ?)
		`, templateID, positionID, order+1); err != nil {
			return err
		}
	}

	return nil
}

func parseSQLiteTime(value string) time.Time {
	parsed, err := time.Parse("2006-01-02 15:04:05", value)
	if err != nil {
		return time.Time{}
	}
	return parsed
}

func (s *Store) MoveOffboardingTemplateSigner(
	ctx context.Context,
	companyID, templateID, positionID int,
	direction string,
) error {
	if direction != "up" && direction != "down" {
		return errors.New("invalid move direction")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var templateCount int
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM offboarding_templates
		WHERE id = ? AND company_id = ?
	`, templateID, companyID).Scan(&templateCount); err != nil {
		return err
	}
	if templateCount == 0 {
		return sql.ErrNoRows
	}

	var currentOrder int
	err = tx.QueryRowContext(ctx, `
		SELECT sort_order
		FROM offboarding_template_signers
		WHERE template_id = ? AND position_id = ?
	`, templateID, positionID).Scan(&currentOrder)
	if err != nil {
		return err
	}

	var targetOrder int
	if direction == "up" {
		targetOrder = currentOrder - 1
	} else {
		targetOrder = currentOrder + 1
	}

	if targetOrder < 1 {
		return nil
	}

	var targetCount int
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM offboarding_template_signers
		WHERE template_id = ? AND sort_order = ?
	`, templateID, targetOrder).Scan(&targetCount); err != nil {
		return err
	}
	if targetCount == 0 {
		return nil
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE offboarding_template_signers
		SET sort_order = ?
		WHERE template_id = ? AND sort_order = ?
	`, currentOrder, templateID, targetOrder); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE offboarding_template_signers
		SET sort_order = ?
		WHERE template_id = ? AND position_id = ?
	`, targetOrder, templateID, positionID); err != nil {
		return err
	}

	return tx.Commit()
}

func syncOffboardingTemplateSigners(
	ctx context.Context,
	tx *sql.Tx,
	companyID, templateID int,
	selectedPositionIDs []int,
) error {
	rows, err := tx.QueryContext(ctx, `
		SELECT position_id
		FROM offboarding_template_signers
		WHERE template_id = ?
	`, templateID)
	if err != nil {
		return err
	}

	existing := make(map[int]bool)
	for rows.Next() {
		var positionID int
		if err := rows.Scan(&positionID); err != nil {
			rows.Close()
			return err
		}
		existing[positionID] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	selected := make(map[int]bool, len(selectedPositionIDs))
	for _, positionID := range selectedPositionIDs {
		if positionID <= 0 {
			return fmt.Errorf("invalid position id")
		}
		if selected[positionID] {
			return fmt.Errorf("position %d is listed more than once", positionID)
		}
		selected[positionID] = true
	}

	for positionID := range existing {
		if !selected[positionID] {
			if _, err := tx.ExecContext(ctx, `
				DELETE FROM offboarding_template_signers
				WHERE template_id = ? AND position_id = ?
			`, templateID, positionID); err != nil {
				return err
			}
		}
	}

	var maxOrder int
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(MAX(sort_order), 0)
		FROM offboarding_template_signers
		WHERE template_id = ?
	`, templateID).Scan(&maxOrder); err != nil {
		return err
	}

	for _, positionID := range selectedPositionIDs {
		if existing[positionID] {
			continue
		}

		var positionCount int
		if err := tx.QueryRowContext(ctx, `
			SELECT COUNT(*)
			FROM positions
			WHERE id = ? AND company_id = ?
		`, positionID, companyID).Scan(&positionCount); err != nil {
			return err
		}
		if positionCount == 0 {
			return fmt.Errorf("position %d does not exist in this company", positionID)
		}

		maxOrder++

		if _, err := tx.ExecContext(ctx, `
			INSERT INTO offboarding_template_signers (
				template_id, position_id, sort_order
			) VALUES (?, ?, ?)
		`, templateID, positionID, maxOrder); err != nil {
			return err
		}
	}

	return nil
}

func (s *Store) ActiveEmployeesByPosition(
	ctx context.Context,
	companyID, positionID int,
) ([]domain.OffboardingSheetEmployee, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT
			e.id,
			coalesce(
				nullif(trim(u.full_name), ''),
				nullif(trim(
					coalesce(u.last_name, '') || ' ' ||
					coalesce(u.first_name, '') || ' ' ||
					coalesce(u.middle_name, '')
				), ''),
				nullif(trim(e.work_email), ''),
				'Сотрудник'
			) AS full_name,
			coalesce(p.name, '')
		FROM employees AS e
		LEFT JOIN users AS u ON u.id = e.user_id
		LEFT JOIN positions AS p ON p.id = e.position_id
		WHERE e.company_id = ?
			AND e.position_id = ?
			AND e.status = 'active'
		ORDER BY lower(coalesce(
			nullif(trim(u.full_name), ''),
			nullif(trim(
				coalesce(u.last_name, '') || ' ' ||
				coalesce(u.first_name, '') || ' ' ||
				coalesce(u.middle_name, '')
			), ''),
			nullif(trim(e.work_email), ''),
			'Сотрудник'
		))
	`, companyID, positionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	employees := make([]domain.OffboardingSheetEmployee, 0)
	for rows.Next() {
		var employee domain.OffboardingSheetEmployee

		if err := rows.Scan(
			&employee.ID,
			&employee.FullName,
			&employee.Position,
		); err != nil {
			return nil, err
		}

		employees = append(employees, employee)
	}

	return employees, rows.Err()
}

func (s *Store) ActiveServiceAccountsByEmployee(
	ctx context.Context,
	companyID, employeeID int,
) ([]domain.OffboardingSheetServiceOption, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT
			s.id,
			s.name
		FROM service_accounts AS sa
		JOIN services AS s ON s.id = sa.service_id
		WHERE sa.company_id = ?
			AND sa.employee_id = ?
			AND sa.status = 'active'
			AND s.is_active = 1
		ORDER BY lower(s.name)
	`, companyID, employeeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	services := make([]domain.OffboardingSheetServiceOption, 0)
	for rows.Next() {
		var service domain.OffboardingSheetServiceOption
		if err := rows.Scan(
			&service.ServiceID,
			&service.ServiceName,
		); err != nil {
			return nil, err
		}
		services = append(services, service)
	}

	return services, rows.Err()
}

func (s *Store) ServicePrimarySignerPosition(
	ctx context.Context,
	companyID, serviceID int,
) (domain.Position, error) {
	var position domain.Position

	err := s.db.QueryRowContext(ctx, `
		SELECT
			p.id,
			p.name
		FROM service_signers AS ss
		JOIN positions AS p ON p.id = ss.position_id
		WHERE ss.service_id = ?
			AND p.company_id = ?
		ORDER BY ss.priority
		LIMIT 1
	`, serviceID, companyID).Scan(
		&position.ID,
		&position.Name,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return domain.Position{}, nil
	}
	if err != nil {
		return domain.Position{}, err
	}

	return position, nil
}

func (s *Store) ActiveEmployees(
	ctx context.Context,
	companyID int,
) ([]domain.OffboardingSheetEmployee, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT
			e.id,
			coalesce(
				nullif(trim(u.full_name), ''),
				nullif(trim(
					coalesce(u.last_name, '') || ' ' ||
					coalesce(u.first_name, '') || ' ' ||
					coalesce(u.middle_name, '')
				), ''),
				nullif(trim(e.work_email), ''),
				'Сотрудник'
			) AS full_name,
			coalesce(p.name, '')
		FROM employees AS e
		LEFT JOIN users AS u ON u.id = e.user_id
		LEFT JOIN positions AS p ON p.id = e.position_id
		WHERE e.company_id = ?
			AND e.status = 'active'
		ORDER BY lower(coalesce(
			nullif(trim(u.full_name), ''),
			nullif(trim(
				coalesce(u.last_name, '') || ' ' ||
				coalesce(u.first_name, '') || ' ' ||
				coalesce(u.middle_name, '')
			), ''),
			nullif(trim(e.work_email), ''),
			'Сотрудник'
		))
	`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	employees := make([]domain.OffboardingSheetEmployee, 0)
	for rows.Next() {
		var employee domain.OffboardingSheetEmployee

		if err := rows.Scan(
			&employee.ID,
			&employee.FullName,
			&employee.Position,
		); err != nil {
			return nil, err
		}

		employees = append(employees, employee)
	}

	return employees, rows.Err()
}

func (s *Store) EmployeeCard(
	ctx context.Context,
	companyID, employeeID int,
) (domain.EmployeeCard, error) {
	var card domain.EmployeeCard
	var dateHired string
	var showBirthday int

	err := s.db.QueryRowContext(ctx, `
		SELECT
    e.id,
    coalesce(e.user_id, 0),
    e.company_id,
    coalesce(u.last_name, ''),
    coalesce(u.first_name, ''),
    coalesce(u.middle_name, ''),
    coalesce(u.avatar_image, ''),
    coalesce(p.name, ''),
    coalesce(e.work_email, ''),
    coalesce(e.internal_phone, ''),
    coalesce(e.primary_department_id, 0),
    coalesce(d.name, ''),
    e.role,
    e.status,
    e.date_hired,
    coalesce(e.last_work_day, ''),
    coalesce(e.mattermost_username, ''),
    e.show_personal_email,
    e.show_in_directory,
    e.version,
    coalesce(u.id, 0),
    coalesce(u.city, ''),
    coalesce(u.mobile_phone, ''),
    coalesce(u.personal_email, ''),
    coalesce(u.telegram_username, ''),
    coalesce(u.birthday, ''),
    coalesce(u.show_birthday, 0)
FROM employees AS e
LEFT JOIN users AS u ON u.id = e.user_id
LEFT JOIN positions AS p ON p.id = e.position_id
LEFT JOIN departments AS d ON d.id = e.primary_department_id
WHERE e.id = ?
    AND e.company_id = ?
	`, employeeID, companyID).Scan(
		&card.Employee.ID,
		&card.Employee.UserID,
		&card.Employee.CompanyID,
		&card.User.LastName,
		&card.User.FirstName,
		&card.User.MiddleName,
		&card.User.AvatarImage,
		&card.Employee.Position,
		&card.Employee.WorkEmail,
		&card.Employee.InternalPhone,
		&card.Employee.PrimaryDepartmentID,
		&card.Department,
		&card.Employee.Role,
		&card.Employee.Status,
		&dateHired,
		&card.Employee.LastWorkDay,
		&card.Employee.MattermostUsername,
		&card.Employee.ShowPersonalEmail,
		&card.Employee.ShowInDirectory,
		&card.Employee.Version,
		&card.User.ID,
		&card.User.City,
		&card.User.MobilePhone,
		&card.User.PersonalEmail,
		&card.User.TelegramUsername,
		&card.User.Birthday,
		&showBirthday,
	)

	if err != nil {
		return domain.EmployeeCard{}, err
	}

	parsedDateHired, err := time.Parse("2006-01-02", dateHired)
	if err != nil {
		parsedDateHired, err = time.Parse(time.RFC3339, dateHired)
	}
	if err != nil {
		return domain.EmployeeCard{}, err
	}

	card.Employee.DateHired = parsedDateHired
	card.User.ShowBirthday = showBirthday != 0

	return card, nil
}

func (s *Store) UpdateEmployeeLastWorkDay(
	ctx context.Context,
	actorUserID, companyID, employeeID int,
	lastWorkDay string,
) error {
	var value sql.NullString

	if lastWorkDay != "" {
		if _, err := time.Parse("2006-01-02", lastWorkDay); err != nil {
			return errors.New("invalid last work day")
		}

		value = sql.NullString{
			String: lastWorkDay,
			Valid:  true,
		}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	result, err := tx.ExecContext(ctx, `
		UPDATE employees
		SET last_work_day = ?,
			updated_at = CURRENT_TIMESTAMP,
			version = version + 1
		WHERE id = ?
			AND company_id = ?
			AND status = 'active'
	`, value, employeeID, companyID)
	if err != nil {
		return err
	}

	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed != 1 {
		return sql.ErrNoRows
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO audit_logs (
			actor_user_id,
			company_id,
			action,
			entity_type,
			entity_id,
			details
		) VALUES (?, ?, 'employee.last_work_day.updated', 'employee', ?, ?)
	`, actorUserID, companyID, employeeID, lastWorkDay); err != nil {
		return err
	}

	return tx.Commit()
}

func (s *Store) OffboardingSheetEmployee(
	ctx context.Context,
	companyID, employeeID int,
) (domain.OffboardingSheetEmployee, error) {
	var employee domain.OffboardingSheetEmployee

	err := s.db.QueryRowContext(ctx, `
		SELECT
			e.id,
			coalesce(
				nullif(trim(u.full_name), ''),
				nullif(trim(
					coalesce(u.last_name, '') || ' ' ||
					coalesce(u.first_name, '') || ' ' ||
					coalesce(u.middle_name, '')
				), ''),
				nullif(trim(e.work_email), ''),
				'Сотрудник'
			),
			coalesce(p.name, '')
		FROM employees AS e
		LEFT JOIN users AS u ON u.id = e.user_id
		LEFT JOIN positions AS p ON p.id = e.position_id
		WHERE e.id = ?
			AND e.company_id = ?
	`, employeeID, companyID).Scan(
		&employee.ID,
		&employee.FullName,
		&employee.Position,
	)

	if err != nil {
		return domain.OffboardingSheetEmployee{}, err
	}

	return employee, nil
}
