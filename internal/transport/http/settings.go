package http

import (
	"errors"
	"net/http"
	"strings"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/service"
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
	switch r.URL.Query().Get("saved") {
	case "1":
		notice = msgSettingsSaved
	}
	switch r.URL.Query().Get("test") {
	case "email":
		notice = "Тестовое письмо отправлено."
	case "telegram":
		notice = "Тестовое сообщение в Telegram отправлено."
	case "mattermost":
		notice = "Тестовое сообщение в Mattermost отправлено."
	}

	telegram := h.telegramConnectView(r.Context(), h.currentUser(r))
	channels := h.notificationChannelsView(r.Context(), h.currentUser(r))
	h.settingsTemplate(w, r, http.StatusOK, notice, "", telegram, channels)
}

func (h *Handler) settingsTestError(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	status int,
	message string,
) {
	telegram := h.telegramConnectView(r.Context(), session)
	channels := h.notificationChannelsView(r.Context(), session)
	h.settingsTemplate(w, r, status, "", message, telegram, channels)
}

func (h *Handler) settingsTestEmail(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)
	channels := h.notificationChannelsView(r.Context(), session)
	if !channels.EmailAvailable {
		h.settingsTestError(w, r, session, http.StatusBadRequest,
			"Почта не настроена: включите и сохраните SMTP в управлении уведомлениями.")
		return
	}
	user, err := h.store.UserByID(r.Context(), session.User.ID)
	if err != nil || strings.TrimSpace(user.Email) == "" {
		h.settingsTestError(w, r, session, http.StatusBadRequest,
			"У вашей учётной записи не указан email для получения тестового письма.")
		return
	}
	if err := h.settings.SendTest(r.Context(), session.ActiveCompanyID, user.Email); err != nil {
		message := "Не удалось отправить тестовое письмо: " + err.Error()
		if runes := []rune(message); len(runes) > 300 {
			message = string(runes[:300]) + "…"
		}
		h.settingsTestError(w, r, session, http.StatusBadRequest, message)
		return
	}
	http.Redirect(w, r, "/settings?test=email", http.StatusSeeOther)
}

func (h *Handler) settingsTestTelegram(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)
	channels := h.notificationChannelsView(r.Context(), session)
	if !channels.TelegramAvailable {
		h.settingsTestError(w, r, session, http.StatusBadRequest,
			"Telegram не подключён: подключите бота уведомлений и сохраните chat ID.")
		return
	}
	user, err := h.store.UserByID(r.Context(), session.User.ID)
	if err != nil || !user.TelegramBotConnected() {
		h.settingsTestError(w, r, session, http.StatusBadRequest,
			"Telegram не подключён: подключите бота уведомлений и сохраните chat ID.")
		return
	}
	if err := h.settings.SendTelegram(
		r.Context(), session.ActiveCompanyID, user.TelegramChatID,
		"Тестовое сообщение Corporate Workspace. Если вы видите его, настройки Telegram работают.",
	); err != nil {
		message := "Не удалось отправить сообщение в Telegram: " + err.Error()
		if errors.Is(err, service.ErrTelegramNotConfigured) {
			message = "Отправка в Telegram не настроена: укажите и сохраните токен бота (и URL прокси, если используется)."
		}
		if runes := []rune(message); len(runes) > 300 {
			message = string(runes[:300]) + "…"
		}
		h.settingsTestError(w, r, session, http.StatusBadRequest, message)
		return
	}
	http.Redirect(w, r, "/settings?test=telegram", http.StatusSeeOther)
}

func (h *Handler) settingsTestMattermost(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)
	channels := h.notificationChannelsView(r.Context(), session)
	if !channels.MattermostAvailable {
		h.settingsTestError(w, r, session, http.StatusBadRequest,
			"Mattermost не настроен: укажите сервер и токен в управлении уведомлениями, а также никнейм в профиле.")
		return
	}
	entry, err := h.store.EmployeeByUser(r.Context(), session.ActiveCompanyID, session.User.ID)
	if err != nil || strings.TrimSpace(entry.Employee.MattermostUsername) == "" {
		h.settingsTestError(w, r, session, http.StatusBadRequest,
			"Mattermost не настроен: укажите никнейм Mattermost в профиле.")
		return
	}
	if err := h.settings.SendMattermost(
		r.Context(), session.ActiveCompanyID, entry.Employee.MattermostUsername,
		"Тестовое сообщение Corporate Workspace. Если вы видите его, настройки Mattermost работают.",
	); err != nil {
		message := "Не удалось отправить сообщение в Mattermost: " + err.Error()
		if errors.Is(err, service.ErrMattermostNotConfigured) {
			message = "Отправка в Mattermost не настроена: укажите и сохраните URL сервера и токен бота."
		}
		if runes := []rune(message); len(runes) > 300 {
			message = string(runes[:300]) + "…"
		}
		h.settingsTestError(w, r, session, http.StatusBadRequest, message)
		return
	}
	http.Redirect(w, r, "/settings?test=mattermost", http.StatusSeeOther)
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
	dutyNotifyDayBefore := r.FormValue("duty_notify_day_before") != ""
	dutyNotifyHourBefore := r.FormValue("duty_notify_hour_before") != ""
	dutyNotifyDepartmentDaily := r.FormValue("duty_notify_department_daily") != ""
	sidebarWidgets := session.User.SidebarWidgetsEnabled
	if r.FormValue("sidebar_widgets_present") != "" {
		sidebarWidgets = r.FormValue("sidebar_widgets_enabled") != ""
	}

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
		sidebarWidgets,
		dutyNotifyDayBefore,
		dutyNotifyHourBefore,
		dutyNotifyDepartmentDaily,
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
