package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"unicode/utf8"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

const maxTagNameLength = 60

func (s *Store) Tags(ctx context.Context, companyID int) ([]domain.Tag, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT
	t.id,
	t.company_id,
	t.name,
	(SELECT count(*) FROM tag_links AS tl
	 WHERE tl.tag_id = t.id AND tl.employee_id IS NOT NULL) AS employees,
	(SELECT count(*) FROM tag_links AS tl
	 WHERE tl.tag_id = t.id AND tl.position_id IS NOT NULL) AS positions
FROM tags AS t
WHERE t.company_id = ?
ORDER BY t.name_key, t.name, t.id
`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tags []domain.Tag

	for rows.Next() {
		var tag domain.Tag

		if err := rows.Scan(
			&tag.ID, &tag.CompanyID, &tag.Name, &tag.Employees, &tag.Positions,
		); err != nil {
			return nil, err
		}

		tags = append(tags, tag)
	}

	return tags, rows.Err()
}

func (s *Store) CreateTag(
	ctx context.Context,
	actorUserID, companyID int,
	name string,
) (int, error) {
	name, key, err := normalizeTagName(name)
	if err != nil {
		return 0, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	taken, err := tagNameTakenTx(ctx, tx, companyID, key, 0)
	if err != nil {
		return 0, err
	}
	if taken {
		return 0, repository.ErrTagNameTaken
	}

	result, err := tx.ExecContext(ctx, `
INSERT INTO tags (company_id, name, name_key) VALUES (?, ?, ?)
`, companyID, name, key)
	if err != nil {
		return 0, err
	}

	id64, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	id := int(id64)

	if err = tagAuditTx(ctx, tx, actorUserID, companyID, "tag.created", id); err != nil {
		return 0, err
	}

	if err = tx.Commit(); err != nil {
		return 0, err
	}

	return id, nil
}

func (s *Store) RenameTag(
	ctx context.Context,
	actorUserID, companyID, tagID int,
	name string,
) error {
	name, key, err := normalizeTagName(name)
	if err != nil {
		return err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var current string

	err = tx.QueryRowContext(ctx, `
SELECT name FROM tags WHERE id = ? AND company_id = ?
`, tagID, companyID).Scan(&current)
	if errors.Is(err, sql.ErrNoRows) {
		return repository.ErrTagNotFound
	}
	if err != nil {
		return err
	}

	if name == current {
		return nil
	}

	taken, err := tagNameTakenTx(ctx, tx, companyID, key, tagID)
	if err != nil {
		return err
	}
	if taken {
		return repository.ErrTagNameTaken
	}

	if _, err = tx.ExecContext(ctx, `
UPDATE tags
SET name = ?, name_key = ?, updated_at = CURRENT_TIMESTAMP
WHERE id = ? AND company_id = ?
`, name, key, tagID, companyID); err != nil {
		return err
	}

	if err = tagAuditTx(ctx, tx, actorUserID, companyID, "tag.renamed", tagID); err != nil {
		return err
	}

	return tx.Commit()
}

func (s *Store) DeleteTag(
	ctx context.Context,
	actorUserID, companyID, tagID int,
) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var exists int

	if err = tx.QueryRowContext(ctx, `
SELECT count(*) FROM tags WHERE id = ? AND company_id = ?
`, tagID, companyID).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return repository.ErrTagNotFound
	}

	if _, err = tx.ExecContext(ctx, `
DELETE FROM tags WHERE id = ? AND company_id = ?
`, tagID, companyID); err != nil {
		return err
	}

	if err = tagAuditTx(ctx, tx, actorUserID, companyID, "tag.deleted", tagID); err != nil {
		return err
	}

	return tx.Commit()
}

func (s *Store) EmployeeTags(
	ctx context.Context,
	companyID, employeeID int,
) ([]domain.Tag, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT t.id, t.company_id, t.name
FROM tag_links AS tl
JOIN tags AS t ON t.id = tl.tag_id
WHERE tl.employee_id = ? AND t.company_id = ?
ORDER BY t.name_key, t.name, t.id
`, employeeID, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tags []domain.Tag

	for rows.Next() {
		var tag domain.Tag

		if err := rows.Scan(&tag.ID, &tag.CompanyID, &tag.Name); err != nil {
			return nil, err
		}

		tags = append(tags, tag)
	}

	return tags, rows.Err()
}

func (s *Store) EmployeeTagsByCompany(
	ctx context.Context,
	companyID int,
) (map[int][]domain.Tag, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT tl.employee_id, t.id, t.company_id, t.name
FROM tag_links AS tl
JOIN tags AS t ON t.id = tl.tag_id
JOIN employees AS e ON e.id = tl.employee_id AND e.company_id = t.company_id
WHERE t.company_id = ? AND tl.employee_id IS NOT NULL
ORDER BY tl.employee_id, t.name_key, t.name, t.id
`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[int][]domain.Tag)

	for rows.Next() {
		var employeeID int
		var tag domain.Tag

		if err := rows.Scan(&employeeID, &tag.ID, &tag.CompanyID, &tag.Name); err != nil {
			return nil, err
		}

		result[employeeID] = append(result[employeeID], tag)
	}

	return result, rows.Err()
}

func (s *Store) SetEmployeeTags(
	ctx context.Context,
	actorUserID, companyID, employeeID int,
	tagIDs []int,
) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var employeeExists int

	if err = tx.QueryRowContext(ctx, `
SELECT count(*) FROM employees WHERE id = ? AND company_id = ?
`, employeeID, companyID).Scan(&employeeExists); err != nil {
		return err
	}
	if employeeExists == 0 {
		return repository.ErrEmployeeNotFound
	}

	companyTags, err := companyTagIDsTx(ctx, tx, companyID)
	if err != nil {
		return err
	}

	unique := make([]int, 0, len(tagIDs))
	seen := make(map[int]bool, len(tagIDs))

	for _, tagID := range tagIDs {
		if tagID <= 0 || !companyTags[tagID] {
			return repository.ErrTagNotFound
		}
		if seen[tagID] {
			continue
		}

		seen[tagID] = true
		unique = append(unique, tagID)
	}

	if _, err = tx.ExecContext(ctx, `
DELETE FROM tag_links WHERE employee_id = ?
`, employeeID); err != nil {
		return err
	}

	for _, tagID := range unique {
		if _, err = tx.ExecContext(ctx, `
INSERT INTO tag_links (tag_id, employee_id) VALUES (?, ?)
`, tagID, employeeID); err != nil {
			return err
		}
	}

	var actor any
	if actorUserID > 0 {
		actor = actorUserID
	}

	if _, err = tx.ExecContext(ctx, `
INSERT INTO audit_logs (
	actor_user_id, company_id, action, entity_type, entity_id, details
)
VALUES (?, ?, 'employee.tags_updated', 'employee', ?, 'employee tags updated')
`, actor, companyID, employeeID); err != nil {
		return err
	}

	return tx.Commit()
}

func normalizeTagName(name string) (string, string, error) {
	name = strings.Join(strings.Fields(name), " ")

	if name == "" || utf8.RuneCountInString(name) > maxTagNameLength {
		return "", "", repository.ErrTagNameInvalid
	}

	return name, strings.ToLower(name), nil
}

func tagNameTakenTx(
	ctx context.Context,
	tx *sql.Tx,
	companyID int,
	key string,
	excludeID int,
) (bool, error) {
	var count int

	if err := tx.QueryRowContext(ctx, `
SELECT count(*) FROM tags WHERE company_id = ? AND name_key = ? AND id <> ?
`, companyID, key, excludeID).Scan(&count); err != nil {
		return false, err
	}

	return count > 0, nil
}

func companyTagIDsTx(
	ctx context.Context,
	tx *sql.Tx,
	companyID int,
) (map[int]bool, error) {
	rows, err := tx.QueryContext(ctx, `
SELECT id FROM tags WHERE company_id = ?
`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ids := make(map[int]bool)

	for rows.Next() {
		var id int

		if err := rows.Scan(&id); err != nil {
			return nil, err
		}

		ids[id] = true
	}

	return ids, rows.Err()
}

func tagAuditTx(
	ctx context.Context,
	tx *sql.Tx,
	actorUserID, companyID int,
	action string,
	tagID int,
) error {
	var actor any
	if actorUserID > 0 {
		actor = actorUserID
	}

	_, err := tx.ExecContext(ctx, `
INSERT INTO audit_logs (
	actor_user_id, company_id, action, entity_type, entity_id, details
)
VALUES (?, ?, ?, 'tag', ?, ?)
`, actor, companyID, action, tagID, action)

	return err
}
