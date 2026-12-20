package service

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestUpdateTelegramEncryptsKeepsAndClearsToken(t *testing.T) {
	ctx := context.Background()
	store, svc := newSettingsFixture(t)

	if err := svc.Update(ctx, 1, "root", validSettingsInput()); err != nil {
		t.Fatalf("Update() = %v", err)
	}

	if err := svc.UpdateTelegram(ctx, 1, "root", TelegramInput{
		URL:   "https://site.example/tbot/itsend.php",
		Token: "tg-secret",
	}); err != nil {
		t.Fatalf("UpdateTelegram() = %v", err)
	}

	saved := store.settings[1]
	if saved.TelegramProxyURL != "https://site.example/tbot/itsend.php" {
		t.Fatalf("TelegramProxyURL = %q", saved.TelegramProxyURL)
	}
	if saved.TelegramTokenEnc == "" || strings.Contains(saved.TelegramTokenEnc, "tg-secret") {
		t.Fatalf("token must be encrypted: %q", saved.TelegramTokenEnc)
	}
	if !saved.TelegramTokenSet() || !saved.TelegramDeliveryConfigured() {
		t.Fatalf("saved Telegram settings are not enabled: %+v", saved)
	}
	if saved.SMTPHost != "smtp.example.com" || saved.DailyDigestTime != "09:00" {
		t.Fatalf("Telegram update lost mail settings: %+v", saved)
	}

	config, ok, err := svc.TelegramConfig(ctx, 1)
	if err != nil || !ok ||
		config.ProxyURL != "https://site.example/tbot/itsend.php" ||
		config.Token != "tg-secret" {
		t.Fatalf("TelegramConfig() = %+v, %v, %v", config, ok, err)
	}

	encrypted := saved.TelegramTokenEnc
	if err := svc.UpdateTelegram(ctx, 1, "root", TelegramInput{
		URL: "https://other.example/send",
	}); err != nil {
		t.Fatalf("UpdateTelegram(empty token) = %v", err)
	}
	saved = store.settings[1]
	if saved.TelegramTokenEnc != encrypted || saved.TelegramProxyURL != "https://other.example/send" {
		t.Fatalf("empty token must keep the stored one: %+v", saved)
	}

	for name, input := range map[string]TelegramInput{
		"http url":            {URL: "http://site.example/tbot/itsend.php"},
		"relative url":        {URL: "site.example/tbot/itsend.php"},
		"line break in url":   {URL: "https://site.example/\r\nX: y"},
		"line break in token": {Token: "abc\r\ndef"},
	} {
		if err := svc.UpdateTelegram(ctx, 1, "root", input); err == nil {
			t.Errorf("%s: expected validation error", name)
		}
	}

	if err := svc.UpdateTelegram(ctx, 1, "root", TelegramInput{
		URL:        "https://site.example/tbot/itsend.php",
		ClearToken: true,
	}); err == nil {
		t.Fatal("clearing the token while a proxy URL is set must be rejected")
	}

	if err := svc.UpdateTelegram(ctx, 1, "root", TelegramInput{
		URL:        "",
		ClearToken: true,
	}); err != nil {
		t.Fatalf("UpdateTelegram(clear both) = %v", err)
	}
	saved = store.settings[1]
	if saved.TelegramProxyURL != "" || saved.TelegramTokenEnc != "" || saved.TelegramDeliveryConfigured() {
		t.Fatalf("cleared Telegram settings = %+v", saved)
	}
	if _, ok, err := svc.TelegramConfig(ctx, 1); err != nil || ok {
		t.Fatalf("TelegramConfig() after clear = %v, %v", ok, err)
	}

	if err := svc.UpdateTelegram(ctx, 1, "root", TelegramInput{
		URL: "https://site.example/tbot/itsend.php",
	}); err == nil {
		t.Fatal("proxy URL without a token must be rejected")
	}
}

func TestTelegramDirectModeAndSecretKeyRequirement(t *testing.T) {
	ctx := context.Background()
	store, svc := newSettingsFixture(t)

	// Empty proxy URL means direct api.telegram.org mode: only a token is needed.
	if err := svc.UpdateTelegram(ctx, 1, "root", TelegramInput{Token: "direct-token"}); err != nil {
		t.Fatalf("UpdateTelegram(direct) = %v", err)
	}
	config, ok, err := svc.TelegramConfig(ctx, 1)
	if err != nil || !ok || config.ProxyURL != "" || config.Token != "direct-token" {
		t.Fatalf("direct TelegramConfig() = %+v, %v, %v", config, ok, err)
	}
	if !store.settings[1].TelegramDeliveryConfigured() {
		t.Fatal("direct mode must be configured when a token is saved")
	}

	noKey := NewSettingsService(&fakeSettingsStore{}, nil)
	var settingsErr *SettingsError
	if err := noKey.UpdateTelegram(ctx, 1, "root", TelegramInput{
		Token: "secret",
	}); !errors.As(err, &settingsErr) {
		t.Fatalf("saving a token without a secret key: got %v", err)
	}
}

func TestSendTelegramUsesStoredConfig(t *testing.T) {
	ctx := context.Background()
	_, svc := newSettingsFixture(t)

	if err := svc.UpdateTelegram(ctx, 1, "root", TelegramInput{
		URL:   "https://site.example/tbot/itsend.php",
		Token: "tg-token",
	}); err != nil {
		t.Fatalf("UpdateTelegram() = %v", err)
	}

	var gotConfig TelegramConfig
	var gotChatID, gotMessage string
	svc.telegramSend = func(
		_ context.Context,
		config TelegramConfig,
		chatID, message string,
	) error {
		gotConfig = config
		gotChatID = chatID
		gotMessage = message

		return nil
	}

	if err := svc.SendTelegram(ctx, 1, "123456789", "Привет из Telegram"); err != nil {
		t.Fatalf("SendTelegram() = %v", err)
	}
	if gotConfig.ProxyURL != "https://site.example/tbot/itsend.php" ||
		gotConfig.Token != "tg-token" ||
		gotChatID != "123456789" || gotMessage != "Привет из Telegram" {
		t.Fatalf("sent telegram = %+v %q %q", gotConfig, gotChatID, gotMessage)
	}

	if err := svc.SendTelegram(ctx, 2, "123456789", "hello"); !errors.Is(err, ErrTelegramNotConfigured) {
		t.Fatalf("another company must not use these settings: got %v", err)
	}

	if err := svc.UpdateTelegram(ctx, 1, "root", TelegramInput{ClearToken: true}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SendTelegram(ctx, 1, "123456789", "hello"); !errors.Is(err, ErrTelegramNotConfigured) {
		t.Fatalf("cleared token must disable delivery: got %v", err)
	}
}
