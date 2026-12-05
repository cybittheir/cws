package sqlite

import (
	"context"
	"errors"
	"testing"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

func TestLinkAccountLinksExistingUser(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	input := validStoreInput(t, store)

	created, err := store.CreateAccount(ctx, 1, 2, input, "bcrypt-hash")
	if err != nil {
		t.Fatalf("CreateAccount() = %v, want nil", err)
	}

	linkInput := validStoreInput(t, store)
	linkInput.Email = input.Email

	account, err := store.LinkAccount(ctx, 1, 1, linkInput)
	if err != nil {
		t.Fatalf("LinkAccount() = %v, want nil", err)
	}

	if account.UserID != created.UserID {
		t.Errorf("UserID = %d, want %d", account.UserID, created.UserID)
	}
	if account.CompanyID != 1 {
		t.Errorf("CompanyID = %d, want 1", account.CompanyID)
	}
	if account.EmployeeID == 0 {
		t.Error("EmployeeID = 0, want new employee ID")
	}
	if account.Role != domain.RoleEmployee {
		t.Errorf("Role = %q, want %q", account.Role, domain.RoleEmployee)
	}
	if !account.Active {
		t.Error("Active = false, want true")
	}
}

func TestLinkAccountRejectsAlreadyLinkedUser(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	input := validStoreInput(t, store)

	created, err := store.CreateAccount(ctx, 1, 1, input, "bcrypt-hash")
	if err != nil {
		t.Fatalf("CreateAccount() = %v, want nil", err)
	}

	linkInput := validStoreInput(t, store)
	linkInput.Email = input.Email

	_, err = store.LinkAccount(ctx, 1, 1, linkInput)
	if !errors.Is(err, repository.ErrAccountAlreadyLinked) {
		t.Fatalf("LinkAccount() error = %v, want %v", err, repository.ErrAccountAlreadyLinked)
	}

	var membershipCount int
	err = store.db.QueryRow(`
SELECT count(*)
FROM company_memberships
WHERE user_id = ? AND company_id = 1
`, created.UserID).Scan(&membershipCount)
	if err != nil {
		t.Fatalf("query membership count: %v", err)
	}

	if membershipCount != 1 {
		t.Errorf("membership count = %d, want 1", membershipCount)
	}
}

func TestLinkAccountRejectsUnknownUser(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	input := validStoreInput(t, store)
	input.Email = "missing.user@example.com"

	_, err := store.LinkAccount(ctx, 1, 1, input)
	if !errors.Is(err, repository.ErrUserNotFound) {
		t.Fatalf("LinkAccount() error = %v, want %v", err, repository.ErrUserNotFound)
	}
}

func TestLinkAccountCreatesEmployeeWhenMissing(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	input := validStoreInput(t, store)

	created, err := store.CreateAccount(ctx, 1, 2, input, "bcrypt-hash")
	if err != nil {
		t.Fatalf("CreateAccount() = %v, want nil", err)
	}

	var employeeCount int
	err = store.db.QueryRow(`
SELECT count(*)
FROM employees
WHERE user_id = ? AND company_id = 1
`, created.UserID).Scan(&employeeCount)
	if err != nil {
		t.Fatalf("query employee count before link: %v", err)
	}
	if employeeCount != 0 {
		t.Fatalf("employee count before link = %d, want 0", employeeCount)
	}

	linkInput := validStoreInput(t, store)
	linkInput.Email = input.Email

	account, err := store.LinkAccount(ctx, 1, 1, linkInput)
	if err != nil {
		t.Fatalf("LinkAccount() = %v, want nil", err)
	}

	err = store.db.QueryRow(`
SELECT count(*)
FROM employees
WHERE user_id = ? AND company_id = 1
`, created.UserID).Scan(&employeeCount)
	if err != nil {
		t.Fatalf("query employee count after link: %v", err)
	}

	if employeeCount != 1 {
		t.Errorf("employee count after link = %d, want 1", employeeCount)
	}
	if account.EmployeeID == 0 {
		t.Error("EmployeeID = 0, want created employee ID")
	}
}

func TestLinkAccountPreservesPassword(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	input := validStoreInput(t, store)

	created, err := store.CreateAccount(ctx, 1, 2, input, "original-bcrypt-hash")
	if err != nil {
		t.Fatalf("CreateAccount() = %v, want nil", err)
	}

	linkInput := validStoreInput(t, store)
	linkInput.Email = input.Email

	if _, err := store.LinkAccount(ctx, 1, 1, linkInput); err != nil {
		t.Fatalf("LinkAccount() = %v, want nil", err)
	}

	var passwordHash string
	err = store.db.QueryRow(`
SELECT password_hash
FROM users
WHERE id = ?
`, created.UserID).Scan(&passwordHash)
	if err != nil {
		t.Fatalf("query password hash: %v", err)
	}

	if passwordHash != "original-bcrypt-hash" {
		t.Errorf("password hash = %q, want %q", passwordHash, "original-bcrypt-hash")
	}
}
