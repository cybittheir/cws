package http

import (
	"context"
	"net/http"
	"strings"
	"time"

	"corporate-workspace/internal/domain"
	sqlstore "corporate-workspace/internal/repository/sqlite"
)

const superCookieName = "cwsuper"

// IsSuperAdmin is used by sidebar.html. Regular users always have ID > 0.
func (p Page) IsSuperAdmin() bool {
	return p.User.ID == 0 && p.User.Email != ""
}

func (h *Handler) superLoginPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, http.StatusOK, "super_login.html", Page{
		Title: "Вход суперадминистратора",
	})
}

func (h *Handler) superLogin(w http.ResponseWriter, r *http.Request) {
	username := strings.TrimSpace(r.FormValue("username"))
	password := r.FormValue("password")

	admin, err := h.store.AuthenticateSuperAdmin(r.Context(), username, password)
	if err != nil {
		h.render(w, r, http.StatusUnauthorized, "super_login.html", Page{
			Title: "Вход суперадминистратора",
			Error: "Неверное имя пользователя или пароль.",
		})
		return
	}

	if err := h.store.DeleteExpiredSuperAdminSessions(r.Context()); err != nil {
		h.logger.Printf("delete expired super admin sessions: %v", err)
	}

	token, err := sqlstore.NewToken()
	if err != nil {
		http.Error(w, "session error", http.StatusInternalServerError)
		return
	}

	csrfToken, err := sqlstore.NewToken()
	if err != nil {
		http.Error(w, "session error", http.StatusInternalServerError)
		return
	}

	ttl := time.Duration(h.cfg.Security.SessionTTLSeconds) * time.Second
	if err := h.store.CreateSuperAdminSession(
		r.Context(), admin.ID, token, csrfToken, ttl,
	); err != nil {
		http.Error(w, "session error", http.StatusInternalServerError)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     superCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   h.cfg.Security.SessionTTLSeconds,
		Secure:   h.cfg.Security.CookieSecure,
	})

	http.Redirect(w, r, "/management/organizations", http.StatusSeeOther)
}

func (h *Handler) superLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(superCookieName); err == nil {
		_ = h.store.DeleteSuperAdminSession(r.Context(), c.Value)
	}

	h.clearSuperCookie(w)
	http.Redirect(w, r, "/super/login", http.StatusSeeOther)
}

func (h *Handler) clearSuperCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     superCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   h.cfg.Security.CookieSecure,
	})
}

// authManagement accepts a super administrator session first and falls back
// to the regular user session. Used for /management/organizations routes.
func (h *Handler) authManagement(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !onAdminHost(r) {
			h.auth(next)(w, r)
			return
		}

		c, err := r.Cookie(superCookieName)
		if err == nil {
			ss, err := h.store.SuperAdminSession(r.Context(), c.Value)
			if err == nil {
				session := domain.SessionContext{
					User: domain.User{
						Name:  ss.Admin.Username,
						Email: ss.Admin.Username,
					},
					IsSystemAdmin: true,
				}

				ctx := context.WithValue(r.Context(), userKey{}, session)
				ctx = context.WithValue(ctx, csrfKey{}, ss.CSRFToken)
				next(w, r.WithContext(ctx))

				return
			}

			h.clearSuperCookie(w)
		}

		http.Redirect(w, r, "/super/login", http.StatusFound)
	}
}
