package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"corporate-workspace/internal/config"
	"corporate-workspace/internal/repository"
)

func setTestMattermostUsername(t *testing.T, h *Handler, userID int, username string) {
	t.Helper()

	ctx := context.Background()
	entry, err := h.store.EmployeeByUser(ctx, 1, userID)
	if err != nil {
		t.Fatalf("EmployeeByUser() = %v", err)
	}

	if _, err := h.store.UpdateOwnContacts(ctx, userID, 1, 1, repository.ContactUpdate{
		MattermostUsername: username,
		Version:            entry.Employee.Version,
	}); err != nil {
		t.Fatalf("UpdateOwnContacts() = %v", err)
	}
}

func TestProfilePageHidesMattermostUntilOrganizationConfiguresIt(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, func(c *config.Config) {
		c.Integrations.MattermostBaseURL = "https://global.example.com"
	}))
	setTestMattermostUsername(t, h, 2, "ivan_mm")

	render := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/profile", nil)
		req = addTestUser(req, tagTestSession(t, h, 2), "valid-csrf")
		rec := httptest.NewRecorder()
		h.profile(rec, req)

		return rec
	}

	rec := render()
	if rec.Code != http.StatusOK {
		t.Fatalf("profile status = %d, want 200; body:\n%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "MATTERMOST") {
		t.Fatalf("Mattermost field must be hidden without organization settings:\n%s", rec.Body.String())
	}

	// Configuring another organization must not enable it for company 1.
	ctx := context.Background()
	other, err := h.store.CompanySettings(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	other.MattermostURL = "https://other.example.com"
	if err := h.store.SaveCompanySettings(ctx, "test", other); err != nil {
		t.Fatal(err)
	}

	rec = render()
	if strings.Contains(rec.Body.String(), "MATTERMOST") {
		t.Fatalf("another organization's Mattermost settings leaked into the profile:\n%s", rec.Body.String())
	}

	configureCompanyMattermost(t, h, "https://mattermost.example.com")
	rec = render()
	if rec.Code != http.StatusOK {
		t.Fatalf("profile status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "MATTERMOST") || !strings.Contains(body, "ivan_mm") {
		t.Fatalf("configured organization must show the Mattermost field:\n%s", body)
	}
	if strings.Contains(body, "other.example.com") || strings.Contains(body, "global.example.com") {
		t.Fatalf("profile used a foreign Mattermost URL:\n%s", body)
	}
}

func TestDirectoryAndEmployeeCardMattermostVisibilityScopedToOrganization(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, func(c *config.Config) {
		c.Integrations.MattermostBaseURL = "https://global.example.com"
	}))
	setTestMattermostUsername(t, h, 2, "ivan_mm")

	session := tagTestSession(t, h, 2)

	renderDirectory := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/directory", nil)
		req = addTestUser(req, session, "csrf-token")
		rec := httptest.NewRecorder()
		h.directory(rec, req)

		return rec
	}
	renderCard := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.employeeCard(rec, employeeCardRequest("2", employeeSession(99)))

		return rec
	}

	rec := renderDirectory()
	if rec.Code != http.StatusOK {
		t.Fatalf("directory status = %d, want 200", rec.Code)
	}
	if body := rec.Body.String(); strings.Contains(body, "ivan_mm") ||
		strings.Contains(body, "mattermost.example.com") {
		t.Fatalf("directory must hide Mattermost without organization settings:\n%s", body)
	}

	rec = renderCard()
	if rec.Code != http.StatusOK {
		t.Fatalf("employee card status = %d, want 200", rec.Code)
	}
	if body := rec.Body.String(); strings.Contains(body, "MATTERMOST") ||
		strings.Contains(body, "ivan_mm") {
		t.Fatalf("employee card must hide Mattermost without organization settings:\n%s", body)
	}

	// Another organization's settings must not affect company 1.
	ctx := context.Background()
	other, err := h.store.CompanySettings(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	other.MattermostURL = "https://other.example.com"
	if err := h.store.SaveCompanySettings(ctx, "test", other); err != nil {
		t.Fatal(err)
	}

	rec = renderDirectory()
	if strings.Contains(rec.Body.String(), "ivan_mm") {
		t.Fatal("another organization's Mattermost settings leaked into the directory")
	}
	rec = renderCard()
	if strings.Contains(rec.Body.String(), "MATTERMOST") {
		t.Fatal("another organization's Mattermost settings leaked into the employee card")
	}

	configureCompanyMattermost(t, h, "https://mattermost.example.com")

	rec = renderDirectory()
	body := rec.Body.String()
	if !strings.Contains(body, `href="mattermost://mattermost.example.com/dc/messages/@ivan_mm"`) {
		t.Fatalf("directory does not link to Mattermost when configured:\n%s", body)
	}
	if strings.Contains(body, "other.example.com") || strings.Contains(body, "global.example.com") {
		t.Fatalf("directory used a foreign Mattermost URL:\n%s", body)
	}

	rec = renderCard()
	body = rec.Body.String()
	if !strings.Contains(body, "MATTERMOST") ||
		!strings.Contains(body, `href="mattermost://mattermost.example.com/dc/messages/@ivan_mm"`) {
		t.Fatalf("employee card does not link to Mattermost when configured:\n%s", body)
	}
}

func TestAccountLinkHidesMattermostWhenDisabled(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, func(c *config.Config) {
		c.Integrations.MattermostBaseURL = "https://global.example.com"
	}))

	req := httptest.NewRequest(http.MethodGet, "/accounts/link", nil)
	req = addTestUser(req, testSession(), "valid-csrf")
	rec := httptest.NewRecorder()
	h.accountLinkNew(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body:\n%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), `name="mattermost_username"`) {
		t.Fatalf("Mattermost field must be hidden:\n%s", rec.Body.String())
	}

	configureCompanyMattermost(t, h, "https://mattermost.example.com")

	req = httptest.NewRequest(http.MethodGet, "/accounts/link", nil)
	req = addTestUser(req, testSession(), "valid-csrf")
	rec = httptest.NewRecorder()
	h.accountLinkNew(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body:\n%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `name="mattermost_username"`) {
		t.Fatalf("Mattermost field must be visible:\n%s", rec.Body.String())
	}
}
