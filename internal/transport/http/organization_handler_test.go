package http

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"corporate-workspace/internal/domain"
)

func TestOrganizationsListAllowsCompanyAdmin(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	req := httptest.NewRequest(
		http.MethodGet,
		"/management/organizations",
		nil,
	)
	req = addTestUser(
		req,
		sessionForUser(testUser()),
		"valid-csrf",
	)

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

func TestOrganizationsListRejectsEmployee(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	employee := testUser()
	employee.Memberships = []domain.Membership{
		{
			CompanyID: 1,
			Role:      domain.RoleEmployee,
			Active:    true,
		},
	}

	req := httptest.NewRequest(
		http.MethodGet,
		"/management/organizations",
		nil,
	)
	req = addTestUser(
		req,
		sessionForUser(employee),
		"valid-csrf",
	)

	rec := httptest.NewRecorder()
	h.organizationsList(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf(
			"status = %d, want %d; body:\n%s",
			rec.Code, http.StatusForbidden, rec.Body.String(),
		)
	}
}

func TestOrganizationCreateAllowsCompanyAdmin(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	form := url.Values{}
	form.Set("csrf_token", "valid-csrf")
	form.Set("name", "ООО «Тестовая»")
	form.Set("logo_text", "Т")
	form.Set("time_zone", "Asia/Vladivostok")
	form.Set("default_theme", "mist")

	req := httptest.NewRequest(
		http.MethodPost,
		"/management/organizations/new",
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	err := h.store.CreateSession(
		req.Context(),
		1,
		1,
		"valid-session",
		"valid-csrf",
		time.Hour,
	)
	if err != nil {
		t.Fatalf("CreateSession() error = %v", err)
	}

	req.AddCookie(&http.Cookie{
		Name:  "cw_session",
		Value: "valid-session",
	})

	req = addTestUser(
		req,
		sessionForUser(testUser()),
		"valid-csrf",
	)

	rec := httptest.NewRecorder()
	h.organizationCreate(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf(
			"status = %d, want %d; body:\n%s",
			rec.Code, http.StatusSeeOther, rec.Body.String(),
		)
	}

	location := rec.Header().Get("Location")
	if location != "/management/organizations?status=created" {
		t.Fatalf(
			"Location = %q, want %q",
			location,
			"/management/organizations?status=created",
		)
	}

	session, err := h.store.Session(req.Context(), "valid-session")
	if err != nil {
		t.Fatalf("Session() error = %v", err)
	}

	if session.ActiveCompanyID == 1 {
		t.Fatalf(
			"ActiveCompanyID = %d, want new company ID",
			session.ActiveCompanyID,
		)
	}
}

func TestOrganizationCreateRejectsEmployee(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	form := url.Values{}
	form.Set("csrf_token", "valid-csrf")
	form.Set("name", "ООО «Запрещённая»")
	form.Set("time_zone", "Asia/Vladivostok")
	form.Set("default_theme", "mist")

	req := httptest.NewRequest(
		http.MethodPost,
		"/management/organizations/new",
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	employee := testUser()
	employee.Memberships = []domain.Membership{
		{
			CompanyID: 1,
			Role:      domain.RoleEmployee,
			Active:    true,
		},
	}

	req = addTestUser(
		req,
		sessionForUser(employee),
		"valid-csrf",
	)

	rec := httptest.NewRecorder()
	h.organizationCreate(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf(
			"status = %d, want %d; body:\n%s",
			rec.Code, http.StatusForbidden, rec.Body.String(),
		)
	}
}
