package sqlite

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

func validStoreInput(t *testing.T, store *Store) domain.AccountInput {
	t.Helper()

	positionID := testPositionID(t, store, 1, "Разработчик")

	return domain.AccountInput{
		Email:              "new.user@example.com",
		FirstName:          "Иван",
		LastName:           "Петров",
		MiddleName:         "Алексеевич",
		PositionID:         positionID,
		City:               "Владивосток",
		WorkEmail:          "i.petrov@example.com",
		InternalPhone:      "101",
		MobilePhone:        "+7 900 000-00-10",
		PersonalEmail:      "ivan.personal@example.com",
		ShowPersonalEmail:  true,
		TelegramUsername:   "ivanpetrov",
		MattermostUsername: "ivanpetrov",
		DepartmentID:       0,
		Role:               domain.RoleEmployee,
		Active:             true,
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

	input := validStoreInput(t, store)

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
	if account.TelegramUsername != input.TelegramUsername {
		t.Errorf(
			"TelegramUsername = %q, want %q",
			account.TelegramUsername,
			input.TelegramUsername,
		)
	}
	if account.MattermostUsername != input.MattermostUsername {
		t.Errorf(
			"MattermostUsername = %q, want %q",
			account.MattermostUsername,
			input.MattermostUsername,
		)
	}
}

func TestCreateAccountRejectsDuplicateLoginEmail(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	input := validStoreInput(t, store)

	if _, err := store.CreateAccount(ctx, 1, 1, input, "bcrypt-hash"); err != nil {
		t.Fatalf("first CreateAccount() = %v, want nil", err)
	}

	duplicate := validStoreInput(t, store)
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

	input := validStoreInput(t, store)

	if _, err := store.CreateAccount(ctx, 1, 1, input, "bcrypt-hash"); err != nil {
		t.Fatalf("first CreateAccount() = %v, want nil", err)
	}

	duplicate := validStoreInput(t, store)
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

func createSession(t *testing.T, store *Store, userID, companyID int, token, csrfToken string) {
	t.Helper()

	err := store.CreateSession(context.Background(), userID, companyID, token, csrfToken, time.Hour)
	if err != nil {
		t.Fatalf("CreateSession() = %v, want nil", err)
	}
}

func countSessions(t *testing.T, store *Store, userID int) int {
	t.Helper()

	var count int
	err := store.db.QueryRow(
		"SELECT count(*) FROM sessions WHERE user_id = ?",
		userID,
	).Scan(&count)
	if err != nil {
		t.Fatalf("count sessions: %v", err)
	}

	return count
}

func TestUpdateAccountChangesMembershipAndEmployee(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	created, err := store.CreateAccount(ctx, 1, 1, validStoreInput(t, store), "bcrypt-hash")
	if err != nil {
		t.Fatalf("CreateAccount() = %v, want nil", err)
	}

	input := validStoreInput(t, store)
	input.FirstName = "Обновлённый"
	input.PositionID = testPositionID(t, store, 1, "Senior Go-разработчик")
	input.Role = domain.RoleDepartmentManager
	input.Active = false

	updated, err := store.UpdateAccount(ctx, 1, 1, created.UserID, input)
	if err != nil {
		t.Fatalf("UpdateAccount() = %v, want nil", err)
	}

	if updated.UserID != created.UserID {
		t.Errorf("UserID = %d, want %d", updated.UserID, created.UserID)
	}
	if updated.FirstName != input.FirstName {
		t.Errorf("FirstName = %q, want %q", updated.FirstName, input.FirstName)
	}
	if updated.PositionID != input.PositionID {
		t.Errorf("PositionID = %d, want %d", updated.PositionID, input.PositionID)
	}
	if updated.Role != domain.RoleDepartmentManager {
		t.Errorf("Role = %q, want %q", updated.Role, domain.RoleDepartmentManager)
	}
	if updated.Active {
		t.Error("Active = true, want false")
	}

	var version int
	err = store.db.QueryRow(
		"SELECT version FROM employees WHERE id = ?",
		created.EmployeeID,
	).Scan(&version)
	if err != nil {
		t.Fatalf("query employee version: %v", err)
	}
	if version != 2 {
		t.Errorf("employee version = %d, want 2", version)
	}
}

func TestUpdateAccountPreservesProfileOnlyFields(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	created, err := store.CreateAccount(ctx, 1, 1, validStoreInput(t, store), "bcrypt-hash")
	if err != nil {
		t.Fatalf("CreateAccount() = %v, want nil", err)
	}

	input := validStoreInput(t, store)
	input.Email = "renamed.user@example.com"
	input.WorkEmail = "renamed.work@example.com"
	input.MobilePhone = "must-not-overwrite"
	input.PersonalEmail = "must-not-overwrite@example.com"
	input.TelegramUsername = "must-not-overwrite"
	input.MattermostUsername = "newmattermost"
	input.ShowPersonalEmail = false

	updated, err := store.UpdateAccount(ctx, 1, 1, created.UserID, input)
	if err != nil {
		t.Fatalf("UpdateAccount() = %v, want nil", err)
	}

	if updated.Email != input.Email {
		t.Errorf("Email = %q, want %q", updated.Email, input.Email)
	}
	if updated.FullName != "Петров Иван Алексеевич" {
		t.Errorf("FullName = %q, want synced full name", updated.FullName)
	}
	if updated.MobilePhone != "+7 900 000-00-10" {
		t.Errorf("MobilePhone = %q, want preserved profile value", updated.MobilePhone)
	}
	if updated.PersonalEmail != "ivan.personal@example.com" {
		t.Errorf("PersonalEmail = %q, want preserved profile value", updated.PersonalEmail)
	}
	if updated.TelegramUsername != "ivanpetrov" {
		t.Errorf("TelegramUsername = %q, want preserved profile value", updated.TelegramUsername)
	}
	if !updated.ShowPersonalEmail {
		t.Error("ShowPersonalEmail = false, want preserved true")
	}
	if updated.MattermostUsername != "newmattermost" {
		t.Errorf("MattermostUsername = %q, want %q", updated.MattermostUsername, "newmattermost")
	}
}

func TestResetAccountPasswordRevokesSessions(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	created, err := store.CreateAccount(ctx, 1, 1, validStoreInput(t, store), "old-bcrypt-hash")
	if err != nil {
		t.Fatalf("CreateAccount() = %v, want nil", err)
	}

	createSession(t, store, created.UserID, 1, "session-one", "csrf-one")
	createSession(t, store, created.UserID, 1, "session-two", "csrf-two")

	if count := countSessions(t, store, created.UserID); count != 2 {
		t.Fatalf("session count before reset = %d, want 2", count)
	}

	err = store.ResetAccountPassword(ctx, 1, 1, created.UserID, "new-bcrypt-hash")
	if err != nil {
		t.Fatalf("ResetAccountPassword() = %v, want nil", err)
	}

	if count := countSessions(t, store, created.UserID); count != 0 {
		t.Errorf("session count after reset = %d, want 0", count)
	}

	var passwordHash string
	err = store.db.QueryRow(
		"SELECT password_hash FROM users WHERE id = ?",
		created.UserID,
	).Scan(&passwordHash)
	if err != nil {
		t.Fatalf("query password hash: %v", err)
	}
	if passwordHash != "new-bcrypt-hash" {
		t.Errorf("password hash = %q, want %q", passwordHash, "new-bcrypt-hash")
	}
}

func TestDeactivateAccountScopesToCompany(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	created, err := store.CreateAccount(ctx, 1, 1, validStoreInput(t, store), "bcrypt-hash")
	if err != nil {
		t.Fatalf("CreateAccount() = %v, want nil", err)
	}

	_, err = store.db.Exec(`
INSERT INTO company_memberships (user_id, company_id, role, status)
VALUES (?, 2, 'employee', 'active')
`, created.UserID)
	if err != nil {
		t.Fatalf("insert second membership: %v", err)
	}

	createSession(t, store, created.UserID, 1, "alpha-session", "alpha-csrf")
	createSession(t, store, created.UserID, 2, "beta-session", "beta-csrf")

	err = store.DeactivateAccount(ctx, 1, 1, created.UserID)
	if err != nil {
		t.Fatalf("DeactivateAccount() = %v, want nil", err)
	}

	var membershipCount int
	err = store.db.QueryRow(`
SELECT count(*)
FROM company_memberships
WHERE user_id = ? AND company_id = 1 AND status = 'active'
`, created.UserID).Scan(&membershipCount)
	if err != nil {
		t.Fatalf("query alpha membership: %v", err)
	}
	if membershipCount != 0 {
		t.Errorf("active memberships in company 1 = %d, want 0", membershipCount)
	}

	err = store.db.QueryRow(`
SELECT count(*)
FROM company_memberships
WHERE user_id = ? AND company_id = 2 AND status = 'active'
`, created.UserID).Scan(&membershipCount)
	if err != nil {
		t.Fatalf("query beta membership: %v", err)
	}
	if membershipCount != 1 {
		t.Errorf("active memberships in company 2 = %d, want 1", membershipCount)
	}

	var alphaSessions, betaSessions int
	if err = store.db.QueryRow(
		"SELECT count(*) FROM sessions WHERE user_id = ? AND active_company_id = 1",
		created.UserID,
	).Scan(&alphaSessions); err != nil {
		t.Fatalf("query alpha sessions: %v", err)
	}
	if err = store.db.QueryRow(
		"SELECT count(*) FROM sessions WHERE user_id = ? AND active_company_id = 2",
		created.UserID,
	).Scan(&betaSessions); err != nil {
		t.Fatalf("query beta sessions: %v", err)
	}

	if alphaSessions != 0 {
		t.Errorf("alpha sessions = %d, want 0", alphaSessions)
	}
	if betaSessions != 1 {
		t.Errorf("beta sessions = %d, want 1", betaSessions)
	}
}

func TestCSRFTokenReturnsSessionToken(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	created, err := store.CreateAccount(ctx, 1, 1, validStoreInput(t, store), "bcrypt-hash")
	if err != nil {
		t.Fatalf("CreateAccount() = %v, want nil", err)
	}

	createSession(t, store, created.UserID, 1, "session-token", "csrf-token")

	token, err := store.CSRFToken(ctx, "session-token")
	if err != nil {
		t.Fatalf("CSRFToken() = %v, want nil", err)
	}
	if token != "csrf-token" {
		t.Errorf("CSRFToken() = %q, want %q", token, "csrf-token")
	}
}

func TestCSRFTokenGeneratesTokenForLegacySession(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	created, err := store.CreateAccount(ctx, 1, 1, validStoreInput(t, store), "bcrypt-hash")
	if err != nil {
		t.Fatalf("CreateAccount() = %v, want nil", err)
	}

	if _, err = store.db.Exec(`
INSERT INTO sessions (token, user_id, active_company_id, csrf_token, expires_at)
VALUES ('legacy-session', ?, 1, '', datetime('now', '+1 hour'))
`, created.UserID); err != nil {
		t.Fatalf("insert legacy session: %v", err)
	}

	first, err := store.CSRFToken(ctx, "legacy-session")
	if err != nil {
		t.Fatalf("first CSRFToken() = %v, want nil", err)
	}
	if first == "" {
		t.Fatal("first CSRFToken() is empty")
	}

	second, err := store.CSRFToken(ctx, "legacy-session")
	if err != nil {
		t.Fatalf("second CSRFToken() = %v, want nil", err)
	}
	if second != first {
		t.Errorf("second CSRFToken() = %q, want stable token %q", second, first)
	}
}
