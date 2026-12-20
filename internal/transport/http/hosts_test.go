package http

import (
	"context"
	"net/http"
	"testing"

	"corporate-workspace/internal/service"
)

func TestDecideHost(t *testing.T) {
	cases := []struct {
		scope service.HostScope
		path  string
		want  hostDecision
	}{
		{service.ScopeCompanyApp, "/login", hostAllow},
		{service.ScopeCompanyApp, "/directory", hostAllow},
		{service.ScopeCompanyApp, "/management/organizations", hostAllow},
		{service.ScopeCompanyApp, "/static/styles.css", hostAllow},
		{service.ScopeCompanyApp, "/super/login", hostNotFound},
		{service.ScopeCompanyApp, "/super", hostNotFound},
		{service.ScopeCompanyApp, "/healthz", hostAllow},
		{service.ScopeCompanyApp, "/favicon.ico", hostAllow},
		{service.ScopeCompanyApp, "/integrations/telegram/webhook", hostAllow},

		{service.ScopeAdmin, "/", hostRedirectManagement},
		{service.ScopeAdmin, "/super/login", hostAllow},
		{service.ScopeAdmin, "/super/logout", hostAllow},
		{service.ScopeAdmin, "/management/organizations", hostAllow},
		{service.ScopeAdmin, "/static/styles.css", hostAllow},
		{service.ScopeAdmin, "/healthz", hostAllow},
		{service.ScopeAdmin, "/favicon.ico", hostAllow},
		{service.ScopeAdmin, "/integrations/telegram/webhook", hostAllow},
		{service.ScopeAdmin, "/login", hostNotFound},
		{service.ScopeAdmin, "/directory", hostNotFound},
		{service.ScopeAdmin, "/accounts", hostNotFound},
		{service.ScopeAdmin, "/api/users/search", hostNotFound},
		{service.ScopeAdmin, "/superuser", hostNotFound},

		{service.ScopeCompanyAPI, "/directory", hostNotFound},
		{service.ScopeCompanyAPI, "/healthz", hostAllow},
		{service.ScopeCompanyAPI, "/favicon.ico", hostAllow},
		{service.ScopeCompanyAPI, "/integrations/telegram/webhook", hostAllow},

		{service.ScopeNone, "/login", hostNotFound},
		{service.ScopeNone, "/super/login", hostNotFound},
		{service.ScopeNone, "/static/styles.css", hostNotFound},
		{service.ScopeNone, "/healthz", hostAllow},
		{service.ScopeNone, "/favicon.ico", hostAllow},
		{service.ScopeNone, "/integrations/telegram/webhook", hostAllow},
	}

	for _, tc := range cases {
		if got := decideHost(tc.scope, tc.path); got != tc.want {
			t.Errorf("decideHost(%v, %q) = %v, want %v", tc.scope, tc.path, got, tc.want)
		}
	}
}

// withCompanyHost marks the request as received on the workspace host of the
// given company, as hostScope does in production.
func withCompanyHost(r *http.Request, companyID int) *http.Request {
	ctx := context.WithValue(r.Context(), hostRouteKey{}, service.HostRoute{
		Scope:     service.ScopeCompanyApp,
		CompanyID: companyID,
	})

	return r.WithContext(ctx)
}
