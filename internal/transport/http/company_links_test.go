package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"corporate-workspace/internal/domain"
)

func postOrganizationLink(
	t *testing.T,
	id, linkID string,
	form url.Values,
	session domain.SessionContext,
	adminHost bool,
	handler http.HandlerFunc,
) *httptest.ResponseRecorder {
	t.Helper()

	target := "/management/organizations/" + id + "/settings/links"
	if linkID != "" {
		target += "/" + linkID
	}

	r := httptest.NewRequest(http.MethodPost, target, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if linkID != "" {
		r.SetPathValue("linkID", linkID)
	}

	if adminHost {
		r = withAdminHost(r)
	} else {
		r = withCompanyHost(r, 1)
	}

	req := organizationSettingsRequest(r, id, session)
	rec := httptest.NewRecorder()
	handler(rec, req)

	return rec
}

func TestOrganizationLinksManagement(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()
	admin := sessionForUser(testUser())

	add := url.Values{
		"title": {"  Корпоративная вики  "},
		"url":   {"https://wiki.alpha.example"},
	}

	rec := postOrganizationLink(t, "1", "", add, admin, false, h.organizationLinkCreate)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("add status = %d, want 303; body:\n%s", rec.Code, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); location != "/management/organizations/1/settings?status=link-added" {
		t.Errorf("add Location = %q", location)
	}

	links, err := h.store.CompanyLinks(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(links) != 1 || links[0].Title != "Корпоративная вики" ||
		links[0].URL != "https://wiki.alpha.example" {
		t.Fatalf("links after add = %+v", links)
	}
	linkID := links[0].ID

	// Invalid address is rejected and the entered values stay in the form.
	rec = postOrganizationLink(t, "1", "", url.Values{
		"title": {"Плохая ссылка"},
		"url":   {"javascript:alert(1)"},
	}, admin, false, h.organizationLinkCreate)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid add status = %d, want 400", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "полный адрес сайта") {
		t.Error("invalid add response does not show a URL validation message")
	}
	if !strings.Contains(body, "Плохая ссылка") || !strings.Contains(body, "javascript:alert(1)") {
		t.Error("invalid add response must preserve the entered title and URL")
	}

	links, err = h.store.CompanyLinks(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(links) != 1 {
		t.Fatalf("invalid add created a link: %+v", links)
	}

	// The settings page lists the link with edit and delete forms.
	page := httptest.NewRecorder()
	h.organizationSettings(page, organizationSettingsRequest(
		withCompanyHost(httptest.NewRequest(http.MethodGet, "/management/organizations/1/settings", nil), 1),
		"1", admin,
	))
	if page.Code != http.StatusOK {
		t.Fatalf("settings page status = %d, want 200; body:\n%s", page.Code, page.Body.String())
	}
	settingsBody := page.Body.String()
	for _, fragment := range []string{
		"Ссылки на внутренние сайты",
		`name="title"`,
		`name="url"`,
		"Корпоративная вики",
		"https://wiki.alpha.example",
		`action="/management/organizations/1/settings/links/` + strconv.Itoa(linkID) + `/update"`,
		`form="link-delete-` + strconv.Itoa(linkID) + `"`,
		`action="/management/organizations/1/settings/links/` + strconv.Itoa(linkID) + `/delete"`,
	} {
		if !strings.Contains(settingsBody, fragment) {
			t.Errorf("organization settings page does not contain %q", fragment)
		}
	}

	// Update changes the title and address.
	rec = postOrganizationLink(t, "1", strconv.Itoa(linkID), url.Values{
		"title": {"Вики портал"},
		"url":   {"http://wiki2.internal"},
	}, admin, false, h.organizationLinkUpdate)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("update status = %d, want 303; body:\n%s", rec.Code, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); location != "/management/organizations/1/settings?status=link-updated" {
		t.Errorf("update Location = %q", location)
	}

	links, err = h.store.CompanyLinks(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(links) != 1 || links[0].Title != "Вики портал" || links[0].URL != "http://wiki2.internal" {
		t.Fatalf("links after update = %+v", links)
	}

	rec = postOrganizationLink(t, "1", strconv.Itoa(linkID), url.Values{
		"title": {"Вики"},
		"url":   {"ftp://wiki2.internal"},
	}, admin, false, h.organizationLinkUpdate)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid update status = %d, want 400", rec.Code)
	}
	links, err = h.store.CompanyLinks(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if links[0].Title != "Вики портал" || links[0].URL != "http://wiki2.internal" {
		t.Fatalf("invalid update changed the link: %+v", links[0])
	}

	// Another company's link cannot be edited or deleted through company 1.
	foreign, err := h.store.CreateCompanyLink(ctx, 1, 2, "Сайт Беты", "https://beta.example")
	if err != nil {
		t.Fatal(err)
	}

	rec = postOrganizationLink(t, "1", strconv.Itoa(foreign.ID), url.Values{
		"title": {"Чужое"},
		"url":   {"https://evil.example"},
	}, admin, false, h.organizationLinkUpdate)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("foreign update status = %d, want 400", rec.Code)
	}

	rec = postOrganizationLink(t, "1", strconv.Itoa(foreign.ID), url.Values{}, admin, false, h.organizationLinkDelete)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("foreign delete status = %d, want 400", rec.Code)
	}

	otherLinks, err := h.store.CompanyLinks(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(otherLinks) != 1 || otherLinks[0].Title != "Сайт Беты" || otherLinks[0].URL != "https://beta.example" {
		t.Fatalf("foreign link was changed: %+v", otherLinks)
	}

	rec = postOrganizationLink(t, "1", "abc", url.Values{}, admin, false, h.organizationLinkDelete)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("bad link id status = %d, want 404", rec.Code)
	}

	rec = postOrganizationLink(t, "1", strconv.Itoa(linkID), url.Values{}, admin, false, h.organizationLinkDelete)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("delete status = %d, want 303; body:\n%s", rec.Code, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); location != "/management/organizations/1/settings?status=link-deleted" {
		t.Errorf("delete Location = %q", location)
	}

	links, err = h.store.CompanyLinks(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(links) != 0 {
		t.Fatalf("links after delete = %+v", links)
	}
}

func TestOrganizationLinksForbiddenForEmployee(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	employee := sessionForUser(employeeUser())

	rec := postOrganizationLink(t, "1", "", url.Values{
		"title": {"Вики"},
		"url":   {"https://wiki.example.com"},
	}, employee, false, h.organizationLinkCreate)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("employee add status = %d, want 403", rec.Code)
	}

	links, err := h.store.CompanyLinks(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(links) != 0 {
		t.Fatalf("employee created a link: %+v", links)
	}
}

func TestOrganizationLinksSuperAdminOnAdminHost(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	super := sessionForUser(testUser())
	super.IsSystemAdmin = true

	rec := postOrganizationLink(t, "2", "", url.Values{
		"title": {"Портал Беты"},
		"url":   {"https://beta.example"},
	}, super, true, h.organizationLinkCreate)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("super admin add status = %d, want 303; body:\n%s", rec.Code, rec.Body.String())
	}

	links, err := h.store.CompanyLinks(context.Background(), 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(links) != 1 || links[0].Title != "Портал Беты" || links[0].URL != "https://beta.example" {
		t.Fatalf("super admin link = %+v", links)
	}
}

func TestCompanyLinksWidgetShowsConfiguredSitesAndIsolation(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()

	session := sidebarTestSession(t, h, 2)
	if _, ok := sidebarWidgetByTitle(h.sidebarWidgets(ctx, session), "Ссылки"); ok {
		t.Fatal("links widget must be hidden when the company has no links")
	}

	if _, err := h.store.CreateCompanyLink(ctx, 1, 1, "Вики", "https://wiki.alpha.example"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.store.CreateCompanyLink(
		ctx, 1, 1, "HR & <b>", "https://hr.alpha.example/?a=1&b=2",
	); err != nil {
		t.Fatal(err)
	}
	if _, err := h.store.CreateCompanyLink(ctx, 1, 2, "Сайт Беты", "https://beta.example"); err != nil {
		t.Fatal(err)
	}

	widgets := h.sidebarWidgets(ctx, session)
	linksWidget, ok := sidebarWidgetByTitle(widgets, "Ссылки")
	if !ok {
		t.Fatalf("links widget missing: %+v", widgets)
	}
	if len(linksWidget.Items) != 0 {
		t.Fatalf("links widget must use clickable links, got items %v", linksWidget.Items)
	}
	if len(linksWidget.Links) != 2 ||
		linksWidget.Links[0].Title != "Вики" ||
		linksWidget.Links[0].URL != "https://wiki.alpha.example" ||
		linksWidget.Links[1].Title != "HR & <b>" ||
		linksWidget.Links[1].URL != "https://hr.alpha.example/?a=1&b=2" {
		t.Fatalf("links widget entries = %+v", linksWidget.Links)
	}

	req := httptest.NewRequest(http.MethodGet, "/directory", nil)
	req = addTestUser(req, session, "csrf-token")
	rec := httptest.NewRecorder()
	h.directory(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("directory status = %d, want 200; body:\n%s", rec.Code, rec.Body.String())
	}

	body := rec.Body.String()
	for _, fragment := range []string{
		`<small>Ссылки</small>`,
		`<a href="https://wiki.alpha.example" target="_blank" rel="noopener noreferrer">Вики</a>`,
		`<a href="https://hr.alpha.example/?a=1&amp;b=2" target="_blank" rel="noopener noreferrer">HR &amp; &lt;b&gt;</a>`,
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("directory page does not contain %q", fragment)
		}
	}
	if strings.Contains(body, "beta.example") || strings.Contains(body, "Сайт Беты") {
		t.Error("another company's link leaked into the sidebar widget")
	}
}
