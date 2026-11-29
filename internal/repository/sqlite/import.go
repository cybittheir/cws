package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"corporate-workspace/internal/repository"
)

const importLookupChunk = 400

func (s *Store) ImportLookup(
	ctx context.Context,
	companyID int,
	emails []string,
) (repository.ImportLookup, error) {
	lookup := repository.ImportLookup{
		UsersByLogin:         make(map[string]int),
		EmployeesByWorkEmail: make(map[string]repository.ImportEmployeeRef),
	}

	for start := 0; start < len(emails); start += importLookupChunk {
		end := start + importLookupChunk
		if end > len(emails) {
			end = len(emails)
		}

		chunk := emails[start:end]
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(chunk)), ",")

		args := make([]any, 0, len(chunk))
		for _, email := range chunk {
			args = append(args, email)
		}

		if err := s.scanLoginEmails(ctx, placeholders, args, lookup.UsersByLogin); err != nil {
			return lookup, err
		}

		employeeArgs := append([]any{companyID}, args...)

		if err := s.scanWorkEmails(
			ctx, placeholders, employeeArgs, lookup.EmployeesByWorkEmail,
		); err != nil {
			return lookup, err
		}
	}

	return lookup, nil
}

func (s *Store) scanLoginEmails(
	ctx context.Context,
	placeholders string,
	args []any,
	into map[string]int,
) error {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, lower(email) FROM users WHERE lower(email) IN (`+placeholders+`)
`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			id    int
			email string
		)

		if err := rows.Scan(&id, &email); err != nil {
			return err
		}

		into[email] = id
	}

	return rows.Err()
}

func (s *Store) scanWorkEmails(
	ctx context.Context,
	placeholders string,
	args []any,
	into map[string]repository.ImportEmployeeRef,
) error {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, coalesce(user_id, 0), lower(work_email)
FROM employees
WHERE company_id = ? AND lower(work_email) IN (`+placeholders+`)
`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			ref   repository.ImportEmployeeRef
			email string
		)

		if err := rows.Scan(&ref.EmployeeID, &ref.UserID, &email); err != nil {
			return err
		}

		into[email] = ref
	}

	return rows.Err()
}

func (s *Store) SaveImportBatch(
	ctx context.Context,
	id string,
	companyID, actorUserID int,
	payload []byte,
	expiresAt time.Time,
) error {
	if _, err := s.db.ExecContext(ctx, `
DELETE FROM import_batches WHERE expires_at <= CURRENT_TIMESTAMP
`); err != nil {
		return err
	}

	_, err := s.db.ExecContext(ctx, `
INSERT INTO import_batches (id, company_id, created_by, payload, expires_at)
VALUES (?, ?, ?, ?, ?)
`, id, companyID, actorUserID, string(payload), expiresAt.UTC().Format(invitationTimeLayout))

	return err
}

func (s *Store) ImportBatch(
	ctx context.Context,
	id string,
	companyID, actorUserID int,
) ([]byte, error) {
	var payload string

	err := s.db.QueryRowContext(ctx, `
SELECT payload
FROM import_batches
WHERE id = ? AND company_id = ? AND created_by = ? AND expires_at > CURRENT_TIMESTAMP
`, id, companyID, actorUserID).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, repository.ErrImportBatchNotFound
	}
	if err != nil {
		return nil, err
	}

	return []byte(payload), nil
}
