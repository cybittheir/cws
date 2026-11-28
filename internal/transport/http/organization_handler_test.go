package http

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"corporate-workspace/internal/domain"
)

func employeeUser() domain.User {
	employee := testUser()
	employee.Memberships = []domain.Membership{
		{
			CompanyID: 1,
			Role:      domain.RoleEmployee,
			Active:    true,
		},
	}

	return employee
}

func organizationForm(name string) url.Values {
	form := url.Values{}
	form.Set("csrf_token", "valid-csrf")
	form.Set("name", name)
	form.Set("logo_text", "Т")
	form.Set("time_zone", "Asia/Vladivostok")
	form.Set("default_theme", "mist")

	return form
}

func TestOrganizationsListAllowsSuperAdmin(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	req := httptest.NewRequest(http.MethodGet, "/management/organizations", nil)

	session := sessionForUser(testUser())
	session.IsSystemAdmin = true
	req = addTestUser(req, session, "valid-csrf")

	rec := httptest.NewRecorder()
	h.organizationsList(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf(
			"status = %d, want %d; body:\n%s",
			rec.Code, http.StatusOK, rec.Body.String(),
		)
	}

	if !strings.Contains(rec.Body.String(), "Организации") {
		t.Fatalf("expected organizations page, got:\n%s", rec.Body.String())
	}
}

func TestOrganizationsListRejectsCompanyAdmin(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	req := httptest.NewRequest(http.MethodGet, "/management/organizations", nil)
	req = addTestUser(req, sessionForUser(testUser()), "valid-csrf")

	rec := httptest.NewRecorder()
	h.organizationsList(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf(
			"status = %d, want %d; body:\n%s",
			rec.Code, http.StatusForbidden, rec.Body.String(),
		)
	}
}

func TestOrganizationsListRejectsEmployee(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	req := httptest.NewRequest(http.MethodGet, "/management/organizations", nil)
	req = addTestUser(req, sessionForUser(employeeUser()), "valid-csrf")

	rec := httptest.NewRecorder()
	h.organizationsList(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf(
			"status = %d, want %d; body:\n%s",
			rec.Code, http.StatusForbidden, rec.Body.String(),
		)
	}
}

func TestOrganizationCreateAllowsSuperAdmin(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	form := organizationForm("ООО «Тестовая»")

	req := httptest.NewRequest(
		http.MethodPost,
		"/management/organizations/new",
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	session := sessionForUser(testUser())
	session.User.ID = 0
	session.IsSystemAdmin = true
	req = addTestUser(req, session, "valid-csrf")

	rec := httptest.NewRecorder()
	h.organizationCreate(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf(
			"status = %d, want %d; body:\n%s",
			rec.Code, http.StatusSeeOther, rec.Body.String(),
		)
	}

	location := rec.Header().Get("Location")

	if !strings.HasPrefix(location, "/management/organizations/") ||
		!strings.HasSuffix(location, "/admins?status=created") {
		t.Fatalf(
			"Location = %q, want /management/organizations/<id>/admins?status=created",
			location,
		)
	}
}

func TestOrganizationCreateRejectsCompanyAdmin(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	form := organizationForm("ООО «Запрещённая»")

	req := httptest.NewRequest(
		http.MethodPost,
		"/management/organizations/new",
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = addTestUser(req, sessionForUser(testUser()), "valid-csrf")

	rec := httptest.NewRecorder()
	h.organizationCreate(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf(
			"status = %d, want %d; body:\n%s",
			rec.Code, http.StatusForbidden, rec.Body.String(),
		)
	}
}

func TestOrganizationCreateRejectsEmployee(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	form := organizationForm("ООО «Запрещённая»")

	req := httptest.NewRequest(
		http.MethodPost,
		"/management/organizations/new",
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = addTestUser(req, sessionForUser(employeeUser()), "valid-csrf")

	rec := httptest.NewRecorder()
	h.organizationCreate(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf(
			"status = %d, want %d; body:\n%s",
			rec.Code, http.StatusForbidden, rec.Body.String(),
		)
	}
}
