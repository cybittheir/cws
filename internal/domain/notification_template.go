package domain

const (
	NotificationTemplateBirthdays  = "birthdays"
	NotificationTemplateVacations  = "vacations"
	NotificationTemplateInvitation = "invitation"
	NotificationTemplateBooking    = "booking"
	NotificationTemplateEvent      = "event"

	NotificationTemplateDutyDayBefore       = "duty_day_before"
	NotificationTemplateDutyHourBefore      = "duty_hour_before"
	NotificationTemplateDutyDepartmentDaily = "duty_department_daily"

	NotificationTemplateOnboardingManager    = "onboarding_manager"
	NotificationTemplateOnboardingExecutor   = "onboarding_executor"
	NotificationTemplateOnboardingSysadmin   = "onboarding_sysadmin"
	NotificationTemplateOnboardingReminder   = "onboarding_reminder"
	NotificationTemplateOnboardingDeletion   = "onboarding_deletion"
	NotificationTemplateOnboardingInvitation = "onboarding_invitation"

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

	notificationTemplateDutyDayBeforeSubject       = "%TITLE% — %COMPANY%"
	notificationTemplateDutyHourBeforeSubject      = "%TITLE% — %COMPANY%"
	notificationTemplateDutyDepartmentDailySubject = "%TITLE% — %COMPANY%"
	notificationTemplateDutyBody                   = "Добрый день, %NAME%!\n\n%TITLE%:\n%LIST%"

	notificationTemplateOnboardingManagerSubject = "Заявка на рабочее место: %CANDIDATE% — %COMPANY%"
	notificationTemplateOnboardingManagerBody    = "Здравствуйте, %FULLNAME%!\n\n" +
		"Вам назначена заявка на рабочее место для %CANDIDATE%.\n" +
		"Дата выхода: %START_DATE%.\n" +
		"Открыть карточку кандидата: %LINK%\n\n" +
		"Ссылка действует 2 часа и открывает вход без пароля."

	notificationTemplateOnboardingExecutorSubject = "Заявка на доступ для %CANDIDATE% — %COMPANY%"
	notificationTemplateOnboardingExecutorBody    = "Здравствуйте, %FULLNAME%!\n\n" +
		"Для кандидата %CANDIDATE% (выход %START_DATE%) необходимы сервисы:\n%SERVICES%\n\n" +
		"Email кандидата: %EMAIL%\n" +
		"Открыть заявку: %LINK%"

	notificationTemplateOnboardingSysadminSubject = "Заявка на оборудование рабочего места: %CANDIDATE% — %COMPANY%"
	notificationTemplateOnboardingSysadminBody    = "Здравствуйте, %FULLNAME%!\n\n" +
		"Требуется оборудовать рабочее место для %CANDIDATE%.\n" +
		"Дата выхода: %START_DATE%.\n" +
		"Открыть заявку: %LINK%"

	notificationTemplateOnboardingReminderSubject = "Напоминание о заявке на рабочее место: %CANDIDATE% — %COMPANY%"
	notificationTemplateOnboardingReminderBody    = "Здравствуйте, %FULLNAME%!\n\n" +
		"Напоминаем о заявке на рабочее место для %CANDIDATE%.\n" +
		"Дата выхода: %START_DATE%.\n" +
		"Остались невыполненные задачи:\n%SERVICES%\n\n" +
		"Открыть заявку: %LINK%"

	notificationTemplateOnboardingDeletionSubject = "Удаление учётных записей кандидата: %CANDIDATE% — %COMPANY%"
	notificationTemplateOnboardingDeletionBody    = "Здравствуйте, %FULLNAME%!\n\n" +
		"Кандидат %CANDIDATE% не вышел на работу. Заявка отменена.\n" +
		"Удалите или верните ресурсы по сервисам:\n%SERVICES%\n\n" +
		"Открыть заявку: %LINK%"

	notificationTemplateOnboardingInvitationSubject = "Доступ в «%COMPANY%» открыт"
	notificationTemplateOnboardingInvitationBody    = "Здравствуйте, %FULLNAME%!\n\n" +
		"Ваш доступ в корпоративное пространство «%COMPANY%» активирован.\n" +
		"Войти можно по ссылке: %LINK%"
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
	{
		Kind:        NotificationTemplateDutyDayBefore,
		Label:       "Дежурство: за сутки",
		Description: "Напоминание дежурному о своём дежурстве за сутки до начала.",
		Variables: notificationTemplateCommonVariables(
			NotificationTemplateVariable{Token: "%TITLE%", Description: "заголовок уведомления"},
			NotificationTemplateVariable{Token: "%LIST%", Description: "список дежурств"},
		),
		DefaultSubject: notificationTemplateDutyDayBeforeSubject,
		DefaultBody:    notificationTemplateDutyBody,
	},
	{
		Kind:        NotificationTemplateDutyHourBefore,
		Label:       "Дежурство: за час",
		Description: "Напоминание дежурному о своём дежурстве за час до начала.",
		Variables: notificationTemplateCommonVariables(
			NotificationTemplateVariable{Token: "%TITLE%", Description: "заголовок уведомления"},
			NotificationTemplateVariable{Token: "%LIST%", Description: "список дежурств"},
		),
		DefaultSubject: notificationTemplateDutyHourBeforeSubject,
		DefaultBody:    notificationTemplateDutyBody,
	},
	{
		Kind:        NotificationTemplateDutyDepartmentDaily,
		Label:       "Дежурство: ежедневная сводка",
		Description: "Ежедневная сводка о дежурствах на следующий день для дежурных и руководителей.",
		Variables: notificationTemplateCommonVariables(
			NotificationTemplateVariable{Token: "%TITLE%", Description: "заголовок сводки"},
			NotificationTemplateVariable{Token: "%LIST%", Description: "список дежурств на следующий день"},
		),
		DefaultSubject: notificationTemplateDutyDepartmentDailySubject,
		DefaultBody:    notificationTemplateDutyBody,
	},
	{
		Kind:        NotificationTemplateOnboardingManager,
		Label:       "Заявка: руководителю",
		Description: "Письмо руководителю со ссылкой на карточку кандидата.",
		Variables: notificationTemplateOnboardingVariables(
			NotificationTemplateVariable{Token: "%LINK%", Description: "одноразовая ссылка-вход на карточку кандидата"},
		),
		DefaultSubject: notificationTemplateOnboardingManagerSubject,
		DefaultBody:    notificationTemplateOnboardingManagerBody,
	},
	{
		Kind:        NotificationTemplateOnboardingExecutor,
		Label:       "Заявка: исполнителю",
		Description: "Письмо ответственному за сервисы кандидата.",
		Variables: notificationTemplateOnboardingVariables(
			NotificationTemplateVariable{Token: "%SERVICES%", Description: "список необходимых сервисов"},
			NotificationTemplateVariable{Token: "%LINK%", Description: "ссылка на карточку кандидата"},
		),
		DefaultSubject: notificationTemplateOnboardingExecutorSubject,
		DefaultBody:    notificationTemplateOnboardingExecutorBody,
	},
	{
		Kind:        NotificationTemplateOnboardingSysadmin,
		Label:       "Заявка: сисадмину",
		Description: "Письмо ответственному за оборудование рабочего места.",
		Variables: notificationTemplateOnboardingVariables(
			NotificationTemplateVariable{Token: "%LINK%", Description: "ссылка на карточку кандидата"},
		),
		DefaultSubject: notificationTemplateOnboardingSysadminSubject,
		DefaultBody:    notificationTemplateOnboardingSysadminBody,
	},
	{
		Kind:        NotificationTemplateOnboardingReminder,
		Label:       "Заявка: напоминание",
		Description: "Напоминание исполнителям и HR/Администраторам за день до выхода.",
		Variables: notificationTemplateOnboardingVariables(
			NotificationTemplateVariable{Token: "%SERVICES%", Description: "список невыполненных задач"},
			NotificationTemplateVariable{Token: "%LINK%", Description: "ссылка на карточку кандидата"},
		),
		DefaultSubject: notificationTemplateOnboardingReminderSubject,
		DefaultBody:    notificationTemplateOnboardingReminderBody,
	},
	{
		Kind:        NotificationTemplateOnboardingDeletion,
		Label:       "Заявка: удаление",
		Description: "Письмо исполнителям при отмене заявки или удалении сервиса.",
		Variables: notificationTemplateOnboardingVariables(
			NotificationTemplateVariable{Token: "%SERVICES%", Description: "список сервисов для удаления"},
			NotificationTemplateVariable{Token: "%LINK%", Description: "ссылка на карточку кандидата"},
		),
		DefaultSubject: notificationTemplateOnboardingDeletionSubject,
		DefaultBody:    notificationTemplateOnboardingDeletionBody,
	},
	{
		Kind:        NotificationTemplateOnboardingInvitation,
		Label:       "Заявка: приглашение",
		Description: "Письмо кандидату после активации с доступом на сайт.",
		Variables: notificationTemplateCommonVariables(
			NotificationTemplateVariable{Token: "%LINK%", Description: "ссылка для входа на сайт"},
		),
		DefaultSubject: notificationTemplateOnboardingInvitationSubject,
		DefaultBody:    notificationTemplateOnboardingInvitationBody,
	},
}

func notificationTemplateOnboardingVariables(extra ...NotificationTemplateVariable) []NotificationTemplateVariable {
	return notificationTemplateCommonVariables(append([]NotificationTemplateVariable{
		{Token: "%CANDIDATE%", Description: "ФИО кандидата"},
		{Token: "%START_DATE%", Description: "дата выхода кандидата"},
		{Token: "%EMAIL%", Description: "email кандидата"},
	}, extra...)...)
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
