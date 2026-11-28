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

func TestResetCompanyAdminPassword(t *testing.T) {
	ctx := context.Background()
	s := newSuperTestStore(t)

	company, err := s.CreateCompany(ctx, 0, domain.Company{Name: "Reset Co"})
	if err != nil {
		t.Fatal(err)
	}

	oldHash, err := bcrypt.GenerateFromPassword([]byte("old-password-123"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}

	adminID, err := s.CreateCompanyAdminUser(
		ctx, 0, company.ID, "a@example.com", "Anna", "Ivanova", string(oldHash),
	)
	if err != nil {
		t.Fatal(err)
	}

	if err := s.CreateSession(ctx, adminID, company.ID, "tok", "csrf", time.Hour); err != nil {
		t.Fatal(err)
	}

	newHash, err := bcrypt.GenerateFromPassword([]byte("new-password-456"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}

	if err := s.ResetCompanyAdminPassword(ctx, 0, company.ID, adminID, string(newHash)); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Authenticate(ctx, "a@example.com", "old-password-123"); err == nil {
		t.Fatal("old password must stop working")
	}
	if _, err := s.Authenticate(ctx, "a@example.com", "new-password-456"); err != nil {
		t.Fatalf("new password must work: %v", err)
	}

	var sessions int
	if err := s.db.QueryRowContext(ctx,
		"SELECT count(*) FROM sessions WHERE user_id = ?", adminID,
	).Scan(&sessions); err != nil || sessions != 0 {
		t.Fatalf("sessions must be revoked: %d, %v", sessions, err)
	}

	other, err := s.CreateCompany(ctx, 0, domain.Company{Name: "Other Co"})
	if err != nil {
		t.Fatal(err)
	}

	err = s.ResetCompanyAdminPassword(ctx, 0, other.ID, adminID, string(newHash))
	if !errors.Is(err, repository.ErrNotCompanyAdmin) {
		t.Fatalf("admin of another company: got %v", err)
	}
}
