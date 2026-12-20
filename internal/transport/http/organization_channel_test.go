package http

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"corporate-workspace/internal/domain"
)

func postOrganizationTestForm(
	t *testing.T,
	path string,
	form url.Values,
	session domain.SessionContext,
	handler http.HandlerFunc,
) *httptest.ResponseRecorder {
	t.Helper()

	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	rec := httptest.NewRecorder()
	handler(rec, organizationSettingsRequest(
		withCompanyHost(r, 1), "1", session,
	))

	return rec
}

func TestOrganizationSettingsPageHasChannelTestForms(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	admin := sessionForUser(testUser())

	for _, status := range []string{"", "?status=telegram-sent", "?status=mattermost-sent"} {
		rec := renderOrganizationNotificationsPage(
			t, h, "/management/organizations/1/notifications"+status, admin,
		)
		if rec.Code != http.StatusOK {
			t.Fatalf("settings page %s status = %d, want 200; body:\n%s",
				status, rec.Code, rec.Body.String())
		}

		body := rec.Body.String()
		for _, fragment := range []string{
			`action="/management/organizations/1/settings/test-mail"`,
			"Проверка почты",
			`action="/management/organizations/1/settings/test-telegram"`,
			"Проверка Telegram",
			`name="chat_id"`,
			`action="/management/organizations/1/settings/test-mattermost"`,
			"Проверка Mattermost",
			`name="username"`,
		} {
			if !strings.Contains(body, fragment) {
				t.Errorf("settings page %s does not contain %q", status, fragment)
			}
		}

		if status == "?status=telegram-sent" && !strings.Contains(body, "Тестовое сообщение в Telegram отправлено.") {
			t.Error("telegram-sent notice is missing")
		}
		if status == "?status=mattermost-sent" && !strings.Contains(body, "Тестовое сообщение в Mattermost отправлено.") {
			t.Error("mattermost-sent notice is missing")
		}
	}
}

func TestOrganizationChannelTestsValidateInputAndReportDisabled(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	admin := sessionForUser(testUser())

	telegramPath := "/management/organizations/1/settings/test-telegram"
	mattermostPath := "/management/organizations/1/settings/test-mattermost"

	for _, chatID := range []string{"", "abc", "@channel"} {
		rec := postOrganizationTestForm(t, telegramPath, url.Values{
			"chat_id": {chatID},
		}, admin, h.organizationTelegramTest)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "числовой chat ID") {
			t.Errorf("Telegram chat_id %q: status = %d, want 400 with validation message", chatID, rec.Code)
		}
	}

	rec := postOrganizationTestForm(t, telegramPath, url.Values{
		"chat_id": {"123456789"},
	}, admin, h.organizationTelegramTest)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unconfigured Telegram test status = %d, want 400", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Отправка в Telegram не настроена") {
		t.Error("unconfigured Telegram test does not explain that settings are missing")
	}

	for _, username := range []string{"", "@ivan"} {
		rec = postOrganizationTestForm(t, mattermostPath, url.Values{
			"username": {username},
		}, admin, h.organizationMattermostTest)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "никнейм получателя Mattermost") {
			t.Errorf("Mattermost username %q: status = %d, want 400 with validation message", username, rec.Code)
		}
	}

	rec = postOrganizationTestForm(t, mattermostPath, url.Values{
		"username": {"ivan"},
	}, admin, h.organizationMattermostTest)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unconfigured Mattermost test status = %d, want 400", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Отправка в Mattermost не настроена") {
		t.Error("unconfigured Mattermost test does not explain that settings are missing")
	}

	employee := sessionForUser(employeeUser())
	for _, path := range []string{telegramPath, mattermostPath} {
		rec = postOrganizationTestForm(t, path, url.Values{
			"chat_id":  {"123456789"},
			"username": {"ivan"},
		}, employee, h.organizationTelegramTest)
		if path == mattermostPath {
			rec = postOrganizationTestForm(t, path, url.Values{
				"username": {"ivan"},
			}, employee, h.organizationMattermostTest)
		}
		if rec.Code != http.StatusForbidden {
			t.Errorf("employee %s status = %d, want 403", path, rec.Code)
		}
	}
}
