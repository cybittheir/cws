package service

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository/sqlite"
)

func newOrganizationTestService(t *testing.T) *OrganizationService {
	t.Helper()

	store, err := sqlite.Open(
		filepath.Join(t.TempDir(), "organizations-test.db"),
		true,
	)
	if err != nil {
		t.Fatalf("sqlite.Open() error = %v", err)
	}
	t.Cleanup(func() {
		_ = store.Close()
	})

	return NewOrganizationService(store)
}

func TestOrganizationServiceListSeededCompanies(t *testing.T) {
	svc := newOrganizationTestService(t)

	companies, err := svc.List(context.Background())
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}

	if len(companies) < 2 {
		t.Fatalf("len(companies) = %d, want at least 2", len(companies))
	}

	if companies[0].Name == "" {
		t.Fatal("first company name is empty")
	}
}

func TestOrganizationServiceCreateAndFetch(t *testing.T) {
	svc := newOrganizationTestService(t)
	ctx := context.Background()

	created, err := svc.Create(ctx, 1, domain.Company{
		Name:     "ООО «Гамма»",
		TimeZone: "Asia/Vladivostok",
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if created.ID == 0 {
		t.Fatal("created company ID = 0")
	}
	if created.LogoText != "О" {
		t.Errorf("LogoText = %q, want %q", created.LogoText, "О")
	}
	if created.DefaultTheme != domain.DefaultThemeCode {
		t.Errorf("DefaultTheme = %q, want %q", created.DefaultTheme, domain.DefaultThemeCode)
	}

	got, err := svc.Get(ctx, created.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}

	if got.Name != "ООО «Гамма»" {
		t.Errorf("Name = %q, want %q", got.Name, "ООО «Гамма»")
	}
}

func TestOrganizationServiceUpdate(t *testing.T) {
	svc := newOrganizationTestService(t)
	ctx := context.Background()

	created, err := svc.Create(ctx, 1, domain.Company{
		Name: "ООО «Дельта»",
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	created.Name = "ООО «Дельта Плюс»"
	created.DefaultTheme = "olive"

	if err := svc.Update(ctx, created); err != nil {
		t.Fatalf("Update() error = %v", err)
	}

	got, err := svc.Get(ctx, created.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}

	if got.Name != "ООО «Дельта Плюс»" {
		t.Errorf("Name = %q, want %q", got.Name, "ООО «Дельта Плюс»")
	}
	if got.DefaultTheme != "olive" {
		t.Errorf("DefaultTheme = %q, want %q", got.DefaultTheme, "olive")
	}
}

func TestOrganizationServiceRejectsInvalidCompany(t *testing.T) {
	svc := newOrganizationTestService(t)

	_, err := svc.Create(context.Background(), 1, domain.Company{
		Name: "",
	})
	if !errors.Is(err, ErrOrganizationInvalid) {
		t.Fatalf("Create() error = %v, want ErrOrganizationInvalid", err)
	}
}

func TestOrganizationServiceCountsCyrillicInCharacters(t *testing.T) {
	svc := newOrganizationTestService(t)
	ctx := context.Background()

	// 80 Cyrillic characters take 160 bytes but are a valid 80-character name.
	name := strings.Repeat("А", 80)

	created, err := svc.Create(ctx, 1, domain.Company{
		Name:     name,
		LogoText: "АЛЬФ",
		TimeZone: "Europe/Moscow",
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if created.LogoText != "АЛЬФ" {
		t.Errorf("LogoText = %q, want АЛЬФ", created.LogoText)
	}

	_, err = svc.Create(ctx, 1, domain.Company{
		Name:     "ООО «Пять букв»",
		LogoText: "АЛЬФА",
	})
	if !errors.Is(err, ErrOrganizationInvalid) {
		t.Fatalf("five-letter logo: error = %v, want ErrOrganizationInvalid", err)
	}

	var orgErr *OrganizationError
	if !errors.As(err, &orgErr) || !strings.Contains(orgErr.Message, "логотипа") {
		t.Fatalf("five-letter logo: error = %v, want a logo message", err)
	}
}

func TestOrganizationServiceCreateGrantsCreatorAdminMembership(t *testing.T) {
	svc := newOrganizationTestService(t)
	ctx := context.Background()

	created, err := svc.Create(ctx, 1, domain.Company{
		Name:     "ООО «Создатель»",
		TimeZone: "Asia/Vladivostok",
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	user, err := svc.store.UserByID(ctx, 1)
	if err != nil {
		t.Fatalf("UserByID() error = %v", err)
	}

	var found bool
	for _, membership := range user.Memberships {
		if membership.CompanyID == created.ID &&
			membership.Role == domain.RoleCompanyAdmin &&
			membership.Active {
			found = true
			break
		}
	}

	if !found {
		t.Fatalf("creator user %d has no active company_admin membership for company %d; memberships: %+v",
			1, created.ID, user.Memberships)
	}
}
