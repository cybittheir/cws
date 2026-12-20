package http

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"corporate-workspace/internal/config"
	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/version"
)

func newFaviconTestHandler(t *testing.T) *Handler {
	t.Helper()

	return newFormTestHandler(t, testConfig(t, func(cfg *config.Config) {
		cfg.Paths.Uploads = t.TempDir()
	}))
}

func faviconUploadRequest(
	t *testing.T,
	data []byte,
	session domain.SessionContext,
) *http.Request {
	t.Helper()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("favicon", "favicon.ico")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/management/organizations/1/settings/favicon", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.SetPathValue("id", "1")

	return addTestUser(withCompanyHost(req, 1), session, "valid-csrf")
}

func serveTestFavicon(t *testing.T, h *Handler) *httptest.ResponseRecorder {
	t.Helper()

	rec := httptest.NewRecorder()
	h.favicon(rec, httptest.NewRequest(http.MethodGet, "/favicon.ico", nil))

	return rec
}

func renderTestManagement(
	t *testing.T,
	h *Handler,
	target string,
	session domain.SessionContext,
) *httptest.ResponseRecorder {
	t.Helper()

	req := addTestUser(
		withCompanyHost(httptest.NewRequest(http.MethodGet, target, nil), 1),
		session, "valid-csrf",
	)
	rec := httptest.NewRecorder()
	h.management(rec, req)

	return rec
}

func TestFaviconServesDefaultAndCustomAndCanReset(t *testing.T) {
	h := newFaviconTestHandler(t)
	admin := sessionForUser(testUser())

	defaultData, err := assets.ReadFile("web/static/favicon.ico")
	if err != nil {
		t.Fatalf("read embedded favicon: %v", err)
	}
	if !bytes.HasPrefix(defaultData, icoSignature) {
		t.Fatal("embedded default favicon must be an ICO file")
	}

	rec := serveTestFavicon(t, h)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/x-icon" {
		t.Fatalf("default favicon response = %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	if !bytes.Equal(rec.Body.Bytes(), defaultData) {
		t.Fatal("default favicon response does not match the embedded icon")
	}

	page := renderOrganizationSettingsPage(t, h, "/management/organizations/1/settings", admin)
	if page.Code != http.StatusOK {
		t.Fatalf("organization settings page status = %d, want 200; body:\n%s", page.Code, page.Body.String())
	}
	body := page.Body.String()
	for _, fragment := range []string{
		`action="/management/organizations/1/settings/favicon"`,
		`name="favicon"`,
		`enctype="multipart/form-data"`,
		"Favicon сайта",
		"Загрузить favicon",
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("organization settings page does not contain %q", fragment)
		}
	}
	if strings.Contains(body, `/management/organizations/1/settings/favicon/delete`) {
		t.Error("reset form must be hidden when the default favicon is used")
	}

	customICO := append([]byte{0, 0, 1, 0, 1, 0}, []byte("custom-favicon-data")...)
	rec = httptest.NewRecorder()
	h.faviconUpload(rec, faviconUploadRequest(t, customICO, admin))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("ICO upload status = %d, want 303; body:\n%s", rec.Code, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); location != "/management/organizations/1/settings?status=favicon-saved" {
		t.Errorf("ICO upload Location = %q", location)
	}

	rec = serveTestFavicon(t, h)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/x-icon" ||
		!bytes.Equal(rec.Body.Bytes(), customICO) {
		t.Fatalf("custom ICO was not served: %d %q len=%d",
			rec.Code, rec.Header().Get("Content-Type"), rec.Body.Len())
	}

	page = renderOrganizationSettingsPage(t, h, "/management/organizations/1/settings", admin)
	body = page.Body.String()
	for _, fragment := range []string{
		`action="/management/organizations/1/settings/favicon/delete"`,
		"Вернуть стандартный",
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("organization settings page with custom favicon does not contain %q", fragment)
		}
	}

	// A PNG favicon also replaces the icon and is served with the PNG type.
	customPNG := append(append([]byte{}, pngSignature...), []byte("png-favicon-data")...)
	rec = httptest.NewRecorder()
	h.faviconUpload(rec, faviconUploadRequest(t, customPNG, admin))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("PNG upload status = %d, want 303; body:\n%s", rec.Code, rec.Body.String())
	}

	rec = serveTestFavicon(t, h)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" ||
		!bytes.Equal(rec.Body.Bytes(), customPNG) {
		t.Fatalf("custom PNG was not served: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}

	// Invalid files are rejected and do not replace the current icon.
	rec = httptest.NewRecorder()
	h.faviconUpload(rec, faviconUploadRequest(t, []byte("not an icon"), admin))
	if rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), "ICO или PNG") {
		t.Fatalf("invalid favicon status = %d, want 400 with format message", rec.Code)
	}
	rec = serveTestFavicon(t, h)
	if rec.Header().Get("Content-Type") != "image/png" || !bytes.Equal(rec.Body.Bytes(), customPNG) {
		t.Fatal("invalid upload changed the stored favicon")
	}

	// Employees cannot replace or reset the site favicon.
	employee := sessionForUser(employeeUser())
	rec = httptest.NewRecorder()
	h.faviconUpload(rec, faviconUploadRequest(t, customICO, employee))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("employee upload status = %d, want 403", rec.Code)
	}

	deleteReq := httptest.NewRequest(
		http.MethodPost, "/management/organizations/1/settings/favicon/delete", nil,
	)
	deleteReq.SetPathValue("id", "1")
	deleteReq = addTestUser(withCompanyHost(deleteReq, 1), employee, "valid-csrf")
	rec = httptest.NewRecorder()
	h.faviconDelete(rec, deleteReq)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("employee delete status = %d, want 403", rec.Code)
	}

	rec = serveTestFavicon(t, h)
	if !bytes.Equal(rec.Body.Bytes(), customPNG) {
		t.Fatal("employee changed the site favicon")
	}

	deleteReq = httptest.NewRequest(
		http.MethodPost, "/management/organizations/1/settings/favicon/delete", nil,
	)
	deleteReq.SetPathValue("id", "1")
	deleteReq = addTestUser(withCompanyHost(deleteReq, 1), admin, "valid-csrf")
	rec = httptest.NewRecorder()
	h.faviconDelete(rec, deleteReq)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("reset status = %d, want 303; body:\n%s", rec.Code, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); location != "/management/organizations/1/settings?status=favicon-deleted" {
		t.Errorf("reset Location = %q", location)
	}

	rec = serveTestFavicon(t, h)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/x-icon" ||
		!bytes.Equal(rec.Body.Bytes(), defaultData) {
		t.Fatal("reset did not restore the default favicon")
	}

	page = renderOrganizationSettingsPage(
		t, h, "/management/organizations/1/settings?status=favicon-deleted", admin,
	)
	if strings.Contains(page.Body.String(), `/management/organizations/1/settings/favicon/delete`) {
		t.Error("reset form must disappear after restoring the default favicon")
	}
	if !strings.Contains(page.Body.String(), "Восстановлен стандартный favicon.") {
		t.Error("reset notice is missing")
	}
}

func TestPagesLinkFaviconAndFooterShowsVersion(t *testing.T) {
	h := newFaviconTestHandler(t)
	admin := sessionForUser(testUser())

	login := httptest.NewRecorder()
	h.loginPage(login, httptest.NewRequest(http.MethodGet, "/login", nil))
	if !strings.Contains(login.Body.String(), `<link rel="icon" href="/favicon.ico" type="image/x-icon">`) {
		t.Error("login page does not link the favicon")
	}

	page := renderTestManagement(t, h, "/management", admin)
	if page.Code != http.StatusOK {
		t.Fatalf("management page status = %d, want 200", page.Code)
	}
	body := page.Body.String()
	for _, fragment := range []string{
		`<link rel="icon" href="/favicon.ico" type="image/x-icon">`,
		"Corporate Workspace " + version.Current().Full,
		"by ",
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("management page does not contain %q", fragment)
		}
	}

	// The favicon upload form lives in the organization settings area, not on
	// the main management page.
	if strings.Contains(body, `action="/management/favicon"`) ||
		strings.Contains(body, "Favicon сайта") {
		t.Error("management page must not contain the favicon upload area")
	}
	settingsPage := renderOrganizationSettingsPage(
		t, h, "/management/organizations/1/settings", admin,
	)
	if !strings.Contains(settingsPage.Body.String(), `action="/management/organizations/1/settings/favicon"`) {
		t.Error("organization settings page does not contain the favicon upload form")
	}

	health := httptest.NewRecorder()
	h.health(health, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if health.Code != http.StatusOK {
		t.Fatalf("health status = %d, want 200", health.Code)
	}
	var payload map[string]string
	if err := json.Unmarshal(health.Body.Bytes(), &payload); err != nil {
		t.Fatalf("health JSON = %q: %v", health.Body.String(), err)
	}
	if payload["status"] != "ok" || payload["version"] != version.Short() {
		t.Errorf("health payload = %+v", payload)
	}
}
