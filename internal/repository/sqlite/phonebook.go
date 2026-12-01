package sqlite

import (
	"context"
	"database/sql"
	"errors"
)

func (s *Store) PhonebookToken(ctx context.Context, companyID int) (string, error) {
	var token string

	err := s.db.QueryRowContext(ctx,
		`SELECT token FROM company_phonebook WHERE company_id = ?`, companyID,
	).Scan(&token)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}

	return token, err
}

func (s *Store) SetPhonebookToken(ctx context.Context, companyID int, token string) error {
	if token == "" {
		_, err := s.db.ExecContext(ctx,
			`DELETE FROM company_phonebook WHERE company_id = ?`, companyID)

		return err
	}

	_, err := s.db.ExecContext(ctx, `
INSERT INTO company_phonebook (company_id, token) VALUES (?, ?)
ON CONFLICT(company_id) DO UPDATE
SET token = excluded.token, updated_at = CURRENT_TIMESTAMP
`, companyID, token)

	return err
}
