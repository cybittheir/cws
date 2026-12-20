package service

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestCompanyLinkValidationAndNormalization(t *testing.T) {
	ctx := context.Background()
	store, svc := newSettingsFixture(t)

	wiki, err := svc.AddCompanyLink(ctx, 1, 1, "  Корпоративная   вики  ", " https://wiki.alpha.example/wiki?tab=main ")
	if err != nil {
		t.Fatalf("AddCompanyLink() = %v", err)
	}
	if wiki.Title != "Корпоративная вики" || wiki.URL != "https://wiki.alpha.example/wiki?tab=main" {
		t.Fatalf("normalized link = %+v", wiki)
	}

	intranet, err := svc.AddCompanyLink(ctx, 1, 1, "Внутренний портал", "http://intranet.local")
	if err != nil {
		t.Fatalf("AddCompanyLink(http) = %v", err)
	}
	if intranet.URL != "http://intranet.local" {
		t.Fatalf("http link URL = %q", intranet.URL)
	}

	longTitle := strings.Repeat("я", 121)
	longURL := "https://wiki.example.com/" + strings.Repeat("a", 2048)

	cases := map[string]struct{ title, url string }{
		"empty title":       {"   ", "https://wiki.example.com"},
		"title too long":    {longTitle, "https://wiki.example.com"},
		"empty url":         {"Вики", "   "},
		"no scheme":         {"Вики", "wiki.example.com"},
		"relative url":      {"Вики", "/wiki"},
		"ftp url":           {"Вики", "ftp://wiki.example.com"},
		"javascript url":    {"Вики", "javascript:alert(1)"},
		"scheme only":       {"Вики", "https://"},
		"space in url":      {"Вики", "https://wiki.example.com/a b"},
		"line break":        {"Вики", "https://wiki.example.com/\r\nX-Test: 1"},
		"url too long":      {"Вики", longURL},
		"data url":          {"Вики", "data:text/html,<script>alert(1)</script>"},
		"protocol relative": {"Вики", "//wiki.example.com"},
	}

	for name, tc := range cases {
		var settingsErr *SettingsError
		_, err := svc.AddCompanyLink(ctx, 1, 1, tc.title, tc.url)
		if !errors.As(err, &settingsErr) {
			t.Errorf("%s: error = %v, want *SettingsError", name, err)
		}
	}

	links, err := svc.CompanyLinks(ctx, 1)
	if err != nil {
		t.Fatalf("CompanyLinks() = %v", err)
	}
	if len(links) != 2 {
		t.Fatalf("invalid inputs created links: %+v", links)
	}

	if len(store.links) != 2 {
		t.Fatalf("store links = %+v", store.links)
	}
}

func TestCompanyLinkUpdateAndDeleteScopedToCompany(t *testing.T) {
	ctx := context.Background()
	_, svc := newSettingsFixture(t)

	link, err := svc.AddCompanyLink(ctx, 1, 1, "Вики", "https://wiki.example.com")
	if err != nil {
		t.Fatal(err)
	}

	if err := svc.UpdateCompanyLink(ctx, 1, 1, link.ID, "  Новое   имя ", "https://new.example.com"); err != nil {
		t.Fatalf("UpdateCompanyLink() = %v", err)
	}

	links, err := svc.CompanyLinks(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(links) != 1 || links[0].Title != "Новое имя" || links[0].URL != "https://new.example.com" {
		t.Fatalf("updated links = %+v", links)
	}

	var settingsErr *SettingsError
	if err := svc.UpdateCompanyLink(ctx, 1, 2, link.ID, "Чужая", "https://evil.example"); !errors.As(err, &settingsErr) ||
		!strings.Contains(settingsErr.Message, "не найдена") {
		t.Fatalf("update foreign link error = %v, want not found message", err)
	}
	if err := svc.DeleteCompanyLink(ctx, 1, 2, link.ID); !errors.As(err, &settingsErr) ||
		!strings.Contains(settingsErr.Message, "не найдена") {
		t.Fatalf("delete foreign link error = %v, want not found message", err)
	}

	// Validation errors on update must not change the stored link.
	if err := svc.UpdateCompanyLink(ctx, 1, 1, link.ID, "Вики", "javascript:alert(1)"); !errors.As(err, &settingsErr) {
		t.Fatalf("update invalid URL error = %v, want *SettingsError", err)
	}

	links, err = svc.CompanyLinks(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(links) != 1 || links[0].Title != "Новое имя" || links[0].URL != "https://new.example.com" {
		t.Fatalf("links changed after rejected updates = %+v", links)
	}

	if err := svc.DeleteCompanyLink(ctx, 1, 1, link.ID); err != nil {
		t.Fatalf("DeleteCompanyLink() = %v", err)
	}
	if err := svc.DeleteCompanyLink(ctx, 1, 1, link.ID); !errors.As(err, &settingsErr) {
		t.Fatalf("second delete error = %v, want *SettingsError", err)
	}

	links, err = svc.CompanyLinks(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(links) != 0 {
		t.Fatalf("links after delete = %+v", links)
	}
}
