package http

import (
	"context"
	"net/url"
	"strings"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/service"
)

const (
	telegramRegistrationTTLMin = 10
	telegramRegistrationTTLMax = 30
	telegramRegistrationTTLDef = 15
)

// TelegramConnectView is the Telegram registration card shown in the user
// settings. When the chat is already connected it shows the checkbox; otherwise
// it shows a fresh one-time code and a t.me link with that code.
type TelegramConnectView struct {
	Connected  bool
	BotName    string
	Code       string
	Link       string
	ExpiresAt  string
	TTLMinutes int
}

func telegramBotLink(botName, code string) string {
	if strings.TrimSpace(botName) == "" || strings.TrimSpace(code) == "" {
		return ""
	}

	return "https://t.me/" + url.PathEscape(botName) + "?start=" + url.QueryEscape(code)
}

// telegramConnectView builds the registration card for the active company and
// generates a new registration code when the employee is not connected yet.
func (h *Handler) telegramConnectView(
	ctx context.Context,
	session domain.SessionContext,
) *TelegramConnectView {
	companyID := session.ActiveCompanyID
	if companyID <= 0 || session.User.ID <= 0 {
		return nil
	}

	settings, err := h.settings.Get(ctx, companyID)
	if err != nil {
		h.logger.Printf("telegram connect settings: %v", err)
		return nil
	}
	if !settings.TelegramDeliveryConfigured() {
		return nil
	}

	ttl := settings.TelegramCodeTTLMinutes
	if ttl < telegramRegistrationTTLMin || ttl > telegramRegistrationTTLMax {
		ttl = telegramRegistrationTTLDef
	}

	view := &TelegramConnectView{
		Connected:  session.User.TelegramBotConnected(),
		BotName:    settings.TelegramBotName,
		TTLMinutes: ttl,
	}
	if view.Connected {
		return view
	}

	location := h.sidebarLocation(session)
	var lastErr error

	for attempt := 0; attempt < 5; attempt++ {
		code, err := service.GenerateTelegramRegistrationCode()
		if err != nil {
			lastErr = err
			break
		}

		expiresAt := h.loginTime().UTC().Add(time.Duration(ttl) * time.Minute)
		err = h.store.SaveTelegramRegistrationCode(
			ctx,
			session.User.ID,
			companyID,
			service.HashTelegramRegistrationCode(code),
			expiresAt,
		)
		if err != nil {
			lastErr = err
			continue
		}

		view.Code = code
		view.ExpiresAt = expiresAt.In(location).Format("15:04")
		view.Link = telegramBotLink(view.BotName, code)

		return view
	}

	if lastErr != nil {
		h.logger.Printf("telegram registration code: %v", lastErr)
	}

	return view
}
