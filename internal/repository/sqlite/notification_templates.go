package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"corporate-workspace/internal/domain"
)

// NotificationTemplates returns the saved notification templates of a company.
func (s *Store) NotificationTemplates(
	ctx context.Context,
	companyID int,
) ([]domain.NotificationTemplate, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT company_id, kind, subject, body
FROM company_notification_templates
WHERE company_id = ?
ORDER BY kind
`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var templates []domain.NotificationTemplate

	for rows.Next() {
		var template domain.NotificationTemplate
		if err := rows.Scan(
			&template.CompanyID, &template.Kind, &template.Subject, &template.Body,
		); err != nil {
			return nil, err
		}

		templates = append(templates, template)
	}

	return templates, rows.Err()
}

// NotificationTemplate returns one saved template and whether it exists.
func (s *Store) NotificationTemplate(
	ctx context.Context,
	companyID int,
	kind string,
) (domain.NotificationTemplate, bool, error) {
	var template domain.NotificationTemplate

	err := s.db.QueryRowContext(ctx, `
SELECT company_id, kind, subject, body
FROM company_notification_templates
WHERE company_id = ? AND kind = ?
`, companyID, kind).Scan(
		&template.CompanyID, &template.Kind, &template.Subject, &template.Body,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.NotificationTemplate{}, false, nil
	}
	if err != nil {
		return domain.NotificationTemplate{}, false, err
	}

	return template, true, nil
}

// SaveNotificationTemplate creates or replaces one notification template.
func (s *Store) SaveNotificationTemplate(
	ctx context.Context,
	actorUserID, companyID int,
	kind, subject, body string,
) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err = tx.ExecContext(ctx, `
INSERT INTO company_notification_templates (
	company_id, kind, subject, body, updated_at
)
VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP)
ON CONFLICT(company_id, kind) DO UPDATE SET
	subject = excluded.subject,
	body = excluded.body,
	updated_at = CURRENT_TIMESTAMP
`, companyID, kind, subject, body); err != nil {
		return err
	}

	var actor any
	if actorUserID > 0 {
		actor = actorUserID
	}

	if _, err = tx.ExecContext(ctx, `
INSERT INTO audit_logs (
	actor_user_id, company_id, action, entity_type, entity_id, details
)
VALUES (?, ?, 'notification_template.updated', 'notification_template', NULL, ?)
`, actor, companyID, kind); err != nil {
		return err
	}

	return tx.Commit()
}
