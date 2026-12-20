package service

import (
	"context"
	"html"
	"sort"
	"strings"
	"unicode/utf8"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

// NotificationTemplates returns the saved notification templates of a company.
func (s *SettingsService) NotificationTemplates(
	ctx context.Context,
	companyID int,
) ([]domain.NotificationTemplate, error) {
	return s.store.NotificationTemplates(ctx, companyID)
}

// NotificationTemplate returns the saved template of a company or its default
// when the organization has not customized it yet.
func (s *SettingsService) NotificationTemplate(
	ctx context.Context,
	companyID int,
	kind string,
) (domain.NotificationTemplate, error) {
	info, ok := domain.NotificationTemplateInfoFor(kind)
	if !ok {
		return domain.NotificationTemplate{}, settingsError("Неизвестный шаблон уведомления.")
	}

	template, found, err := s.store.NotificationTemplate(ctx, companyID, kind)
	if err != nil {
		return domain.NotificationTemplate{}, err
	}
	if found {
		template.CompanyID = companyID
		template.Kind = kind

		return template, nil
	}

	return domain.NotificationTemplate{
		CompanyID: companyID,
		Kind:      info.Kind,
		Subject:   info.DefaultSubject,
		Body:      info.DefaultBody,
	}, nil
}

// UpdateNotificationTemplate validates and stores the subject and body of one
// notification kind for a company.
func (s *SettingsService) UpdateNotificationTemplate(
	ctx context.Context,
	actorUserID, companyID int,
	kind, subject, body string,
) error {
	if _, ok := domain.NotificationTemplateInfoFor(kind); !ok {
		return settingsError("Неизвестный шаблон уведомления.")
	}

	subject = strings.TrimSpace(subject)
	body = strings.TrimSpace(body)

	if subject == "" {
		return settingsError("Укажите тему письма.")
	}
	if strings.ContainsAny(subject, "\r\n") {
		return settingsError("Тема письма не должна содержать переводы строк.")
	}
	if utf8.RuneCountInString(subject) > domain.NotificationTemplateSubjectMaxLen {
		return settingsError("Тема письма не должна превышать 200 символов.")
	}
	if body == "" {
		return settingsError("Укажите текст уведомления.")
	}
	if utf8.RuneCountInString(body) > domain.NotificationTemplateBodyMaxLen {
		return settingsError("Текст уведомления не должен превышать 10000 символов.")
	}

	return s.store.SaveNotificationTemplate(
		ctx, actorUserID, companyID, kind, subject, body,
	)
}

// notificationPerson carries the recipient name parts used for %NAME% and
// %FULLNAME% substitution.
type notificationPerson struct {
	FirstName  string
	LastName   string
	MiddleName string
	FullName   string
}

func digestPerson(recipient repository.DigestRecipient) notificationPerson {
	return notificationPerson{
		FirstName:  recipient.FirstName,
		LastName:   recipient.LastName,
		MiddleName: recipient.MiddleName,
		FullName:   recipient.FullName,
	}
}

func mattermostPerson(recipient repository.MattermostRecipient) notificationPerson {
	return notificationPerson{
		FirstName:  recipient.FirstName,
		LastName:   recipient.LastName,
		MiddleName: recipient.MiddleName,
		FullName:   recipient.FullName,
	}
}

func telegramPerson(recipient repository.TelegramRecipient) notificationPerson {
	return notificationPerson{
		FirstName:  recipient.FirstName,
		LastName:   recipient.LastName,
		MiddleName: recipient.MiddleName,
		FullName:   recipient.FullName,
	}
}

func userPerson(user domain.User) notificationPerson {
	return notificationPerson{
		FirstName:  user.FirstName,
		LastName:   user.LastName,
		MiddleName: user.MiddleName,
		FullName:   user.Name,
	}
}

func cleanPersonPart(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

// notificationPersonNames builds the short and full display names used by
// notification variables. Explicit name parts win; the stored full name is a
// fallback for records that only carry a display name.
func notificationPersonNames(
	firstName, lastName, middleName, fallback string,
) (string, string) {
	first := cleanPersonPart(firstName)
	last := cleanPersonPart(lastName)
	middle := cleanPersonPart(middleName)
	stored := cleanPersonPart(fallback)

	var parts []string
	for _, part := range []string{first, middle, last} {
		if part != "" {
			parts = append(parts, part)
		}
	}

	fullName := strings.Join(parts, " ")
	if fullName == "" {
		fullName = stored
	}

	name := first
	if name == "" && fullName != "" {
		name = strings.Fields(fullName)[0]
	}

	return name, fullName
}

// substituteNotificationVars replaces known %NAME% tokens in a single pass;
// unknown tokens stay untouched.
func substituteNotificationVars(text string, vars map[string]string) string {
	if len(vars) == 0 || text == "" {
		return text
	}

	keys := make([]string, 0, len(vars))
	for key := range vars {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	pairs := make([]string, 0, len(keys)*2)
	for _, key := range keys {
		pairs = append(pairs, "%"+key+"%", vars[key])
	}

	return strings.NewReplacer(pairs...).Replace(text)
}

// renderNotificationTemplate substitutes recipient variables into the subject
// and body, producing a plain-text body and an HTML-safe version.
func renderNotificationTemplate(
	template domain.NotificationTemplate,
	companyName string,
	person notificationPerson,
	extraText map[string]string,
	extraHTML map[string]string,
) (subject, text, htmlBody string) {
	name, fullName := notificationPersonNames(
		person.FirstName, person.LastName, person.MiddleName, person.FullName,
	)

	textVars := map[string]string{
		"NAME":     name,
		"FULLNAME": fullName,
		"COMPANY":  companyName,
	}
	for key, value := range extraText {
		textVars[key] = value
	}

	subject = substituteNotificationVars(template.Subject, textVars)
	text = substituteNotificationVars(template.Body, textVars)

	htmlVars := make(map[string]string, len(textVars)+len(extraHTML))
	for key, value := range textVars {
		value = strings.ReplaceAll(value, "\r\n", "\n")
		htmlVars[key] = strings.ReplaceAll(html.EscapeString(value), "\n", "<br>")
	}
	for key, value := range extraHTML {
		htmlVars[key] = value
	}

	return subject, text, notificationTemplateHTML(template.Body, htmlVars)
}

func notificationTemplateHTML(body string, htmlVars map[string]string) string {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	body = strings.ReplaceAll(body, "\r", "\n")

	escaped := html.EscapeString(body)
	lines := strings.Split(escaped, "\n")

	var builder strings.Builder
	builder.WriteString("<div>")

	for i, line := range lines {
		if i > 0 {
			builder.WriteString("<br>")
		}

		builder.WriteString(substituteNotificationVars(line, htmlVars))
	}

	builder.WriteString("</div>")

	return builder.String()
}
