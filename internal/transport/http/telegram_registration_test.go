package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
	"corporate-workspace/internal/service"
)

func configureTelegramSettings(
	t *testing.T,
	h *Handler,
	botName string,
	ttl int,
) {
	t.Helper()

	if err := h.settings.UpdateTelegram(context.Background(), 1, "admin", service.TelegramInput{
		URL:            "https://proxy.example/itsend.php",
		Token:          "tg-test-token",
		BotName:        botName,
		CodeTTLMinutes: ttl,
	}); err != nil {
		t.Fatalf("UpdateTelegram() = %v", err)
	}
}

func renderUserSettingsPage(
	t *testing.T,
	h *Handler,
	session domain.SessionContext,
) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, "/settings", nil)
	req = addTestUser(req, session, "csrf-token")
	rec := httptest.NewRecorder()
	h.settingsPage(rec, req)

	return rec
}

func extractTelegramCode(t *testing.T, body string) string {
	t.Helper()

	const marker = `<code class="telegram-code">`
	start := strings.Index(body, marker)
	if start < 0 {
		t.Fatalf("telegram registration code not found in page:\n%s", body)
	}
	rest := body[start+len(marker):]
	end := strings.Index(rest, "</code>")
	if end < 0 {
		t.Fatalf("unterminated telegram registration code in page:\n%s", body)
	}

	return rest[:end]
}

func TestOrganizationTelegramBotNameAndCodeTTLSave(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()
	admin := sessionForUser(testUser())

	form := url.Values{
		"telegram_proxy_url":        {"https://site.example/itsend.php"},
		"telegram_token":            {"secret"},
		"telegram_bot_name":         {"@my_company_bot"},
		"telegram_code_ttl_minutes": {"20"},
	}

	rec := postOrganizationTelegramSave(t, "1", form, admin, false, h.organizationTelegramSave)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("save status = %d, want 303; body:\n%s", rec.Code, rec.Body.String())
	}

	settings, err := h.store.CompanySettings(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if settings.TelegramBotName != "my_company_bot" || settings.TelegramCodeTTLMinutes != 20 {
		t.Fatalf("saved telegram bot fields = %q / %d",
			settings.TelegramBotName, settings.TelegramCodeTTLMinutes)
	}

	page := renderOrganizationNotificationsPage(
		t, h, "/management/organizations/1/notifications", admin,
	)
	if page.Code != http.StatusOK {
		t.Fatalf("notifications page status = %d, want 200", page.Code)
	}
	body := page.Body.String()
	for _, fragment := range []string{
		`name="telegram_bot_name"`,
		`value="my_company_bot"`,
		`name="telegram_code_ttl_minutes"`,
		`value="20"`,
		`/integrations/telegram/webhook`,
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("notifications page does not contain %q", fragment)
		}
	}

	invalidBot := url.Values{}
	for key, values := range form {
		invalidBot[key] = append([]string(nil), values...)
	}
	invalidBot.Set("telegram_bot_name", "bad name")

	rec = postOrganizationTelegramSave(t, "1", invalidBot, admin, false, h.organizationTelegramSave)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "Имя бота Telegram") {
		t.Fatalf("invalid bot name status = %d, want 400 with message", rec.Code)
	}

	for _, ttl := range []string{"9", "31"} {
		invalidTTL := url.Values{}
		for key, values := range form {
			invalidTTL[key] = append([]string(nil), values...)
		}
		invalidTTL.Set("telegram_code_ttl_minutes", ttl)

		rec = postOrganizationTelegramSave(t, "1", invalidTTL, admin, false, h.organizationTelegramSave)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "от 10 до 30") {
			t.Errorf("TTL %s: status = %d, want 400 with message", ttl, rec.Code)
		}
	}

	settings, err = h.store.CompanySettings(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if settings.TelegramBotName != "my_company_bot" || settings.TelegramCodeTTLMinutes != 20 {
		t.Fatalf("invalid saves changed bot fields = %q / %d",
			settings.TelegramBotName, settings.TelegramCodeTTLMinutes)
	}
}

func TestUserSettingsShowsTelegramRegistrationLinkAndRegeneratesCode(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()
	h.now = func() time.Time {
		return time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	}

	user, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}

	// Telegram is not configured for the organization: no registration card.
	rec := renderUserSettingsPage(t, h, sessionForUser(user))
	if rec.Code != http.StatusOK {
		t.Fatalf("settings page status = %d, want 200", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "telegram-connect") {
		t.Fatal("telegram registration card must be hidden when Telegram is not configured")
	}

	configureTelegramSettings(t, h, "cws_test_bot", 20)

	rec = renderUserSettingsPage(t, h, sessionForUser(user))
	if rec.Code != http.StatusOK {
		t.Fatalf("settings page status = %d, want 200; body:\n%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	code := extractTelegramCode(t, body)
	if len(code) != 12 {
		t.Fatalf("registration code %q must have length 12", code)
	}
	for _, fragment := range []string{
		`class="digest-layers telegram-connect"`,
		"Код регистрации:",
		`href="https://t.me/cws_test_bot?start=` + code + `"`,
		"Открыть бота @cws_test_bot",
		"/start " + code,
		"20 мин.",
		"10:20",
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("settings page does not contain %q", fragment)
		}
	}
	if strings.Contains(body, "Бот уведомлений подключён") {
		t.Error("disconnected user must not see the connected checkbox")
	}

	// Opening the page again generates a new code; the previous code is no
	// longer valid.
	rec = renderUserSettingsPage(t, h, sessionForUser(user))
	newCode := extractTelegramCode(t, rec.Body.String())
	if newCode == code {
		t.Fatal("opening the settings page must generate a new registration code")
	}
	if _, err := h.store.CompleteTelegramRegistration(
		ctx, service.HashTelegramRegistrationCode(code), "123456789", h.now(),
	); !errors.Is(err, repository.ErrTelegramCodeInvalid) {
		t.Fatalf("previous code must be invalid after reopening the page: %v", err)
	}

	// Without a bot name the code is still shown, but there is no t.me link.
	if err := h.settings.UpdateTelegram(ctx, 1, "admin", service.TelegramInput{
		URL:            "https://proxy.example/itsend.php",
		Token:          "",
		BotName:        "",
		CodeTTLMinutes: 15,
	}); err != nil {
		t.Fatalf("UpdateTelegram(clear bot name) = %v", err)
	}
	rec = renderUserSettingsPage(t, h, sessionForUser(user))
	body = rec.Body.String()
	extractTelegramCode(t, body)
	if !strings.Contains(body, "Имя бота ещё не задано") {
		t.Error("settings page must explain that the bot name is not configured")
	}
	if strings.Contains(body, "https://t.me/") {
		t.Error("settings page must not render a bot link without a bot name")
	}
}

func TestTelegramBotConnectedCheckboxAndDisconnect(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	h.now = func() time.Time { return now }
	configureTelegramSettings(t, h, "cws_test_bot", 15)

	user, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}

	rec := renderUserSettingsPage(t, h, sessionForUser(user))
	code := extractTelegramCode(t, rec.Body.String())

	if _, err := h.store.CompleteTelegramRegistration(
		ctx, service.HashTelegramRegistrationCode(code), "555666777", now,
	); err != nil {
		t.Fatalf("CompleteTelegramRegistration() = %v", err)
	}

	user, err = h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if user.TelegramChatID != "555666777" {
		t.Fatalf("TelegramChatID = %q, want 555666777", user.TelegramChatID)
	}
	if user.TelegramRegisteredAt == "" || !user.TelegramBotConnected() {
		t.Fatalf("Telegram registration timestamp = %q, connected=%v",
			user.TelegramRegisteredAt, user.TelegramBotConnected())
	}
	if !user.CalendarDigestTelegram {
		t.Fatal("Telegram digest channel must be enabled after bot registration")
	}

	rec = renderUserSettingsPage(t, h, sessionForUser(user))
	body := rec.Body.String()
	for _, fragment := range []string{
		`name="telegram_connected"`,
		`name="telegram_connected_present"`,
		"checked",
		"Бот уведомлений подключён",
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("connected settings page does not contain %q", fragment)
		}
	}
	if strings.Contains(body, "Код регистрации:") || strings.Contains(body, `class="telegram-code"`) {
		t.Error("connected user must see the checkbox instead of a registration link and code")
	}

	// Saving the form with the checked checkbox keeps the binding.
	saveSettings := func(keepConnected bool) *httptest.ResponseRecorder {
		form := url.Values{
			"theme":                      {"dark"},
			"telegram_connected_present": {"1"},
		}
		if keepConnected {
			form.Set("telegram_connected", "1")
		}
		req := httptest.NewRequest(http.MethodPost, "/settings", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req = addTestUser(req, sessionForUser(user), "valid-csrf")
		rec := httptest.NewRecorder()
		h.settingsSave(rec, req)

		return rec
	}

	if rec := saveSettings(true); rec.Code != http.StatusSeeOther {
		t.Fatalf("save with checked checkbox status = %d, want 303", rec.Code)
	}
	updated, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if updated.TelegramChatID != "555666777" {
		t.Fatalf("checked checkbox cleared TelegramChatID: %q", updated.TelegramChatID)
	}

	// Unchecking the checkbox deletes the chat id and the next visit shows a
	// fresh registration link/code.
	if rec := saveSettings(false); rec.Code != http.StatusSeeOther {
		t.Fatalf("save with unchecked checkbox status = %d, want 303", rec.Code)
	}
	updated, err = h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if updated.TelegramChatID != "" || updated.TelegramRegisteredAt != "" || updated.TelegramBotConnected() {
		t.Fatalf("unchecked checkbox did not clear Telegram binding: chat=%q registered=%q",
			updated.TelegramChatID, updated.TelegramRegisteredAt)
	}
	if updated.CalendarDigestTelegram {
		t.Fatal("unchecked checkbox must disable the Telegram delivery channel")
	}

	rec = renderUserSettingsPage(t, h, sessionForUser(updated))
	body = rec.Body.String()
	code = extractTelegramCode(t, body)
	if !strings.Contains(body, `href="https://t.me/cws_test_bot?start=`+code+`"`) {
		t.Error("after disconnect the settings page must show a new bot link with a code")
	}
	if strings.Contains(body, "Бот уведомлений подключён") {
		t.Error("after disconnect the connected checkbox must disappear")
	}

	// The manual Telegram chat ID field is no longer part of profile editing.
	profileReq := httptest.NewRequest(http.MethodGet, "/profile/edit", nil)
	profileReq = addTestUser(profileReq, sessionForUser(updated), "csrf-token")
	profileRec := httptest.NewRecorder()
	h.edit(profileRec, profileReq)
	if strings.Contains(profileRec.Body.String(), `name="telegram_chat_id"`) {
		t.Error("profile edit must not contain the manual Telegram chat ID field")
	}
}

func postTelegramWebhook(
	t *testing.T,
	h *Handler,
	body string,
) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(
		http.MethodPost,
		"/integrations/telegram/webhook",
		strings.NewReader(body),
	)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.telegramWebhook(rec, req)

	return rec
}

func decodeWebhookResult(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()

	if rec.Code != http.StatusOK {
		t.Fatalf("webhook status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("webhook JSON = %q: %v", rec.Body.String(), err)
	}

	return payload
}

func TestTelegramWebhookCompletesRegistration(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	h.now = func() time.Time { return now }

	saveCode := func(userID, companyID int, code string, expires time.Time) {
		t.Helper()
		if err := h.store.SaveTelegramRegistrationCode(
			ctx, userID, companyID, service.HashTelegramRegistrationCode(code), expires,
		); err != nil {
			t.Fatalf("SaveTelegramRegistrationCode() = %v", err)
		}
	}
	generateCode := func() string {
		t.Helper()
		code, err := service.GenerateTelegramRegistrationCode()
		if err != nil {
			t.Fatal(err)
		}

		return code
	}

	// Standard Telegram Update JSON with the /start deep-link command.
	code := generateCode()
	saveCode(2, 1, code, now.Add(15*time.Minute))
	body := fmt.Sprintf(
		`{"update_id":1,"message":{"message_id":2,"chat":{"id":123456789,"type":"private"},"text":"/start %s"}}`,
		code,
	)
	rec := postTelegramWebhook(t, h, body)
	payload := decodeWebhookResult(t, rec)
	if payload["ok"] != true || payload["registered"] != true {
		t.Fatalf("webhook result = %+v", payload)
	}
	user, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if user.TelegramChatID != "123456789" {
		t.Fatalf("TelegramChatID = %q, want 123456789", user.TelegramChatID)
	}
	if user.TelegramRegisteredAt == "" || !user.TelegramBotConnected() || !user.CalendarDigestTelegram {
		t.Fatalf("webhook registration did not mark Telegram connected/enabled: %+v", user)
	}

	// The code is single-use.
	rec = postTelegramWebhook(t, h, body)
	payload = decodeWebhookResult(t, rec)
	if payload["ok"] != false || payload["error"] != "invalid code" {
		t.Fatalf("reused code result = %+v", payload)
	}
	user, err = h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if user.TelegramChatID != "123456789" {
		t.Fatalf("reused code changed TelegramChatID: %q", user.TelegramChatID)
	}

	// Plain code message (lowercase input is normalized) and a simplified
	// payload with top-level chat_id/code also work.
	code = generateCode()
	saveCode(1, 1, code, now.Add(15*time.Minute))
	rec = postTelegramWebhook(t, h, fmt.Sprintf(
		`{"message":{"chat":{"id":456,"type":"private"},"text":"%s"}}`,
		strings.ToLower(code),
	))
	payload = decodeWebhookResult(t, rec)
	if payload["ok"] != true || payload["registered"] != true {
		t.Fatalf("plain code result = %+v", payload)
	}
	admin, err := h.store.UserByID(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if admin.TelegramChatID != "456" {
		t.Fatalf("admin TelegramChatID = %q, want 456", admin.TelegramChatID)
	}

	code = generateCode()
	saveCode(2, 1, code, now.Add(15*time.Minute))
	rec = postTelegramWebhook(t, h, fmt.Sprintf(
		`{"chat_id":"654321","code":"%s"}`, code,
	))
	payload = decodeWebhookResult(t, rec)
	if payload["ok"] != true || payload["registered"] != true {
		t.Fatalf("simple payload result = %+v", payload)
	}
	user, err = h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if user.TelegramChatID != "654321" {
		t.Fatalf("TelegramChatID = %q, want 654321", user.TelegramChatID)
	}

	// An expired code is rejected and does not change the stored chat id.
	expiredCode := generateCode()
	saveCode(2, 1, expiredCode, now.Add(-time.Minute))
	rec = postTelegramWebhook(t, h, fmt.Sprintf(
		`{"message":{"chat":{"id":777,"type":"private"},"text":"/start %s"}}`, expiredCode,
	))
	payload = decodeWebhookResult(t, rec)
	if payload["ok"] != false || payload["error"] != "invalid code" {
		t.Fatalf("expired code result = %+v", payload)
	}
	user, err = h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if user.TelegramChatID != "654321" {
		t.Fatalf("expired code changed TelegramChatID: %q", user.TelegramChatID)
	}

	// Group chats are not bound to an employee; /start without a valid code is
	// ignored.
	code = generateCode()
	saveCode(2, 1, code, now.Add(15*time.Minute))
	groupBody := fmt.Sprintf(
		`{"message":{"chat":{"id":-100123,"type":"supergroup"},"text":"/start %s"}}`, code,
	)
	payload = decodeWebhookResult(t, postTelegramWebhook(t, h, groupBody))
	if payload["ok"] != false || payload["error"] != "private chat required" {
		t.Fatalf("group chat result = %+v", payload)
	}

	bareStart := `{"message":{"chat":{"id":123456789,"type":"private"},"text":"/start"}}`
	payload = decodeWebhookResult(t, postTelegramWebhook(t, h, bareStart))
	if payload["ok"] != true || payload["ignored"] != true {
		t.Fatalf("bare /start result = %+v", payload)
	}
}
