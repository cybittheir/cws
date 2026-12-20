package http

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"corporate-workspace/internal/repository"
	"corporate-workspace/internal/service"
)

const maxTelegramWebhookBytes = 64 << 10

type telegramWebhookMessage struct {
	Text string `json:"text"`
	Chat struct {
		ID   json.RawMessage `json:"id"`
		Type string          `json:"type"`
	} `json:"chat"`
}

type telegramWebhookPayload struct {
	Message *telegramWebhookMessage `json:"message"`
	ChatID  json.RawMessage         `json:"chat_id"`
	Text    string                  `json:"text"`
	Code    string                  `json:"code"`
}

func writeTelegramWebhookJSON(w http.ResponseWriter, status int, payload map[string]any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func telegramWebhookChatID(raw json.RawMessage) string {
	value := strings.TrimSpace(string(raw))
	if value == "" || value == "null" {
		return ""
	}
	if strings.HasPrefix(value, `"`) {
		var decoded string
		if err := json.Unmarshal(raw, &decoded); err != nil {
			return ""
		}

		return strings.TrimSpace(decoded)
	}

	return value
}

func telegramRegistrationCodeFromText(text string) string {
	fields := strings.Fields(strings.TrimSpace(text))
	if len(fields) == 0 {
		return ""
	}

	raw := fields[0]
	if strings.HasPrefix(raw, "/start") {
		if len(fields) < 2 {
			return ""
		}
		raw = fields[1]
	}

	code := service.NormalizeTelegramRegistrationCode(raw)
	if !service.ValidTelegramRegistrationCodeFormat(code) {
		return ""
	}

	return code
}

// telegramWebhook receives Telegram updates (directly from Telegram or
// forwarded by a webhook proxy) and completes the employee registration by the
// one-time code sent to the bot. Both the standard Telegram Update JSON and a
// simplified JSON with top-level chat_id and text/code are accepted.
func (h *Handler) telegramWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxTelegramWebhookBytes+1))
	if err != nil || len(body) == 0 || len(body) > maxTelegramWebhookBytes {
		writeTelegramWebhookJSON(w, http.StatusBadRequest, map[string]any{
			"ok": false, "error": "invalid body",
		})
		return
	}

	var payload telegramWebhookPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		writeTelegramWebhookJSON(w, http.StatusBadRequest, map[string]any{
			"ok": false, "error": "invalid json",
		})
		return
	}

	text := ""
	chatID := ""
	chatType := ""

	if payload.Message != nil {
		text = strings.TrimSpace(payload.Message.Text)
		chatID = telegramWebhookChatID(payload.Message.Chat.ID)
		chatType = strings.TrimSpace(payload.Message.Chat.Type)
	}
	if text == "" {
		text = strings.TrimSpace(payload.Text)
	}
	if text == "" {
		text = strings.TrimSpace(payload.Code)
	}
	if chatID == "" {
		chatID = telegramWebhookChatID(payload.ChatID)
	}

	if chatID == "" || text == "" {
		writeTelegramWebhookJSON(w, http.StatusOK, map[string]any{
			"ok": true, "ignored": true,
		})
		return
	}
	if chatType != "" && chatType != "private" {
		writeTelegramWebhookJSON(w, http.StatusOK, map[string]any{
			"ok": false, "error": "private chat required",
		})
		return
	}
	if validateTelegramChatID(chatID) != nil || strings.HasPrefix(chatID, "-") {
		writeTelegramWebhookJSON(w, http.StatusOK, map[string]any{
			"ok": false, "error": "invalid chat id",
		})
		return
	}

	code := telegramRegistrationCodeFromText(text)
	if code == "" {
		writeTelegramWebhookJSON(w, http.StatusOK, map[string]any{
			"ok": true, "ignored": true,
		})
		return
	}

	registration, err := h.store.CompleteTelegramRegistration(
		r.Context(),
		service.HashTelegramRegistrationCode(code),
		chatID,
		h.loginTime().UTC(),
	)
	if errors.Is(err, repository.ErrTelegramCodeInvalid) {
		if companyID, onCompanyHost := companyHostID(r); onCompanyHost {
			_ = h.settings.SendTelegram(
				r.Context(), companyID, chatID,
				"Код регистрации не найден или истёк. Откройте «Настройки» на сайте и получите новый код.",
			)
		}

		writeTelegramWebhookJSON(w, http.StatusOK, map[string]any{
			"ok": false, "error": "invalid code",
		})
		return
	}
	if err != nil {
		h.logger.Printf("telegram webhook registration: %v", err)
		writeTelegramWebhookJSON(w, http.StatusInternalServerError, map[string]any{
			"ok": false, "error": "internal error",
		})
		return
	}

	if err := h.settings.SendTelegram(
		r.Context(),
		registration.CompanyID,
		chatID,
		"Бот уведомлений подключён. Регистрация завершена.",
	); err != nil {
		h.logger.Printf("telegram registration confirmation for user %d: %v", registration.UserID, err)
	}

	writeTelegramWebhookJSON(w, http.StatusOK, map[string]any{
		"ok": true, "registered": true,
	})
}
