package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
	"corporate-workspace/internal/service"
)

type switchHostsStore struct {
	repository.Store

	hosts []domain.CompanyHost
}

func (s switchHostsStore) CompanyHosts(_ context.Context, companyID int) ([]domain.CompanyHost, error) {
	var result []domain.CompanyHost

	for _, host := range s.hosts {
		if host.CompanyID == companyID {
			result = append(result, host)
		}
	}

	return result, nil
}

func TestSwitchCompanyRedirectsToCompanyDomain(t *testing.T) {
	store := switchHostsStore{hosts: []domain.CompanyHost{
		{Host: "cs.beta.example", CompanyID: 2, Kind: domain.HostKindApp},
	}}

	h := newTestHandler(store)
	h.hosts = service.NewHostService(store, func(host string) string { return "https://" + host }, nil)

	session := testSession()
	session.User.Memberships = append(session.User.Memberships,
		domain.Membership{CompanyID: 2, Role: domain.RoleCompanyAdmin, Active: true},
		domain.Membership{CompanyID: 3, Role: domain.RoleCompanyAdmin, Active: true},
	)

	cases := []struct {
		form     string
		wantCode int
		wantLoc  string
	}{
		{"company_id=2", http.StatusSeeOther, "https://cs.beta.example/login"},
		{"company_id=1", http.StatusSeeOther, "/directory"},
		{"company_id=3", http.StatusConflict, ""},
		{"company_id=9", http.StatusForbidden, ""},
		{"company_id=abc", http.StatusBadRequest, ""},
	}

	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodPost, "/switch-company", strings.NewReader(tc.form))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req = addTestUser(req, session, "valid-csrf")

		rec := httptest.NewRecorder()
		h.switchCompany(rec, req)

		if rec.Code != tc.wantCode {
			t.Errorf("%s: status = %d, want %d", tc.form, rec.Code, tc.wantCode)
		}

		if got := rec.Header().Get("Location"); got != tc.wantLoc {
			t.Errorf("%s: Location = %q, want %q", tc.form, got, tc.wantLoc)
		}
	}
}
