package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const telegramDirectAPI = "https://api.telegram.org"

// TelegramConfig is the decrypted per-organization Telegram integration.
type TelegramConfig struct {
	// ProxyURL is the full HTTPS webhook-proxy endpoint (for example
	// https://site.example/tbot/itsend.php). Empty means api.telegram.org.
	ProxyURL string
	Token    string
}

// SendTelegramMessage sends a Telegram message to a chat. When ProxyURL is set
// it follows the webhook-proxy contract: POST JSON with chat_id and text and
// the token in the tc query parameter (like the itsend.php proxy example).
// Otherwise it calls the Telegram Bot API sendMessage method directly.
func SendTelegramMessage(
	ctx context.Context,
	config TelegramConfig,
	chatID, message string,
) error {
	client := &http.Client{Timeout: 15 * time.Second}

	return sendTelegram(ctx, client, config, chatID, message)
}

type telegramSendPayload struct {
	ChatID                string `json:"chat_id"`
	Text                  string `json:"text"`
	DisableWebPagePreview bool   `json:"disable_web_page_preview"`
}

func sendTelegram(
	ctx context.Context,
	client *http.Client,
	config TelegramConfig,
	chatID, message string,
) error {
	if ctx == nil {
		ctx = context.Background()
	}

	token := strings.TrimSpace(config.Token)
	if token == "" {
		return ErrTelegramNotConfigured
	}

	chatID = strings.TrimSpace(chatID)
	if chatID == "" {
		return errors.New("telegram chat id is empty")
	}

	message = strings.TrimSpace(message)
	if message == "" {
		return errors.New("telegram message is empty")
	}

	endpoint, err := telegramEndpoint(config, token)
	if err != nil {
		return err
	}

	encoded, err := json.Marshal(telegramSendPayload{
		ChatID:                chatID,
		Text:                  message,
		DisableWebPagePreview: true,
	})
	if err != nil {
		return err
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(encoded))
	if err != nil {
		return err
	}

	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")

	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	data, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return err
	}

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		detail := truncateTelegramDetail(strings.TrimSpace(string(data)))
		if detail != "" {
			return fmt.Errorf("status %d: %s", response.StatusCode, detail)
		}

		return fmt.Errorf("status %d", response.StatusCode)
	}

	if body := bytes.TrimSpace(data); len(body) > 0 {
		var result struct {
			OK          *bool  `json:"ok"`
			Description string `json:"description"`
		}

		if err := json.Unmarshal(body, &result); err == nil &&
			result.OK != nil && !*result.OK {
			description := strings.TrimSpace(result.Description)
			if description == "" {
				description = "unknown error"
			}

			return fmt.Errorf("telegram: %s", truncateTelegramDetail(description))
		}
	}

	return nil
}

func telegramEndpoint(config TelegramConfig, token string) (string, error) {
	proxyURL := strings.TrimSpace(config.ProxyURL)
	if proxyURL == "" {
		return telegramDirectAPI + "/bot" + url.PathEscape(token) + "/sendMessage", nil
	}

	parsed, err := url.Parse(proxyURL)
	if err != nil || parsed.Host == "" {
		return "", errors.New("invalid telegram proxy URL")
	}

	query := parsed.Query()
	query.Set("tc", token)
	parsed.RawQuery = query.Encode()

	return parsed.String(), nil
}

func truncateTelegramDetail(detail string) string {
	runes := []rune(detail)
	if len(runes) > 300 {
		return string(runes[:300]) + "…"
	}

	return detail
}
