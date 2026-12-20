package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

// CompanyLinks returns the internal websites of a company in display order.
func (s *Store) CompanyLinks(ctx context.Context, companyID int) ([]domain.CompanyLink, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, company_id, title, url
FROM company_links
WHERE company_id = ?
ORDER BY id
`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var links []domain.CompanyLink

	for rows.Next() {
		var link domain.CompanyLink
		if err := rows.Scan(&link.ID, &link.CompanyID, &link.Title, &link.URL); err != nil {
			return nil, err
		}

		links = append(links, link)
	}

	return links, rows.Err()
}

func (s *Store) CreateCompanyLink(
	ctx context.Context,
	actorUserID, companyID int,
	title, linkURL string,
) (domain.CompanyLink, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.CompanyLink{}, err
	}
	defer func() { _ = tx.Rollback() }()

	result, err := tx.ExecContext(ctx, `
INSERT INTO company_links (company_id, title, url)
VALUES (?, ?, ?)
`, companyID, title, linkURL)
	if err != nil {
		return domain.CompanyLink{}, err
	}

	id64, err := result.LastInsertId()
	if err != nil {
		return domain.CompanyLink{}, err
	}
	id := int(id64)

	if err = companyLinkAuditTx(
		ctx, tx, actorUserID, companyID, "company_link.created", id, title,
	); err != nil {
		return domain.CompanyLink{}, err
	}

	if err = tx.Commit(); err != nil {
		return domain.CompanyLink{}, err
	}

	return domain.CompanyLink{
		ID:        id,
		CompanyID: companyID,
		Title:     title,
		URL:       linkURL,
	}, nil
}

func (s *Store) UpdateCompanyLink(
	ctx context.Context,
	actorUserID, companyID, linkID int,
	title, linkURL string,
) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	result, err := tx.ExecContext(ctx, `
UPDATE company_links
SET title = ?, url = ?, updated_at = CURRENT_TIMESTAMP
WHERE id = ? AND company_id = ?
`, title, linkURL, linkID, companyID)
	if err != nil {
		return err
	}

	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed == 0 {
		return repository.ErrCompanyLinkNotFound
	}

	if err = companyLinkAuditTx(
		ctx, tx, actorUserID, companyID, "company_link.updated", linkID, title,
	); err != nil {
		return err
	}

	return tx.Commit()
}

func (s *Store) DeleteCompanyLink(
	ctx context.Context,
	actorUserID, companyID, linkID int,
) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var title string
	err = tx.QueryRowContext(ctx, `
SELECT title FROM company_links WHERE id = ? AND company_id = ?
`, linkID, companyID).Scan(&title)
	if errors.Is(err, sql.ErrNoRows) {
		return repository.ErrCompanyLinkNotFound
	}
	if err != nil {
		return err
	}

	if _, err = tx.ExecContext(ctx, `
DELETE FROM company_links WHERE id = ? AND company_id = ?
`, linkID, companyID); err != nil {
		return err
	}

	if err = companyLinkAuditTx(
		ctx, tx, actorUserID, companyID, "company_link.deleted", linkID, title,
	); err != nil {
		return err
	}

	return tx.Commit()
}

func companyLinkAuditTx(
	ctx context.Context,
	tx *sql.Tx,
	actorUserID, companyID int,
	action string,
	linkID int,
	title string,
) error {
	var actor any
	if actorUserID > 0 {
		actor = actorUserID
	}

	_, err := tx.ExecContext(ctx, `
INSERT INTO audit_logs (
	actor_user_id, company_id, action, entity_type, entity_id, details
)
VALUES (?, ?, ?, 'company_link', ?, ?)
`, actor, companyID, action, linkID, title)

	return err
}
