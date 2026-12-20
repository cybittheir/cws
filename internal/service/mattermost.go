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

// MattermostConfig is the decrypted per-organization Mattermost integration.
type MattermostConfig struct {
	BaseURL string
	Token   string
}

// SendMattermostMessage sends a direct Mattermost message to an employee. It
// resolves the employee by username, opens (or reuses) the direct channel with
// the bot account and posts the message there.
func SendMattermostMessage(
	ctx context.Context,
	config MattermostConfig,
	username, message string,
) error {
	client := &http.Client{Timeout: 15 * time.Second}
	return sendMattermost(ctx, client, config, username, message)
}

func sendMattermost(
	ctx context.Context,
	client *http.Client,
	config MattermostConfig,
	username, message string,
) error {
	if ctx == nil {
		ctx = context.Background()
	}

	baseURL := strings.TrimRight(strings.TrimSpace(config.BaseURL), "/")
	token := strings.TrimSpace(config.Token)
	if baseURL == "" || token == "" {
		return ErrMattermostNotConfigured
	}

	username = strings.TrimSpace(username)
	if username == "" {
		return errors.New("mattermost username is empty")
	}

	var bot struct {
		ID string `json:"id"`
	}
	if err := mattermostRequest(
		ctx, client, http.MethodGet, baseURL+"/api/v4/users/me", token, nil, &bot,
	); err != nil {
		return fmt.Errorf("mattermost current user: %w", err)
	}
	if bot.ID == "" {
		return errors.New("mattermost current user has no id")
	}

	var target struct {
		ID string `json:"id"`
	}
	if err := mattermostRequest(
		ctx, client, http.MethodGet,
		baseURL+"/api/v4/users/username/"+url.PathEscape(username),
		token, nil, &target,
	); err != nil {
		return fmt.Errorf("mattermost user %q: %w", username, err)
	}
	if target.ID == "" {
		return fmt.Errorf("mattermost user %q not found", username)
	}

	var channel struct {
		ID string `json:"id"`
	}
	if err := mattermostRequest(
		ctx, client, http.MethodPost, baseURL+"/api/v4/channels/direct",
		token, []string{bot.ID, target.ID}, &channel,
	); err != nil {
		return fmt.Errorf("mattermost direct channel: %w", err)
	}
	if channel.ID == "" {
		return errors.New("mattermost direct channel has no id")
	}

	post := map[string]string{
		"channel_id": channel.ID,
		"message":    message,
	}
	if err := mattermostRequest(
		ctx, client, http.MethodPost, baseURL+"/api/v4/posts",
		token, post, nil,
	); err != nil {
		return fmt.Errorf("mattermost post: %w", err)
	}

	return nil
}

func mattermostRequest(
	ctx context.Context,
	client *http.Client,
	method, endpoint, token string,
	payload any,
	result any,
) error {
	var body io.Reader

	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return err
		}

		body = bytes.NewReader(encoded)
	}

	request, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return err
	}

	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Accept", "application/json")
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}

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
		detail := strings.TrimSpace(string(data))
		if len(detail) > 300 {
			detail = detail[:300] + "…"
		}
		if detail != "" {
			return fmt.Errorf("status %d: %s", response.StatusCode, detail)
		}

		return fmt.Errorf("status %d", response.StatusCode)
	}

	if result != nil && len(bytes.TrimSpace(data)) > 0 {
		if err := json.Unmarshal(data, result); err != nil {
			return fmt.Errorf("decode response: %w", err)
		}
	}

	return nil
}
