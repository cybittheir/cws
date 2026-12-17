package sqlite

import (
	"context"
	"errors"
	"testing"

	"corporate-workspace/internal/domain"
)

func createTestCompany(t *testing.T, s *Store, name string) int {
	t.Helper()

	result, err := s.db.Exec(
		`INSERT INTO companies (name, time_zone, default_theme) VALUES (?, 'UTC', 'light')`,
		name,
	)
	if err != nil {
		t.Fatal(err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}

	return int(id)
}

func TestCompanySettings(t *testing.T) {
	ctx := context.Background()
	s := newSuperTestStore(t)
	alpha := createTestCompany(t, s, "Alpha")
	beta := createTestCompany(t, s, "Beta")

	got, err := s.CompanySettings(ctx, alpha)
	if err != nil || got != domain.DefaultCompanySettings(alpha) {
		t.Fatalf("defaults: %+v, %v", got, err)
	}

	want := domain.CompanySettings{
		CompanyID: alpha, SMTPEnabled: true, SMTPHost: "smtp.alpha.example", SMTPPort: 465,
		SMTPSecurity: domain.SMTPSecurityTLS, SMTPUsername: "mailer", SMTPPasswordEnc: "v1:opaque",
		SMTPFromAddress: "noreply@alpha.example", SMTPFromName: "Alpha", ImportMaxNew: 250,
	}

	for range 2 {
		if err = s.SaveCompanySettings(ctx, "root", want); err != nil {
			t.Fatal(err)
		}
	}

	if got, err = s.CompanySettings(ctx, alpha); err != nil || got != want {
		t.Fatalf("roundtrip: %+v, %v", got, err)
	}

	if got, err = s.CompanySettings(ctx, beta); err != nil || got.SMTPEnabled || got.ImportMaxNew != 150 {
		t.Fatalf("settings must not leak between companies: %+v, %v", got, err)
	}

	bad := want
	bad.SMTPSecurity = "plaintext"

	if err = s.SaveCompanySettings(ctx, "root", bad); err == nil {
		t.Error("unknown security mode must be rejected")
	}
}

func TestCompanySettingsBookingScalesRoundtrip(t *testing.T) {
	ctx := context.Background()
	s := newSuperTestStore(t)
	alpha := createTestCompany(t, s, "Alpha")

	settings := domain.DefaultCompanySettings(alpha)
	settings.CarBookingStartTime = "09:00"
	settings.CarBookingEndTime = "18:00"
	settings.CarBookingStepMinutes = 15
	settings.CarBookingDefaultDurationMinutes = 45
	settings.MeetingRoomBookingStartTime = "10:00"
	settings.MeetingRoomBookingEndTime = "12:00"
	settings.MeetingRoomBookingStepMinutes = 30
	settings.MeetingRoomBookingDefaultDurationMinutes = 60

	if err := s.SaveCompanySettings(ctx, "root", settings); err != nil {
		t.Fatal(err)
	}

	got, err := s.CompanySettings(ctx, alpha)
	if err != nil {
		t.Fatal(err)
	}
	if got != settings {
		t.Fatalf("booking scales roundtrip = %+v, want %+v", got, settings)
	}
}

func TestCompanyHosts(t *testing.T) {
	ctx := context.Background()
	s := newSuperTestStore(t)
	alpha := createTestCompany(t, s, "Alpha")
	beta := createTestCompany(t, s, "Beta")

	if err := s.SetCompanyHost(ctx, alpha, domain.HostKindApp, "cs.alpha.example"); err != nil {
		t.Fatal(err)
	}

	found, ok, err := s.CompanyHostByName(ctx, "cs.alpha.example")
	if err != nil || !ok || found.CompanyID != alpha || found.Kind != domain.HostKindApp {
		t.Fatalf("lookup: %+v ok=%v err=%v", found, ok, err)
	}

	if _, ok, _ = s.CompanyHostByName(ctx, "unknown.example"); ok {
		t.Error("unknown host must not resolve")
	}

	if err = s.SetCompanyHost(ctx, beta, domain.HostKindApp, "cs.alpha.example"); !errors.Is(err, domain.ErrHostTaken) {
		t.Fatalf("duplicate host: got %v", err)
	}

	if err = s.SetCompanyHost(ctx, alpha, domain.HostKindApp, "cs2.alpha.example"); err != nil {
		t.Fatal(err)
	}

	if _, ok, _ = s.CompanyHostByName(ctx, "cs.alpha.example"); ok {
		t.Error("the replaced host must be released")
	}

	if err = s.SetCompanyHost(ctx, alpha, domain.HostKindAPI, "api.alpha.example"); err != nil {
		t.Fatal(err)
	}

	if hosts, err := s.CompanyHosts(ctx, alpha); err != nil || len(hosts) != 2 {
		t.Fatalf("hosts: %+v, %v", hosts, err)
	}

	if err = s.SetCompanyHost(ctx, alpha, domain.HostKindAPI, ""); err != nil {
		t.Fatal(err)
	}

	if hosts, _ := s.CompanyHosts(ctx, alpha); len(hosts) != 1 {
		t.Fatalf("an empty host must remove the binding: %+v", hosts)
	}
}
