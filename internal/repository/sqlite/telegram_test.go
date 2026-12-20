package sqlite

import (
	"context"
	"testing"
	"time"

	"corporate-workspace/internal/repository"
)

func TestTelegramDigestRecipientsRequireBotRegistration(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	// User 1 has a legacy manual chat id but never completed the bot
	// registration, so the legacy value must not be treated as connected.
	if _, err := store.db.ExecContext(ctx, `
UPDATE users
SET telegram_chat_id = '111', telegram_username = 'anna',
    calendar_digest_birthdays = 1, calendar_digest_telegram = 1
WHERE id = 1
`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.ExecContext(ctx, `
UPDATE users
SET telegram_chat_id = '222', telegram_username = 'ivan',
    telegram_registered_at = '2026-12-20 10:00:00',
    calendar_digest_birthdays = 1, calendar_digest_vacations = 1,
    calendar_digest_telegram = 1
WHERE id = 2
`); err != nil {
		t.Fatal(err)
	}

	legacy, err := store.UserByID(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if legacy.TelegramChatID != "111" || legacy.TelegramRegisteredAt != "" || legacy.TelegramBotConnected() {
		t.Fatalf("legacy user Telegram fields = %q / %q connected=%v",
			legacy.TelegramChatID, legacy.TelegramRegisteredAt, legacy.TelegramBotConnected())
	}

	registered, err := store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if registered.TelegramChatID != "222" || registered.TelegramUsername != "ivan" ||
		registered.TelegramRegisteredAt == "" || !registered.TelegramBotConnected() {
		t.Fatalf("registered user Telegram fields = %q / %q / %q",
			registered.TelegramChatID, registered.TelegramUsername, registered.TelegramRegisteredAt)
	}

	birthdays, err := store.TelegramDigestRecipients(ctx, 1, "birthdays")
	if err != nil {
		t.Fatal(err)
	}
	if len(birthdays) != 1 {
		t.Fatalf("birthday Telegram recipients = %+v, want only registered user 2", birthdays)
	}
	if birthdays[0].UserID != 2 || birthdays[0].ChatID != "222" || birthdays[0].Username != "ivan" {
		t.Fatalf("birthday recipient = %+v", birthdays[0])
	}

	vacations, err := store.TelegramDigestRecipients(ctx, 1, "vacations")
	if err != nil {
		t.Fatal(err)
	}
	if len(vacations) != 1 || vacations[0].UserID != 2 || vacations[0].ChatID != "222" {
		t.Fatalf("vacation Telegram recipients = %+v, want only user 2", vacations)
	}

	// Once the legacy user completes registration (registered_at is set), the
	// chat id starts receiving notifications.
	if _, err := store.db.ExecContext(ctx, `
UPDATE users SET telegram_registered_at = '2026-12-20 11:00:00' WHERE id = 1
`); err != nil {
		t.Fatal(err)
	}
	birthdays, err = store.TelegramDigestRecipients(ctx, 1, "birthdays")
	if err != nil {
		t.Fatal(err)
	}
	if len(birthdays) != 2 || birthdays[0].UserID != 1 || birthdays[1].UserID != 2 {
		t.Fatalf("birthday recipients after registration = %+v, want users 1 and 2", birthdays)
	}

	// A user without a chat id or with the Telegram channel disabled must not
	// receive Telegram notifications.
	if _, err := store.db.ExecContext(ctx, `
UPDATE users SET telegram_chat_id = '' WHERE id = 1
`); err != nil {
		t.Fatal(err)
	}
	birthdays, err = store.TelegramDigestRecipients(ctx, 1, "birthdays")
	if err != nil {
		t.Fatal(err)
	}
	if len(birthdays) != 1 || birthdays[0].UserID != 2 {
		t.Fatalf("recipients without chat id = %+v, want only user 2", birthdays)
	}

	if _, err := store.db.ExecContext(ctx, `
UPDATE users SET calendar_digest_telegram = 0 WHERE id = 2
`); err != nil {
		t.Fatal(err)
	}
	birthdays, err = store.TelegramDigestRecipients(ctx, 1, "birthdays")
	if err != nil {
		t.Fatal(err)
	}
	if len(birthdays) != 0 {
		t.Fatalf("recipients with disabled Telegram channel = %+v, want none", birthdays)
	}

	if got, err := store.TelegramDigestRecipients(ctx, 2, "birthdays"); err != nil || len(got) != 0 {
		t.Fatalf("another company's Telegram recipients = %+v, %v", got, err)
	}

	if _, err := store.TelegramDigestRecipients(ctx, 1, "holidays"); err == nil {
		t.Fatal("unknown digest layer must be rejected")
	}
}

func TestCompleteTelegramRegistrationMarksUserConnected(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)

	if err := store.SaveTelegramRegistrationCode(ctx, 2, 1, "hash-1", now.Add(15*time.Minute)); err != nil {
		t.Fatalf("SaveTelegramRegistrationCode() = %v", err)
	}

	registration, err := store.CompleteTelegramRegistration(ctx, "hash-1", "987654321", now)
	if err != nil {
		t.Fatalf("CompleteTelegramRegistration() = %v", err)
	}
	if registration.UserID != 2 || registration.CompanyID != 1 || registration.ChatID != "987654321" {
		t.Fatalf("registration = %+v", registration)
	}

	user, err := store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if user.TelegramChatID != "987654321" || user.TelegramRegisteredAt == "" || !user.TelegramBotConnected() {
		t.Fatalf("user after registration = %+v", user)
	}
	if !user.CalendarDigestTelegram {
		t.Fatal("Telegram digest channel must turn on after bot registration")
	}

	if _, err := store.CompleteTelegramRegistration(ctx, "hash-1", "111222333", now); err != repository.ErrTelegramCodeInvalid {
		t.Fatalf("reused code error = %v, want ErrTelegramCodeInvalid", err)
	}

	if err := store.SaveTelegramRegistrationCode(ctx, 2, 1, "hash-2", now.Add(15*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := store.ClearUserTelegramChatID(ctx, 2); err != nil {
		t.Fatalf("ClearUserTelegramChatID() = %v", err)
	}
	user, err = store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if user.TelegramChatID != "" || user.TelegramRegisteredAt != "" || user.TelegramBotConnected() {
		t.Fatalf("user after disconnect = %+v", user)
	}
	if user.CalendarDigestTelegram {
		t.Fatal("Telegram digest channel must turn off after disconnect")
	}
	if _, err := store.CompleteTelegramRegistration(ctx, "hash-2", "111222333", now); err != repository.ErrTelegramCodeInvalid {
		t.Fatalf("cleared pending code error = %v, want ErrTelegramCodeInvalid", err)
	}
}

func TestSaveUserTelegramChatIDMarksConnectedAndClearsPendingCode(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)

	if err := store.SaveTelegramRegistrationCode(ctx, 2, 1, "pending-hash", now.Add(15*time.Minute)); err != nil {
		t.Fatalf("SaveTelegramRegistrationCode() = %v", err)
	}
	if err := store.SaveUserTelegramChatID(ctx, 2, "254325142"); err != nil {
		t.Fatalf("SaveUserTelegramChatID() = %v", err)
	}

	user, err := store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if user.TelegramChatID != "254325142" || user.TelegramRegisteredAt == "" ||
		!user.TelegramBotConnected() || !user.CalendarDigestTelegram {
		t.Fatalf("user after manual chat ID save = %+v", user)
	}
	if _, err := store.CompleteTelegramRegistration(ctx, "pending-hash", "111222333", now); err != repository.ErrTelegramCodeInvalid {
		t.Fatalf("pending code after manual save error = %v, want ErrTelegramCodeInvalid", err)
	}

	if err := store.SaveUserTelegramChatID(ctx, 2, "987654321"); err != nil {
		t.Fatalf("SaveUserTelegramChatID(change) = %v", err)
	}
	user, err = store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if user.TelegramChatID != "987654321" || !user.TelegramBotConnected() {
		t.Fatalf("user after manual chat ID change = %+v", user)
	}

	if err := store.ClearUserTelegramChatID(ctx, 2); err != nil {
		t.Fatalf("ClearUserTelegramChatID() = %v", err)
	}
	user, err = store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if user.TelegramChatID != "" || user.TelegramRegisteredAt != "" ||
		user.TelegramBotConnected() || user.CalendarDigestTelegram {
		t.Fatalf("user after disconnect = %+v", user)
	}
}
