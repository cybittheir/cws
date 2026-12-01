package http

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
	sqlstore "corporate-workspace/internal/repository/sqlite"
	"corporate-workspace/internal/service"
)

const linkRequestNotice = "Если такой адрес есть в системе, мы отправили на него ссылку для входа. Она действует 15 минут."

func noStore(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
}

// startSession creates a session cookie for a verified user.
func (h *Handler) startSession(w http.ResponseWriter, r *http.Request, userID, companyID int) (string, error) {
	if err := h.store.DeleteExpiredSessions(r.Context()); err != nil {
		h.logger.Printf("delete expired sessions: %v", err)
	}

	token, err := sqlstore.NewToken()
	if err != nil {
		return "", err
	}

	csrfToken, err := sqlstore.NewToken()
	if err != nil {
		return "", err
	}

	ttl := time.Duration(h.cfg.Security.SessionTTLSeconds) * time.Second

	if err := h.store.CreateSession(r.Context(), userID, companyID, token, csrfToken, ttl); err != nil {
		return "", err
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "cw_session",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   h.cfg.Security.SessionTTLSeconds,
		Secure:   h.cfg.Security.CookieSecure,
	})

	return token, nil
}

func (h *Handler) loginLinkRequest(w http.ResponseWriter, r *http.Request) {
	companyID, onCompanyHost := companyHostID(r)
	if !onCompanyHost {
		h.render(w, r, http.StatusBadRequest, "login.html", Page{
			Title: "Вход",
			Error: "Войти по ссылке можно только на адресе вашей организации.",
		})

		return
	}

	if !h.linkLimiter.Allow(clientIP(r), time.Now()) {
		h.render(w, r, http.StatusTooManyRequests, "login.html", Page{
			Title: "Вход",
			Error: "Слишком много запросов. Попробуйте позже.",
		})

		return
	}

	email := strings.TrimSpace(r.FormValue("email"))

	// Sending in the background keeps the response time identical for known
	// and unknown addresses.
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		if err := h.loginLinks.Request(ctx, companyID, email); err != nil {
			h.logger.Printf("login link request: %v", err)
		}
	}()

	h.render(w, r, http.StatusOK, "login.html", Page{Title: "Вход", Notice: linkRequestNotice})
}

func (h *Handler) loginLinkPage(w http.ResponseWriter, r *http.Request) {
	noStore(w)

	token := r.PathValue("token")

	err := h.loginLinks.Check(r.Context(), token)
	if errors.Is(err, repository.ErrLinkInvalid) {
		h.render(w, r, http.StatusGone, "login_link.html", Page{Title: "Вход по ссылке", LinkInvalid: true})

		return
	}

	if err != nil {
		h.logger.Printf("check login link: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)

		return
	}

	h.render(w, r, http.StatusOK, "login_link.html", Page{Title: "Вход по ссылке", LinkToken: token})
}

func (h *Handler) loginLinkSubmit(w http.ResponseWriter, r *http.Request) {
	noStore(w)

	userID, companyID, err := h.loginLinks.Consume(r.Context(), r.PathValue("token"))
	if errors.Is(err, repository.ErrLinkInvalid) {
		h.render(w, r, http.StatusGone, "login_link.html", Page{Title: "Вход по ссылке", LinkInvalid: true})

		return
	}

	if err != nil {
		h.logger.Printf("consume login link: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)

		return
	}

	if hostCompanyID, ok := companyHostID(r); !ok || hostCompanyID != companyID {
		h.render(w, r, http.StatusGone, "login_link.html", Page{Title: "Вход по ссылке", LinkInvalid: true})

		return
	}

	token, err := h.startSession(w, r, userID, companyID)
	if err != nil {
		h.logger.Printf("start session after link: %v", err)
		http.Error(w, "session error", http.StatusInternalServerError)

		return
	}

	if err := h.store.MarkSessionViaLink(r.Context(), token); err != nil {
		h.logger.Printf("mark session via link: %v", err)
	}

	http.Redirect(w, r, "/profile/password", http.StatusSeeOther)
}

func (h *Handler) invitePage(w http.ResponseWriter, r *http.Request) {
	noStore(w)

	token := r.PathValue("token")

	info, ok := h.previewInvite(w, r, token)
	if !ok {
		return
	}

	h.render(w, r, http.StatusOK, "invite.html", Page{
		Title:       "Приглашение",
		LinkToken:   token,
		InviteName:  info.FullName,
		InviteEmail: info.Email,
	})
}

func (h *Handler) previewInvite(
	w http.ResponseWriter,
	r *http.Request,
	token string,
) (repository.InvitationInfo, bool) {
	info, err := h.invitations.Preview(r.Context(), token)

	hostCompanyID, onCompanyHost := companyHostID(r)
	if errors.Is(err, repository.ErrLinkInvalid) || (err == nil && (!onCompanyHost || hostCompanyID != info.CompanyID)) {
		h.render(w, r, http.StatusGone, "invite.html", Page{Title: "Приглашение", LinkInvalid: true})

		return repository.InvitationInfo{}, false
	}

	if err != nil {
		h.logger.Printf("preview invitation: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)

		return repository.InvitationInfo{}, false
	}

	return info, true
}

func (h *Handler) inviteSubmit(w http.ResponseWriter, r *http.Request) {
	noStore(w)

	token := r.PathValue("token")

	info, ok := h.previewInvite(w, r, token)
	if !ok {
		return
	}

	page := Page{Title: "Приглашение", LinkToken: token, InviteName: info.FullName, InviteEmail: info.Email}

	password := r.FormValue("password")
	if password != r.FormValue("password_confirm") {
		page.Error = "Пароли не совпадают."
		h.render(w, r, http.StatusBadRequest, "invite.html", page)

		return
	}

	userID, companyID, err := h.invitations.Accept(r.Context(), token, password)

	switch {
	case errors.Is(err, service.ErrSelfPasswordInvalid):
		page.Error = "Пароль должен быть не короче 8 символов и не длиннее 72 байт."
		h.render(w, r, http.StatusBadRequest, "invite.html", page)

		return
	case errors.Is(err, repository.ErrLinkInvalid):
		h.render(w, r, http.StatusGone, "invite.html", Page{Title: "Приглашение", LinkInvalid: true})

		return
	case err != nil:
		h.logger.Printf("accept invitation: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)

		return
	}

	if _, err := h.startSession(w, r, userID, companyID); err != nil {
		h.logger.Printf("start session after invitation: %v", err)
		http.Redirect(w, r, "/login", http.StatusSeeOther)

		return
	}

	http.Redirect(w, r, "/directory", http.StatusSeeOther)
}

func (h *Handler) ownPasswordPage(w http.ResponseWriter, r *http.Request) {
	session, _ := r.Context().Value(userKey{}).(domain.SessionContext)
	page := Page{
		Title:           "Пароль",
		User:            session.User,
		ActiveCompanyID: session.ActiveCompanyID,
		CSRFToken:       h.csrfToken(r),
	}

	if c, err := r.Cookie("cw_session"); err == nil {
		if viaLink, _ := h.store.SessionViaLink(r.Context(), c.Value); viaLink {
			page.Notice = "Вы вошли по ссылке. Задайте пароль, чтобы входить без писем, или пропустите этот шаг."
		}
	}

	h.render(w, r, http.StatusOK, "own_password.html", page)
}

func (h *Handler) ownPasswordSave(w http.ResponseWriter, r *http.Request) {
	session, _ := r.Context().Value(userKey{}).(domain.SessionContext)
	page := Page{
		Title:           "Пароль",
		User:            session.User,
		ActiveCompanyID: session.ActiveCompanyID,
		CSRFToken:       h.csrfToken(r),
	}

	cookie, err := r.Cookie("cw_session")
	if err != nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)

		return
	}

	password := r.FormValue("password")
	if password != r.FormValue("password_confirm") {
		page.Error = "Пароли не совпадают."
		h.render(w, r, http.StatusBadRequest, "own_password.html", page)

		return
	}

	err = h.loginLinks.SetOwnPassword(r.Context(), session.User.ID, cookie.Value, password)

	switch {
	case errors.Is(err, service.ErrSelfPasswordInvalid):
		page.Error = "Пароль должен быть не короче 8 символов и не длиннее 72 байт."
		h.render(w, r, http.StatusBadRequest, "own_password.html", page)

		return
	case err != nil:
		h.logger.Printf("set own password: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)

		return
	}

	http.Redirect(w, r, "/directory", http.StatusSeeOther)
}

func (h *Handler) accountInvite(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	targetUserID, err := accountIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	result, err := h.invitations.Resend(r.Context(), session, targetUserID)

	outcome := "sent"

	switch {
	case errors.Is(err, repository.ErrLinkTooSoon):
		outcome = "toosoon"
	case err != nil:
		h.accountError(w, err)
		return
	case result.SendError != nil:
		h.logger.Printf("resend invitation: user=%d: %v", targetUserID, result.SendError)

		outcome = "failed"
	case result.Reactivated:
		outcome = "reactivated"
	}

	http.Redirect(
		w, r,
		"/accounts/"+strconv.Itoa(targetUserID)+"/edit?invite="+outcome,
		http.StatusSeeOther,
	)
}
