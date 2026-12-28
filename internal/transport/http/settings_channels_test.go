package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/service"
)

func checkboxMarkup(body, name string) string {
	marker := `name="` + name + `"`
	index := strings.Index(body, marker)
	if index < 0 {
		return ""
	}
	start := index - 120
	if start < 0 {
		start = 0
	}
	end := index + len(marker) + 160
	if end > len(body) {
		end = len(body)
	}

	return body[start:end]
}

func postUserSettingsForm(
	t *testing.T,
	h *Handler,
	session domain.SessionContext,
	form url.Values,
) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(
		http.MethodPost,
		"/settings",
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = addTestUser(req, session, "valid-csrf")
	rec := httptest.NewRecorder()
	h.settingsSave(rec, req)

	return rec
}

func TestUserSettingsDeliveryChannelCheckboxes(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	h.now = func() time.Time { return now }

	configureTelegramSettings(t, h, "cws_test_bot", 15)

	// Initially the employee is not connected to the Telegram bot and
	// Mattermost is not configured.
	page := renderUserSettingsPage(t, h, tagTestSession(t, h, 2))
	if page.Code != http.StatusOK {
		t.Fatalf("settings page status = %d, want 200; body:\n%s", page.Code, page.Body.String())
	}
	body := page.Body.String()
	for _, fragment := range []string{
		"Куда отправлять рассылку",
		`name="calendar_digest_channels_present"`,
		`name="calendar_digest_email"`,
		"Почта",
		"Подключите бота уведомлений ниже, чтобы получать рассылку в Telegram.",
		"Mattermost не настроен в управлении уведомлениями.",
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("settings page does not contain %q", fragment)
		}
	}
	if checked := checkboxMarkup(body, "calendar_digest_email"); checked == "" || strings.Contains(checked, "checked") {
		t.Error("e-mail delivery channel must be unchecked by default")
	}
	if checked := checkboxMarkup(body, "sidebar_widgets_enabled"); !strings.Contains(checked, "checked") {
		t.Error("sidebar widgets must be checked by default")
	}
	if strings.Contains(body, `name="calendar_digest_telegram"`) {
		t.Error("unconnected Telegram channel must render as a disabled checkbox without a field name")
	}
	if strings.Contains(body, `name="calendar_digest_mattermost"`) {
		t.Error("unavailable Mattermost channel must render as a disabled checkbox without a field name")
	}

	// A forged enabled value for an unavailable channel is ignored.
	session := tagTestSession(t, h, 2)
	rec := postUserSettingsForm(t, h, session, url.Values{
		"theme":                            {"dark"},
		"calendar_digest_channels_present": {"1"},
		"calendar_digest_email":            {"on"},
		"calendar_digest_telegram":         {"on"},
		"calendar_digest_mattermost":       {"on"},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("save unavailable channels status = %d, want 303; body:\n%s", rec.Code, rec.Body.String())
	}
	user, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !user.CalendarDigestEmail || user.CalendarDigestTelegram {
		t.Fatalf("saved email/telegram channels = %v/%v, want true/false",
			user.CalendarDigestEmail, user.CalendarDigestTelegram)
	}
	if user.CalendarDigestMattermost {
		t.Fatal("unavailable Mattermost channel must keep the stored default preference (off)")
	}

	// Complete Telegram bot registration and configure Mattermost with an
	// employee nickname: both channels become available and checked.
	page = renderUserSettingsPage(t, h, tagTestSession(t, h, 2))
	code := extractTelegramCode(t, page.Body.String())
	if _, err := h.store.CompleteTelegramRegistration(
		ctx, service.HashTelegramRegistrationCode(code), "555666777", now,
	); err != nil {
		t.Fatalf("CompleteTelegramRegistration() = %v", err)
	}
	if err := h.settings.UpdateMattermost(ctx, 1, "admin", service.MattermostInput{
		URL:   "https://mattermost.example.com",
		Token: "bot-token",
	}); err != nil {
		t.Fatalf("UpdateMattermost() = %v", err)
	}
	setTestMattermostUsername(t, h, 2, "ivan_mm")

	page = renderUserSettingsPage(t, h, tagTestSession(t, h, 2))
	body = page.Body.String()
	if page.Code != http.StatusOK {
		t.Fatalf("connected settings page status = %d, want 200; body:\n%s", page.Code, page.Body.String())
	}
	if markup := checkboxMarkup(body, "calendar_digest_telegram"); markup == "" || !strings.Contains(markup, "checked") {
		t.Error("Telegram channel must render checked after bot registration")
	}
	if markup := checkboxMarkup(body, "calendar_digest_mattermost"); markup == "" ||
		strings.Contains(markup, "disabled") || strings.Contains(markup, "checked") {
		t.Error("available Mattermost channel must render as an enabled unchecked checkbox by default")
	}
	if strings.Contains(body, "Подключите бота уведомлений ниже") {
		t.Error("connected Telegram channel must not show the connection hint")
	}

	// Save a different set of available channels: disable e-mail and
	// Telegram, keep Mattermost.
	rec = postUserSettingsForm(t, h, tagTestSession(t, h, 2), url.Values{
		"theme":                            {"dark"},
		"calendar_digest_channels_present": {"1"},
		"calendar_digest_mattermost":       {"on"},
		"calendar_digest_birthdays":        {"on"},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("save channels status = %d, want 303; body:\n%s", rec.Code, rec.Body.String())
	}
	user, err = h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if user.CalendarDigestEmail || user.CalendarDigestTelegram || !user.CalendarDigestMattermost {
		t.Fatalf("saved channels = email:%v telegram:%v mattermost:%v, want false/false/true",
			user.CalendarDigestEmail, user.CalendarDigestTelegram, user.CalendarDigestMattermost)
	}
	if !user.CalendarDigestBirthdays || user.CalendarDigestHolidays || user.CalendarDigestVacations {
		t.Fatalf("saved digest layers = %v/%v/%v, want true/false/false",
			user.CalendarDigestBirthdays, user.CalendarDigestHolidays, user.CalendarDigestVacations)
	}
}

func TestManualTelegramChatIDConnectHideChangeAndDisconnect(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()
	configureTelegramSettings(t, h, "cws_test_bot", 15)

	// A disconnected employee sees the manual chat ID field for send-only
	// deployments.
	page := renderUserSettingsPage(t, h, tagTestSession(t, h, 2))
	if page.Code != http.StatusOK {
		t.Fatalf("settings page status = %d, want 200; body:\n%s", page.Code, page.Body.String())
	}
	body := page.Body.String()
	for _, fragment := range []string{
		"Chat ID для ручного подключения",
		`name="telegram_chat_id"`,
		"работает только на отправку",
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("disconnected settings page does not contain %q", fragment)
		}
	}

	// Invalid manual chat IDs are rejected without changing the binding.
	for _, invalid := range []string{"abc", "-100123"} {
		rec := postUserSettingsForm(t, h, tagTestSession(t, h, 2), url.Values{
			"theme":                            {"dark"},
			"calendar_digest_channels_present": {"1"},
			"calendar_digest_email":            {"on"},
			"telegram_chat_id":                 {invalid},
		})
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "chat ID") {
			t.Fatalf("invalid chat ID %q: status = %d, want 400 with message; body:\n%s",
				invalid, rec.Code, rec.Body.String())
		}
		user, err := h.store.UserByID(ctx, 2)
		if err != nil {
			t.Fatal(err)
		}
		if user.TelegramChatID != "" || user.TelegramBotConnected() || user.CalendarDigestTelegram {
			t.Fatalf("invalid chat ID %q changed user: %+v", invalid, user)
		}
	}

	// Save a valid chat ID manually: the user becomes connected, Telegram
	// digest delivery turns on, and the pending registration code is removed.
	rec := postUserSettingsForm(t, h, tagTestSession(t, h, 2), url.Values{
		"theme":                            {"dark"},
		"calendar_digest_channels_present": {"1"},
		"calendar_digest_email":            {"on"},
		"telegram_chat_id":                 {" 254325142 "},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("manual save status = %d, want 303; body:\n%s", rec.Code, rec.Body.String())
	}
	user, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if user.TelegramChatID != "254325142" || user.TelegramRegisteredAt == "" ||
		!user.TelegramBotConnected() || !user.CalendarDigestTelegram {
		t.Fatalf("user after manual chat ID save = %+v", user)
	}

	// After saving, the chat ID is not shown; the employee sees the connected
	// checkbox, a field to change it, and the disconnect hint.
	page = renderUserSettingsPage(t, h, tagTestSession(t, h, 2))
	if page.Code != http.StatusOK {
		t.Fatalf("connected settings page status = %d, want 200", page.Code)
	}
	body = page.Body.String()
	for _, fragment := range []string{
		"Изменить chat ID",
		`name="telegram_chat_id"`,
		`placeholder="Новый chat ID"`,
		"Сохранённый chat ID не показывается",
		"отключиться от бота",
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("connected settings page does not contain %q", fragment)
		}
	}
	if !strings.Contains(checkboxMarkup(body, "telegram_connected"), "checked") {
		t.Error("connected checkbox must be checked")
	}
	if strings.Contains(body, "254325142") {
		t.Fatal("saved chat ID must not be rendered into the settings page")
	}
	if strings.Contains(body, "Код регистрации:") {
		t.Error("connected user must not see a registration code")
	}

	// A new chat ID can be saved while the connected checkbox stays checked.
	rec = postUserSettingsForm(t, h, tagTestSession(t, h, 2), url.Values{
		"theme":                            {"dark"},
		"telegram_connected_present":       {"1"},
		"telegram_connected":               {"1"},
		"telegram_chat_id":                 {" 987654321 "},
		"calendar_digest_channels_present": {"1"},
		"calendar_digest_email":            {"on"},
		"calendar_digest_telegram":         {"on"},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("chat ID change status = %d, want 303; body:\n%s", rec.Code, rec.Body.String())
	}
	user, err = h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if user.TelegramChatID != "987654321" || !user.TelegramBotConnected() ||
		user.TelegramRegisteredAt == "" {
		t.Fatalf("user after chat ID change = %+v", user)
	}

	// An invalid replacement keeps the previous chat ID.
	rec = postUserSettingsForm(t, h, tagTestSession(t, h, 2), url.Values{
		"theme":                      {"dark"},
		"telegram_connected_present": {"1"},
		"telegram_connected":         {"1"},
		"telegram_chat_id":           {"not-a-chat-id"},
	})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "chat ID") {
		t.Fatalf("invalid replacement status = %d, want 400 with message", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "987654321") {
		t.Fatal("stored chat ID must not be rendered into the error page")
	}
	user, err = h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if user.TelegramChatID != "987654321" {
		t.Fatalf("invalid replacement changed chat ID: %q", user.TelegramChatID)
	}

	// Unchecking the connected checkbox deletes the chat ID. The next visit
	// shows the bot link/code and the manual chat ID field again.
	rec = postUserSettingsForm(t, h, tagTestSession(t, h, 2), url.Values{
		"theme":                            {"dark"},
		"telegram_connected_present":       {"1"},
		"calendar_digest_channels_present": {"1"},
		"calendar_digest_email":            {"on"},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("disconnect status = %d, want 303; body:\n%s", rec.Code, rec.Body.String())
	}
	user, err = h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if user.TelegramChatID != "" || user.TelegramRegisteredAt != "" ||
		user.TelegramBotConnected() || user.CalendarDigestTelegram {
		t.Fatalf("user after disconnect = %+v", user)
	}

	page = renderUserSettingsPage(t, h, tagTestSession(t, h, 2))
	body = page.Body.String()
	if strings.Contains(body, "Бот уведомлений подключён") {
		t.Error("disconnected user must not see the connected checkbox")
	}
	for _, fragment := range []string{"Код регистрации:", "Chat ID для ручного подключения"} {
		if !strings.Contains(body, fragment) {
			t.Errorf("disconnected settings page does not contain %q", fragment)
		}
	}
}

func TestLegacyTelegramChatIDIsNotShownAsConnected(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()
	configureTelegramSettings(t, h, "cws_test_bot", 15)

	// Simulate an employee who still has a chat ID entered manually before
	// bot registration existed. Without telegram_registered_at the bot is not
	// connected, so the registration link must be shown.
	user, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	user.TelegramChatID = "254325142"
	user.TelegramRegisteredAt = ""
	user.CalendarDigestTelegram = false
	session := sessionForUser(user)

	page := renderUserSettingsPage(t, h, session)
	if page.Code != http.StatusOK {
		t.Fatalf("settings page status = %d, want 200; body:\n%s", page.Code, page.Body.String())
	}
	body := page.Body.String()
	if strings.Contains(body, "Бот уведомлений подключён") {
		t.Fatal("legacy chat id without bot registration must not show the connected checkbox")
	}
	if strings.Contains(body, `name="telegram_connected"`) {
		t.Fatal("legacy chat id must not render the connected checkbox input")
	}
	extractTelegramCode(t, body)
	if !strings.Contains(body, "Подключите бота уведомлений ниже") {
		t.Error("disconnected employee must see the Telegram channel hint")
	}

	// A forged attempt to enable the Telegram delivery channel is ignored.
	rec := postUserSettingsForm(t, h, session, url.Values{
		"theme":                            {"dark"},
		"calendar_digest_channels_present": {"1"},
		"calendar_digest_email":            {"on"},
		"calendar_digest_telegram":         {"on"},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("save status = %d, want 303; body:\n%s", rec.Code, rec.Body.String())
	}
	updated, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if updated.CalendarDigestTelegram {
		t.Fatal("Telegram delivery channel must stay off while the bot is not connected")
	}
}
