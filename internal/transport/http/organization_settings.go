package http

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/service"
)

type organizationSettingsView struct {
	Company        domain.Company
	AppHost        string
	PublicURL      string
	Settings       domain.CompanySettings
	LoginPolicy    domain.LoginPolicy
	PhonebookToken string
	YealinkURL     string
	FanvilURL      string
	Links          []domain.CompanyLink
	// LinkTitle and LinkURL preserve the add form after a validation error.
	LinkTitle string
	LinkURL   string

	NotificationTemplate        domain.NotificationTemplate
	NotificationTemplateInfo    domain.NotificationTemplateInfo
	NotificationTemplateOptions []domain.NotificationTemplateInfo
}

// requireSuperAdmin allows only the super admin panel host with a super admin
// session. It guards organization administration that stays with the super
// administrator: creating organizations and assigning their administrators.
func (h *Handler) requireSuperAdmin(
	w http.ResponseWriter,
	r *http.Request,
) (domain.SessionContext, bool) {
	session := h.currentUser(r)

	if !onAdminHost(r) || !session.IsSystemAdmin {
		http.Error(w, "forbidden", http.StatusForbidden)
		return session, false
	}

	return session, true
}

// canManageOrganization reports whether the session may change the given
// organization. System administrators manage every organization; company
// administrators manage only the organization they are currently signed in to.
func (h *Handler) canManageOrganization(
	session domain.SessionContext,
	companyID int,
) bool {
	if session.IsSystemAdmin {
		return true
	}

	if companyID < 1 ||
		session.Membership == nil ||
		!session.Membership.Active ||
		session.Membership.Role != domain.RoleCompanyAdmin {
		return false
	}

	return session.Membership.CompanyID == companyID &&
		session.ActiveCompanyID == companyID
}

// organizationAccess also enforces where the request came from: the super
// administrator works in the admin panel, a company administrator works on
// the host of that same company.
func (h *Handler) organizationAccess(
	session domain.SessionContext,
	r *http.Request,
	companyID int,
) bool {
	if !h.canManageOrganization(session, companyID) {
		return false
	}

	if session.IsSystemAdmin {
		return onAdminHost(r)
	}

	hostCompanyID, onCompanyHost := companyHostID(r)

	return onCompanyHost && hostCompanyID == companyID
}

// requireOrganizationAccess guards organization pages shared by the super
// administrator and the administrator of the organization itself.
func (h *Handler) requireOrganizationAccess(
	w http.ResponseWriter,
	r *http.Request,
	companyID int,
) (domain.SessionContext, bool) {
	session := h.currentUser(r)

	if !h.organizationAccess(session, r, companyID) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return session, false
	}

	return session, true
}

func (h *Handler) loadOrganizationSettings(
	ctx context.Context,
	id int,
) (*organizationSettingsView, error) {
	company, err := h.organizations.Get(ctx, id)
	if err != nil {
		return nil, err
	}

	settings, err := h.settings.Get(ctx, id)
	if err != nil {
		return nil, err
	}

	hosts, err := h.hosts.Hosts(ctx, id)
	if err != nil {
		return nil, err
	}

	loginPolicy, err := h.settings.LoginPolicy(ctx, id)
	if err != nil {
		return nil, err
	}

	links, err := h.store.CompanyLinks(ctx, id)
	if err != nil {
		return nil, err
	}

	view := &organizationSettingsView{
		Company:     company,
		Settings:    settings,
		LoginPolicy: loginPolicy,
		Links:       links,
	}

	if err := h.fillNotificationTemplate(
		ctx, view, domain.NotificationTemplateBirthdays,
	); err != nil {
		return nil, err
	}

	for _, host := range hosts {
		if host.Kind == domain.HostKindApp {
			view.AppHost = host.Host
			view.PublicURL = h.cfg.PublicBaseURL(host.Host)
		}
	}

	token, err := h.store.PhonebookToken(ctx, id)
	if err != nil {
		return nil, err
	}

	view.PhonebookToken = token

	if token != "" && view.PublicURL != "" {
		base := strings.TrimRight(view.PublicURL, "/")
		view.YealinkURL = base + "/phonebook/yealink.xml?token=" + token
		view.FanvilURL = base + "/phonebook/fanvil.xml?token=" + token
	}

	return view, nil
}

func (h *Handler) fillNotificationTemplate(
	ctx context.Context,
	view *organizationSettingsView,
	kind string,
) error {
	info, ok := domain.NotificationTemplateInfoFor(kind)
	if !ok {
		kind = domain.NotificationTemplateBirthdays
		info, _ = domain.NotificationTemplateInfoFor(kind)
	}

	template, err := h.settings.NotificationTemplate(ctx, view.Company.ID, kind)
	if err != nil {
		return err
	}

	view.NotificationTemplate = template
	view.NotificationTemplateInfo = info
	view.NotificationTemplateOptions = domain.NotificationTemplateInfos()

	return nil
}

func (h *Handler) renderOrganizationSettings(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	status int,
	view *organizationSettingsView,
	message, notice string,
) {
	h.render(w, r, status, "organization_settings.html", Page{
		Title:            "Настройки организации: " + view.Company.Name,
		ActivePage:       "management",
		User:             session.User,
		OrgSettings:      view,
		Error:            message,
		Notice:           notice,
		CSRFToken:        h.csrfToken(r),
		IsSystemAdmin:    session.IsSystemAdmin,
		HasCustomFavicon: h.hasCustomFavicon(),
	})
}

func (h *Handler) renderOrganizationNotifications(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	status int,
	view *organizationSettingsView,
	message, notice string,
) {
	h.render(w, r, status, "organization_notifications.html", Page{
		Title:         "Уведомления: " + view.Company.Name,
		ActivePage:    "management",
		User:          session.User,
		OrgSettings:   view,
		Error:         message,
		Notice:        notice,
		CSRFToken:     h.csrfToken(r),
		IsSystemAdmin: session.IsSystemAdmin,
	})
}

func (h *Handler) organizationNotificationsFailure(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	view *organizationSettingsView,
	err error,
) {
	var settingsErr *service.SettingsError

	message := "Не удалось сохранить настройки."
	if errors.As(err, &settingsErr) {
		message = settingsErr.Message
	} else {
		h.logger.Printf("organization notifications: %v", err)
	}

	h.renderOrganizationNotifications(w, r, session, http.StatusBadRequest, view, message, "")
}

func (h *Handler) organizationSettingsFailure(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	view *organizationSettingsView,
	err error,
) {
	var settingsErr *service.SettingsError

	message := "Не удалось сохранить настройки."
	if errors.As(err, &settingsErr) {
		message = settingsErr.Message
	} else {
		h.logger.Printf("organization settings: %v", err)
	}

	h.renderOrganizationSettings(w, r, session, http.StatusBadRequest, view, message, "")
}

func settingsRedirect(w http.ResponseWriter, r *http.Request, id int, status string) {
	http.Redirect(
		w, r,
		"/management/organizations/"+strconv.Itoa(id)+"/settings?status="+status,
		http.StatusSeeOther,
	)
}

func notificationsPath(r *http.Request, session domain.SessionContext, id int) string {
	if !onAdminHost(r) && !session.IsSystemAdmin {
		return "/management/notifications"
	}

	return "/management/organizations/" + strconv.Itoa(id) + "/notifications"
}

func notificationsRedirect(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	id int,
	status string,
) {
	http.Redirect(
		w, r,
		notificationsPath(r, session, id)+"?status="+status,
		http.StatusSeeOther,
	)
}

func notificationNotice(status string) string {
	switch status {
	case "mail-saved":
		return "Настройки почты сохранены."
	case "mattermost-saved":
		return "Настройки Mattermost сохранены."
	case "telegram-saved":
		return "Настройки Telegram сохранены."
	case "template-saved":
		return "Шаблон уведомления сохранён."
	case "mail-sent":
		return "Тестовое письмо отправлено."
	case "telegram-sent":
		return "Тестовое сообщение в Telegram отправлено."
	case "mattermost-sent":
		return "Тестовое сообщение в Mattermost отправлено."
	default:
		return ""
	}
}

func (h *Handler) loadNotificationsView(
	r *http.Request,
	id int,
) (*organizationSettingsView, error) {
	view, err := h.loadOrganizationSettings(r.Context(), id)
	if err != nil {
		return nil, err
	}

	kind := strings.TrimSpace(r.URL.Query().Get("template"))
	if kind == "" {
		kind = domain.NotificationTemplateBirthdays
	}
	if _, ok := domain.NotificationTemplateInfoFor(kind); ok {
		if err := h.fillNotificationTemplate(r.Context(), view, kind); err != nil {
			return nil, err
		}
	}

	return view, nil
}

// notificationsSettings renders the notification management area for the
// active company of a company workspace session.
func (h *Handler) notificationsSettings(w http.ResponseWriter, r *http.Request) {
	if onAdminHost(r) {
		http.Redirect(w, r, "/management/organizations", http.StatusFound)
		return
	}

	session := h.currentUser(r)
	id := session.ActiveCompanyID
	if id <= 0 || !h.organizationAccess(session, r, id) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	view, err := h.loadNotificationsView(r, id)
	if err != nil {
		h.organizationError(w, err)
		return
	}

	h.renderOrganizationNotifications(
		w, r, session, http.StatusOK, view, "",
		notificationNotice(r.URL.Query().Get("status")),
	)
}

// organizationNotifications renders the same area for an explicit organization;
// it is also used by the super administrator on the admin host.
func (h *Handler) organizationNotifications(w http.ResponseWriter, r *http.Request) {
	id, err := organizationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	session, ok := h.requireOrganizationAccess(w, r, id)
	if !ok {
		return
	}

	view, err := h.loadNotificationsView(r, id)
	if err != nil {
		h.organizationError(w, err)
		return
	}

	h.renderOrganizationNotifications(
		w, r, session, http.StatusOK, view, "",
		notificationNotice(r.URL.Query().Get("status")),
	)
}

func formInt(r *http.Request, name string) int {
	raw := strings.TrimSpace(r.FormValue(name))
	if raw == "" {
		return 0
	}

	value, err := strconv.Atoi(raw)
	if err != nil {
		return -1
	}

	return value
}

func (h *Handler) organizationSettings(w http.ResponseWriter, r *http.Request) {
	id, err := organizationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	session, ok := h.requireOrganizationAccess(w, r, id)
	if !ok {
		return
	}

	view, err := h.loadOrganizationSettings(r.Context(), id)
	if err != nil {
		h.organizationError(w, err)
		return
	}

	notice := ""

	switch r.URL.Query().Get("status") {
	case "host-saved":
		notice = "Адрес сайта сохранён."
	case "booking-saved":
		notice = "Шкалы времени бронирований сохранены."
	case "calendars-saved":
		notice = "Подключение календарей сохранено."
	case "login-saved":
		notice = "Правила входа по паролю сохранены."
	case "import-saved":
		notice = "Ограничение на импорт сохранено."
	case "favicon-saved":
		notice = "Favicon сайта обновлён."
	case "favicon-deleted":
		notice = "Восстановлен стандартный favicon."
	case "phonebook-saved":
		notice = "Ссылки справочника обновлены. Старые ссылки больше не работают."
	case "phonebook-disabled":
		notice = "Телефонный справочник выключен."
	case "logo-saved":
		notice = "Логотип организации сохранён."
	case "logo-deleted":
		notice = "Логотип организации удалён."
	case "link-added":
		notice = "Ссылка добавлена."
	case "link-updated":
		notice = "Ссылка сохранена."
	case "link-deleted":
		notice = "Ссылка удалена."
	}

	h.renderOrganizationSettings(w, r, session, http.StatusOK, view, "", notice)
}

func (h *Handler) organizationHostSave(w http.ResponseWriter, r *http.Request) {
	id, err := organizationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	session, ok := h.requireOrganizationAccess(w, r, id)
	if !ok {
		return
	}

	view, err := h.loadOrganizationSettings(r.Context(), id)
	if err != nil {
		h.organizationError(w, err)
		return
	}

	raw := r.FormValue("app_host")

	if err := h.hosts.SetHost(r.Context(), id, domain.HostKindApp, raw); err != nil {
		view.AppHost = strings.TrimSpace(raw)
		view.PublicURL = ""
		h.organizationSettingsFailure(w, r, session, view, err)

		return
	}

	settingsRedirect(w, r, id, "host-saved")
}

func (h *Handler) organizationMailSave(w http.ResponseWriter, r *http.Request) {
	id, err := organizationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	session, ok := h.requireOrganizationAccess(w, r, id)
	if !ok {
		return
	}

	view, err := h.loadOrganizationSettings(r.Context(), id)
	if err != nil {
		h.organizationError(w, err)
		return
	}

	input := service.SettingsInput{
		SMTPEnabled:              r.FormValue("smtp_enabled") == "1",
		SMTPHost:                 r.FormValue("smtp_host"),
		SMTPPort:                 formInt(r, "smtp_port"),
		SMTPSecurity:             r.FormValue("smtp_security"),
		SMTPUsername:             r.FormValue("smtp_username"),
		SMTPPassword:             r.FormValue("smtp_password"),
		ClearPassword:            r.FormValue("clear_password") == "1",
		SMTPFromAddress:          r.FormValue("smtp_from_address"),
		SMTPFromName:             r.FormValue("smtp_from_name"),
		ImportMaxNew:             formInt(r, "import_max_new"),
		BirthdayDigestWeekends:   r.FormValue("birthday_digest_weekends") == "1",
		DailyDigestTime:          r.FormValue("daily_digest_time"),
		BirthdayAdvanceEnabled:   r.FormValue("birthday_advance_enabled") == "1",
		BirthdayAdvanceDays:      formInt(r, "birthday_advance_days"),
		BirthdayAdvanceEveryDay:  formEveryDay(r, "birthday_advance"),
		VacationReminderDays:     formInt(r, "vacation_reminder_days"),
		VacationReminderEveryDay: formEveryDay(r, "vacation_reminder"),
	}

	if err := h.settings.Update(r.Context(), id, session.User.Name, input); err != nil {
		view.Settings.SMTPEnabled = input.SMTPEnabled
		view.Settings.SMTPHost = input.SMTPHost
		view.Settings.SMTPPort = input.SMTPPort
		view.Settings.SMTPSecurity = input.SMTPSecurity
		view.Settings.SMTPUsername = input.SMTPUsername
		view.Settings.SMTPFromAddress = input.SMTPFromAddress
		view.Settings.SMTPFromName = input.SMTPFromName
		view.Settings.ImportMaxNew = input.ImportMaxNew
		view.Settings.BirthdayDigestWeekends = input.BirthdayDigestWeekends
		view.Settings.DailyDigestTime = input.DailyDigestTime
		view.Settings.BirthdayAdvanceEnabled = input.BirthdayAdvanceEnabled
		view.Settings.BirthdayAdvanceDays = input.BirthdayAdvanceDays
		view.Settings.BirthdayAdvanceEveryDay = input.BirthdayAdvanceEveryDay
		view.Settings.VacationReminderDays = input.VacationReminderDays
		view.Settings.VacationReminderEveryDay = input.VacationReminderEveryDay
		h.organizationNotificationsFailure(w, r, session, view, err)

		return
	}

	notificationsRedirect(w, r, session, id, "mail-saved")
}

func (h *Handler) organizationImportLimitSave(w http.ResponseWriter, r *http.Request) {
	id, err := organizationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	session, ok := h.requireOrganizationAccess(w, r, id)
	if !ok {
		return
	}

	view, err := h.loadOrganizationSettings(r.Context(), id)
	if err != nil {
		h.organizationError(w, err)
		return
	}

	limit := formInt(r, "import_max_new")
	if err := h.settings.UpdateImportLimit(r.Context(), id, session.User.Name, limit); err != nil {
		view.Settings.ImportMaxNew = limit
		h.organizationSettingsFailure(w, r, session, view, err)

		return
	}

	settingsRedirect(w, r, id, "import-saved")
}

func formEveryDay(r *http.Request, prefix string) bool {
	if r.FormValue(prefix+"_every_day") != "" {
		return true
	}

	switch r.FormValue(prefix + "_mode") {
	case "daily", "every_day", "everyday":
		return true
	default:
		return false
	}
}

func (h *Handler) organizationMattermostSave(w http.ResponseWriter, r *http.Request) {
	id, err := organizationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	session, ok := h.requireOrganizationAccess(w, r, id)
	if !ok {
		return
	}

	view, err := h.loadOrganizationSettings(r.Context(), id)
	if err != nil {
		h.organizationError(w, err)
		return
	}

	input := service.MattermostInput{
		URL:        r.FormValue("mattermost_url"),
		Token:      r.FormValue("mattermost_token"),
		ClearToken: r.FormValue("clear_mattermost_token") == "1",
	}

	if err := h.settings.UpdateMattermost(r.Context(), id, session.User.Name, input); err != nil {
		view.Settings.MattermostURL = strings.TrimRight(strings.TrimSpace(input.URL), "/")
		h.organizationNotificationsFailure(w, r, session, view, err)

		return
	}

	notificationsRedirect(w, r, session, id, "mattermost-saved")
}

func (h *Handler) organizationTelegramSave(w http.ResponseWriter, r *http.Request) {
	id, err := organizationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	session, ok := h.requireOrganizationAccess(w, r, id)
	if !ok {
		return
	}

	view, err := h.loadOrganizationSettings(r.Context(), id)
	if err != nil {
		h.organizationError(w, err)
		return
	}

	input := service.TelegramInput{
		URL:            r.FormValue("telegram_proxy_url"),
		Token:          r.FormValue("telegram_token"),
		ClearToken:     r.FormValue("clear_telegram_token") == "1",
		BotName:        r.FormValue("telegram_bot_name"),
		CodeTTLMinutes: formInt(r, "telegram_code_ttl_minutes"),
	}

	if err := h.settings.UpdateTelegram(
		r.Context(), id, session.User.Name, input,
	); err != nil {
		view.Settings.TelegramProxyURL = strings.TrimSpace(input.URL)
		view.Settings.TelegramBotName = service.NormalizeTelegramBotName(input.BotName)
		if input.CodeTTLMinutes > 0 {
			view.Settings.TelegramCodeTTLMinutes = input.CodeTTLMinutes
		}
		h.organizationNotificationsFailure(w, r, session, view, err)

		return
	}

	notificationsRedirect(w, r, session, id, "telegram-saved")
}

func (h *Handler) organizationNotificationTemplateSave(
	w http.ResponseWriter,
	r *http.Request,
) {
	id, err := organizationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	session, ok := h.requireOrganizationAccess(w, r, id)
	if !ok {
		return
	}

	view, err := h.loadOrganizationSettings(r.Context(), id)
	if err != nil {
		h.organizationError(w, err)
		return
	}

	kind := strings.TrimSpace(r.FormValue("template"))
	subject := r.FormValue("subject")
	body := r.FormValue("body")

	if err := h.settings.UpdateNotificationTemplate(
		r.Context(), session.User.ID, id, kind, subject, body,
	); err != nil {
		if info, ok := domain.NotificationTemplateInfoFor(kind); ok {
			view.NotificationTemplate = domain.NotificationTemplate{
				CompanyID: id,
				Kind:      kind,
				Subject:   subject,
				Body:      body,
			}
			view.NotificationTemplateInfo = info
		}
		h.organizationNotificationsFailure(w, r, session, view, err)

		return
	}

	http.Redirect(
		w, r,
		notificationsPath(r, session, id)+"?template="+
			url.QueryEscape(kind)+"&status=template-saved#notification-templates",
		http.StatusSeeOther,
	)
}

func companyLinkIDFromPath(r *http.Request) (int, error) {
	id, err := strconv.Atoi(r.PathValue("linkID"))
	if err != nil || id < 1 {
		return 0, errors.New("invalid company link id")
	}

	return id, nil
}

func (h *Handler) organizationLinkCreate(w http.ResponseWriter, r *http.Request) {
	id, err := organizationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	session, ok := h.requireOrganizationAccess(w, r, id)
	if !ok {
		return
	}

	view, err := h.loadOrganizationSettings(r.Context(), id)
	if err != nil {
		h.organizationError(w, err)
		return
	}

	title := r.FormValue("title")
	rawURL := r.FormValue("url")

	if _, err := h.settings.AddCompanyLink(
		r.Context(), session.User.ID, id, title, rawURL,
	); err != nil {
		view.LinkTitle = strings.TrimSpace(title)
		view.LinkURL = strings.TrimSpace(rawURL)
		h.organizationSettingsFailure(w, r, session, view, err)

		return
	}

	settingsRedirect(w, r, id, "link-added")
}

func (h *Handler) organizationLinkUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := organizationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	linkID, err := companyLinkIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	session, ok := h.requireOrganizationAccess(w, r, id)
	if !ok {
		return
	}

	view, err := h.loadOrganizationSettings(r.Context(), id)
	if err != nil {
		h.organizationError(w, err)
		return
	}

	if err := h.settings.UpdateCompanyLink(
		r.Context(), session.User.ID, id, linkID,
		r.FormValue("title"), r.FormValue("url"),
	); err != nil {
		h.organizationSettingsFailure(w, r, session, view, err)

		return
	}

	settingsRedirect(w, r, id, "link-updated")
}

func (h *Handler) organizationLinkDelete(w http.ResponseWriter, r *http.Request) {
	id, err := organizationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	linkID, err := companyLinkIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	session, ok := h.requireOrganizationAccess(w, r, id)
	if !ok {
		return
	}

	view, err := h.loadOrganizationSettings(r.Context(), id)
	if err != nil {
		h.organizationError(w, err)
		return
	}

	if err := h.settings.DeleteCompanyLink(
		r.Context(), session.User.ID, id, linkID,
	); err != nil {
		h.organizationSettingsFailure(w, r, session, view, err)

		return
	}

	settingsRedirect(w, r, id, "link-deleted")
}

func (h *Handler) organizationBookingSave(w http.ResponseWriter, r *http.Request) {
	id, err := organizationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	session, ok := h.requireOrganizationAccess(w, r, id)
	if !ok {
		return
	}

	view, err := h.loadOrganizationSettings(r.Context(), id)
	if err != nil {
		h.organizationError(w, err)
		return
	}

	input := service.BookingScalesInput{
		CarStartTime:              r.FormValue("car_booking_start_time"),
		CarEndTime:                r.FormValue("car_booking_end_time"),
		CarStepMinutes:            formInt(r, "car_booking_step_minutes"),
		CarDefaultDurationMinutes: formInt(r, "car_booking_default_duration_minutes"),
		MeetingRoomStartTime:      r.FormValue("meeting_room_booking_start_time"),
		MeetingRoomEndTime:        r.FormValue("meeting_room_booking_end_time"),
		MeetingRoomStepMinutes:    formInt(r, "meeting_room_booking_step_minutes"),
		MeetingRoomDefaultDurationMinutes: formInt(
			r, "meeting_room_booking_default_duration_minutes",
		),
	}

	// Disabled booking calendars hide their scale fields. Preserve the stored
	// values of a disabled resource so saving the enabled resource's scale
	// keeps passing validation and does not change hidden settings.
	if !view.Settings.CarBookingEnabled {
		input.CarStartTime = view.Settings.CarBookingStartTime
		input.CarEndTime = view.Settings.CarBookingEndTime
		input.CarStepMinutes = view.Settings.CarBookingStepMinutes
		input.CarDefaultDurationMinutes = view.Settings.CarBookingDefaultDurationMinutes
	}
	if !view.Settings.MeetingRoomBookingEnabled {
		input.MeetingRoomStartTime = view.Settings.MeetingRoomBookingStartTime
		input.MeetingRoomEndTime = view.Settings.MeetingRoomBookingEndTime
		input.MeetingRoomStepMinutes = view.Settings.MeetingRoomBookingStepMinutes
		input.MeetingRoomDefaultDurationMinutes = view.Settings.MeetingRoomBookingDefaultDurationMinutes
	}

	if err := h.settings.UpdateBookingScales(r.Context(), id, session.User.Name, input); err != nil {
		view.Settings.CarBookingStartTime = strings.TrimSpace(input.CarStartTime)
		view.Settings.CarBookingEndTime = strings.TrimSpace(input.CarEndTime)
		view.Settings.CarBookingStepMinutes = input.CarStepMinutes
		view.Settings.CarBookingDefaultDurationMinutes = input.CarDefaultDurationMinutes
		view.Settings.MeetingRoomBookingStartTime = strings.TrimSpace(input.MeetingRoomStartTime)
		view.Settings.MeetingRoomBookingEndTime = strings.TrimSpace(input.MeetingRoomEndTime)
		view.Settings.MeetingRoomBookingStepMinutes = input.MeetingRoomStepMinutes
		view.Settings.MeetingRoomBookingDefaultDurationMinutes = input.MeetingRoomDefaultDurationMinutes
		h.organizationSettingsFailure(w, r, session, view, err)

		return
	}

	settingsRedirect(w, r, id, "booking-saved")
}

func (h *Handler) organizationCalendarsSave(w http.ResponseWriter, r *http.Request) {
	id, err := organizationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	session, ok := h.requireOrganizationAccess(w, r, id)
	if !ok {
		return
	}

	view, err := h.loadOrganizationSettings(r.Context(), id)
	if err != nil {
		h.organizationError(w, err)
		return
	}

	input := service.CalendarModulesInput{
		CarBookingEnabled:         r.FormValue("car_booking_enabled") == "1",
		MeetingRoomBookingEnabled: r.FormValue("meeting_room_booking_enabled") == "1",
		DutiesEnabled:             r.FormValue("duties_enabled") == "1",
	}

	if err := h.settings.UpdateCalendarModules(
		r.Context(), id, session.User.Name, input,
	); err != nil {
		view.Settings.CarBookingEnabled = input.CarBookingEnabled
		view.Settings.MeetingRoomBookingEnabled = input.MeetingRoomBookingEnabled
		view.Settings.DutiesEnabled = input.DutiesEnabled
		h.organizationSettingsFailure(w, r, session, view, err)

		return
	}

	settingsRedirect(w, r, id, "calendars-saved")
}

func (h *Handler) organizationLoginPolicySave(w http.ResponseWriter, r *http.Request) {
	id, err := organizationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	session, ok := h.requireOrganizationAccess(w, r, id)
	if !ok {
		return
	}

	view, err := h.loadOrganizationSettings(r.Context(), id)
	if err != nil {
		h.organizationError(w, err)
		return
	}

	input := service.SecuritySettingsInput{
		MaxFailedAttempts: formInt(r, "login_max_failed_attempts"),
		LockoutMinutes:    formInt(r, "login_lockout_minutes"),
	}

	if err := h.settings.UpdateLoginPolicy(
		r.Context(), id, session.User.Name, input,
	); err != nil {
		view.LoginPolicy = domain.LoginPolicy{
			CompanyID:         id,
			MaxFailedAttempts: input.MaxFailedAttempts,
			LockoutMinutes:    input.LockoutMinutes,
		}
		h.organizationSettingsFailure(w, r, session, view, err)

		return
	}

	settingsRedirect(w, r, id, "login-saved")
}

func (h *Handler) organizationMailTest(w http.ResponseWriter, r *http.Request) {
	id, err := organizationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	session, ok := h.requireOrganizationAccess(w, r, id)
	if !ok {
		return
	}

	view, err := h.loadOrganizationSettings(r.Context(), id)
	if err != nil {
		h.organizationError(w, err)
		return
	}

	if err := h.settings.SendTest(r.Context(), id, r.FormValue("to")); err != nil {
		message := "Не удалось отправить письмо: " + err.Error()

		if errors.Is(err, service.ErrSMTPNotConfigured) {
			message = "Отправка почты выключена: включите и сохраните настройки SMTP."
		}

		if runes := []rune(message); len(runes) > 300 {
			message = string(runes[:300]) + "…"
		}

		h.renderOrganizationNotifications(w, r, session, http.StatusBadRequest, view, message, "")

		return
	}

	notificationsRedirect(w, r, session, id, "mail-sent")
}

func (h *Handler) organizationTelegramTest(w http.ResponseWriter, r *http.Request) {
	id, err := organizationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	session, ok := h.requireOrganizationAccess(w, r, id)
	if !ok {
		return
	}

	view, err := h.loadOrganizationSettings(r.Context(), id)
	if err != nil {
		h.organizationError(w, err)
		return
	}

	chatID := strings.TrimSpace(r.FormValue("chat_id"))
	if chatID == "" || validateTelegramChatID(chatID) != nil {
		h.renderOrganizationNotifications(
			w, r, session, http.StatusBadRequest, view,
			"Укажите корректный числовой chat ID получателя.", "",
		)

		return
	}

	if err := h.settings.SendTelegram(
		r.Context(), id, chatID,
		"Тестовое сообщение Corporate Workspace. Если вы видите его, настройки Telegram работают.",
	); err != nil {
		message := "Не удалось отправить сообщение в Telegram: " + err.Error()

		if errors.Is(err, service.ErrTelegramNotConfigured) {
			message = "Отправка в Telegram не настроена: укажите и сохраните токен бота (и URL прокси, если используется)."
		}

		if runes := []rune(message); len(runes) > 300 {
			message = string(runes[:300]) + "…"
		}

		h.renderOrganizationNotifications(w, r, session, http.StatusBadRequest, view, message, "")

		return
	}

	notificationsRedirect(w, r, session, id, "telegram-sent")
}

func (h *Handler) organizationMattermostTest(w http.ResponseWriter, r *http.Request) {
	id, err := organizationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	session, ok := h.requireOrganizationAccess(w, r, id)
	if !ok {
		return
	}

	view, err := h.loadOrganizationSettings(r.Context(), id)
	if err != nil {
		h.organizationError(w, err)
		return
	}

	username := strings.TrimSpace(r.FormValue("username"))
	if username == "" || validateMessengerUsername(username) != nil {
		h.renderOrganizationNotifications(
			w, r, session, http.StatusBadRequest, view,
			"Укажите корректный никнейм получателя Mattermost без @.", "",
		)

		return
	}

	if err := h.settings.SendMattermost(
		r.Context(), id, username,
		"Тестовое сообщение Corporate Workspace. Если вы видите его, настройки Mattermost работают.",
	); err != nil {
		message := "Не удалось отправить сообщение в Mattermost: " + err.Error()

		if errors.Is(err, service.ErrMattermostNotConfigured) {
			message = "Отправка в Mattermost не настроена: укажите и сохраните URL сервера и токен бота."
		}

		if runes := []rune(message); len(runes) > 300 {
			message = string(runes[:300]) + "…"
		}

		h.renderOrganizationNotifications(w, r, session, http.StatusBadRequest, view, message, "")

		return
	}

	notificationsRedirect(w, r, session, id, "mattermost-sent")
}
