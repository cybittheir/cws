package http

import (
	"context"
	"strings"

	"corporate-workspace/internal/domain"
)

// NotificationChannelsView describes which digest delivery channels are
// available to the signed-in employee. Unavailable channels are still rendered
// in the settings form as disabled checkboxes with an explanation.
type NotificationChannelsView struct {
	EmailAvailable      bool
	EmailHint           string
	TelegramConfigured  bool
	TelegramAvailable   bool
	TelegramHint        string
	MattermostAvailable bool
	MattermostHint      string
}

func (h *Handler) notificationChannelsView(
	ctx context.Context,
	session domain.SessionContext,
) *NotificationChannelsView {
	view := &NotificationChannelsView{
		EmailHint:      "Почта не настроена в управлении уведомлениями.",
		TelegramHint:   "Telegram не настроен в управлении уведомлениями.",
		MattermostHint: "Mattermost не настроен в управлении уведомлениями.",
	}

	if session.ActiveCompanyID <= 0 || h.settings == nil {
		return view
	}

	settings, err := h.settings.Get(ctx, session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("notification channels settings: %v", err)
		return view
	}

	if strings.TrimSpace(session.User.Email) != "" {
		if _, ok, err := h.settings.SMTPConfig(ctx, session.ActiveCompanyID); err == nil && ok {
			view.EmailAvailable = true
			view.EmailHint = ""
		} else if err != nil {
			h.logger.Printf("notification channels SMTP check: %v", err)
		}
	}
	if !settings.SMTPEnabled {
		view.EmailHint = "Отправка почты выключена в управлении уведомлениями."
	}

	if settings.TelegramDeliveryConfigured() {
		view.TelegramConfigured = true
		if session.User.TelegramBotConnected() {
			view.TelegramAvailable = true
			view.TelegramHint = ""
		} else {
			view.TelegramHint = "Подключите бота уведомлений ниже, чтобы получать рассылку в Telegram."
		}
	}

	if !settings.MattermostDeliveryConfigured() {
		return view
	}

	view.MattermostHint = "Укажите никнейм Mattermost в профиле."
	if h.store == nil {
		return view
	}

	entry, err := h.store.EmployeeByUser(ctx, session.ActiveCompanyID, session.User.ID)
	if err != nil {
		h.logger.Printf("notification channels employee: %v", err)
		return view
	}
	if strings.TrimSpace(entry.Employee.MattermostUsername) == "" {
		return view
	}

	view.MattermostAvailable = true
	view.MattermostHint = ""

	return view
}
