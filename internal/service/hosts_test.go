package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

type fakeHostStore struct {
	repository.Store

	hosts map[string]domain.CompanyHost
}

func (f *fakeHostStore) CompanyHostByName(_ context.Context, host string) (domain.CompanyHost, bool, error) {
	found, ok := f.hosts[host]

	return found, ok, nil
}

func (f *fakeHostStore) CompanyHosts(_ context.Context, companyID int) ([]domain.CompanyHost, error) {
	var result []domain.CompanyHost

	for _, host := range f.hosts {
		if host.CompanyID == companyID {
			result = append(result, host)
		}
	}

	return result, nil
}

func (f *fakeHostStore) SetCompanyHost(_ context.Context, companyID int, kind, host string) error {
	if f.hosts == nil {
		f.hosts = map[string]domain.CompanyHost{}
	}

	if existing, ok := f.hosts[host]; ok && existing.CompanyID != companyID {
		return domain.ErrHostTaken
	}

	for name, existing := range f.hosts {
		if existing.CompanyID == companyID && existing.Kind == kind {
			delete(f.hosts, name)
		}
	}

	if host != "" {
		f.hosts[host] = domain.CompanyHost{Host: host, CompanyID: companyID, Kind: kind}
	}

	return nil
}

func testAdminHost(hostname string) bool {
	return hostname == "127.0.0.1" || hostname == "admin.example"
}

func newTestHostService() *HostService {
	return NewHostService(
		&fakeHostStore{},
		func(host string) string { return "https://" + host },
		testAdminHost,
	)
}

func TestNormalizeHost(t *testing.T) {
	valid := map[string]string{
		"cs.alpha.example":     "cs.alpha.example",
		"  CS.Alpha.Example. ": "cs.alpha.example",
		"alpha.localhost":      "alpha.localhost",
		"api.alpha.example":    "api.alpha.example",
	}

	for input, want := range valid {
		if got, err := NormalizeHost(input); err != nil || got != want {
			t.Errorf("NormalizeHost(%q) = %q, %v; want %q", input, got, err, want)
		}
	}

	invalid := []string{
		"", "alpha", "http://cs.alpha.example", "cs.alpha.example:8080",
		"cs.alpha.example/path", "127.0.0.1", "::1", "-bad.example", "bad_.example",
		"a..example", "тест.рф", "a b.example", strings.Repeat("a", 64) + ".example",
	}

	for _, input := range invalid {
		var settingsErr *SettingsError
		if _, err := NormalizeHost(input); !errors.As(err, &settingsErr) {
			t.Errorf("NormalizeHost(%q) must be rejected, got %v", input, err)
		}
	}
}

func TestRequestHostname(t *testing.T) {
	cases := map[string]string{
		"cs.alpha.example":      "cs.alpha.example",
		"CS.Alpha.Example:8080": "cs.alpha.example",
		"cs.alpha.example.":     "cs.alpha.example",
		"127.0.0.1:8080":        "127.0.0.1",
		"[::1]:8080":            "::1",
	}

	for input, want := range cases {
		if got := RequestHostname(input); got != want {
			t.Errorf("RequestHostname(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestHostBindingsAndLinks(t *testing.T) {
	ctx := context.Background()
	svc := newTestHostService()

	if _, err := svc.AppBaseURL(ctx, 1); !errors.Is(err, ErrNoAppHost) {
		t.Fatalf("no host yet: got %v", err)
	}

	if err := svc.SetHost(ctx, 1, domain.HostKindApp, " CS.Alpha.Example "); err != nil {
		t.Fatal(err)
	}

	if got, err := svc.AppBaseURL(ctx, 1); err != nil || got != "https://cs.alpha.example" {
		t.Fatalf("AppBaseURL = %q, %v", got, err)
	}

	var settingsErr *SettingsError
	if err := svc.SetHost(ctx, 2, domain.HostKindApp, "cs.alpha.example"); !errors.As(err, &settingsErr) {
		t.Fatalf("a host of another company: got %v", err)
	}

	if err := svc.SetHost(ctx, 1, domain.HostKindApp, ""); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.AppBaseURL(ctx, 1); !errors.Is(err, ErrNoAppHost) {
		t.Fatalf("host removed: got %v", err)
	}
}

func TestHostRoutes(t *testing.T) {
	ctx := context.Background()
	svc := newTestHostService()

	if err := svc.SetHost(ctx, 1, domain.HostKindApp, "cs.alpha.example"); err != nil {
		t.Fatal(err)
	}

	if err := svc.SetHost(ctx, 1, domain.HostKindAPI, "api.alpha.example"); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		host      string
		scope     HostScope
		companyID int
	}{
		{"cs.alpha.example:8080", ScopeCompanyApp, 1},
		{"CS.ALPHA.EXAMPLE", ScopeCompanyApp, 1},
		{"api.alpha.example", ScopeCompanyAPI, 1},
		{"127.0.0.1:8080", ScopeAdmin, 0},
		{"admin.example", ScopeAdmin, 0},
		{"stranger.example", ScopeNone, 0},
		{"cs.beta.example", ScopeNone, 0},
	}

	for _, tc := range cases {
		route, err := svc.Route(ctx, tc.host)
		if err != nil || route.Scope != tc.scope || route.CompanyID != tc.companyID {
			t.Errorf("Route(%q) = %+v, %v; want scope %v company %d", tc.host, route, err, tc.scope, tc.companyID)
		}
	}

	var settingsErr *SettingsError
	if err := svc.SetHost(ctx, 2, domain.HostKindApp, "admin.example"); !errors.As(err, &settingsErr) {
		t.Fatalf("an admin host must not be bound to a company: got %v", err)
	}
}
