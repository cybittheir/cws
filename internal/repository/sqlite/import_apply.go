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

func (s *Store) ApplyImport(
	ctx context.Context,
	actorUserID, companyID int,
	batchID string,
	ops []repository.ImportOp,
) ([]repository.ImportApplied, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	// Claiming the batch inside the transaction makes a double submit impossible,
	// and a rollback gives the batch back.
	result, err := tx.ExecContext(ctx, `
DELETE FROM import_batches
WHERE id = ? AND company_id = ? AND created_by = ? AND expires_at > CURRENT_TIMESTAMP
`, batchID, companyID, actorUserID)
	if err != nil {
		return nil, err
	}

	claimed, err := result.RowsAffected()
	if err != nil {
		return nil, err
	}
	if claimed != 1 {
		return nil, repository.ErrImportBatchNotFound
	}

	applied := make([]repository.ImportApplied, 0, len(ops))

	var created, updated, linked int

	for _, op := range ops {
		var (
			userID int
			opErr  error
		)

		switch op.Kind {
		case repository.ImportOpCreate:
			userID, opErr = createImportedTx(ctx, tx, actorUserID, companyID, op)
			created++
		case repository.ImportOpUpdate:
			userID, opErr = updateImportedTx(ctx, tx, actorUserID, companyID, op)
			updated++
		case repository.ImportOpLink:
			userID, opErr = linkImportedTx(ctx, tx, actorUserID, companyID, op)
			linked++
		default:
			opErr = fmt.Errorf("unknown import operation %q", op.Kind)
		}

		if opErr != nil {
			return nil, &repository.ImportApplyError{Line: op.Line, Err: opErr}
		}

		applied = append(applied, repository.ImportApplied{
			Line:   op.Line,
			Kind:   op.Kind,
			UserID: userID,
		})
	}

	if _, err = tx.ExecContext(ctx, `
INSERT INTO audit_logs (
	actor_user_id, company_id, action, entity_type, entity_id, details
)
VALUES (?, ?, 'accounts.imported', 'company', ?, ?)
`, importActor(actorUserID), companyID, companyID,
		fmt.Sprintf("created=%d updated=%d linked=%d", created, updated, linked),
	); err != nil {
		return nil, err
	}

	if err = tx.Commit(); err != nil {
		return nil, err
	}

	return applied, nil
}

func importActor(actorUserID int) any {
	if actorUserID > 0 {
		return actorUserID
	}

	return nil
}

func createImportedTx(
	ctx context.Context,
	tx *sql.Tx,
	actorUserID, companyID int,
	op repository.ImportOp,
) (int, error) {
	workEmail := strings.ToLower(strings.TrimSpace(op.WorkEmail))

	return insertInvitedAccountTx(ctx, tx, actorUserID, companyID, domain.AccountInput{
		Email:           workEmail,
		WorkEmail:       workEmail,
		FirstName:       op.FirstName,
		LastName:        op.LastName,
		MiddleName:      op.MiddleName,
		Position:        op.Position,
		City:            op.City,
		InternalPhone:   op.InternalPhone,
		MobilePhone:     op.MobilePhone,
		DepartmentID:    op.DepartmentID,
		ShowInDirectory: true,
	}, op.TokenHash, op.ExpiresAt)
}

func preferNonEmpty(value, current string) string {
	if value != "" {
		return value
	}

	return current
}

func updateImportedTx(
	ctx context.Context,
	tx *sql.Tx,
	actorUserID, companyID int,
	op repository.ImportOp,
) (int, error) {
	if op.SetDepartment {
		if err := validateDepartmentTx(ctx, tx, companyID, op.DepartmentID); err != nil {
			return 0, err
		}
	}

	var first, last, middle, city, mobile string

	err := tx.QueryRowContext(ctx, `
SELECT
	coalesce(first_name, ''),
	coalesce(last_name, ''),
	coalesce(middle_name, ''),
	coalesce(city, ''),
	coalesce(mobile_phone, '')
FROM users
WHERE id = ?
`, op.UserID).Scan(&first, &last, &middle, &city, &mobile)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, repository.ErrUserNotFound
	}
	if err != nil {
		return 0, err
	}

	first = preferNonEmpty(op.FirstName, first)
	last = preferNonEmpty(op.LastName, last)
	middle = preferNonEmpty(op.MiddleName, middle)
	city = preferNonEmpty(op.City, city)
	mobile = preferNonEmpty(op.MobilePhone, mobile)

	if _, err = tx.ExecContext(ctx, `
UPDATE users
SET first_name = ?, last_name = ?, middle_name = ?, full_name = ?, city = ?, mobile_phone = ?
WHERE id = ?
`, first, last, middle, joinName(last, first, middle), city, mobile, op.UserID); err != nil {
		return 0, err
	}

	result, err := tx.ExecContext(ctx, `
UPDATE employees
SET
	position = coalesce(NULLIF(?, ''), position),
	work_email = coalesce(NULLIF(?, ''), work_email),
	internal_phone = coalesce(NULLIF(?, ''), internal_phone),
	primary_department_id = CASE WHEN ? THEN NULLIF(?, 0) ELSE primary_department_id END,
	updated_at = CURRENT_TIMESTAMP,
	version = version + 1
WHERE company_id = ? AND user_id = ?
`,
		op.Position,
		strings.ToLower(strings.TrimSpace(op.WorkEmail)),
		op.InternalPhone,
		op.SetDepartment,
		op.DepartmentID,
		companyID,
		op.UserID,
	)
	if err != nil {
		return 0, err
	}

	changed, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if changed != 1 {
		return 0, errors.New("employee card not found")
	}

	if _, err = tx.ExecContext(ctx, `
INSERT INTO audit_logs (
	actor_user_id, company_id, action, entity_type, entity_id, details
)
VALUES (?, ?, 'account.imported_updated', 'user', ?, 'updated by import')
`, importActor(actorUserID), companyID, op.UserID); err != nil {
		return 0, err
	}

	return op.UserID, nil
}

func linkImportedTx(
	ctx context.Context,
	tx *sql.Tx,
	actorUserID, companyID int,
	op repository.ImportOp,
) (int, error) {
	if err := validateDepartmentTx(ctx, tx, companyID, op.DepartmentID); err != nil {
		return 0, err
	}

	var users, memberships, employees int

	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM users WHERE id = ?`, op.UserID).Scan(&users); err != nil {
		return 0, err
	}
	if users == 0 {
		return 0, repository.ErrUserNotFound
	}

	if err := tx.QueryRowContext(ctx, `
SELECT count(*) FROM company_memberships WHERE user_id = ? AND company_id = ?
`, op.UserID, companyID).Scan(&memberships); err != nil {
		return 0, err
	}

	if err := tx.QueryRowContext(ctx, `
SELECT count(*) FROM employees WHERE user_id = ? AND company_id = ?
`, op.UserID, companyID).Scan(&employees); err != nil {
		return 0, err
	}

	if memberships > 0 && employees > 0 {
		return 0, repository.ErrAccountAlreadyLinked
	}

	if memberships == 0 {
		if _, err := tx.ExecContext(ctx, `
INSERT INTO company_memberships (user_id, company_id, role, status)
VALUES (?, ?, 'employee', 'active')
`, op.UserID, companyID); err != nil {
			return 0, err
		}
	}

	if employees == 0 {
		if _, err := tx.ExecContext(ctx, `
INSERT INTO employees (
	user_id, company_id, position, work_email, internal_phone,
	mattermost_username, show_personal_email, show_in_directory,
	primary_department_id, role, status, date_hired, version
)
VALUES (?, ?, ?, ?, ?, '', 0, 1, NULLIF(?, 0), 'employee', 'active', date('now'), 1)
`,
			op.UserID,
			companyID,
			op.Position,
			strings.ToLower(strings.TrimSpace(op.WorkEmail)),
			op.InternalPhone,
			op.DepartmentID,
		); err != nil {
			return 0, err
		}
	}

	if _, err := tx.ExecContext(ctx, `
INSERT INTO audit_logs (
	actor_user_id, company_id, action, entity_type, entity_id, details
)
VALUES (?, ?, 'account.imported_linked', 'user', ?, 'linked by import')
`, importActor(actorUserID), companyID, op.UserID); err != nil {
		return 0, err
	}

	return op.UserID, nil
}
