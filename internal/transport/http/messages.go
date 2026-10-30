package http

import (
	"errors"
	"strings"

	"corporate-workspace/internal/service"
)

const (
	msgAccountCreated            = "Учётная запись создана."
	msgAccountUpdated            = "Изменения сохранены."
	msgPasswordReset             = "Все предыдущие серверные сессии пользователя завершены."
	msgPasswordResetTitle        = "Пароль сброшен"
	msgAccountCreatedTitle       = "Временный пароль создан"
	msgAccountForbidden          = "Действие запрещено текущей ролью."
	msgAccountSaveFailed         = "Не удалось сохранить изменения."
	msgWorkEmailAlreadyUsed      = "Рабочий email уже используется другим сотрудником в этой компании."
	msgLoginEmailAlreadyUsed     = "Пользователь с таким email для входа уже существует."
	msgDepartmentForeignCompany  = "Выбранное подразделение не принадлежит текущей компании."
	msgInvalidDepartment         = "Некорректное подразделение."
	msgContactsSaved             = "Контакты сохранены."
	msgContactsSaveFailed        = "Данные не сохранены: запись изменилась в другой вкладке или доступ запрещён."
	msgInvalidContactVersion     = "Данные не сохранены: некорректная версия записи."
	msgInvalidPersonalEmail      = "Данные не сохранены: укажите корректный личный email."
	msgInvalidTelegramUsername   = "Данные не сохранены: укажите корректный никнейм Telegram без @."
	msgInvalidMattermostUsername = "Данные не сохранены: укажите корректный никнейм Mattermost без @."
	msgMattermostDisabled        = "Интеграция Mattermost не настроена."
	msgCSRFTokenMissing          = "CSRF-токен отсутствует."
	msgCSRFTokenInvalid          = "Недействительный CSRF-токен."
	msgDirectoryTitle            = "Справочник сотрудников"
	msgAccountsTitle             = "Учётные записи"
	msgAccountNewTitle           = "Новая учётная запись"
	msgAccountEditTitle          = "Изменение учётной записи"
	msgAccountCreateSubmit       = "Создать учётную запись"
	msgAccountUpdateSubmit       = "Сохранить изменения"
	msgProfileTitle              = "Мой профиль"
	msgProfileEditTitle          = "Изменить контакты"
	msgManagementTitle           = "Управление"
	msgOrganizationsTitle        = "Организации"
	msgOrganizationNewTitle      = "Новая организация"
	msgOrganizationEditTitle     = "Организация"
	msgOrganizationCreateSubmit  = "Создать"
	msgOrganizationUpdateSubmit  = "Сохранить"
	msgOrganizationCreated       = "Организация создана."
	msgOrganizationUpdated       = "Организация обновлена."
	msgOrganizationInvalid       = "Проверьте название, логотип, часовой пояс и тему."
	msgOrganizationSaveFailed    = "Не удалось сохранить организацию."
)

func accountUserMessage(err error) string {
	if errors.Is(err, service.ErrAccountForbidden) {
		return msgAccountForbidden
	}
	if errors.Is(err, service.ErrAccountInvalid) {
		return err.Error()
	}

	message := err.Error()

	switch {
	case strings.Contains(message, "UNIQUE constraint failed: employees.company_id, employees.work_email"):
		return msgWorkEmailAlreadyUsed
	case strings.Contains(message, "UNIQUE constraint failed: users.email"):
		return msgLoginEmailAlreadyUsed
	case strings.Contains(message, "department does not belong to company"):
		return msgDepartmentForeignCompany
	}

	return msgAccountSaveFailed
}
