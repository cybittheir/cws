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

func postOrganizationTelegramSave(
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
		"/management/organizations/"+id+"/settings/telegram",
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

func TestOrganizationTelegramSettingsSaveAndPage(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()
	admin := sessionForUser(testUser())

	page := httptest.NewRecorder()
	h.organizationNotifications(page, organizationSettingsRequest(
		withCompanyHost(
			httptest.NewRequest(http.MethodGet, "/management/organizations/1/notifications", nil), 1,
		),
		"1", admin,
	))
	if page.Code != http.StatusOK {
		t.Fatalf("notifications page status = %d, want 200; body:\n%s", page.Code, page.Body.String())
	}

	body := page.Body.String()
	for _, fragment := range []string{
		`action="/management/organizations/1/settings/telegram"`,
		`name="telegram_proxy_url"`,
		`name="telegram_token"`,
		"Сохранить Telegram",
		"api.telegram.org",
		"параметром tc",
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("notifications page does not contain %q", fragment)
		}
	}
	if strings.Contains(body, `name="clear_telegram_token"`) {
		t.Error("page must not offer clearing a token that is not saved")
	}

	rec := postOrganizationTelegramSave(t, "1", url.Values{
		"telegram_proxy_url": {"https://site.example/tbot/itsend.php"},
		"telegram_token":     {"tg-secret-123"},
	}, admin, false, h.organizationTelegramSave)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("save status = %d, want 303; body:\n%s", rec.Code, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); location != "/management/notifications?status=telegram-saved" {
		t.Errorf("Location = %q", location)
	}

	config, ok, err := h.settings.TelegramConfig(ctx, 1)
	if err != nil || !ok ||
		config.ProxyURL != "https://site.example/tbot/itsend.php" ||
		config.Token != "tg-secret-123" {
		t.Fatalf("TelegramConfig() = %+v, %v, %v", config, ok, err)
	}

	settings, err := h.store.CompanySettings(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if settings.TelegramTokenEnc == "" || strings.Contains(settings.TelegramTokenEnc, "tg-secret-123") {
		t.Fatalf("token must be stored encrypted: %q", settings.TelegramTokenEnc)
	}

	page = httptest.NewRecorder()
	h.organizationNotifications(page, organizationSettingsRequest(
		withCompanyHost(
			httptest.NewRequest(
				http.MethodGet,
				"/management/organizations/1/notifications?status=telegram-saved",
				nil,
			),
			1,
		),
		"1", admin,
	))
	if page.Code != http.StatusOK {
		t.Fatalf("saved settings page status = %d, want 200", page.Code)
	}
	body = page.Body.String()
	for _, fragment := range []string{
		`name="clear_telegram_token"`,
		`value="https://site.example/tbot/itsend.php"`,
		"Настройки Telegram сохранены.",
		"сохранён; оставьте пустым, чтобы не менять",
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("saved settings page does not contain %q", fragment)
		}
	}
	if strings.Contains(body, "tg-secret-123") {
		t.Error("saved token must never be rendered into the page")
	}

	// Empty token keeps the stored one while the proxy URL can change.
	rec = postOrganizationTelegramSave(t, "1", url.Values{
		"telegram_proxy_url": {"https://new.example/itsend.php"},
		"telegram_token":     {""},
	}, admin, false, h.organizationTelegramSave)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("empty token status = %d, want 303; body:\n%s", rec.Code, rec.Body.String())
	}
	config, ok, err = h.settings.TelegramConfig(ctx, 1)
	if err != nil || !ok || config.ProxyURL != "https://new.example/itsend.php" || config.Token != "tg-secret-123" {
		t.Fatalf("empty token must keep the saved token: %+v, %v, %v", config, ok, err)
	}

	rec = postOrganizationTelegramSave(t, "1", url.Values{
		"telegram_proxy_url": {"http://site.example/itsend.php"},
		"telegram_token":     {"other-token"},
	}, admin, false, h.organizationTelegramSave)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "HTTPS") {
		t.Fatalf("http proxy URL status = %d, want 400 with HTTPS message", rec.Code)
	}
	config, ok, err = h.settings.TelegramConfig(ctx, 1)
	if err != nil || !ok || config.ProxyURL != "https://new.example/itsend.php" || config.Token != "tg-secret-123" {
		t.Fatalf("invalid URL changed saved settings: %+v, %v, %v", config, ok, err)
	}

	rec = postOrganizationTelegramSave(t, "1", url.Values{
		"telegram_proxy_url":   {"https://new.example/itsend.php"},
		"clear_telegram_token": {"1"},
	}, admin, false, h.organizationTelegramSave)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("clear token with proxy URL status = %d, want 400", rec.Code)
	}
	if _, ok, err = h.settings.TelegramConfig(ctx, 1); err != nil || !ok {
		t.Fatalf("token must stay saved after rejected clear: ok=%v err=%v", ok, err)
	}

	rec = postOrganizationTelegramSave(t, "1", url.Values{
		"telegram_proxy_url":   {""},
		"clear_telegram_token": {"1"},
	}, admin, false, h.organizationTelegramSave)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("clear both status = %d, want 303; body:\n%s", rec.Code, rec.Body.String())
	}
	if _, ok, err = h.settings.TelegramConfig(ctx, 1); err != nil || ok {
		t.Fatalf("cleared settings must be disabled: ok=%v err=%v", ok, err)
	}
}

func TestOrganizationTelegramSettingsForbiddenForEmployee(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	employee := sessionForUser(employeeUser())

	rec := postOrganizationTelegramSave(t, "1", url.Values{
		"telegram_proxy_url": {"https://site.example/itsend.php"},
		"telegram_token":     {"secret"},
	}, employee, false, h.organizationTelegramSave)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("employee save status = %d, want 403", rec.Code)
	}

	if _, ok, err := h.settings.TelegramConfig(context.Background(), 1); err != nil || ok {
		t.Fatalf("employee saved Telegram settings: ok=%v err=%v", ok, err)
	}
}

func TestValidateTelegramChatID(t *testing.T) {
	for _, valid := range []string{"", "123456789", "-1001234567890"} {
		if err := validateTelegramChatID(valid); err != nil {
			t.Errorf("validateTelegramChatID(%q) = %v, want nil", valid, err)
		}
	}

	for _, invalid := range []string{"abc", "@ivan", "12 3", "-", "123\n456"} {
		if err := validateTelegramChatID(invalid); err == nil {
			t.Errorf("validateTelegramChatID(%q) = nil, want error", invalid)
		}
	}
}
