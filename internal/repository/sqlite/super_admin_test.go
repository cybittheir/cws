package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

func newSuperTestStore(t *testing.T) *Store {
	t.Helper()

	s, err := Open(filepath.Join(t.TempDir(), "test.db"), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })

	return s
}

func TestSuperAdminLifecycle(t *testing.T) {
	ctx := context.Background()
	s := newSuperTestStore(t)

	if err := s.CreateSuperAdmin(ctx, "ab", "long-password-123"); !errors.Is(err, ErrSuperAdminInvalid) {
		t.Fatalf("short username: got %v", err)
	}
	if err := s.CreateSuperAdmin(ctx, "control", "short"); !errors.Is(err, ErrSuperAdminInvalid) {
		t.Fatalf("short password: got %v", err)
	}
	if err := s.CreateSuperAdmin(ctx, "Control", "long-password-123"); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateSuperAdmin(ctx, "control", "long-password-123"); err == nil {
		t.Fatal("duplicate username must fail")
	}

	admin, err := s.AuthenticateSuperAdmin(ctx, "CONTROL", "long-password-123")
	if err != nil || admin.ID == 0 || admin.Username != "control" {
		t.Fatalf("authenticate: %+v, %v", admin, err)
	}
	if _, err := s.AuthenticateSuperAdmin(ctx, "control", "wrong-password-123"); err == nil {
		t.Fatal("wrong password must fail")
	}

	if err := s.CreateSuperAdminSession(ctx, admin.ID, "tok", "csrf", time.Hour); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SuperAdminSession(ctx, "tok"); err != nil {
		t.Fatalf("session must be valid: %v", err)
	}

	if err := s.SetSuperAdminPassword(ctx, "control", "another-password-456"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SuperAdminSession(ctx, "tok"); err == nil {
		t.Fatal("sessions must be revoked after password change")
	}
	if _, err := s.AuthenticateSuperAdmin(ctx, "control", "long-password-123"); err == nil {
		t.Fatal("old password must stop working")
	}
	if _, err := s.AuthenticateSuperAdmin(ctx, "control", "another-password-456"); err != nil {
		t.Fatalf("new password: %v", err)
	}
}

func TestCompanyAdminManagement(t *testing.T) {
	ctx := context.Background()
	s := newSuperTestStore(t)

	company, err := s.CreateCompany(ctx, 0, domain.Company{Name: "Test Co"})
	if err != nil {
		t.Fatal(err)
	}

	var memberships int
	if err := s.db.QueryRowContext(ctx,
		"SELECT count(*) FROM company_memberships WHERE company_id = ?", company.ID,
	).Scan(&memberships); err != nil || memberships != 0 {
		t.Fatalf("super admin must not get membership: %d, %v", memberships, err)
	}

	first, err := s.CreateCompanyAdminUser(ctx, 0, company.ID, "a@example.com", "Anna", "Ivanova", "hash")
	if err != nil {
		t.Fatal(err)
	}

	_, err = s.CreateCompanyAdminUser(ctx, 0, company.ID, "A@Example.com", "Anna", "Ivanova", "hash")
	if !errors.Is(err, repository.ErrEmailTaken) {
		t.Fatalf("duplicate email: got %v", err)
	}

	admins, err := s.CompanyAdmins(ctx, company.ID)
	if err != nil || len(admins) != 1 || admins[0].ID != first {
		t.Fatalf("admins: %+v, %v", admins, err)
	}

	err = s.RemoveCompanyAdmin(ctx, 0, company.ID, first, domain.RoleEmployee)
	if !errors.Is(err, repository.ErrLastCompanyAdmin) {
		t.Fatalf("last admin: got %v", err)
	}

	second, err := s.CreateCompanyAdminUser(ctx, 0, company.ID, "b@example.com", "Boris", "Petrov", "hash")
	if err != nil {
		t.Fatal(err)
	}

	err = s.RemoveCompanyAdmin(ctx, 0, company.ID, second, domain.RoleCompanyAdmin)
	if !errors.Is(err, repository.ErrInvalidNewRole) {
		t.Fatalf("invalid role: got %v", err)
	}

	if err := s.RemoveCompanyAdmin(ctx, 0, company.ID, first, domain.RoleEmployee); err != nil {
		t.Fatal(err)
	}

	err = s.RemoveCompanyAdmin(ctx, 0, company.ID, first, domain.RoleEmployee)
	if !errors.Is(err, repository.ErrNotCompanyAdmin) {
		t.Fatalf("not an admin: got %v", err)
	}

	if err := s.AssignCompanyAdminByEmail(ctx, 0, company.ID, "a@example.com"); err != nil {
		t.Fatalf("assign by email as super admin: %v", err)
	}

	admins, err = s.CompanyAdmins(ctx, company.ID)
	if err != nil || len(admins) != 2 {
		t.Fatalf("admins after reassign: %+v, %v", admins, err)
	}
}
