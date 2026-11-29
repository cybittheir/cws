package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"corporate-workspace/internal/service"
)

func withAdminHost(r *http.Request) *http.Request {
	ctx := context.WithValue(r.Context(), hostRouteKey{}, service.HostRoute{Scope: service.ScopeAdmin})

	return r.WithContext(ctx)
}

func TestOrganizationSettingsAccess(t *testing.T) {
	h := newTestHandler(&fakeStore{})

	super := testSession()
	super.IsSystemAdmin = true

	cases := []struct {
		name string
		req  func() *http.Request
		want int
	}{
		{"company admin on a company host", func() *http.Request {
			r := httptest.NewRequest(http.MethodGet, "/management/organizations/1/settings", nil)

			return addTestUser(withCompanyHost(r, 1), testSession(), "valid-csrf")
		}, http.StatusForbidden},
		{"system admin role outside the admin host", func() *http.Request {
			r := httptest.NewRequest(http.MethodGet, "/management/organizations/1/settings", nil)

			return addTestUser(withCompanyHost(r, 1), super, "valid-csrf")
		}, http.StatusForbidden},
		{"super admin on the admin host, bad id", func() *http.Request {
			r := httptest.NewRequest(http.MethodGet, "/management/organizations/x/settings", nil)

			return addTestUser(withAdminHost(r), super, "valid-csrf")
		}, http.StatusNotFound},
	}

	for _, tc := range cases {
		rec := httptest.NewRecorder()
		h.organizationSettings(rec, tc.req())

		if rec.Code != tc.want {
			t.Errorf("%s: status = %d, want %d", tc.name, rec.Code, tc.want)
		}
	}
}
