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
		SELECT id, company_id, name, created_by_user_id, updated_by_user_id, created_at, updated_at
		FROM offboarding_templates
		WHERE company_id = ?
		ORDER BY lower(name), id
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
			&template.Name,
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

	items, err := s.offboardingTemplateItems(ctx, companyID)
	if err != nil {
		return nil, err
	}

	for _, item := range items {
		index, ok := byID[item.TemplateID]
		if !ok {
			continue
		}
		templates[index].Items = append(templates[index].Items, item)
	}

	return templates, nil
}

func (s *Store) OffboardingTemplate(ctx context.Context, companyID, templateID int) (domain.OffboardingTemplate, error) {
	var template domain.OffboardingTemplate
	var createdAt, updatedAt string

	err := s.db.QueryRowContext(ctx, `
		SELECT id, company_id, name, created_by_user_id, updated_by_user_id, created_at, updated_at
		FROM offboarding_templates
		WHERE id = ? AND company_id = ?
	`, templateID, companyID).Scan(
		&template.ID,
		&template.CompanyID,
		&template.Name,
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

	items, err := s.offboardingTemplateItemsForTemplate(ctx, templateID)
	if err != nil {
		return domain.OffboardingTemplate{}, err
	}
	template.Items = items

	return template, nil
}

func (s *Store) CreateOffboardingTemplate(
	ctx context.Context,
	actorUserID, companyID int,
	input domain.OffboardingTemplateInput,
) (domain.OffboardingTemplate, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return domain.OffboardingTemplate{}, errors.New("template name is required")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.OffboardingTemplate{}, err
	}
	defer func() { _ = tx.Rollback() }()

	result, err := tx.ExecContext(ctx, `
		INSERT INTO offboarding_templates (
			company_id, name, created_by_user_id, updated_by_user_id, created_at, updated_at
		) VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`, companyID, name, actorUserID, actorUserID)
	if err != nil {
		return domain.OffboardingTemplate{}, err
	}

	templateID64, err := result.LastInsertId()
	if err != nil {
		return domain.OffboardingTemplate{}, err
	}
	templateID := int(templateID64)

	if err := insertOffboardingTemplateItems(ctx, tx, companyID, templateID, input.PositionIDs); err != nil {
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
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return domain.OffboardingTemplate{}, errors.New("template name is required")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.OffboardingTemplate{}, err
	}
	defer func() { _ = tx.Rollback() }()

	result, err := tx.ExecContext(ctx, `
		UPDATE offboarding_templates
		SET name = ?, updated_by_user_id = ?, updated_at = CURRENT_TIMESTAMP
		WHERE id = ? AND company_id = ?
	`, name, actorUserID, templateID, companyID)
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

	if _, err := tx.ExecContext(ctx, `
		DELETE FROM offboarding_template_items
		WHERE template_id = ?
	`, templateID); err != nil {
		return domain.OffboardingTemplate{}, err
	}

	if err := insertOffboardingTemplateItems(ctx, tx, companyID, templateID, input.PositionIDs); err != nil {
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

func (s *Store) offboardingTemplateItems(ctx context.Context, companyID int) ([]domain.OffboardingTemplateItem, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT i.id, i.template_id, i.position_id, i.position_name, i.sort_order
		FROM offboarding_template_items AS i
		JOIN offboarding_templates AS t ON t.id = i.template_id
		WHERE t.company_id = ?
		ORDER BY i.template_id, i.sort_order, i.id
	`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanOffboardingTemplateItems(rows)
}

func (s *Store) offboardingTemplateItemsForTemplate(ctx context.Context, templateID int) ([]domain.OffboardingTemplateItem, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, template_id, position_id, position_name, sort_order
		FROM offboarding_template_items
		WHERE template_id = ?
		ORDER BY sort_order, id
	`, templateID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanOffboardingTemplateItems(rows)
}

func scanOffboardingTemplateItems(rows *sql.Rows) ([]domain.OffboardingTemplateItem, error) {
	items := make([]domain.OffboardingTemplateItem, 0)

	for rows.Next() {
		var item domain.OffboardingTemplateItem
		if err := rows.Scan(
			&item.ID,
			&item.TemplateID,
			&item.PositionID,
			&item.PositionName,
			&item.SortOrder,
		); err != nil {
			return nil, err
		}
		items = append(items, item)
	}

	return items, rows.Err()
}

func insertOffboardingTemplateItems(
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

		var positionName string
		if err := tx.QueryRowContext(ctx, `
        SELECT name
        FROM positions
        WHERE id = ? AND company_id = ?
`, positionID, companyID).Scan(&positionName); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("position %d does not exist", positionID)
			}
			return err
		}

		var employeeCount int
		if err := tx.QueryRowContext(ctx, `
                        SELECT COUNT(*)
                        FROM employees
                        WHERE company_id = ?
                          AND status = 'active'
                          AND position_id = ?
                `, companyID, positionID).Scan(&employeeCount); err != nil {
			return err
		}
		if employeeCount == 0 {
			return fmt.Errorf(
				"no active employee holds position %q in this company",
				positionName,
			)
		}

		if _, err := tx.ExecContext(ctx, `
			INSERT INTO offboarding_template_items (
				template_id, position_id, position_name, sort_order
			) VALUES (?, ?, ?, ?)
		`, templateID, positionID, positionName, order+1); err != nil {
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
