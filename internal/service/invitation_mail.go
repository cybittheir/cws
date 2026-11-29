package service

import (
	"context"
	"fmt"
	"html"
	"strings"
	"time"

	"corporate-workspace/internal/mailer"
)

// SMTPInvitationSender delivers invitations through the SMTP settings stored
// in the database. When SMTP is disabled it fails, so the account stays
// inactive and the import report shows the problem.
type SMTPInvitationSender struct {
	settings *SettingsService
}

func NewSMTPInvitationSender(settings *SettingsService) *SMTPInvitationSender {
	return &SMTPInvitationSender{settings: settings}
}

func (s *SMTPInvitationSender) Send(ctx context.Context, invitation Invitation) error {
	return s.settings.Send(ctx, invitation.CompanyID, buildInvitationMessage(invitation))
}

func buildInvitationMessage(invitation Invitation) mailer.Message {
	location, err := time.LoadLocation(invitation.TimeZone)
	if err != nil {
		location = time.UTC
	}

	expires := invitation.ExpiresAt.In(location).Format("02.01.2006 15:04")

	greeting := "Здравствуйте!"
	if invitation.FullName != "" {
		greeting = "Здравствуйте, " + invitation.FullName + "!"
	}

	text := fmt.Sprintf(
		"%s\n\nВас пригласили в корпоративное пространство «%s».\n"+
			"Чтобы задать пароль и войти, откройте ссылку:\n%s\n\n"+
			"Ссылка действует до %s.\n"+
			"Если вы не ожидали это письмо, просто проигнорируйте его.\n",
		greeting, invitation.CompanyName, invitation.Link, expires,
	)

	page := fmt.Sprintf(
		"<p>%s</p>"+
			"<p>Вас пригласили в корпоративное пространство «%s».</p>"+
			"<p><a href=\"%s\">Задать пароль и войти</a></p>"+
			"<p>Ссылка действует до %s.</p>"+
			"<p>Если вы не ожидали это письмо, просто проигнорируйте его.</p>",
		html.EscapeString(greeting),
		html.EscapeString(invitation.CompanyName),
		html.EscapeString(invitation.Link),
		html.EscapeString(expires),
	)

	return mailer.Message{
		To:      invitation.Email,
		Subject: "Приглашение в «" + strings.TrimSpace(invitation.CompanyName) + "»",
		Text:    text,
		HTML:    page,
	}
}
