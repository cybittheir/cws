package http

import (
	"context"
	"errors"
	"net/http"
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
	PhonebookToken string
	YealinkURL     string
	FanvilURL      string
}

// requireSuperAdmin allows only the super admin panel host with a super admin
// session: these pages hold domains and mail credentials.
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

	view := &organizationSettingsView{Company: company, Settings: settings}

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

func (h *Handler) renderOrganizationSettings(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	status int,
	view *organizationSettingsView,
	message, notice string,
) {
	h.render(w, r, status, "organization_settings.html", Page{
		Title:         "Адрес и почта: " + view.Company.Name,
		ActivePage:    "management",
		User:          session.User,
		OrgSettings:   view,
		Error:         message,
		Notice:        notice,
		CSRFToken:     h.csrfToken(r),
		IsSystemAdmin: session.IsSystemAdmin,
	})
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
	session, ok := h.requireSuperAdmin(w, r)
	if !ok {
		return
	}

	id, err := organizationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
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
	case "mail-saved":
		notice = "Настройки почты сохранены."
	case "mail-sent":
		notice = "Тестовое письмо отправлено."
	case "phonebook-saved":
		notice = "Ссылки справочника обновлены. Старые ссылки больше не работают."
	case "phonebook-disabled":
		notice = "Телефонный справочник выключен."
	}

	h.renderOrganizationSettings(w, r, session, http.StatusOK, view, "", notice)
}

func (h *Handler) organizationHostSave(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireSuperAdmin(w, r)
	if !ok {
		return
	}

	id, err := organizationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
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
	session, ok := h.requireSuperAdmin(w, r)
	if !ok {
		return
	}

	id, err := organizationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	view, err := h.loadOrganizationSettings(r.Context(), id)
	if err != nil {
		h.organizationError(w, err)
		return
	}

	input := service.SettingsInput{
		SMTPEnabled:     r.FormValue("smtp_enabled") == "1",
		SMTPHost:        r.FormValue("smtp_host"),
		SMTPPort:        formInt(r, "smtp_port"),
		SMTPSecurity:    r.FormValue("smtp_security"),
		SMTPUsername:    r.FormValue("smtp_username"),
		SMTPPassword:    r.FormValue("smtp_password"),
		ClearPassword:   r.FormValue("clear_password") == "1",
		SMTPFromAddress: r.FormValue("smtp_from_address"),
		SMTPFromName:    r.FormValue("smtp_from_name"),
		ImportMaxNew:    formInt(r, "import_max_new"),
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
		h.organizationSettingsFailure(w, r, session, view, err)

		return
	}

	settingsRedirect(w, r, id, "mail-saved")
}

func (h *Handler) organizationMailTest(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireSuperAdmin(w, r)
	if !ok {
		return
	}

	id, err := organizationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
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

		h.renderOrganizationSettings(w, r, session, http.StatusBadRequest, view, message, "")

		return
	}

	settingsRedirect(w, r, id, "mail-sent")
}
