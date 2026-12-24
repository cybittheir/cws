package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"corporate-workspace/internal/service"
)

func TestUserSettingsChannelTestButtonsReadiness(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	settingsSession := tagTestSession(t, h, 2)

	// Initially SMTP, Telegram and Mattermost are not configured: all three
	// Test buttons are rendered disabled.
	rec := renderUserSettingsPage(t, h, settingsSession)
	body := rec.Body.String()
	for _, action := range []string{
		`formaction="/settings/test/email"`,
		`formaction="/settings/test/telegram"`,
		`formaction="/settings/test/mattermost"`,
	} {
		index := strings.Index(body, action)
		if index < 0 {
			t.Fatalf("settings page does not contain %q", action)
		}
		start := index - 150
		if start < 0 {
			start = 0
		}
		end := index + 250
		if end > len(body) {
			end = len(body)
		}
		if !strings.Contains(body[start:end], "disabled") {
			t.Errorf("unconfigured test button %s must be disabled", action)
		}
	}

	// Configure SMTP, Telegram with a connected chat ID and Mattermost with a
	// nickname: all channel Test buttons become active.
	ctx := context.Background()
	if err := h.settings.Update(ctx, 1, "admin", service.SettingsInput{
		SMTPEnabled:     true,
		SMTPHost:        "smtp.example.com",
		SMTPPort:        587,
		SMTPSecurity:    "starttls",
		SMTPFromAddress: "noreply@example.com",
		ImportMaxNew:    150,
		DailyDigestTime: "09:00",
	}); err != nil {
		t.Fatalf("Update(settings) = %v", err)
	}
	configureTelegramSettings(t, h, "cws_test_bot", 15)
	if err := h.store.SaveUserTelegramChatID(ctx, 2, "254325142"); err != nil {
		t.Fatalf("SaveUserTelegramChatID() = %v", err)
	}
	if err := h.settings.UpdateMattermost(ctx, 1, "admin", service.MattermostInput{
		URL:   "https://mattermost.example.com",
		Token: "bot-token",
	}); err != nil {
		t.Fatalf("UpdateMattermost() = %v", err)
	}
	setTestMattermostUsername(t, h, 2, "ivan_mm")

	rec = renderUserSettingsPage(t, h, tagTestSession(t, h, 2))
	body = rec.Body.String()
	for _, action := range []string{
		`formaction="/settings/test/email"`,
		`formaction="/settings/test/telegram"`,
		`formaction="/settings/test/mattermost"`,
	} {
		index := strings.Index(body, action)
		if index < 0 {
			t.Fatalf("configured settings page does not contain %q", action)
		}
		closeOffset := strings.Index(body[index:], ">")
		if closeOffset < 0 {
			t.Fatalf("unterminated button tag for %s", action)
		}
		closeIndex := index + closeOffset
		openIndex := strings.LastIndex(body[:index], "<button")
		if openIndex < 0 {
			openIndex = index
		}
		tag := body[openIndex : closeIndex+1]
		if strings.Contains(tag, "disabled") {
			t.Errorf("configured test button %s must be enabled: %s", action, tag)
		}
	}
}

func TestUserSettingsChannelTestsRequireConfiguredChannel(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	session := tagTestSession(t, h, 2)

	post := func(path string, handler http.HandlerFunc) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(url.Values{}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req = addTestUser(req, session, "valid-csrf")
		handler(rec, req)
		return rec
	}

	cases := []struct {
		path    string
		handler http.HandlerFunc
		want    string
	}{
		{"/settings/test/email", h.settingsTestEmail, "Почта не настроена"},
		{"/settings/test/telegram", h.settingsTestTelegram, "Telegram не подключён"},
		{"/settings/test/mattermost", h.settingsTestMattermost, "Mattermost не настроен"},
	}
	for _, tc := range cases {
		rec := post(tc.path, tc.handler)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("%s status=%d body contains %q=%v", tc.path, rec.Code, tc.want,
				strings.Contains(rec.Body.String(), tc.want))
		}
	}

	// Success notices from redirects are shown on the settings page.
	for _, testCase := range []struct {
		query string
		want  string
	}{
		{"?test=email", "Тестовое письмо отправлено."},
		{"?test=telegram", "Тестовое сообщение в Telegram отправлено."},
		{"?test=mattermost", "Тестовое сообщение в Mattermost отправлено."},
	} {
		req := httptest.NewRequest(http.MethodGet, "/settings"+testCase.query, nil)
		req = addTestUser(req, session, "valid-csrf")
		rec := httptest.NewRecorder()
		h.settingsPage(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), testCase.want) {
			t.Errorf("settings %s does not show %q", testCase.query, testCase.want)
		}
	}
}
