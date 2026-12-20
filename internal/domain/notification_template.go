package domain

const (
	NotificationTemplateBirthdays  = "birthdays"
	NotificationTemplateVacations  = "vacations"
	NotificationTemplateInvitation = "invitation"
	NotificationTemplateBooking    = "booking"
	NotificationTemplateEvent      = "event"

	NotificationTemplateSubjectMaxLen = 200
	NotificationTemplateBodyMaxLen    = 10000
)

// NotificationTemplate is an editable subject and body of one notification
// kind. Templates belong to a company; an absent row means the default text.
type NotificationTemplate struct {
	CompanyID int
	Kind      string
	Subject   string
	Body      string
}

// NotificationTemplateVariable describes one %TOKEN% available in a template.
type NotificationTemplateVariable struct {
	Token       string
	Description string
}

// NotificationTemplateInfo describes an editable notification kind for the
// organization settings form.
type NotificationTemplateInfo struct {
	Kind           string
	Label          string
	Description    string
	Variables      []NotificationTemplateVariable
	DefaultSubject string
	DefaultBody    string
}

const (
	notificationTemplateBirthdaySubject = "%TITLE% — %COMPANY%"
	notificationTemplateBirthdayBody    = "Добрый день, %NAME%!\n\n%LIST%"

	notificationTemplateVacationSubject = "%TITLE% — %COMPANY%"
	notificationTemplateVacationBody    = "Добрый день, %NAME%!\n\n%LIST%"

	notificationTemplateInvitationSubject = "Приглашение в «%COMPANY%»"
	notificationTemplateInvitationBody    = "Здравствуйте, %FULLNAME%!\n\n" +
		"Вас пригласили в корпоративное пространство «%COMPANY%».\n" +
		"Чтобы задать пароль и войти, откройте ссылку:\n%LINK%\n\n" +
		"Ссылка действует до %EXPIRES%.\n" +
		"Если вы не ожидали это письмо, просто проигнорируйте его."

	notificationTemplateBookingSubject = "Уведомление о бронировании — %COMPANY%"
	notificationTemplateBookingBody    = "Добрый день, %NAME%!\n\n" +
		"%EVENT%\n\nОткрыть в календаре: %EVENT_URL%"

	notificationTemplateEventSubject = "Напоминание о событии — %COMPANY%"
	notificationTemplateEventBody    = "Добрый день, %NAME%!\n\n" +
		"%EVENT%\n\nОткрыть в календаре: %EVENT_URL%"
)

func notificationTemplateCommonVariables(extra ...NotificationTemplateVariable) []NotificationTemplateVariable {
	variables := []NotificationTemplateVariable{
		{Token: "%NAME%", Description: "имя получателя уведомления"},
		{Token: "%FULLNAME%", Description: "полное имя получателя уведомления"},
		{Token: "%COMPANY%", Description: "название организации"},
	}

	return append(variables, extra...)
}

var notificationTemplateInfos = []NotificationTemplateInfo{
	{
		Kind:        NotificationTemplateBirthdays,
		Label:       "Дни рождения",
		Description: "Ежедневный дайджест дней рождения для подписчиков слоя.",
		Variables: notificationTemplateCommonVariables(
			NotificationTemplateVariable{Token: "%TITLE%", Description: "заголовок рассылки («Дни рождения сегодня» или «Скоро дни рождения»)"},
			NotificationTemplateVariable{Token: "%LIST%", Description: "список дней рождения"},
		),
		DefaultSubject: notificationTemplateBirthdaySubject,
		DefaultBody:    notificationTemplateBirthdayBody,
	},
	{
		Kind:        NotificationTemplateVacations,
		Label:       "Отпуска",
		Description: "Напоминание о приближающихся отпусках для подписчиков слоя.",
		Variables: notificationTemplateCommonVariables(
			NotificationTemplateVariable{Token: "%TITLE%", Description: "заголовок рассылки («Скоро отпуск»)"},
			NotificationTemplateVariable{Token: "%LIST%", Description: "список отпусков"},
		),
		DefaultSubject: notificationTemplateVacationSubject,
		DefaultBody:    notificationTemplateVacationBody,
	},
	{
		Kind:        NotificationTemplateInvitation,
		Label:       "Приглашение",
		Description: "Письмо с приглашением сотрудника в корпоративное пространство.",
		Variables: notificationTemplateCommonVariables(
			NotificationTemplateVariable{Token: "%LINK%", Description: "ссылка для задания пароля и входа"},
			NotificationTemplateVariable{Token: "%EXPIRES%", Description: "срок действия ссылки"},
		),
		DefaultSubject: notificationTemplateInvitationSubject,
		DefaultBody:    notificationTemplateInvitationBody,
	},
	{
		Kind:        NotificationTemplateBooking,
		Label:       "Бронирования",
		Description: "Уведомления о бронировании корпоративного авто и переговорной комнаты.",
		Variables: notificationTemplateCommonVariables(
			NotificationTemplateVariable{Token: "%EVENT%", Description: "текст события и время"},
			NotificationTemplateVariable{Token: "%EVENT_URL%", Description: "прямая ссылка на событие в календаре на сайте"},
		),
		DefaultSubject: notificationTemplateBookingSubject,
		DefaultBody:    notificationTemplateBookingBody,
	},
	{
		Kind:        NotificationTemplateEvent,
		Label:       "События",
		Description: "Напоминания о событиях календаря.",
		Variables: notificationTemplateCommonVariables(
			NotificationTemplateVariable{Token: "%EVENT%", Description: "текст события и время"},
			NotificationTemplateVariable{Token: "%EVENT_URL%", Description: "прямая ссылка на событие в календаре на сайте"},
		),
		DefaultSubject: notificationTemplateEventSubject,
		DefaultBody:    notificationTemplateEventBody,
	},
}

// NotificationTemplateInfos returns all editable notification kinds in the
// order shown in the select of the organization settings form.
func NotificationTemplateInfos() []NotificationTemplateInfo {
	result := make([]NotificationTemplateInfo, len(notificationTemplateInfos))
	for i, info := range notificationTemplateInfos {
		result[i] = info
		result[i].Variables = append([]NotificationTemplateVariable(nil), info.Variables...)
	}

	return result
}

// NotificationTemplateInfoFor returns the description of one template kind.
func NotificationTemplateInfoFor(kind string) (NotificationTemplateInfo, bool) {
	for _, info := range notificationTemplateInfos {
		if info.Kind == kind {
			info.Variables = append([]NotificationTemplateVariable(nil), info.Variables...)

			return info, true
		}
	}

	return NotificationTemplateInfo{}, false
}

// DefaultNotificationTemplate returns the built-in subject and body of a kind.
func DefaultNotificationTemplate(kind string) (NotificationTemplate, bool) {
	info, ok := NotificationTemplateInfoFor(kind)
	if !ok {
		return NotificationTemplate{}, false
	}

	return NotificationTemplate{
		Kind:    kind,
		Subject: info.DefaultSubject,
		Body:    info.DefaultBody,
	}, true
}
