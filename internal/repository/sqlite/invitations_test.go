package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

func TestInvitedAccountLifecycle(t *testing.T) {
	ctx := context.Background()
	s := newSuperTestStore(t)

	company, err := s.CreateCompany(ctx, 0, domain.Company{Name: "Invite Co"})
	if err != nil {
		t.Fatal(err)
	}

	analystID := testPositionID(t, s, company.ID, "Аналитик")

	input := domain.AccountInput{
		Email:           "New.Person@example.com",
		WorkEmail:       "new.person@example.com",
		FirstName:       "Новый",
		LastName:        "Сотрудник",
		PositionID:      analystID,
		Role:            domain.RoleCompanyAdmin,
		Active:          true,
		ShowInDirectory: true,
	}

	account, err := s.CreateInvitedAccount(
		ctx, 0, company.ID, input, "hash-1", time.Now().Add(time.Hour),
	)
	if err != nil {
		t.Fatal(err)
	}

	var userStatus, hash, membershipRole, membershipStatus, employeeStatus string

	if err = s.db.QueryRowContext(ctx, `
SELECT u.status, u.password_hash, m.role, m.status, e.status
FROM users u
JOIN company_memberships m ON m.user_id = u.id
JOIN employees e ON e.user_id = u.id
WHERE u.id = ?
`, account.UserID).Scan(&userStatus, &hash, &membershipRole, &membershipStatus, &employeeStatus); err != nil {
		t.Fatal(err)
	}

	if userStatus != "invited" || hash != "" {
		t.Fatalf("user must be passwordless and invited: %q %q", userStatus, hash)
	}
	if membershipRole != "employee" || membershipStatus != "inactive" || employeeStatus != "inactive" {
		t.Fatalf("unexpected membership/employee: %s %s %s", membershipRole, membershipStatus, employeeStatus)
	}

	if _, err = s.Authenticate(ctx, "new.person@example.com", ""); err == nil {
		t.Fatal("passwordless invited user must not authenticate")
	}

	var invitations int

	if err = s.db.QueryRowContext(ctx, `
SELECT count(*) FROM invitations WHERE user_id = ? AND token_hash = 'hash-1'
`, account.UserID).Scan(&invitations); err != nil {
		t.Fatal(err)
	}
	if invitations != 1 {
		t.Fatalf("invitations = %d, want 1", invitations)
	}

	input.Email = "NEW.PERSON@example.com"
	input.WorkEmail = "other@example.com"

	if _, err = s.CreateInvitedAccount(
		ctx, 0, company.ID, input, "hash-2", time.Now().Add(time.Hour),
	); !errors.Is(err, repository.ErrLoginEmailTaken) {
		t.Fatalf("case-insensitive duplicate login: got %v", err)
	}

	if err = s.ActivateInvitedAccount(ctx, 0, company.ID, account.UserID); err != nil {
		t.Fatal(err)
	}

	if err = s.db.QueryRowContext(ctx, `
SELECT m.status, e.status
FROM company_memberships m
JOIN employees e ON e.user_id = m.user_id AND e.company_id = m.company_id
WHERE m.user_id = ?
`, account.UserID).Scan(&membershipStatus, &employeeStatus); err != nil {
		t.Fatal(err)
	}
	if membershipStatus != "active" || employeeStatus != "active" {
		t.Fatalf("after delivery: %s %s", membershipStatus, employeeStatus)
	}

	if err = s.ActivateInvitedAccount(ctx, 0, company.ID, account.UserID); !errors.Is(err, repository.ErrAccountNotInvited) {
		t.Fatalf("second activation: got %v", err)
	}
}
