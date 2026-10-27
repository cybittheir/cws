package sqlite

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"corporate-workspace/internal/domain"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()

	store, err := Open(filepath.Join(t.TempDir(), "test.db"), true)
	if err != nil {
		t.Fatalf("Open() = %v, want nil", err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Errorf("Close() = %v, want nil", err)
		}
	})

	return store
}

func validStoreInput() domain.AccountInput {
	return domain.AccountInput{
		Email:             "new.user@example.com",
		FirstName:         "Иван",
		LastName:          "Петров",
		MiddleName:        "Алексеевич",
		Position:          "Разработчик",
		City:              "Владивосток",
		WorkEmail:         "i.petrov@example.com",
		InternalPhone:     "101",
		MobilePhone:       "+7 900 000-00-10",
		PersonalEmail:     "ivan.personal@example.com",
		ShowPersonalEmail: true,
		TelegramURL:       "https://t.me/ivanpetrov",
		MattermostURL:     "https://mattermost.example.com/@ivanpetrov",
		DepartmentID:      0,
		Role:              domain.RoleEmployee,
		Active:            true,
	}
}

func TestOpenAppliesMigrations(t *testing.T) {
	store := openTestStore(t)

	var tableCount int
	err := store.db.QueryRow(`
SELECT count(*)
FROM sqlite_master
WHERE type = 'table'
AND name IN ('companies', 'users', 'company_memberships', 'employees', 'sessions')
`).Scan(&tableCount)
	if err != nil {
		t.Fatalf("query sqlite_master: %v", err)
	}
	if tableCount != 5 {
		t.Fatalf("table count = %d, want 5", tableCount)
	}
}

func TestCreateAccountCreatesRelatedRecords(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	input := validStoreInput()

	account, err := store.CreateAccount(ctx, 1, 1, input, "bcrypt-hash")
	if err != nil {
		t.Fatalf("CreateAccount() = %v, want nil", err)
	}

	if account.UserID == 0 {
		t.Error("created account has no user ID")
	}
	if account.EmployeeID == 0 {
		t.Error("created account has no employee ID")
	}
	if account.CompanyID != 1 {
		t.Errorf("CompanyID = %d, want 1", account.CompanyID)
	}
	if account.Email != input.Email {
		t.Errorf("Email = %q, want %q", account.Email, input.Email)
	}
	if account.Role != domain.RoleEmployee {
		t.Errorf("Role = %q, want %q", account.Role, domain.RoleEmployee)
	}
	if !account.Active {
		t.Error("created account is not active")
	}
	if account.InternalPhone != input.InternalPhone {
		t.Errorf("InternalPhone = %q, want %q", account.InternalPhone, input.InternalPhone)
	}
	if account.MobilePhone != input.MobilePhone {
		t.Errorf("MobilePhone = %q, want %q", account.MobilePhone, input.MobilePhone)
	}
	if account.PersonalEmail != input.PersonalEmail {
		t.Errorf("PersonalEmail = %q, want %q", account.PersonalEmail, input.PersonalEmail)
	}
	if !account.ShowPersonalEmail {
		t.Error("ShowPersonalEmail = false, want true")
	}
	if account.TelegramURL != input.TelegramURL {
		t.Errorf("TelegramURL = %q, want %q", account.TelegramURL, input.TelegramURL)
	}
	if account.MattermostURL != input.MattermostURL {
		t.Errorf("MattermostURL = %q, want %q", account.MattermostURL, input.MattermostURL)
	}
}

func TestCreateAccountRejectsDuplicateLoginEmail(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	input := validStoreInput()

	if _, err := store.CreateAccount(ctx, 1, 1, input, "bcrypt-hash"); err != nil {
		t.Fatalf("first CreateAccount() = %v, want nil", err)
	}

	duplicate := validStoreInput()
	duplicate.Email = input.Email
	duplicate.WorkEmail = "another.work@example.com"

	_, err := store.CreateAccount(ctx, 1, 1, duplicate, "bcrypt-hash")
	if err == nil {
		t.Fatal("second CreateAccount() = nil, want duplicate email error")
	}
	if !strings.Contains(err.Error(), "UNIQUE constraint failed: users.email") {
		t.Fatalf("error = %v, want users.email unique constraint", err)
	}
}

func TestCreateAccountRejectsDuplicateWorkEmail(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	input := validStoreInput()

	if _, err := store.CreateAccount(ctx, 1, 1, input, "bcrypt-hash"); err != nil {
		t.Fatalf("first CreateAccount() = %v, want nil", err)
	}

	duplicate := validStoreInput()
	duplicate.Email = "another.user@example.com"
	duplicate.WorkEmail = input.WorkEmail

	_, err := store.CreateAccount(ctx, 1, 1, duplicate, "bcrypt-hash")
	if err == nil {
		t.Fatal("second CreateAccount() = nil, want duplicate work email error")
	}
	if !strings.Contains(err.Error(), "UNIQUE constraint failed: employees.company_id, employees.work_email") {
		t.Fatalf("error = %v, want employees work email unique constraint", err)
	}
}
