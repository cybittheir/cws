package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"

	"golang.org/x/crypto/bcrypt"
)

func TestResetPasswordForPromotedInvitedAccount(t *testing.T) {
	ctx := context.Background()
	s := newSuperTestStore(t)
	base := time.Now().UTC()

	company, err := s.CreateCompany(ctx, 0, domain.Company{Name: "Invited Reset Co"})
	if err != nil {
		t.Fatal(err)
	}

	email := "promoted@example.com"
	userID := newInvitedForTest(t, s, company.ID, email, "invite-token", base.Add(time.Hour))

	// Delivering the invitation activates the membership and employee, but
	// keeps users.status = 'invited' until the employee accepts the link.
	if err := s.ActivateInvitedAccount(ctx, 0, company.ID, userID); err != nil {
		t.Fatalf("ActivateInvitedAccount() = %v", err)
	}

	analystID := testPositionID(t, s, company.ID, "Аналитик")
	if _, err := s.UpdateAccount(ctx, 0, company.ID, userID, domain.AccountInput{
		FirstName:  "Тест",
		LastName:   "Тестов",
		PositionID: analystID,
		Role:       domain.RoleCompanyAdmin,
		Active:     true,
	}); err != nil {
		t.Fatalf("UpdateAccount() = %v", err)
	}

	newHash, err := bcrypt.GenerateFromPassword([]byte("temporary-pass-123"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}

	if err := s.ResetAccountPassword(ctx, 0, company.ID, userID, string(newHash)); err != nil {
		t.Fatalf("ResetAccountPassword() = %v", err)
	}

	var status, role, membershipStatus, employeeStatus string
	if err := s.db.QueryRowContext(ctx, `
SELECT u.status, m.role, m.status, e.status
FROM users u
JOIN company_memberships m ON m.user_id = u.id AND m.company_id = ?
JOIN employees e ON e.user_id = u.id AND e.company_id = ?
WHERE u.id = ?
`, company.ID, company.ID, userID).Scan(&status, &role, &membershipStatus, &employeeStatus); err != nil {
		t.Fatal(err)
	}
	if status != "active" {
		t.Errorf("user status = %q, want active", status)
	}
	if role != string(domain.RoleCompanyAdmin) {
		t.Errorf("role = %q, want company_admin", role)
	}
	if membershipStatus != "active" || employeeStatus != "active" {
		t.Errorf("membership/employee status = %q/%q, want active/active", membershipStatus, employeeStatus)
	}

	user, err := s.Authenticate(ctx, email, "temporary-pass-123")
	if err != nil {
		t.Fatalf("Authenticate() after reset = %v", err)
	}
	if user.ID != userID {
		t.Errorf("Authenticate() user ID = %d, want %d", user.ID, userID)
	}

	if _, err := s.PeekInvitation(ctx, "invite-token", base); !errors.Is(err, repository.ErrLinkInvalid) {
		t.Errorf("old invitation after password reset: error = %v, want ErrLinkInvalid", err)
	}
}
