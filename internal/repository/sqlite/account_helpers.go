package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"corporate-workspace/internal/domain"
)

type accountScanner interface {
	Scan(...any) error
}

func scanAccount(scanner accountScanner) (domain.Account, error) {
	var account domain.Account
	var status string

	if err := scanner.Scan(
		&account.UserID,
		&account.EmployeeID,
		&account.CompanyID,
		&account.Email,
		&account.AvatarImage,
		&account.FirstName,
		&account.LastName,
		&account.MiddleName,
		&account.FullName,
		&account.Position,
		&account.PositionID,
		&account.City,
		&account.WorkEmail,
		&account.InternalPhone,
		&account.MobilePhone,
		&account.PersonalEmail,
		&account.ShowPersonalEmail,
		&account.ShowInDirectory,
		&account.IsSysadmin,
		&account.TelegramUsername,
		&account.MattermostUsername,
		&account.DepartmentID,
		&account.Department,
		&account.Role,
		&status,
	); err != nil {
		return domain.Account{}, err
	}

	account.Active = status == "active"
	return account, nil
}

func validateDepartmentTx(
	ctx context.Context,
	tx *sql.Tx,
	companyID, departmentID int,
) error {
	if departmentID == 0 {
		return nil
	}

	var count int

	if err := tx.QueryRowContext(ctx, `
SELECT count(*)
FROM departments
WHERE id = ? AND company_id = ?
`, departmentID, companyID).Scan(&count); err != nil {
		return err
	}

	if count != 1 {
		return errors.New("department does not belong to company")
	}

	return nil
}

func membershipStatus(active bool) string {
	if active {
		return "active"
	}
	return "inactive"
}

func joinName(lastName, firstName, middleName string) string {
	parts := make([]string, 0, 3)

	for _, value := range []string{lastName, firstName, middleName} {
		if value = strings.TrimSpace(value); value != "" {
			parts = append(parts, value)
		}
	}

	return strings.Join(parts, " ")
}

func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
