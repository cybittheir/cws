package http

import (
	"net/http"
	"strings"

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

	telegram := h.telegramConnectView(r.Context(), h.currentUser(r))
	channels := h.notificationChannelsView(r.Context(), h.currentUser(r))
	h.settingsTemplate(w, r, http.StatusOK, notice, "", telegram, channels)
}

func (h *Handler) settingsTemplate(
	w http.ResponseWriter,
	r *http.Request,
	status int,
	notice, message string,
	telegram *TelegramConnectView,
	channels *NotificationChannelsView,
) {
	session := h.currentUser(r)

	companyTheme := domain.DefaultThemeCode
	if session.Company != nil && domain.ValidTheme(session.Company.DefaultTheme) {
		companyTheme = session.Company.DefaultTheme
	}

	h.render(w, r, status, "settings.html", Page{
		Title:             msgSettingsTitle,
		ActivePage:        "settings",
		User:              session.User,
		ActiveCompanyID:   session.ActiveCompanyID,
		Notice:            notice,
		Error:             message,
		Themes:            domain.Themes,
		ThemeInherited:    !domain.ValidTheme(session.User.Theme),
		CompanyTheme:      companyTheme,
		CompanyThemeTitle: domain.ThemeTitle(companyTheme),
		CSRFToken:         h.csrfToken(r),
		CanManage:         h.canManage(session),
		CanManageAccounts: h.canManageAccounts(session),
		Telegram:          telegram,
		Channels:          channels,
	})
}

func (h *Handler) settingsSave(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	theme := r.FormValue("theme")
	if theme != domain.CompanyThemeCode && !domain.ValidTheme(theme) {
		h.settingsTemplate(w, r, http.StatusBadRequest, "", msgInvalidTheme, nil, nil)
		return
	}

	digestBirthdays := r.FormValue("calendar_digest_birthdays") != ""
	digestHolidays := r.FormValue("calendar_digest_holidays") != ""
	digestVacations := r.FormValue("calendar_digest_vacations") != ""

	channels := h.notificationChannelsView(r.Context(), session)

	digestEmail := session.User.CalendarDigestEmail
	digestTelegram := session.User.CalendarDigestTelegram
	digestMattermost := session.User.CalendarDigestMattermost
	if r.FormValue("calendar_digest_channels_present") != "" {
		digestEmail = r.FormValue("calendar_digest_email") != ""
		// Disabled checkboxes are not submitted by the browser. Ignore any
		// forged value for a channel the employee cannot use and keep the
		// stored preference instead.
		if channels.TelegramAvailable {
			digestTelegram = r.FormValue("calendar_digest_telegram") != ""
		}
		if channels.MattermostAvailable {
			digestMattermost = r.FormValue("calendar_digest_mattermost") != ""
		}
	}

	manualChatID := strings.TrimSpace(r.FormValue("telegram_chat_id"))
	if manualChatID != "" && channels.TelegramConfigured &&
		(strings.HasPrefix(manualChatID, "-") || validateTelegramChatID(manualChatID) != nil) {
		telegram := h.telegramConnectView(r.Context(), session)
		h.settingsTemplate(
			w, r, http.StatusBadRequest, "", msgInvalidTelegramChatID, telegram, channels,
		)

		return
	}

	if err := h.store.UpdateUserSettings(
		r.Context(),
		session.User.ID,
		theme,
		digestBirthdays,
		digestHolidays,
		digestVacations,
		digestEmail,
		digestTelegram,
		digestMattermost,
	); err != nil {
		h.logger.Printf("save settings: user=%d: %v", session.User.ID, err)
		h.settingsTemplate(w, r, http.StatusInternalServerError, "", msgSettingsSaveFailed, nil, nil)

		return
	}

	if channels.TelegramConfigured {
		disconnect := session.User.TelegramBotConnected() &&
			r.FormValue("telegram_connected_present") != "" &&
			r.FormValue("telegram_connected") == ""

		switch {
		case disconnect:
			if err := h.store.ClearUserTelegramChatID(r.Context(), session.User.ID); err != nil {
				h.logger.Printf("clear telegram chat id: user=%d: %v", session.User.ID, err)
				h.settingsTemplate(w, r, http.StatusInternalServerError, "", msgSettingsSaveFailed, nil, nil)

				return
			}
		case manualChatID != "":
			if err := h.store.SaveUserTelegramChatID(r.Context(), session.User.ID, manualChatID); err != nil {
				h.logger.Printf("save manual telegram chat id: user=%d: %v", session.User.ID, err)
				h.settingsTemplate(w, r, http.StatusInternalServerError, "", msgSettingsSaveFailed, nil, nil)

				return
			}
		}
	}

	effectiveTheme := theme
	if effectiveTheme == domain.CompanyThemeCode {
		companyTheme := ""
		if session.Company != nil {
			companyTheme = session.Company.DefaultTheme
		}
		effectiveTheme = domain.EffectiveTheme("", companyTheme)
	}

	h.setThemeCookie(w, effectiveTheme)
	http.Redirect(w, r, "/settings?saved=1", http.StatusSeeOther)
}
