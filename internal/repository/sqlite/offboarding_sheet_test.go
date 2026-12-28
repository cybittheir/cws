package sqlite

import (
	"context"
	"testing"
)

func TestActiveEmployeesByPositionIncludesEmployeesWithoutActiveUser(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	// A director employee without a linked user account (a common case for
	// imported/legacy staff) and an employee whose user account is only invited.
	directorPosition := testPositionID(t, store, 1, "Генеральный директор")
	result, err := store.db.ExecContext(ctx, `
INSERT INTO employees (
	user_id, company_id, position_id, work_email, primary_department_id,
	role, status, date_hired, version
) VALUES (NULL, 1, ?, 'director@alpha.example', 4, 'employee', 'active', '2024-01-01', 1)
`, directorPosition)
	if err != nil {
		t.Fatal(err)
	}
	directorID, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}

	economistPosition := testPositionID(t, store, 1, "Ст. экономист")
	result, err = store.db.ExecContext(ctx, `
INSERT INTO users (
	email, password_hash, full_name, theme, status,
	first_name, last_name, middle_name
) VALUES (
	'economist@alpha.example', '', 'Иванова Мария', '', 'invited',
	'Мария', 'Иванова', ''
)
`)
	if err != nil {
		t.Fatalf("insert invited user = %v", err)
	}
	economistUserID, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	result, err = store.db.ExecContext(ctx, `
INSERT INTO employees (
	user_id, company_id, position_id, work_email, primary_department_id,
	role, status, date_hired, version
) VALUES (?, 1, ?, 'economist@alpha.example', 4, 'employee', 'active', '2024-01-01', 1)
`, economistUserID, economistPosition)
	if err != nil {
		t.Fatal(err)
	}
	economistID, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}

	directors, err := store.ActiveEmployeesByPosition(ctx, 1, directorPosition)
	if err != nil {
		t.Fatalf("ActiveEmployeesByPosition(director) = %v", err)
	}
	if len(directors) != 1 || directors[0].ID != int(directorID) ||
		directors[0].FullName != "director@alpha.example" ||
		directors[0].Position != "Генеральный директор" {
		t.Fatalf("director signer options = %+v", directors)
	}

	economists, err := store.ActiveEmployeesByPosition(ctx, 1, economistPosition)
	if err != nil {
		t.Fatalf("ActiveEmployeesByPosition(economist) = %v", err)
	}
	if len(economists) != 1 || economists[0].ID != int(economistID) ||
		economists[0].FullName != "Иванова Мария" ||
		economists[0].Position != "Ст. экономист" {
		t.Fatalf("economist signer options = %+v", economists)
	}

	// The same employee must resolve when the signer is selected on the sheet.
	selected, err := store.OffboardingSheetEmployee(ctx, 1, int(directorID))
	if err != nil {
		t.Fatalf("OffboardingSheetEmployee(director) = %v", err)
	}
	if selected.FullName != "director@alpha.example" || selected.Position != "Генеральный директор" {
		t.Fatalf("selected director = %+v", selected)
	}

	all, err := store.ActiveEmployees(ctx, 1)
	if err != nil {
		t.Fatalf("ActiveEmployees() = %v", err)
	}
	found := false
	for _, employee := range all {
		if employee.ID == int(directorID) {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("ActiveEmployees() does not include employee without user account: %+v", all)
	}
}
