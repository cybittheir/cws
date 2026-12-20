package service

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/mail"
	"strings"
	"unicode/utf8"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/mailer"
	"corporate-workspace/internal/repository"
)

var (
	ErrMailingNoRecipients = errors.New("не выбраны получатели")
	ErrMailingInvalid      = errors.New("проверьте тему и текст письма")
	ErrMailingNoAuthor     = errors.New("у вашей учётной записи не задан корректный email")
)

const (
	maxMailingRecipients = 500
	maxMailingSubject    = 200
	maxMailingText       = 10000
)

// MailingReport summarises a directory mailing.
type MailingReport struct {
	Sent    int
	Failed  int
	Skipped int
}

// MailingService sends messages to employees selected in the directory. The
// message is always sent from the company SMTP account, while Reply-To points
// to the signed-in author. Delivery channels are intentionally not hard-coded
// here: when messenger delivery is added, the recipient's own settings will
// decide where the message goes.
type MailingService struct {
	store repository.Store
	send  func(context.Context, int, mailer.Message) error
}

func NewMailingService(store repository.Store, settings *SettingsService) *MailingService {
	return &MailingService{store: store, send: settings.Send}
}

// SendToEmployees delivers one personal copy of a message to every selected
// employee who has a usable email address.
func (s *MailingService) SendToEmployees(
	ctx context.Context,
	actor domain.User,
	companyID int,
	employeeIDs []int,
	subject, text string,
) (MailingReport, error) {
	subject = strings.TrimSpace(subject)
	text = strings.TrimSpace(text)

	if subject == "" || utf8.RuneCountInString(subject) > maxMailingSubject ||
		text == "" || utf8.RuneCountInString(text) > maxMailingText {
		return MailingReport{}, ErrMailingInvalid
	}

	employeeIDs = uniqueEmployeeIDs(employeeIDs)
	if len(employeeIDs) == 0 {
		return MailingReport{}, ErrMailingNoRecipients
	}
	if len(employeeIDs) > maxMailingRecipients {
		return MailingReport{}, ErrMailingInvalid
	}

	actorEmail, err := validEmail(actor.Email)
	if err != nil {
		return MailingReport{}, ErrMailingNoAuthor
	}

	entries, _, _, _, err := s.store.Directory(ctx, companyID, "")
	if err != nil {
		return MailingReport{}, err
	}

	byEmployee := make(map[int]domain.DirectoryEntry, len(entries))
	for _, entry := range entries {
		byEmployee[entry.Employee.ID] = entry
	}

	report := MailingReport{}

	for _, employeeID := range employeeIDs {
		entry, ok := byEmployee[employeeID]
		if !ok {
			report.Skipped++
			continue
		}

		recipient, err := validEmail(entry.Employee.WorkEmail)
		if err != nil {
			recipient, err = validEmail(entry.User.Email)
		}
		if err != nil {
			report.Failed++
			continue
		}

		message := buildMailingMessage(
			actor,
			actorEmail,
			recipient,
			personalizeMailingText(subject, entry.User),
			personalizeMailingText(text, entry.User),
		)

		if err := s.send(ctx, companyID, message); err != nil {
			report.Failed++

			if errors.Is(err, ErrSMTPNotConfigured) {
				return report, err
			}

			continue
		}

		report.Sent++
	}

	return report, nil
}

// personalizeMailingText substitutes %NAME% and %FULLNAME% with the names of
// the recipient of one copy of a directory mailing.
func personalizeMailingText(text string, user domain.User) string {
	name, fullName := notificationPersonNames(
		user.FirstName, user.LastName, user.MiddleName, user.Name,
	)

	return substituteNotificationVars(text, map[string]string{
		"NAME":     name,
		"FULLNAME": fullName,
	})
}

func buildMailingMessage(
	actor domain.User,
	actorEmail, recipient, subject, text string,
) mailer.Message {
	author := strings.TrimSpace(actor.Name)
	if author == "" {
		author = strings.TrimSpace(actor.FirstName + " " + actor.LastName)
	}
	if author == "" {
		author = actorEmail
	}

	info := fmt.Sprintf(
		"Письмо отправлено от имени организации. Ответы придут автору сообщения: %s <%s>.",
		author, actorEmail,
	)

	bodyText := text + "\n\n—\n" + info
	bodyHTML := "<p>" + strings.ReplaceAll(html.EscapeString(text), "\n", "<br>") +
		"</p><hr><p>" + html.EscapeString(info) + "</p>"

	return mailer.Message{
		To:      recipient,
		ReplyTo: actorEmail,
		Subject: subject,
		Text:    bodyText,
		HTML:    bodyHTML,
	}
}

func uniqueEmployeeIDs(values []int) []int {
	seen := make(map[int]bool, len(values))
	result := make([]int, 0, len(values))

	for _, value := range values {
		if value <= 0 || seen[value] {
			continue
		}

		seen[value] = true
		result = append(result, value)
	}

	return result
}

func validEmail(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, "\r\n") {
		return "", errors.New("invalid email")
	}

	address, err := mail.ParseAddress(raw)
	if err != nil || address.Address != raw {
		return "", errors.New("invalid email")
	}

	return raw, nil
}
