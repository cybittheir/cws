package http

import (
	"net/http"

	"corporate-workspace/internal/domain"
)

const themeCookie = "theme"

func (h *Handler) setThemeCookie(w http.ResponseWriter, theme string) {
	http.SetCookie(w, &http.Cookie{
		Name:     themeCookie,
		Value:    theme,
		Path:     "/",
		MaxAge:   365 * 24 * 60 * 60,
		SameSite: http.SameSiteLaxMode,
	})
}

// syncThemeCookie mirrors the theme stored in the database into a cookie,
// so a new browser or device picks it up without extra requests.
func (h *Handler) syncThemeCookie(w http.ResponseWriter, r *http.Request, theme string) {
	if !domain.ValidTheme(theme) {
		return
	}

	if c, err := r.Cookie(themeCookie); err == nil && c.Value == theme {
		return
	}

	h.setThemeCookie(w, theme)
}

func (h *Handler) settingsPage(w http.ResponseWriter, r *http.Request) {
	notice := ""
	if r.URL.Query().Get("saved") == "1" {
		notice = msgSettingsSaved
	}

	h.settingsTemplate(w, r, http.StatusOK, notice, "")
}

func (h *Handler) settingsTemplate(
	w http.ResponseWriter,
	r *http.Request,
	status int,
	notice, message string,
) {
	session := h.currentUser(r)

	h.render(w, r, status, "settings.html", Page{
		Title:             msgSettingsTitle,
		ActivePage:        "settings",
		User:              session.User,
		ActiveCompanyID:   session.ActiveCompanyID,
		Notice:            notice,
		Error:             message,
		Themes:            domain.Themes,
		CSRFToken:         h.csrfToken(r),
		CanManage:         h.canManage(session),
		CanManageAccounts: h.canManageAccounts(session),
	})
}

func (h *Handler) settingsSave(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	theme := r.FormValue("theme")
	if !domain.ValidTheme(theme) {
		h.settingsTemplate(w, r, http.StatusBadRequest, "", msgInvalidTheme)
		return
	}

	digest := r.FormValue("calendar_digest") != ""

	if err := h.store.UpdateUserSettings(r.Context(), session.User.ID, theme, digest); err != nil {
		h.logger.Printf("save settings: user=%d: %v", session.User.ID, err)
		h.settingsTemplate(w, r, http.StatusInternalServerError, "", msgSettingsSaveFailed)

		return
	}

	h.setThemeCookie(w, theme)
	http.Redirect(w, r, "/settings?saved=1", http.StatusSeeOther)
}
