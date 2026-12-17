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
	form.Set("default_theme", "light")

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

func TestOrganizationsListAllowsCompanyAdminOwnOrganization(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	req := httptest.NewRequest(http.MethodGet, "/management/organizations", nil)
	req = addTestUser(req, sessionForUser(testUser()), "valid-csrf")

	rec := httptest.NewRecorder()
	h.organizationsList(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf(
			"status = %d, want %d; body:\n%s",
			rec.Code, http.StatusOK, rec.Body.String(),
		)
	}

	body := rec.Body.String()
	if !strings.Contains(body, "ООО «Альфа»") {
		t.Fatalf("expected the company admin's own organization, got:\n%s", body)
	}

	if strings.Contains(body, "ООО «Бета»") {
		t.Fatalf("company admin must not see other organizations, got:\n%s", body)
	}

	if strings.Contains(body, "Новая организация") {
		t.Fatalf("company admin must not be offered organization creation, got:\n%s", body)
	}

	if !strings.Contains(body, "Есть") {
		t.Fatalf("company admin must see that the organization has an administrator, got:\n%s", body)
	}

	if strings.Contains(body, "Нет администратора") {
		t.Fatalf("company admin must not see an empty administrator state, got:\n%s", body)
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

func TestOrganizationEditAccess(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	super := sessionForUser(testUser())
	super.IsSystemAdmin = true

	cases := []struct {
		name string
		id   string
		req  func(*http.Request, domain.SessionContext) *http.Request
		want int
	}{
		{
			"company admin edits own organization",
			"1",
			func(r *http.Request, s domain.SessionContext) *http.Request {
				return addTestUser(withCompanyHost(r, 1), s, "valid-csrf")
			},
			http.StatusOK,
		},
		{
			"company admin cannot edit another organization",
			"2",
			func(r *http.Request, s domain.SessionContext) *http.Request {
				return addTestUser(withCompanyHost(r, 1), s, "valid-csrf")
			},
			http.StatusForbidden,
		},
		{
			"employee cannot edit the organization",
			"1",
			func(r *http.Request, s domain.SessionContext) *http.Request {
				return addTestUser(withCompanyHost(r, 1), s, "valid-csrf")
			},
			http.StatusForbidden,
		},
		{
			"super admin edits any organization",
			"2",
			func(r *http.Request, s domain.SessionContext) *http.Request {
				return addTestUser(withAdminHost(r), s, "valid-csrf")
			},
			http.StatusOK,
		},
	}

	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, "/management/organizations/"+tc.id+"/edit", nil)
		req.SetPathValue("id", tc.id)

		session := sessionForUser(testUser())
		if tc.name == "employee cannot edit the organization" {
			session = sessionForUser(employeeUser())
		}
		if tc.name == "super admin edits any organization" {
			session = super
		}

		rec := httptest.NewRecorder()
		h.organizationEdit(rec, tc.req(req, session))

		if rec.Code != tc.want {
			t.Errorf("%s: status = %d, want %d; body:\n%s", tc.name, rec.Code, tc.want, rec.Body.String())
		}
	}
}

func TestOrganizationUpdateAllowsCompanyAdminOwnOrganization(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	form := organizationForm("ООО «Альфа Новая»")

	req := httptest.NewRequest(
		http.MethodPost,
		"/management/organizations/1/edit",
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetPathValue("id", "1")
	req = addTestUser(withCompanyHost(req, 1), sessionForUser(testUser()), "valid-csrf")

	rec := httptest.NewRecorder()
	h.organizationUpdate(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d; body:\n%s", rec.Code, http.StatusSeeOther, rec.Body.String())
	}

	company, err := h.store.GetCompany(req.Context(), 1)
	if err != nil {
		t.Fatalf("GetCompany() = %v", err)
	}

	if company.Name != "ООО «Альфа Новая»" {
		t.Fatalf("company name = %q, want the updated name", company.Name)
	}
}

func TestOrganizationUpdateAllowsSuperAdminWithLongCyrillicName(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	name := strings.Repeat("А", 80)

	form := organizationForm(name)

	req := httptest.NewRequest(
		http.MethodPost,
		"/management/organizations/1/edit",
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetPathValue("id", "1")

	session := sessionForUser(testUser())
	session.IsSystemAdmin = true
	req = addTestUser(withAdminHost(req), session, "valid-csrf")

	rec := httptest.NewRecorder()
	h.organizationUpdate(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d; body:\n%s", rec.Code, http.StatusSeeOther, rec.Body.String())
	}

	company, err := h.store.GetCompany(req.Context(), 1)
	if err != nil {
		t.Fatalf("GetCompany() = %v", err)
	}

	if company.Name != name {
		t.Fatal("a long Cyrillic organization name was not saved")
	}
}

func TestOrganizationUpdateRejectsCompanyAdminOtherOrganization(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	form := organizationForm("ООО «Чужая»")

	req := httptest.NewRequest(
		http.MethodPost,
		"/management/organizations/2/edit",
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetPathValue("id", "2")
	req = addTestUser(withCompanyHost(req, 1), sessionForUser(testUser()), "valid-csrf")

	rec := httptest.NewRecorder()
	h.organizationUpdate(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d; body:\n%s", rec.Code, http.StatusForbidden, rec.Body.String())
	}

	company, err := h.store.GetCompany(req.Context(), 2)
	if err != nil {
		t.Fatalf("GetCompany() = %v", err)
	}

	if company.Name == "ООО «Чужая»" {
		t.Fatal("company admin changed another organization")
	}
}
