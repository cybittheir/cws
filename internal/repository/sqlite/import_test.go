package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

func TestImportLookupAndBatches(t *testing.T) {
	ctx := context.Background()
	s := newSuperTestStore(t)

	company, err := s.CreateCompany(ctx, 0, domain.Company{Name: "Import Co"})
	if err != nil {
		t.Fatal(err)
	}

	other, err := s.CreateCompany(ctx, 0, domain.Company{Name: "Other Import Co"})
	if err != nil {
		t.Fatal(err)
	}

	analystID := testPositionID(t, s, other.ID, "Аналитик")

	account, err := s.CreateInvitedAccount(ctx, 0, other.ID, domain.AccountInput{
		Email:      "Shared@Example.com",
		WorkEmail:  "shared@example.com",
		FirstName:  "Общий",
		LastName:   "Пользователь",
		PositionID: analystID,
	}, "import-hash", time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}

	orphanPositionID := testPositionID(t, s, company.ID, "Аналитик")

	if _, err = s.db.ExecContext(ctx, `
INSERT INTO employees (company_id, position_id, work_email, role, status, date_hired)
VALUES (?, ?, 'Orphan@Example.com', 'employee', 'active', '2024-01-01')
`, company.ID, orphanPositionID); err != nil {
		t.Fatal(err)
	}

	lookup, err := s.ImportLookup(ctx, company.ID, []string{
		"shared@example.com", "orphan@example.com", "none@example.com",
	})
	if err != nil {
		t.Fatal(err)
	}

	if lookup.UsersByLogin["shared@example.com"] != account.UserID || len(lookup.UsersByLogin) != 1 {
		t.Fatalf("users by login: %+v", lookup.UsersByLogin)
	}

	ref, ok := lookup.EmployeesByWorkEmail["orphan@example.com"]
	if !ok || ref.EmployeeID == 0 || ref.UserID != 0 {
		t.Fatalf("orphan employee ref: %+v ok=%v", ref, ok)
	}

	if _, ok := lookup.EmployeesByWorkEmail["shared@example.com"]; ok {
		t.Fatal("employees of other companies must not be visible")
	}

	payload := []byte(`{"a":1}`)

	if err = s.SaveImportBatch(
		ctx, "batch1", company.ID, account.UserID, payload, time.Now().Add(time.Minute),
	); err != nil {
		t.Fatal(err)
	}

	got, err := s.ImportBatch(ctx, "batch1", company.ID, account.UserID)
	if err != nil || string(got) != string(payload) {
		t.Fatalf("ImportBatch() = %q, %v", got, err)
	}

	if _, err = s.ImportBatch(ctx, "batch1", other.ID, account.UserID); !errors.Is(err, repository.ErrImportBatchNotFound) {
		t.Fatalf("foreign company: got %v", err)
	}
	if _, err = s.ImportBatch(ctx, "batch1", company.ID, account.UserID+1); !errors.Is(err, repository.ErrImportBatchNotFound) {
		t.Fatalf("foreign actor: got %v", err)
	}

	if err = s.SaveImportBatch(
		ctx, "batch2", company.ID, account.UserID, payload, time.Now().Add(-time.Minute),
	); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ImportBatch(ctx, "batch2", company.ID, account.UserID); !errors.Is(err, repository.ErrImportBatchNotFound) {
		t.Fatalf("expired batch: got %v", err)
	}
}

func TestApplyImport(t *testing.T) {
	ctx := context.Background()
	s := newSuperTestStore(t)
	future := time.Now().Add(time.Hour)

	company, err := s.CreateCompany(ctx, 0, domain.Company{Name: "Apply Co"})
	if err != nil {
		t.Fatal(err)
	}

	other, err := s.CreateCompany(ctx, 0, domain.Company{Name: "Other Apply Co"})
	if err != nil {
		t.Fatal(err)
	}

	analystID := testPositionID(t, s, company.ID, "Аналитик")
	otherAnalystID := testPositionID(t, s, other.ID, "Аналитик")

	base, err := s.CreateInvitedAccount(ctx, 0, company.ID, domain.AccountInput{
		Email: "base@example.com", WorkEmail: "base@example.com",
		FirstName: "Базовый", LastName: "Сотрудник", PositionID: analystID,
	}, "tb", future)
	if err != nil {
		t.Fatal(err)
	}

	shared, err := s.CreateInvitedAccount(ctx, 0, other.ID, domain.AccountInput{
		Email: "shared@example.com", WorkEmail: "shared@example.com",
		FirstName: "Общий", LastName: "Пользователь", PositionID: otherAnalystID,
	}, "ts", future)
	if err != nil {
		t.Fatal(err)
	}

	if err = s.SaveImportBatch(ctx, "b1", company.ID, base.UserID, []byte("{}"), future); err != nil {
		t.Fatal(err)
	}

	applied, err := s.ApplyImport(ctx, base.UserID, company.ID, "b1", []repository.ImportOp{
		{Kind: repository.ImportOpCreate, Line: 2, LastName: "Новый", FirstName: "Человек", Position: "Аналитик", WorkEmail: "New@Example.com", TokenHash: "t1", ExpiresAt: future},
		{Kind: repository.ImportOpUpdate, Line: 3, UserID: base.UserID, InternalPhone: "777", City: "Томск"},
		{Kind: repository.ImportOpLink, Line: 4, UserID: shared.UserID, Position: "Аналитик", WorkEmail: "shared.work@example.com"},
	})
	if err != nil || len(applied) != 3 {
		t.Fatalf("ApplyImport() = %v, %v", applied, err)
	}

	var userStatus, employeeStatus, workEmail string

	if err = s.db.QueryRowContext(ctx, `
SELECT u.status, e.status, e.work_email
FROM users u JOIN employees e ON e.user_id = u.id
WHERE u.email = 'new@example.com'
`).Scan(&userStatus, &employeeStatus, &workEmail); err != nil {
		t.Fatal(err)
	}
	if userStatus != "invited" || employeeStatus != "inactive" || workEmail != "new@example.com" {
		t.Fatalf("created: %s %s %s", userStatus, employeeStatus, workEmail)
	}

	var phone, city string
	var version int

	if err = s.db.QueryRowContext(ctx, `
SELECT e.internal_phone, e.version, u.city
FROM employees e JOIN users u ON u.id = e.user_id
WHERE u.id = ?
`, base.UserID).Scan(&phone, &version, &city); err != nil {
		t.Fatal(err)
	}
	if phone != "777" || version != 2 || city != "Томск" {
		t.Fatalf("updated: %q v%d %q", phone, version, city)
	}

	var membershipStatus, membershipRole, linkedStatus string

	if err = s.db.QueryRowContext(ctx, `
SELECT m.status, m.role, e.status
FROM company_memberships m
JOIN employees e ON e.user_id = m.user_id AND e.company_id = m.company_id
WHERE m.user_id = ? AND m.company_id = ?
`, shared.UserID, company.ID).Scan(&membershipStatus, &membershipRole, &linkedStatus); err != nil {
		t.Fatal(err)
	}
	if membershipStatus != "active" || membershipRole != "employee" || linkedStatus != "active" {
		t.Fatalf("linked: %s %s %s", membershipStatus, membershipRole, linkedStatus)
	}

	if _, err = s.ApplyImport(ctx, base.UserID, company.ID, "b1", nil); !errors.Is(err, repository.ErrImportBatchNotFound) {
		t.Fatalf("batch must be consumed: got %v", err)
	}

	if err = s.SaveImportBatch(ctx, "b2", company.ID, base.UserID, []byte("{}"), future); err != nil {
		t.Fatal(err)
	}

	_, err = s.ApplyImport(ctx, base.UserID, company.ID, "b2", []repository.ImportOp{
		{Kind: repository.ImportOpCreate, Line: 5, LastName: "Первый", FirstName: "Ок", Position: "Аналитик", WorkEmail: "later@example.com", TokenHash: "t3", ExpiresAt: future},
		{Kind: repository.ImportOpCreate, Line: 6, LastName: "Дубль", FirstName: "Логин", Position: "Аналитик", WorkEmail: "BASE@example.com", TokenHash: "t4", ExpiresAt: future},
	})

	var applyErr *repository.ImportApplyError
	if !errors.As(err, &applyErr) || applyErr.Line != 6 || !errors.Is(err, repository.ErrLoginEmailTaken) {
		t.Fatalf("failing line: got %v", err)
	}

	var leftover int

	if err = s.db.QueryRowContext(ctx, `SELECT count(*) FROM users WHERE email = 'later@example.com'`).Scan(&leftover); err != nil {
		t.Fatal(err)
	}
	if leftover != 0 {
		t.Fatal("a failed import must roll back every operation")
	}

	if _, err = s.ImportBatch(ctx, "b2", company.ID, base.UserID); err != nil {
		t.Fatalf("batch must stay available after a rollback: %v", err)
	}
}
