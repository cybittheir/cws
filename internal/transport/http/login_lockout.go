package http

import (
	"fmt"
	"net/http"
	"time"
)

func (h *Handler) loginTime() time.Time {
	if h.now != nil {
		return h.now()
	}

	return time.Now()
}

// renderLoginLocked shows the login page while password sign-in is blocked.
// The e-mail link button stays enabled: it is a separate sign-in path and is
// never locked by failed password attempts.
func (h *Handler) renderLoginLocked(
	w http.ResponseWriter,
	r *http.Request,
	email string,
	lockedUntil time.Time,
	now time.Time,
) {
	remaining := lockedUntil.Sub(now)
	minutes := int((remaining + time.Minute - 1) / time.Minute)
	if minutes < 1 {
		minutes = 1
	}

	h.render(w, r, http.StatusTooManyRequests, "login.html", Page{
		Title: "Вход",
		Error: fmt.Sprintf(
			"Слишком много неудачных попыток входа по паролю. Вход по паролю временно заблокирован ещё на %d мин. Войти по ссылке на почту можно как обычно.",
			minutes,
		),
		LoginLocked: true,
		LoginEmail:  email,
	})
}
