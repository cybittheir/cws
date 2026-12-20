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

func managementPageRequest(
	target string,
	session domain.SessionContext,
) *http.Request {
	return addTestUser(
		withCompanyHost(httptest.NewRequest(http.MethodGet, target, nil), 1),
		session, "valid-csrf",
	)
}

func TestManagementPageOrderAndNotificationsArea(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	admin := sessionForUser(testUser())

	rec := httptest.NewRecorder()
	h.management(rec, managementPageRequest("/management", admin))
	if rec.Code != http.StatusOK {
		t.Fatalf("management page status = %d, want 200; body:\n%s", rec.Code, rec.Body.String())
	}

	body := rec.Body.String()
	if strings.Contains(body, "<h2>Сотрудники</h2>") {
		t.Error("management page must not duplicate the directory with an Employees card")
	}
	if !strings.Contains(body, `href="/management/notifications"`) {
		t.Error("management page does not link the notifications area")
	}

	positions := map[string]int{
		"Организация":   strings.Index(body, "<h2>Организация</h2>"),
		"Подразделения": strings.Index(body, "<h2>Подразделения</h2>"),
		"Должности":     strings.Index(body, "<h2>Должности</h2>"),
		"Доступы":       strings.Index(body, "<h2>Доступы</h2>"),
		"Сервисы":       strings.Index(body, "<h2>Сервисы</h2>"),
		"Календарь":     strings.Index(body, "<h2>Календарь</h2>"),
		"Отпуска":       strings.Index(body, "<h2>Отпуска</h2>"),
		"Уведомления":   strings.Index(body, "<h2>Уведомления</h2>"),
		"Обходной лист": strings.Index(body, "<h2>Обходной лист</h2>"),
	}
	for title, pos := range positions {
		if pos < 0 {
			t.Fatalf("management page has no %q card", title)
		}
	}

	order := []string{
		"Организация", "Подразделения", "Должности", "Доступы",
		"Сервисы", "Календарь", "Отпуска", "Уведомления", "Обходной лист",
	}
	for i := 1; i < len(order); i++ {
		if positions[order[i-1]] >= positions[order[i]] {
			t.Errorf("management card %q must be before %q", order[i-1], order[i])
		}
	}
	if strings.Contains(body, "Favicon сайта") {
		t.Error("favicon settings must be moved out of the main management page")
	}

	// The separate notifications area contains all channel, scheduler and
	// template settings.
	notifications := httptest.NewRecorder()
	h.notificationsSettings(notifications, managementPageRequest("/management/notifications", admin))
	if notifications.Code != http.StatusOK {
		t.Fatalf("notifications page status = %d, want 200; body:\n%s",
			notifications.Code, notifications.Body.String())
	}
	notificationsBody := notifications.Body.String()
	for _, fragment := range []string{
		"Настройка почты",
		"Проверка почты",
		"Планировщик рассылок",
		"Telegram",
		"Проверка Telegram",
		"Mattermost",
		"Проверка Mattermost",
		"Шаблон уведомления",
		`name="smtp_host"`,
		`name="telegram_proxy_url"`,
		`name="mattermost_url"`,
		`name="birthday_advance_enabled"`,
		`name="vacation_reminder_days"`,
		`name="template"`,
		"Как добавить бота в Mattermost",
		"Enable Bot Account Creation",
	} {
		if !strings.Contains(notificationsBody, fragment) {
			t.Errorf("notifications page does not contain %q", fragment)
		}
	}
	for _, fragment := range []string{
		"Favicon сайта",
		`name="car_booking_start_time"`,
		`action="/management/organizations/1/settings/favicon"`,
	} {
		if strings.Contains(notificationsBody, fragment) {
			t.Errorf("notifications page must not contain %q", fragment)
		}
	}

	// Organization settings keep logo, address, links, bookings, password
	// policy, import limit, phonebook and favicon, but no notification blocks.
	settings := renderOrganizationSettingsPage(
		t, h, "/management/organizations/1/settings", admin,
	)
	if settings.Code != http.StatusOK {
		t.Fatalf("organization settings status = %d, want 200", settings.Code)
	}
	settingsBody := settings.Body.String()
	for _, fragment := range []string{
		"Favicon сайта",
		`action="/management/organizations/1/settings/favicon"`,
		"Ссылки на внутренние сайты",
		"Шкалы времени бронирований",
		"Вход по паролю",
		"Ограничения на импорт",
		"Телефонный справочник",
	} {
		if !strings.Contains(settingsBody, fragment) {
			t.Errorf("organization settings page does not contain %q", fragment)
		}
	}
	for _, fragment := range []string{
		`name="smtp_host"`,
		`name="telegram_proxy_url"`,
		`name="mattermost_url"`,
		`id="notification-templates"`,
		`name="birthday_advance_enabled"`,
		`action="/management/organizations/1/settings/mail"`,
		`action="/management/organizations/1/settings/test-mail"`,
		`action="/management/organizations/1/settings/test-telegram"`,
		`action="/management/organizations/1/settings/test-mattermost"`,
	} {
		if strings.Contains(settingsBody, fragment) {
			t.Errorf("organization settings page must not contain %q", fragment)
		}
	}
}

func TestNotificationsAreaExplicitOrganizationAndAccess(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	employee := sessionForUser(employeeUser())
	rec := httptest.NewRecorder()
	h.notificationsSettings(rec, managementPageRequest("/management/notifications", employee))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("employee notifications status = %d, want 403", rec.Code)
	}

	super := sessionForUser(testUser())
	super.IsSystemAdmin = true
	req := httptest.NewRequest(
		http.MethodGet, "/management/organizations/2/notifications", nil,
	)
	req = addTestUser(withAdminHost(req), super, "valid-csrf")
	req.SetPathValue("id", "2")
	rec = httptest.NewRecorder()
	h.organizationNotifications(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("super admin notifications status = %d, want 200; body:\n%s",
			rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `name="smtp_host"`) {
		t.Error("super admin notifications page does not show notification settings")
	}
}

func TestOrganizationImportLimitSaveKeepsOtherSettings(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	admin := sessionForUser(testUser())

	save := func(limit string) *httptest.ResponseRecorder {
		form := url.Values{"import_max_new": {limit}}
		r := httptest.NewRequest(
			http.MethodPost,
			"/management/organizations/1/settings/import-limit",
			strings.NewReader(form.Encode()),
		)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		rec := httptest.NewRecorder()
		h.organizationImportLimitSave(rec, organizationSettingsRequest(
			withCompanyHost(r, 1), "1", admin,
		))

		return rec
	}

	rec := save("200")
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("import limit status = %d, want 303; body:\n%s", rec.Code, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); location != "/management/organizations/1/settings?status=import-saved" {
		t.Errorf("Location = %q", location)
	}

	settings, err := h.store.CompanySettings(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if settings.ImportMaxNew != 200 {
		t.Fatalf("ImportMaxNew = %d, want 200", settings.ImportMaxNew)
	}

	rec = save("49")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid import limit status = %d, want 400", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "от 50 до 2000") {
		t.Error("invalid import limit response does not show the validation message")
	}
	settings, err = h.store.CompanySettings(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if settings.ImportMaxNew != 200 {
		t.Fatalf("invalid import limit changed stored value: %d", settings.ImportMaxNew)
	}
}
