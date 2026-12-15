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

func TestSettingsWithoutSecretKey(t *testing.T) {
	svc := NewSettingsService(&fakeSettingsStore{}, nil)

	var settingsErr *SettingsError
	if err := svc.Update(context.Background(), 1, "root", validSettingsInput()); !errors.As(err, &settingsErr) {
		t.Fatalf("saving a password without a key: got %v", err)
	}
}
