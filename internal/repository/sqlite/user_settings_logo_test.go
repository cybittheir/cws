package sqlite

import (
	"context"
	"testing"
)

func TestUserDigestLayersAndCompanyLogo(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	user, err := store.UserByID(ctx, 1)
	if err != nil {
		t.Fatalf("UserByID() = %v", err)
	}

	if user.CalendarDigestBirthdays || user.CalendarDigestHolidays || user.CalendarDigestVacations {
		t.Fatalf("digest layers are on by default: %+v", user)
	}

	if err := store.UpdateUserSettings(ctx, 1, "sage", true, false, true); err != nil {
		t.Fatalf("UpdateUserSettings() = %v", err)
	}

	user, err = store.UserByID(ctx, 1)
	if err != nil {
		t.Fatalf("UserByID() = %v", err)
	}

	if user.Theme != "sage" || !user.CalendarDigestBirthdays ||
		user.CalendarDigestHolidays || !user.CalendarDigestVacations {
		t.Fatalf("settings were not saved: %+v", user)
	}

	company, err := store.GetCompany(ctx, 1)
	if err != nil {
		t.Fatalf("GetCompany() = %v", err)
	}

	if company.LogoImage != "" {
		t.Fatalf("logo image is set by default: %q", company.LogoImage)
	}

	if err := store.UpdateCompanyLogo(ctx, 1, "logos/company-1-test.png"); err != nil {
		t.Fatalf("UpdateCompanyLogo() = %v", err)
	}

	company, err = store.GetCompany(ctx, 1)
	if err != nil {
		t.Fatalf("GetCompany() = %v", err)
	}

	if company.LogoImage != "logos/company-1-test.png" {
		t.Fatalf("logo image = %q, want logos/company-1-test.png", company.LogoImage)
	}

	if err := store.UpdateCompanyLogo(ctx, 1, ""); err != nil {
		t.Fatalf("UpdateCompanyLogo(clear) = %v", err)
	}

	company, err = store.GetCompany(ctx, 1)
	if err != nil {
		t.Fatalf("GetCompany() = %v", err)
	}

	if company.LogoImage != "" {
		t.Fatalf("logo image was not cleared: %q", company.LogoImage)
	}
}
