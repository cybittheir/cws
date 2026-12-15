package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/service"
)

func withAdminHost(r *http.Request) *http.Request {
	ctx := context.WithValue(r.Context(), hostRouteKey{}, service.HostRoute{Scope: service.ScopeAdmin})

	return r.WithContext(ctx)
}

func organizationSettingsRequest(
	r *http.Request,
	id string,
	session domain.SessionContext,
) *http.Request {
	r.SetPathValue("id", id)

	return addTestUser(r, session, "valid-csrf")
}

func TestOrganizationSettingsAccess(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	super := sessionForUser(testUser())
	super.IsSystemAdmin = true

	employee := sessionForUser(employeeUser())

	cases := []struct {
		name string
		req  *http.Request
		want int
	}{
		{
			"company admin manages own organization",
			organizationSettingsRequest(
				withCompanyHost(
					httptest.NewRequest(http.MethodGet, "/management/organizations/1/settings", nil),
					1,
				),
				"1", sessionForUser(testUser()),
			),
			http.StatusOK,
		},
		{
			"company admin cannot manage another organization",
			organizationSettingsRequest(
				withCompanyHost(
					httptest.NewRequest(http.MethodGet, "/management/organizations/2/settings", nil),
					1,
				),
				"2", sessionForUser(testUser()),
			),
			http.StatusForbidden,
		},
		{
			"employee cannot manage the organization",
			organizationSettingsRequest(
				withCompanyHost(
					httptest.NewRequest(http.MethodGet, "/management/organizations/1/settings", nil),
					1,
				),
				"1", employee,
			),
			http.StatusForbidden,
		},
		{
			"system admin role outside the admin host",
			organizationSettingsRequest(
				withCompanyHost(
					httptest.NewRequest(http.MethodGet, "/management/organizations/1/settings", nil),
					1,
				),
				"1", super,
			),
			http.StatusForbidden,
		},
		{
			"super admin manages any organization",
			organizationSettingsRequest(
				withAdminHost(
					httptest.NewRequest(http.MethodGet, "/management/organizations/2/settings", nil),
				),
				"2", super,
			),
			http.StatusOK,
		},
		{
			"super admin on the admin host, bad id",
			organizationSettingsRequest(
				withAdminHost(
					httptest.NewRequest(http.MethodGet, "/management/organizations/x/settings", nil),
				),
				"x", super,
			),
			http.StatusNotFound,
		},
	}

	for _, tc := range cases {
		rec := httptest.NewRecorder()
		h.organizationSettings(rec, tc.req)

		if rec.Code != tc.want {
			t.Errorf("%s: status = %d, want %d; body:\n%s", tc.name, rec.Code, tc.want, rec.Body.String())
		}
	}
}

func TestOrganizationMailSaveStoresDigestSchedule(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	form := url.Values{
		"smtp_security":            {"starttls"},
		"smtp_port":                {"587"},
		"import_max_new":           {"150"},
		"birthday_digest_weekends": {"1"},
		"daily_digest_time":        {"18:30"},
	}

	r := httptest.NewRequest(
		http.MethodPost,
		"/management/organizations/1/settings/mail",
		strings.NewReader(form.Encode()),
	)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	rec := httptest.NewRecorder()
	h.organizationMailSave(rec, organizationSettingsRequest(
		withCompanyHost(r, 1),
		"1", sessionForUser(testUser()),
	))

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d; body:\n%s", rec.Code, http.StatusSeeOther, rec.Body.String())
	}

	settings, err := h.store.CompanySettings(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}

	if !settings.BirthdayDigestWeekends {
		t.Error("birthday digest weekends were not saved")
	}

	if settings.DailyDigestTime != "18:30" {
		t.Errorf("daily digest time = %q, want 18:30", settings.DailyDigestTime)
	}
}
