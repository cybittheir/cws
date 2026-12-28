package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"corporate-workspace/internal/domain"
)

func postOrganizationTemplateSave(
	t *testing.T,
	id string,
	form url.Values,
	session domain.SessionContext,
	adminHost bool,
	handler http.HandlerFunc,
) *httptest.ResponseRecorder {
	t.Helper()

	r := httptest.NewRequest(
		http.MethodPost,
		"/management/organizations/"+id+"/settings/templates",
		strings.NewReader(form.Encode()),
	)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	if adminHost {
		r = withAdminHost(r)
	} else {
		r = withCompanyHost(r, 1)
	}

	rec := httptest.NewRecorder()
	handler(rec, organizationSettingsRequest(r, id, session))

	return rec
}

func renderOrganizationSettingsPage(
	t *testing.T,
	h *Handler,
	target string,
	session domain.SessionContext,
) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, target, nil)
	rec := httptest.NewRecorder()
	h.organizationSettings(rec, organizationSettingsRequest(
		withCompanyHost(req, 1), "1", session,
	))

	return rec
}

func renderOrganizationNotificationsPage(
	t *testing.T,
	h *Handler,
	target string,
	session domain.SessionContext,
) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, target, nil)
	rec := httptest.NewRecorder()
	h.organizationNotifications(rec, organizationSettingsRequest(
		withCompanyHost(req, 1), "1", session,
	))

	return rec
}

func TestOrganizationNotificationTemplatesPageAndSave(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()
	admin := sessionForUser(testUser())

	rec := renderOrganizationNotificationsPage(
		t, h, "/management/organizations/1/notifications", admin,
	)
	if rec.Code != http.StatusOK {
		t.Fatalf("settings page status = %d, want 200; body:\n%s", rec.Code, rec.Body.String())
	}

	body := rec.Body.String()
	for _, fragment := range []string{
		`id="notification-templates"`,
		`action="/management/organizations/1/settings/templates"`,
		`name="template" value="birthdays"`,
		`<option value="birthdays" selected>Дни рождения</option>`,
		`<option value="vacations" >Отпуска</option>`,
		`<option value="invitation" >Приглашение</option>`,
		`<option value="booking" >Бронирования</option>`,
		`<option value="event" >События</option>`,
		`value="%TITLE% — %COMPANY%"`,
		`Добрый день, %NAME%!`,
		`%LIST%`,
		`%FULLNAME%`,
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("settings page does not contain %q", fragment)
		}
	}

	// Save a custom vacation template.
	rec = postOrganizationTemplateSave(t, "1", url.Values{
		"template": {"vacations"},
		"subject":  {"Отпуск у %NAME% — %COMPANY%"},
		"body":     {"%FULLNAME%, скоро отпуск!\n%LIST%"},
	}, admin, false, h.organizationNotificationTemplateSave)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("save status = %d, want 303; body:\n%s", rec.Code, rec.Body.String())
	}
	wantLocation := "/management/notifications?template=vacations&status=template-saved#notification-templates"
	if location := rec.Header().Get("Location"); location != wantLocation {
		t.Errorf("Location = %q, want %q", location, wantLocation)
	}

	saved, err := h.settings.NotificationTemplate(ctx, 1, domain.NotificationTemplateVacations)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Subject != "Отпуск у %NAME% — %COMPANY%" ||
		saved.Body != "%FULLNAME%, скоро отпуск!\n%LIST%" {
		t.Fatalf("saved vacation template = %+v", saved)
	}

	birthday, err := h.settings.NotificationTemplate(ctx, 1, domain.NotificationTemplateBirthdays)
	if err != nil {
		t.Fatal(err)
	}
	if birthday.Subject != "%TITLE% — %COMPANY%" {
		t.Fatalf("saving vacation changed birthday template: %+v", birthday)
	}

	// The page reloaded with ?template=vacations shows the saved text and keeps
	// the selected option and hidden template kind.
	rec = renderOrganizationNotificationsPage(
		t, h, "/management/organizations/1/notifications?template=vacations&status=template-saved", admin,
	)
	if rec.Code != http.StatusOK {
		t.Fatalf("vacation page status = %d, want 200", rec.Code)
	}
	body = rec.Body.String()
	for _, fragment := range []string{
		`name="template" value="vacations"`,
		`<option value="vacations" selected>Отпуска</option>`,
		`value="Отпуск у %NAME% — %COMPANY%"`,
		`%FULLNAME%, скоро отпуск!`,
		`Шаблон уведомления сохранён.`,
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("vacation template page does not contain %q", fragment)
		}
	}
	if strings.Contains(body, `value="%TITLE% — %COMPANY%"`) {
		t.Error("vacation template page still shows the birthday subject")
	}

	// Switching back to birthdays shows the default template.
	rec = renderOrganizationNotificationsPage(
		t, h, "/management/organizations/1/notifications?template=birthdays", admin,
	)
	if rec.Code != http.StatusOK {
		t.Fatalf("birthday page status = %d, want 200", rec.Code)
	}
	body = rec.Body.String()
	if !strings.Contains(body, `name="template" value="birthdays"`) ||
		!strings.Contains(body, `value="%TITLE% — %COMPANY%"`) {
		t.Errorf("birthday template page does not show the default template")
	}
	if strings.Contains(body, `value="Отпуск у %NAME% — %COMPANY%"`) {
		t.Error("birthday template page shows the vacation template")
	}

	// Validation errors keep the submitted values and do not overwrite the saved template.
	rec = postOrganizationTemplateSave(t, "1", url.Values{
		"template": {"vacations"},
		"subject":  {"   "},
		"body":     {"Новый текст %LIST%"},
	}, admin, false, h.organizationNotificationTemplateSave)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("empty subject status = %d, want 400", rec.Code)
	}
	body = rec.Body.String()
	if !strings.Contains(body, "Укажите тему письма.") ||
		!strings.Contains(body, "Новый текст %LIST%") ||
		!strings.Contains(body, `name="template" value="vacations"`) {
		t.Errorf("empty subject response lost the submitted form or message")
	}

	rec = postOrganizationTemplateSave(t, "1", url.Values{
		"template": {"vacations"},
		"subject":  {"Тема\r\nBcc: x@y"},
		"body":     {"Текст"},
	}, admin, false, h.organizationNotificationTemplateSave)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "переводы строк") {
		t.Fatalf("subject line break: status = %d, want 400 with message", rec.Code)
	}

	rec = postOrganizationTemplateSave(t, "1", url.Values{
		"template": {"vacations"},
		"subject":  {"Тема"},
		"body":     {"   "},
	}, admin, false, h.organizationNotificationTemplateSave)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "Укажите текст уведомления.") {
		t.Fatalf("empty body: status = %d, want 400 with message", rec.Code)
	}

	rec = postOrganizationTemplateSave(t, "1", url.Values{
		"template": {"unknown"},
		"subject":  {"Тема"},
		"body":     {"Текст"},
	}, admin, false, h.organizationNotificationTemplateSave)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "Неизвестный шаблон уведомления.") {
		t.Fatalf("unknown kind: status = %d, want 400 with message", rec.Code)
	}

	saved, err = h.settings.NotificationTemplate(ctx, 1, domain.NotificationTemplateVacations)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Subject != "Отпуск у %NAME% — %COMPANY%" ||
		saved.Body != "%FULLNAME%, скоро отпуск!\n%LIST%" {
		t.Fatalf("validation errors changed the saved template: %+v", saved)
	}
}

func TestOrganizationNotificationTemplateSaveAllKinds(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()
	admin := sessionForUser(testUser())

	for _, kind := range []string{
		domain.NotificationTemplateBirthdays,
		domain.NotificationTemplateVacations,
		domain.NotificationTemplateInvitation,
		domain.NotificationTemplateBooking,
		domain.NotificationTemplateEvent,
		domain.NotificationTemplateDutyDayBefore,
		domain.NotificationTemplateDutyHourBefore,
		domain.NotificationTemplateDutyDepartmentDaily,
	} {
		subject := "Тема " + kind
		body := "Текст " + kind + " для %NAME%"

		rec := postOrganizationTemplateSave(t, "1", url.Values{
			"template": {kind},
			"subject":  {subject},
			"body":     {body},
		}, admin, false, h.organizationNotificationTemplateSave)
		if rec.Code != http.StatusSeeOther {
			t.Fatalf("%s: save status = %d, want 303; body:\n%s", kind, rec.Code, rec.Body.String())
		}

		saved, err := h.settings.NotificationTemplate(ctx, 1, kind)
		if err != nil {
			t.Fatalf("%s: NotificationTemplate() = %v", kind, err)
		}
		if saved.Subject != subject || saved.Body != body {
			t.Errorf("%s: saved template = %+v", kind, saved)
		}
	}
}

func TestOrganizationNotificationTemplatePagesShowEventVariables(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	admin := sessionForUser(testUser())

	for _, kind := range []string{
		domain.NotificationTemplateBooking,
		domain.NotificationTemplateEvent,
	} {
		rec := renderOrganizationNotificationsPage(
			t, h,
			"/management/organizations/1/notifications?template="+kind,
			admin,
		)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: page status = %d, want 200; body:\n%s", kind, rec.Code, rec.Body.String())
		}

		body := rec.Body.String()
		for _, fragment := range []string{
			`name="template" value="` + kind + `"`,
			`<code>%EVENT%</code>`,
			`<code>%EVENT_URL%</code>`,
			"текст события и время",
			"прямая ссылка на событие в календаре на сайте",
			"Открыть в календаре: %EVENT_URL%",
			"Добрый день, %NAME%!",
		} {
			if !strings.Contains(body, fragment) {
				t.Errorf("%s: page does not contain %q", kind, fragment)
			}
		}
	}
}

func TestOrganizationNotificationTemplateAccessAndIsolation(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()

	employee := sessionForUser(employeeUser())
	rec := postOrganizationTemplateSave(t, "1", url.Values{
		"template": {"event"},
		"subject":  {"Чужая тема"},
		"body":     {"Чужой текст"},
	}, employee, false, h.organizationNotificationTemplateSave)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("employee save status = %d, want 403", rec.Code)
	}

	super := sessionForUser(testUser())
	super.IsSystemAdmin = true
	rec = postOrganizationTemplateSave(t, "2", url.Values{
		"template": {"booking"},
		"subject":  {"Тема Беты"},
		"body":     {"Текст Беты"},
	}, super, true, h.organizationNotificationTemplateSave)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("super admin save status = %d, want 303; body:\n%s", rec.Code, rec.Body.String())
	}

	companyTwo, err := h.settings.NotificationTemplate(ctx, 2, domain.NotificationTemplateBooking)
	if err != nil {
		t.Fatal(err)
	}
	if companyTwo.Subject != "Тема Беты" || companyTwo.Body != "Текст Беты" {
		t.Fatalf("company 2 template = %+v", companyTwo)
	}

	companyOne, err := h.settings.NotificationTemplate(ctx, 1, domain.NotificationTemplateBooking)
	if err != nil {
		t.Fatal(err)
	}
	if companyOne.Subject != "Уведомление о бронировании — %COMPANY%" {
		t.Fatalf("company 1 template changed: %+v", companyOne)
	}

	companyOneEvent, err := h.settings.NotificationTemplate(ctx, 1, domain.NotificationTemplateEvent)
	if err != nil {
		t.Fatal(err)
	}
	if companyOneEvent.Subject != "Напоминание о событии — %COMPANY%" {
		t.Fatalf("employee changed company 1 template: %+v", companyOneEvent)
	}
}
