package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strings"
	"unicode/utf8"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

const maxPositionNameLength = 120

func (s *Store) Positions(ctx context.Context, companyID int) ([]domain.Position, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT
	p.id,
	p.company_id,
	p.name,
	p.rank,
	(SELECT count(*) FROM employees AS e WHERE e.position_id = p.id) AS employees
FROM positions AS p
WHERE p.company_id = ?
`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var positions []domain.Position

	for rows.Next() {
		var p domain.Position

		if err := rows.Scan(&p.ID, &p.CompanyID, &p.Name, &p.Rank, &p.Employees); err != nil {
			return nil, err
		}

		positions = append(positions, p)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	sort.SliceStable(positions, func(i, j int) bool {
		if positions[i].Rank != positions[j].Rank {
			return positions[i].Rank < positions[j].Rank
		}

		return strings.ToLower(positions[i].Name) < strings.ToLower(positions[j].Name)
	})

	return positions, nil
}

func (s *Store) CreatePosition(
	ctx context.Context,
	actorUserID, companyID int,
	name string,
	rank int,
) (int, error) {
	name, err := normalizePositionName(name)
	if err != nil {
		return 0, err
	}
	if !domain.ValidPositionRank(rank) {
		return 0, repository.ErrPositionRankInvalid
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	taken, err := positionNameTakenTx(ctx, tx, companyID, name, 0)
	if err != nil {
		return 0, err
	}
	if taken {
		return 0, repository.ErrPositionNameTaken
	}

	result, err := tx.ExecContext(ctx, `
INSERT INTO positions (company_id, name, rank) VALUES (?, ?, ?)
`, companyID, name, rank)
	if err != nil {
		return 0, err
	}

	id64, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	id := int(id64)

	if err = positionAuditTx(ctx, tx, actorUserID, companyID, "position.created", id); err != nil {
		return 0, err
	}

	if err = tx.Commit(); err != nil {
		return 0, err
	}

	return id, nil
}

func (s *Store) RenamePosition(
	ctx context.Context,
	actorUserID, companyID, positionID int,
	name string,
	rank int,
) error {
	name, err := normalizePositionName(name)
	if err != nil {
		return err
	}
	if !domain.ValidPositionRank(rank) {
		return repository.ErrPositionRankInvalid
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var current string
	var currentRank int

	err = tx.QueryRowContext(ctx, `
SELECT name, rank FROM positions WHERE id = ? AND company_id = ?
`, positionID, companyID).Scan(&current, &currentRank)
	if errors.Is(err, sql.ErrNoRows) {
		return repository.ErrPositionNotFound
	}
	if err != nil {
		return err
	}

	if name == current && rank == currentRank {
		return nil
	}

	taken, err := positionNameTakenTx(ctx, tx, companyID, name, positionID)
	if err != nil {
		return err
	}
	if taken {
		return repository.ErrPositionNameTaken
	}

	if _, err = tx.ExecContext(ctx, `
UPDATE positions SET name = ?, rank = ? WHERE id = ? AND company_id = ?
`, name, rank, positionID, companyID); err != nil {
		return err
	}

	if err = positionAuditTx(ctx, tx, actorUserID, companyID, "position.renamed", positionID); err != nil {
		return err
	}

	return tx.Commit()
}

func (s *Store) DeletePosition(
	ctx context.Context,
	actorUserID, companyID, positionID int,
) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var exists int

	if err = tx.QueryRowContext(ctx, `
SELECT count(*) FROM positions WHERE id = ? AND company_id = ?
`, positionID, companyID).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return repository.ErrPositionNotFound
	}

	var used int

	if err = tx.QueryRowContext(ctx, `
SELECT count(*) FROM employees WHERE position_id = ? AND company_id = ?
`, positionID, companyID).Scan(&used); err != nil {
		return err
	}
	if used > 0 {
		return repository.ErrPositionInUse
	}

	if _, err = tx.ExecContext(ctx, `
DELETE FROM positions WHERE id = ? AND company_id = ?
`, positionID, companyID); err != nil {
		return err
	}

	if err = positionAuditTx(ctx, tx, actorUserID, companyID, "position.deleted", positionID); err != nil {
		return err
	}

	return tx.Commit()
}

func normalizePositionName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")

	if name == "" || utf8.RuneCountInString(name) > maxPositionNameLength {
		return "", repository.ErrPositionNameInvalid
	}

	return name, nil
}

// positionNameTakenTx compares names case-insensitively in Go because
// SQLite lower() and NOCASE only fold ASCII letters.
func positionNameTakenTx(
	ctx context.Context,
	tx *sql.Tx,
	companyID int,
	name string,
	excludeID int,
) (bool, error) {
	rows, err := tx.QueryContext(ctx, `
SELECT name FROM positions WHERE company_id = ? AND id <> ?
`, companyID, excludeID)
	if err != nil {
		return false, err
	}
	defer rows.Close()

	for rows.Next() {
		var existing string

		if err := rows.Scan(&existing); err != nil {
			return false, err
		}

		if strings.EqualFold(existing, name) {
			return true, nil
		}
	}

	return false, rows.Err()
}

func positionAuditTx(
	ctx context.Context,
	tx *sql.Tx,
	actorUserID, companyID int,
	action string,
	positionID int,
) error {
	var actor any
	if actorUserID > 0 {
		actor = actorUserID
	}

	_, err := tx.ExecContext(ctx, `
INSERT INTO audit_logs (
actor_user_id, company_id, action, entity_type, entity_id, details
)
VALUES (?, ?, ?, 'position', ?, ?)
`, actor, companyID, action, positionID, action)

	return err
}
