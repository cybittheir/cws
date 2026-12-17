package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/mailer"
	"corporate-workspace/internal/repository"
)

type fakeSettingsStore struct {
	repository.Store

	settings map[int]domain.CompanySettings
	updater  string
}

func (f *fakeSettingsStore) CompanySettings(_ context.Context, id int) (domain.CompanySettings, error) {
	if settings, ok := f.settings[id]; ok {
		return settings, nil
	}

	return domain.DefaultCompanySettings(id), nil
}

func (f *fakeSettingsStore) SaveCompanySettings(_ context.Context, updatedBy string, settings domain.CompanySettings) error {
	if f.settings == nil {
		f.settings = map[int]domain.CompanySettings{}
	}

	f.settings[settings.CompanyID] = settings
	f.updater = updatedBy

	return nil
}

func validSettingsInput() SettingsInput {
	return SettingsInput{
		SMTPEnabled:     true,
		SMTPHost:        "smtp.example.com",
		SMTPPort:        587,
		SMTPSecurity:    domain.SMTPSecurityStartTLS,
		SMTPUsername:    "mailer",
		SMTPPassword:    "s3cret",
		SMTPFromAddress: "noreply@example.com",
		SMTPFromName:    "Workspace",
		ImportMaxNew:    150,
		DailyDigestTime: "09:00",
	}
}

func newSettingsFixture(t *testing.T) (*fakeSettingsStore, *SettingsService) {
	t.Helper()

	box, err := NewSecretBox(testSecretKey)
	if err != nil {
		t.Fatal(err)
	}

	store := &fakeSettingsStore{}

	return store, NewSettingsService(store, box)
}

func TestSettingsPasswordLifecycleAndIsolation(t *testing.T) {
	ctx := context.Background()
	store, svc := newSettingsFixture(t)

	var sentWith mailer.Config

	svc.send = func(_ context.Context, config mailer.Config, _ mailer.Message) error {
		sentWith = config

		return nil
	}

	if err := svc.Update(ctx, 1, "root", validSettingsInput()); err != nil {
		t.Fatalf("Update() = %v", err)
	}

	stored := store.settings[1].SMTPPasswordEnc
	if stored == "" || strings.Contains(stored, "s3cret") || store.updater != "root" {
		t.Fatalf("password must be stored encrypted: %q (by %q)", stored, store.updater)
	}

	if err := svc.SendTest(ctx, 1, "admin@example.com"); err != nil {
		t.Fatalf("SendTest() = %v", err)
	}

	if sentWith.Password != "s3cret" || sentWith.Host != "smtp.example.com" {
		t.Fatalf("decrypted config: %+v", sentWith)
	}

	if err := svc.SendTest(ctx, 2, "admin@example.com"); !errors.Is(err, ErrSMTPNotConfigured) {
		t.Fatalf("another company must not use these settings: got %v", err)
	}

	keep := validSettingsInput()
	keep.SMTPPassword = ""

	if err := svc.Update(ctx, 1, "root", keep); err != nil || store.settings[1].SMTPPasswordEnc != stored {
		t.Fatalf("empty password must keep the stored one: %v", err)
	}

	clear := validSettingsInput()
	clear.SMTPPassword = ""
	clear.ClearPassword = true

	if err := svc.Update(ctx, 1, "root", clear); err == nil {
		t.Error("enabled SMTP with a username but no password must be rejected")
	}

	clear.SMTPUsername = ""

	if err := svc.Update(ctx, 1, "root", clear); err != nil || store.settings[1].SMTPPasswordEnc != "" {
		t.Fatalf("ClearPassword: %v enc=%q", err, store.settings[1].SMTPPasswordEnc)
	}
}

func TestSettingsValidation(t *testing.T) {
	ctx := context.Background()
	_, svc := newSettingsFixture(t)

	cases := map[string]func(*SettingsInput){
		"bad port":        func(in *SettingsInput) { in.SMTPPort = 70000 },
		"bad sender":      func(in *SettingsInput) { in.SMTPFromAddress = "Имя <a@b.c>" },
		"no host":         func(in *SettingsInput) { in.SMTPHost = "" },
		"limit zero":      func(in *SettingsInput) { in.ImportMaxNew = 0 },
		"limit too small": func(in *SettingsInput) { in.ImportMaxNew = 49 },
		"limit too big":   func(in *SettingsInput) { in.ImportMaxNew = 2001 },
		"bad security":    func(in *SettingsInput) { in.SMTPSecurity = "plain" },
		"line break":      func(in *SettingsInput) { in.SMTPFromName = "A\r\nBcc: x@y.z" },
		"bad digest time": func(in *SettingsInput) { in.DailyDigestTime = "25:00" },
	}

	for name, mutate := range cases {
		input := validSettingsInput()
		mutate(&input)

		var settingsErr *SettingsError
		if err := svc.Update(ctx, 1, "root", input); !errors.As(err, &settingsErr) {
			t.Errorf("%s: error = %v, want *SettingsError", name, err)
		}
	}
}

func TestSettingsUpdatePreservesBookingScales(t *testing.T) {
	ctx := context.Background()
	store, svc := newSettingsFixture(t)

	scales := domain.DefaultCompanySettings(1)
	scales.CarBookingStartTime = "09:00"
	scales.CarBookingEndTime = "18:00"
	scales.CarBookingStepMinutes = 15
	scales.CarBookingDefaultDurationMinutes = 45
	if store.settings == nil {
		store.settings = map[int]domain.CompanySettings{}
	}
	store.settings[1] = scales

	if err := svc.Update(ctx, 1, "root", validSettingsInput()); err != nil {
		t.Fatalf("Update() = %v", err)
	}

	saved := store.settings[1]
	if saved.CarBookingStartTime != "09:00" || saved.CarBookingEndTime != "18:00" ||
		saved.CarBookingStepMinutes != 15 || saved.CarBookingDefaultDurationMinutes != 45 {
		t.Fatalf("mail update lost booking scales: %+v", saved)
	}
}

func TestUpdateBookingScales(t *testing.T) {
	ctx := context.Background()
	store, svc := newSettingsFixture(t)

	if err := svc.Update(ctx, 1, "root", validSettingsInput()); err != nil {
		t.Fatalf("Update() = %v", err)
	}
	before := store.settings[1]

	input := BookingScalesInput{
		CarStartTime:                      "09:00",
		CarEndTime:                        "18:00",
		CarStepMinutes:                    15,
		CarDefaultDurationMinutes:         45,
		MeetingRoomStartTime:              "10:00",
		MeetingRoomEndTime:                "12:00",
		MeetingRoomStepMinutes:            30,
		MeetingRoomDefaultDurationMinutes: 60,
	}
	if err := svc.UpdateBookingScales(ctx, 1, "root", input); err != nil {
		t.Fatalf("UpdateBookingScales() = %v", err)
	}

	saved := store.settings[1]
	if saved.CarBookingStartTime != "09:00" || saved.CarBookingEndTime != "18:00" ||
		saved.CarBookingStepMinutes != 15 || saved.CarBookingDefaultDurationMinutes != 45 ||
		saved.MeetingRoomBookingStartTime != "10:00" || saved.MeetingRoomBookingEndTime != "12:00" ||
		saved.MeetingRoomBookingStepMinutes != 30 || saved.MeetingRoomBookingDefaultDurationMinutes != 60 {
		t.Fatalf("booking scales = %+v", saved)
	}
	if saved.SMTPHost != before.SMTPHost || saved.SMTPPasswordEnc != before.SMTPPasswordEnc ||
		saved.DailyDigestTime != before.DailyDigestTime || saved.ImportMaxNew != before.ImportMaxNew {
		t.Fatalf("booking scale update changed mail settings: %+v", saved)
	}

	invalid := map[string]func(*BookingScalesInput){
		"bad start":         func(in *BookingScalesInput) { in.CarStartTime = "25:00" },
		"end before start":  func(in *BookingScalesInput) { in.CarEndTime = "08:00" },
		"bad step":          func(in *BookingScalesInput) { in.CarStepMinutes = 7 },
		"duration too long": func(in *BookingScalesInput) { in.CarDefaultDurationMinutes = 600 },
		"duration off step": func(in *BookingScalesInput) { in.MeetingRoomDefaultDurationMinutes = 40 },
		"room step zero":    func(in *BookingScalesInput) { in.MeetingRoomStepMinutes = 0 },
	}
	for name, mutate := range invalid {
		bad := input
		mutate(&bad)

		var settingsErr *SettingsError
		if err := svc.UpdateBookingScales(ctx, 1, "root", bad); !errors.As(err, &settingsErr) {
			t.Errorf("%s: error = %v, want *SettingsError", name, err)
		}
	}
}

func TestSettingsWithoutSecretKey(t *testing.T) {
	svc := NewSettingsService(&fakeSettingsStore{}, nil)

	var settingsErr *SettingsError
	if err := svc.Update(context.Background(), 1, "root", validSettingsInput()); !errors.As(err, &settingsErr) {
		t.Fatalf("saving a password without a key: got %v", err)
	}
}
