package service

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/mailer"
	"corporate-workspace/internal/repository"
)

var (
	ErrSMTPNotConfigured       = errors.New("отправка почты не настроена")
	ErrMattermostNotConfigured = errors.New("Mattermost не настроена")
	ErrTelegramNotConfigured   = errors.New("Telegram не настроен")
)

// SettingsError carries a message that is safe to show to the administrator.
type SettingsError struct {
	Message string
}

func (e *SettingsError) Error() string { return e.Message }

func settingsError(message string) error {
	return &SettingsError{Message: message}
}

type SettingsInput struct {
	SMTPEnabled     bool
	SMTPHost        string
	SMTPPort        int
	SMTPSecurity    string
	SMTPUsername    string
	SMTPPassword    string // empty keeps the stored password
	ClearPassword   bool
	SMTPFromAddress string
	SMTPFromName    string
	ImportMaxNew    int
	// BirthdayDigestWeekends keeps the daily birthday digest running on
	// Saturday and Sunday.
	BirthdayDigestWeekends bool
	// DailyDigestTime is the company-local time of the daily digest, "HH:MM".
	DailyDigestTime string
	// BirthdayAdvanceEnabled sends birthday notifications before the birthday.
	BirthdayAdvanceEnabled bool
	// BirthdayAdvanceDays is how many days before the birthday the advance
	// notification is sent (1..30).
	BirthdayAdvanceDays int
	// BirthdayAdvanceEveryDay repeats the advance notification every day of
	// the advance window instead of sending it once.
	BirthdayAdvanceEveryDay bool
	// VacationReminderDays is how many days before a vacation the reminder is
	// sent. Zero disables vacation reminders.
	VacationReminderDays int
	// VacationReminderEveryDay repeats the reminder every day until the
	// vacation starts instead of sending it once.
	VacationReminderEveryDay bool
}

// MattermostInput edits the per-organization Mattermost integration.
type MattermostInput struct {
	URL        string
	Token      string // empty keeps the stored token
	ClearToken bool
}

// TelegramInput edits the per-organization Telegram integration. An empty
// Token keeps the stored token; ClearToken removes it.
type TelegramInput struct {
	URL            string // full HTTPS webhook-proxy endpoint, empty means direct API
	Token          string // empty keeps the stored token
	ClearToken     bool
	BotName        string // bot username without @, used for the registration link
	CodeTTLMinutes int    // registration code lifetime, 10..30; zero keeps current/default
}

// BookingScalesInput edits the visible time scales of the bookable resources
// in the organization settings.
type BookingScalesInput struct {
	CarStartTime              string
	CarEndTime                string
	CarStepMinutes            int
	CarDefaultDurationMinutes int

	MeetingRoomStartTime              string
	MeetingRoomEndTime                string
	MeetingRoomStepMinutes            int
	MeetingRoomDefaultDurationMinutes int
}

// CalendarModulesInput enables or disables the optional calendar modules of
// an organization.
type CalendarModulesInput struct {
	CarBookingEnabled         bool
	MeetingRoomBookingEnabled bool
	DutiesEnabled             bool
}

// SecuritySettingsInput edits the password sign-in lockout policy.
type SecuritySettingsInput struct {
	MaxFailedAttempts int
	LockoutMinutes    int
}

type SettingsService struct {
	store          repository.Store
	box            *SecretBox
	send           func(context.Context, mailer.Config, mailer.Message) error
	mattermostSend func(context.Context, MattermostConfig, string, string) error
	telegramSend   func(context.Context, TelegramConfig, string, string) error
}

func NewSettingsService(store repository.Store, box *SecretBox) *SettingsService {
	return &SettingsService{
		store:          store,
		box:            box,
		send:           mailer.Send,
		mattermostSend: SendMattermostMessage,
		telegramSend:   SendTelegramMessage,
	}
}

func (s *SettingsService) Get(ctx context.Context, companyID int) (domain.CompanySettings, error) {
	return s.store.CompanySettings(ctx, companyID)
}

func (s *SettingsService) Update(
	ctx context.Context,
	companyID int,
	updatedBy string,
	input SettingsInput,
) error {
	current, err := s.store.CompanySettings(ctx, companyID)
	if err != nil {
		return err
	}

	settings := current
	settings.CompanyID = companyID
	settings.SMTPEnabled = input.SMTPEnabled
	settings.SMTPHost = strings.TrimSpace(input.SMTPHost)
	settings.SMTPPort = input.SMTPPort
	settings.SMTPSecurity = strings.TrimSpace(input.SMTPSecurity)
	settings.SMTPUsername = strings.TrimSpace(input.SMTPUsername)
	settings.SMTPFromAddress = strings.TrimSpace(input.SMTPFromAddress)
	settings.SMTPFromName = strings.TrimSpace(input.SMTPFromName)
	settings.ImportMaxNew = input.ImportMaxNew
	settings.BirthdayDigestWeekends = input.BirthdayDigestWeekends
	settings.DailyDigestTime = strings.TrimSpace(input.DailyDigestTime)
	settings.BirthdayAdvanceEnabled = input.BirthdayAdvanceEnabled
	settings.BirthdayAdvanceDays = input.BirthdayAdvanceDays
	settings.BirthdayAdvanceEveryDay = input.BirthdayAdvanceEveryDay
	settings.VacationReminderDays = input.VacationReminderDays
	settings.VacationReminderEveryDay = input.VacationReminderEveryDay

	if settings.SMTPPort == 0 {
		settings.SMTPPort = 587
	}

	if settings.DailyDigestTime == "" {
		settings.DailyDigestTime = domain.DefaultCompanySettings(companyID).DailyDigestTime
	}

	if parsed, err := time.Parse("15:04", settings.DailyDigestTime); err == nil {
		settings.DailyDigestTime = parsed.Format("15:04")
	}

	if settings.BirthdayAdvanceDays == 0 && !settings.BirthdayAdvanceEnabled {
		settings.BirthdayAdvanceDays = domain.DefaultCompanySettings(companyID).BirthdayAdvanceDays
	}

	if err := validateSettings(settings); err != nil {
		return err
	}

	switch {
	case input.ClearPassword:
		settings.SMTPPasswordEnc = ""
	case input.SMTPPassword != "":
		encrypted, err := s.box.Encrypt(input.SMTPPassword)
		if errors.Is(err, ErrSecretKeyMissing) {
			return settingsError("в конфигурации не задан ключ шифрования (security.secret_key): пароль сохранить нельзя")
		}
		if err != nil {
			return err
		}

		settings.SMTPPasswordEnc = encrypted
	}

	if settings.SMTPEnabled && settings.SMTPUsername != "" && settings.SMTPPasswordEnc == "" {
		return settingsError("укажите пароль SMTP или очистите имя пользователя")
	}

	return s.store.SaveCompanySettings(ctx, updatedBy, settings)
}

func bookingScaleFromInput(
	label, startRaw, endRaw string,
	step, duration int,
) (domain.BookingScale, error) {
	start, ok := domain.ParseBookingMinutes(strings.TrimSpace(startRaw))
	if !ok {
		return domain.BookingScale{}, settingsError(label + ": укажите начало в формате ЧЧ:ММ")
	}

	end, ok := domain.ParseBookingMinutes(strings.TrimSpace(endRaw))
	if !ok {
		return domain.BookingScale{}, settingsError(label + ": укажите окончание в формате ЧЧ:ММ")
	}

	scale := domain.BookingScale{
		StartMinutes:           start,
		EndMinutes:             end,
		StepMinutes:            step,
		DefaultDurationMinutes: duration,
	}
	if !scale.Valid() {
		return domain.BookingScale{}, settingsError(fmt.Sprintf(
			"%s: проверьте шкалу — окончание позже начала, шаг от %d до %d мин. делит рабочий день, длительность кратна шагу и не больше рабочего дня",
			label, domain.BookingMinStepMinutes, domain.BookingMaxStepMinutes,
		))
	}

	return scale, nil
}

func validateBookingScales(settings domain.CompanySettings) error {
	if _, err := bookingScaleFromInput(
		"Шкала авто",
		settings.CarBookingStartTime,
		settings.CarBookingEndTime,
		settings.CarBookingStepMinutes,
		settings.CarBookingDefaultDurationMinutes,
	); err != nil {
		return err
	}

	if _, err := bookingScaleFromInput(
		"Шкала переговорной",
		settings.MeetingRoomBookingStartTime,
		settings.MeetingRoomBookingEndTime,
		settings.MeetingRoomBookingStepMinutes,
		settings.MeetingRoomBookingDefaultDurationMinutes,
	); err != nil {
		return err
	}

	return nil
}

// UpdateBookingScales saves only the booking time scales and keeps the mail
// settings and digest schedule untouched.
func (s *SettingsService) UpdateBookingScales(
	ctx context.Context,
	companyID int,
	updatedBy string,
	input BookingScalesInput,
) error {
	current, err := s.store.CompanySettings(ctx, companyID)
	if err != nil {
		return err
	}

	settings := current
	settings.CompanyID = companyID
	settings.CarBookingStartTime = strings.TrimSpace(input.CarStartTime)
	settings.CarBookingEndTime = strings.TrimSpace(input.CarEndTime)
	settings.CarBookingStepMinutes = input.CarStepMinutes
	settings.CarBookingDefaultDurationMinutes = input.CarDefaultDurationMinutes
	settings.MeetingRoomBookingStartTime = strings.TrimSpace(input.MeetingRoomStartTime)
	settings.MeetingRoomBookingEndTime = strings.TrimSpace(input.MeetingRoomEndTime)
	settings.MeetingRoomBookingStepMinutes = input.MeetingRoomStepMinutes
	settings.MeetingRoomBookingDefaultDurationMinutes = input.MeetingRoomDefaultDurationMinutes

	if err := validateBookingScales(settings); err != nil {
		return err
	}

	if parsed, err := time.Parse("15:04", settings.CarBookingStartTime); err == nil {
		settings.CarBookingStartTime = parsed.Format("15:04")
	}
	if parsed, err := time.Parse("15:04", settings.CarBookingEndTime); err == nil {
		settings.CarBookingEndTime = parsed.Format("15:04")
	}
	if parsed, err := time.Parse("15:04", settings.MeetingRoomBookingStartTime); err == nil {
		settings.MeetingRoomBookingStartTime = parsed.Format("15:04")
	}
	if parsed, err := time.Parse("15:04", settings.MeetingRoomBookingEndTime); err == nil {
		settings.MeetingRoomBookingEndTime = parsed.Format("15:04")
	}

	return s.store.SaveCompanySettings(ctx, updatedBy, settings)
}

// UpdateCalendarModules saves only the enabled state of the optional calendar
// modules and keeps all other organization settings untouched.
func (s *SettingsService) UpdateCalendarModules(
	ctx context.Context,
	companyID int,
	updatedBy string,
	input CalendarModulesInput,
) error {
	current, err := s.store.CompanySettings(ctx, companyID)
	if err != nil {
		return err
	}

	current.CompanyID = companyID
	current.CarBookingEnabled = input.CarBookingEnabled
	current.MeetingRoomBookingEnabled = input.MeetingRoomBookingEnabled
	current.DutiesEnabled = input.DutiesEnabled

	return s.store.SaveCompanySettings(ctx, updatedBy, current)
}

func (s *SettingsService) UpdateLoginPolicy(
	ctx context.Context,
	companyID int,
	updatedBy string,
	input SecuritySettingsInput,
) error {
	if input.MaxFailedAttempts < domain.LoginMaxFailedAttemptsMin ||
		input.MaxFailedAttempts > domain.LoginMaxFailedAttemptsMax {
		return settingsError(fmt.Sprintf(
			"неудачных попыток до блокировки: от %d до %d",
			domain.LoginMaxFailedAttemptsMin,
			domain.LoginMaxFailedAttemptsMax,
		))
	}
	if input.LockoutMinutes < domain.LoginLockoutMinutesMin ||
		input.LockoutMinutes > domain.LoginLockoutMinutesMax {
		return settingsError(fmt.Sprintf(
			"длительность блокировки входа: от %d до %d минут",
			domain.LoginLockoutMinutesMin,
			domain.LoginLockoutMinutesMax,
		))
	}

	return s.store.SaveLoginPolicy(ctx, companyID, updatedBy, domain.LoginPolicy{
		CompanyID:         companyID,
		MaxFailedAttempts: input.MaxFailedAttempts,
		LockoutMinutes:    input.LockoutMinutes,
	})
}

// LoginPolicy returns the company password sign-in lockout policy.
func (s *SettingsService) LoginPolicy(ctx context.Context, companyID int) (domain.LoginPolicy, error) {
	return s.store.LoginPolicy(ctx, companyID)
}

// UpdateMattermost saves only the Mattermost URL and bot token of a company.
// An empty token keeps the stored one; ClearToken removes it.
func (s *SettingsService) UpdateMattermost(
	ctx context.Context,
	companyID int,
	updatedBy string,
	input MattermostInput,
) error {
	current, err := s.store.CompanySettings(ctx, companyID)
	if err != nil {
		return err
	}

	settings := current
	settings.CompanyID = companyID
	settings.MattermostURL = strings.TrimRight(strings.TrimSpace(input.URL), "/")

	if strings.ContainsAny(settings.MattermostURL, "\r\n") {
		return settingsError("URL Mattermost не может содержать переводы строк")
	}

	if settings.MattermostURL != "" {
		parsed, err := url.ParseRequestURI(settings.MattermostURL)
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
			return settingsError("URL Mattermost должен быть корректным HTTPS-адресом")
		}
	}

	if strings.ContainsAny(input.Token, "\r\n") {
		return settingsError("токен Mattermost не может содержать переводы строк")
	}

	switch {
	case input.ClearToken:
		settings.MattermostTokenEnc = ""
	case strings.TrimSpace(input.Token) != "":
		encrypted, err := s.box.Encrypt(strings.TrimSpace(input.Token))
		if errors.Is(err, ErrSecretKeyMissing) {
			return settingsError("в конфигурации не задан ключ шифрования (security.secret_key): токен сохранить нельзя")
		}
		if err != nil {
			return err
		}

		settings.MattermostTokenEnc = encrypted
	}

	if settings.MattermostURL == "" && settings.MattermostTokenEnc != "" {
		return settingsError("укажите URL Mattermost или удалите сохранённый токен")
	}

	return s.store.SaveCompanySettings(ctx, updatedBy, settings)
}

// MattermostConfig returns the decrypted Mattermost settings of a company; the
// bool is false when either the URL or the bot token is missing.
func (s *SettingsService) MattermostConfig(
	ctx context.Context,
	companyID int,
) (MattermostConfig, bool, error) {
	settings, err := s.store.CompanySettings(ctx, companyID)
	if err != nil {
		return MattermostConfig{}, false, err
	}

	if !settings.MattermostDeliveryConfigured() {
		return MattermostConfig{}, false, nil
	}

	token, err := s.box.Decrypt(settings.MattermostTokenEnc)
	if err != nil {
		return MattermostConfig{}, false, fmt.Errorf("decrypt mattermost token: %w", err)
	}

	return MattermostConfig{
		BaseURL: strings.TrimRight(strings.TrimSpace(settings.MattermostURL), "/"),
		Token:   token,
	}, true, nil
}

// SendMattermost delivers a direct message to an employee by Mattermost
// username.
func (s *SettingsService) SendMattermost(
	ctx context.Context,
	companyID int,
	username, message string,
) error {
	config, enabled, err := s.MattermostConfig(ctx, companyID)
	if err != nil {
		return err
	}

	if !enabled {
		return ErrMattermostNotConfigured
	}

	return s.mattermostSend(ctx, config, username, message)
}

// UpdateTelegram saves only the Telegram webhook-proxy URL and bot token of a
// company. An empty token keeps the stored one; ClearToken removes it. When
// the proxy URL is empty, messages go directly to api.telegram.org.
func (s *SettingsService) UpdateTelegram(
	ctx context.Context,
	companyID int,
	updatedBy string,
	input TelegramInput,
) error {
	current, err := s.store.CompanySettings(ctx, companyID)
	if err != nil {
		return err
	}

	settings := current
	settings.CompanyID = companyID
	settings.TelegramProxyURL = strings.TrimSpace(input.URL)

	if strings.ContainsAny(settings.TelegramProxyURL, "\r\n") {
		return settingsError("URL прокси Telegram не может содержать переводы строк")
	}

	if settings.TelegramProxyURL != "" {
		parsed, err := url.ParseRequestURI(settings.TelegramProxyURL)
		if err != nil || !strings.EqualFold(parsed.Scheme, "https") || parsed.Host == "" {
			return settingsError("URL прокси Telegram должен быть корректным HTTPS-адресом, например https://site.example/tbot/itsend.php")
		}
	}

	settings.TelegramBotName = NormalizeTelegramBotName(input.BotName)
	if err := ValidateTelegramBotName(settings.TelegramBotName); err != nil {
		return settingsError("Имя бота Telegram: укажите username бота без @ (латиница, цифры и подчёркивание, например my_company_bot)")
	}

	if input.CodeTTLMinutes == 0 {
		if current.TelegramCodeTTLMinutes != 0 {
			settings.TelegramCodeTTLMinutes = current.TelegramCodeTTLMinutes
		} else {
			settings.TelegramCodeTTLMinutes = domain.DefaultCompanySettings(companyID).TelegramCodeTTLMinutes
		}
	} else {
		settings.TelegramCodeTTLMinutes = input.CodeTTLMinutes
	}
	if settings.TelegramCodeTTLMinutes < 10 || settings.TelegramCodeTTLMinutes > 30 {
		return settingsError("срок жизни кода регистрации Telegram: от 10 до 30 минут")
	}

	if strings.ContainsAny(input.Token, "\r\n") {
		return settingsError("токен Telegram не может содержать переводы строк")
	}

	switch {
	case input.ClearToken:
		settings.TelegramTokenEnc = ""
	case strings.TrimSpace(input.Token) != "":
		encrypted, err := s.box.Encrypt(strings.TrimSpace(input.Token))
		if errors.Is(err, ErrSecretKeyMissing) {
			return settingsError("в конфигурации не задан ключ шифрования (security.secret_key): токен сохранить нельзя")
		}
		if err != nil {
			return err
		}

		settings.TelegramTokenEnc = encrypted
	}

	if settings.TelegramProxyURL != "" && settings.TelegramTokenEnc == "" {
		return settingsError("укажите токен Telegram или очистите URL прокси")
	}

	return s.store.SaveCompanySettings(ctx, updatedBy, settings)
}

// TelegramConfig returns the decrypted Telegram settings of a company; the
// bool is false when no bot token is saved.
func (s *SettingsService) TelegramConfig(
	ctx context.Context,
	companyID int,
) (TelegramConfig, bool, error) {
	settings, err := s.store.CompanySettings(ctx, companyID)
	if err != nil {
		return TelegramConfig{}, false, err
	}

	if !settings.TelegramDeliveryConfigured() {
		return TelegramConfig{}, false, nil
	}

	token, err := s.box.Decrypt(settings.TelegramTokenEnc)
	if err != nil {
		return TelegramConfig{}, false, fmt.Errorf("decrypt telegram token: %w", err)
	}

	return TelegramConfig{
		ProxyURL: strings.TrimSpace(settings.TelegramProxyURL),
		Token:    token,
	}, true, nil
}

// SendTelegram delivers a Telegram message to an employee chat id.
func (s *SettingsService) SendTelegram(
	ctx context.Context,
	companyID int,
	chatID, message string,
) error {
	config, enabled, err := s.TelegramConfig(ctx, companyID)
	if err != nil {
		return err
	}

	if !enabled {
		return ErrTelegramNotConfigured
	}

	return s.telegramSend(ctx, config, chatID, message)
}

func (s *SettingsService) UpdateImportLimit(
	ctx context.Context,
	companyID int,
	updatedBy string,
	limit int,
) error {
	if limit < domain.ImportMaxNewMin || limit > domain.ImportMaxNewMax {
		return settingsError(fmt.Sprintf(
			"лимит новых сотрудников за один импорт: от %d до %d",
			domain.ImportMaxNewMin, domain.ImportMaxNewMax,
		))
	}

	current, err := s.store.CompanySettings(ctx, companyID)
	if err != nil {
		return err
	}

	current.CompanyID = companyID
	current.ImportMaxNew = limit

	return s.store.SaveCompanySettings(ctx, updatedBy, current)
}

func validateSettings(settings domain.CompanySettings) error {
	if err := validateBookingScales(settings); err != nil {
		return err
	}

	if settings.ImportMaxNew < domain.ImportMaxNewMin ||
		settings.ImportMaxNew > domain.ImportMaxNewMax {
		return settingsError(fmt.Sprintf(
			"лимит новых сотрудников за один импорт: от %d до %d",
			domain.ImportMaxNewMin,
			domain.ImportMaxNewMax,
		))
	}

	switch settings.SMTPSecurity {
	case domain.SMTPSecurityStartTLS, domain.SMTPSecurityTLS, domain.SMTPSecurityNone:
	default:
		return settingsError("выберите режим шифрования SMTP")
	}

	if settings.SMTPPort < 1 || settings.SMTPPort > 65535 {
		return settingsError("порт SMTP: от 1 до 65535")
	}

	if _, err := time.Parse("15:04", settings.DailyDigestTime); err != nil {
		return settingsError("укажите время ежедневных рассылок в формате ЧЧ:ММ")
	}

	if settings.BirthdayAdvanceDays < 1 || settings.BirthdayAdvanceDays > 30 {
		return settingsError("за сколько дней предупреждать о дне рождения: от 1 до 30")
	}

	if settings.VacationReminderDays < 0 || settings.VacationReminderDays > 30 {
		return settingsError("за сколько дней напоминать об отпуске: от 0 до 30")
	}

	for _, value := range []string{
		settings.SMTPHost, settings.SMTPUsername, settings.SMTPFromAddress, settings.SMTPFromName,
	} {
		if strings.ContainsAny(value, "\r\n") {
			return settingsError("поля не могут содержать переводы строк")
		}
	}

	if !settings.SMTPEnabled {
		return nil
	}

	if settings.SMTPHost == "" || strings.ContainsAny(settings.SMTPHost, " /") {
		return settingsError("укажите адрес SMTP-сервера (только имя хоста)")
	}

	addr, err := mail.ParseAddress(settings.SMTPFromAddress)
	if err != nil || addr.Address != settings.SMTPFromAddress {
		return settingsError("укажите корректный адрес отправителя")
	}

	return nil
}

// SMTPConfig returns the decrypted mail settings of a company; the bool is
// false when sending is disabled.
func (s *SettingsService) SMTPConfig(ctx context.Context, companyID int) (mailer.Config, bool, error) {
	settings, err := s.store.CompanySettings(ctx, companyID)
	if err != nil {
		return mailer.Config{}, false, err
	}

	if !settings.SMTPEnabled {
		return mailer.Config{}, false, nil
	}

	password := ""

	if settings.SMTPPasswordEnc != "" {
		password, err = s.box.Decrypt(settings.SMTPPasswordEnc)
		if err != nil {
			return mailer.Config{}, false, fmt.Errorf("decrypt smtp password: %w", err)
		}
	}

	return mailer.Config{
		Host:        settings.SMTPHost,
		Port:        settings.SMTPPort,
		Security:    settings.SMTPSecurity,
		Username:    settings.SMTPUsername,
		Password:    password,
		FromAddress: settings.SMTPFromAddress,
		FromName:    settings.SMTPFromName,
	}, true, nil
}

func (s *SettingsService) Send(ctx context.Context, companyID int, message mailer.Message) error {
	config, enabled, err := s.SMTPConfig(ctx, companyID)
	if err != nil {
		return err
	}

	if !enabled {
		return ErrSMTPNotConfigured
	}

	return s.send(ctx, config, message)
}

func (s *SettingsService) SendTest(ctx context.Context, companyID int, to string) error {
	return s.Send(ctx, companyID, mailer.Message{
		To:      strings.TrimSpace(to),
		Subject: "Тестовое письмо Corporate Workspace",
		Text:    "Если вы читаете это письмо, настройки SMTP работают.\n",
		HTML:    "<p>Если вы читаете это письмо, настройки SMTP работают.</p>",
	})
}
