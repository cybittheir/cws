package service

import (
	"context"
	"html"
	"time"

	"corporate-workspace/internal/domain"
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
	template, err := s.settings.NotificationTemplate(
		ctx, invitation.CompanyID, domain.NotificationTemplateInvitation,
	)
	if err != nil {
		return err
	}

	return s.settings.Send(ctx, invitation.CompanyID, buildInvitationMessage(template, invitation))
}

func buildInvitationMessage(
	template domain.NotificationTemplate,
	invitation Invitation,
) mailer.Message {
	location, err := time.LoadLocation(invitation.TimeZone)
	if err != nil {
		location = time.UTC
	}

	expires := invitation.ExpiresAt.In(location).Format("02.01.2006 15:04")

	extraText := map[string]string{
		"LINK":    invitation.Link,
		"EXPIRES": expires,
	}
	extraHTML := map[string]string{
		"LINK": `<a href="` + html.EscapeString(invitation.Link) + `">` +
			html.EscapeString(invitation.Link) + `</a>`,
	}

	subject, text, page := renderNotificationTemplate(
		template,
		invitation.CompanyName,
		notificationPerson{
			FirstName:  invitation.FirstName,
			LastName:   invitation.LastName,
			MiddleName: invitation.MiddleName,
			FullName:   invitation.FullName,
		},
		extraText,
		extraHTML,
	)

	return mailer.Message{
		To:      invitation.Email,
		Subject: subject,
		Text:    text,
		HTML:    page,
	}
}
