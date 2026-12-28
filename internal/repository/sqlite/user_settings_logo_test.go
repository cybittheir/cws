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

	if user.CalendarDigestEmail || user.CalendarDigestTelegram || user.CalendarDigestMattermost {
		t.Fatalf("default digest channels = email:%v telegram:%v mattermost:%v, want all off",
			user.CalendarDigestEmail, user.CalendarDigestTelegram, user.CalendarDigestMattermost)
	}
	if !user.SidebarWidgetsEnabled {
		t.Fatal("sidebar widgets must be enabled by default")
	}
	if user.TelegramRegisteredAt != "" || user.TelegramBotConnected() {
		t.Fatalf("new user unexpectedly has Telegram bot connected: %+v", user)
	}

	if err := store.UpdateUserSettings(ctx, 1, "sage", true, false, true, false, true, false, false); err != nil {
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
	if user.CalendarDigestEmail || !user.CalendarDigestTelegram || user.CalendarDigestMattermost {
		t.Fatalf("digest channels were not saved: email:%v telegram:%v mattermost:%v",
			user.CalendarDigestEmail, user.CalendarDigestTelegram, user.CalendarDigestMattermost)
	}
	if user.SidebarWidgetsEnabled {
		t.Fatal("sidebar widgets setting was not saved")
	}
	if user.DutyDepartmentFilterSet || len(user.DutyDepartmentIDs) != 0 {
		t.Fatalf("duty department filter must be unset by default: %+v", user)
	}

	if err := store.UpdateUserDutyDepartments(ctx, 1, []int{2, 1, 2}); err != nil {
		t.Fatalf("UpdateUserDutyDepartments() = %v", err)
	}
	user, err = store.UserByID(ctx, 1)
	if err != nil {
		t.Fatalf("UserByID() = %v", err)
	}
	if !user.DutyDepartmentFilterSet || len(user.DutyDepartmentIDs) != 2 ||
		user.DutyDepartmentIDs[0] != 1 || user.DutyDepartmentIDs[1] != 2 {
		t.Fatalf("duty department filter was not saved: %+v", user)
	}

	if err := store.UpdateUserDutyDepartments(ctx, 1, nil); err != nil {
		t.Fatalf("UpdateUserDutyDepartments(empty) = %v", err)
	}
	user, err = store.UserByID(ctx, 1)
	if err != nil {
		t.Fatalf("UserByID() = %v", err)
	}
	if !user.DutyDepartmentFilterSet || len(user.DutyDepartmentIDs) != 0 {
		t.Fatalf("explicit empty duty department filter was not saved: %+v", user)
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
