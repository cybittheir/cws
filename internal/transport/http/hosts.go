package http

import (
	"context"
	"net/http"
	"path"
	"strings"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/service"
)

type hostRouteKey struct{}

func hostRouteFrom(ctx context.Context) service.HostRoute {
	route, _ := ctx.Value(hostRouteKey{}).(service.HostRoute)

	return route
}

// companyHostID returns the company bound to the request host; the bool is
// false on every host that is not a company workspace.
func companyHostID(r *http.Request) (int, bool) {
	route := hostRouteFrom(r.Context())

	return route.CompanyID, route.Scope == service.ScopeCompanyApp
}

func onAdminHost(r *http.Request) bool {
	return hostRouteFrom(r.Context()).Scope == service.ScopeAdmin
}

// activeMembershipCompanyID returns companyID if the user is an active member
// of it, otherwise 0.
func activeMembershipCompanyID(user domain.User, companyID int) int {
	for _, membership := range user.Memberships {
		if membership.Active && membership.CompanyID == companyID {
			return companyID
		}
	}

	return 0
}

type hostDecision int

const (
	hostAllow hostDecision = iota
	hostNotFound
	hostRedirectManagement
)

func isSuperPath(p string) bool {
	return p == "/super" || strings.HasPrefix(p, "/super/")
}

func isManagementPath(p string) bool {
	return p == "/management" || strings.HasPrefix(p, "/management/")
}

// decideHost says what a host of the given scope may serve. The company
// workspace never serves the super admin panel, and the admin host never
// serves employee screens.
func decideHost(scope service.HostScope, p string) hostDecision {
	if p == "/healthz" || p == "/favicon.ico" || p == "/integrations/telegram/webhook" {
		return hostAllow
	}

	switch scope {
	case service.ScopeCompanyApp:
		if isSuperPath(p) {
			return hostNotFound
		}

		return hostAllow
	case service.ScopeAdmin:
		switch {
		case p == "/":
			return hostRedirectManagement
		case isSuperPath(p), isManagementPath(p), strings.HasPrefix(p, "/static/"):
			return hostAllow
		}
	}

	return hostNotFound
}

func (h *Handler) hostScope(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		route, err := h.hosts.Route(r.Context(), r.Host)
		if err != nil {
			h.logger.Printf("resolve host %q: %v", r.Host, err)
			http.Error(w, "server error", http.StatusInternalServerError)

			return
		}

		switch decideHost(route.Scope, path.Clean("/"+r.URL.Path)) {
		case hostNotFound:
			http.NotFound(w, r)

			return
		case hostRedirectManagement:
			http.Redirect(w, r, "/management/organizations", http.StatusFound)

			return
		}

		ctx := context.WithValue(r.Context(), hostRouteKey{}, route)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
