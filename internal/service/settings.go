package service

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/mailer"
	"corporate-workspace/internal/repository"
)

var ErrSMTPNotConfigured = errors.New("отправка почты не настроена")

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

type SettingsService struct {
	store repository.Store
	box   *SecretBox
	send  func(context.Context, mailer.Config, mailer.Message) error
}

func NewSettingsService(store repository.Store, box *SecretBox) *SettingsService {
	return &SettingsService{store: store, box: box, send: mailer.Send}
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

	settings := domain.CompanySettings{
		CompanyID:              companyID,
		SMTPEnabled:            input.SMTPEnabled,
		SMTPHost:               strings.TrimSpace(input.SMTPHost),
		SMTPPort:               input.SMTPPort,
		SMTPSecurity:           strings.TrimSpace(input.SMTPSecurity),
		SMTPUsername:           strings.TrimSpace(input.SMTPUsername),
		SMTPPasswordEnc:        current.SMTPPasswordEnc,
		SMTPFromAddress:        strings.TrimSpace(input.SMTPFromAddress),
		SMTPFromName:           strings.TrimSpace(input.SMTPFromName),
		ImportMaxNew:           input.ImportMaxNew,
		BirthdayDigestWeekends: input.BirthdayDigestWeekends,
		DailyDigestTime:        strings.TrimSpace(input.DailyDigestTime),
		LastBirthdayDigestDate: current.LastBirthdayDigestDate,
		// Booking scales are edited by a separate form; keep stored values.
		CarBookingStartTime:                      current.CarBookingStartTime,
		CarBookingEndTime:                        current.CarBookingEndTime,
		CarBookingStepMinutes:                    current.CarBookingStepMinutes,
		CarBookingDefaultDurationMinutes:         current.CarBookingDefaultDurationMinutes,
		MeetingRoomBookingStartTime:              current.MeetingRoomBookingStartTime,
		MeetingRoomBookingEndTime:                current.MeetingRoomBookingEndTime,
		MeetingRoomBookingStepMinutes:            current.MeetingRoomBookingStepMinutes,
		MeetingRoomBookingDefaultDurationMinutes: current.MeetingRoomBookingDefaultDurationMinutes,
	}

	if settings.SMTPPort == 0 {
		settings.SMTPPort = 587
	}

	if settings.DailyDigestTime == "" {
		settings.DailyDigestTime = domain.DefaultCompanySettings(companyID).DailyDigestTime
	}

	if parsed, err := time.Parse("15:04", settings.DailyDigestTime); err == nil {
		settings.DailyDigestTime = parsed.Format("15:04")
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
