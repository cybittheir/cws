package domain

import "errors"

const (
	SMTPSecurityStartTLS = "starttls"
	SMTPSecurityTLS      = "tls"
	SMTPSecurityNone     = "none"

	HostKindApp = "app"
	HostKindAPI = "api"

	// ImportMaxNewMin is the smallest allowed per-import limit for new
	// employees. A lower value hides real data and is never useful.
	ImportMaxNewMin = 50
	// ImportMaxNewDefault keeps a normal import below the CSV row cap while
	// still covering a typical department in one pass.
	ImportMaxNewDefault = 150
	// ImportMaxNewMax matches the maximum number of rows accepted from one
	// employee import file.
	ImportMaxNewMax = 2000
)

var ErrHostTaken = errors.New("host is already used by another company")

// CompanyHost binds a domain name to a company. Only the hostname is stored;
// the port is a server-wide setting.
type CompanyHost struct {
	Host      string
	CompanyID int
	Kind      string
}

// CompanySettings are per-company mail settings, import limits and the daily
// digest schedule. SMTPPasswordEnc is encrypted and must never be shown to a
// user.
type CompanySettings struct {
	CompanyID       int
	SMTPEnabled     bool
	SMTPHost        string
	SMTPPort        int
	SMTPSecurity    string
	SMTPUsername    string
	SMTPPasswordEnc string
	SMTPFromAddress string
	SMTPFromName    string
	ImportMaxNew    int
	// BirthdayDigestWeekends keeps the daily birthday digest running on
	// Saturday and Sunday. Weekdays are always included.
	BirthdayDigestWeekends bool
	// DailyDigestTime is the company-local time of the daily digest, "HH:MM".
	DailyDigestTime string
	// LastBirthdayDigestDate is the company-local date of the latest digest
	// run, "YYYY-MM-DD". It prevents sending twice on the same day.
	LastBirthdayDigestDate string
	// Booking scale of the corporate car: start, end, step and default length.
	CarBookingStartTime              string
	CarBookingEndTime                string
	CarBookingStepMinutes            int
	CarBookingDefaultDurationMinutes int
	// Booking scale of the meeting room.
	MeetingRoomBookingStartTime              string
	MeetingRoomBookingEndTime                string
	MeetingRoomBookingStepMinutes            int
	MeetingRoomBookingDefaultDurationMinutes int
	// Calendar modules enabled in the organization. Bookings can be enabled
	// separately for the corporate car and the meeting room; duty shifts are
	// optional for the organization as well.
	CarBookingEnabled         bool
	MeetingRoomBookingEnabled bool
	DutiesEnabled             bool

	// Birthday notification rules. BirthdayAdvanceEnabled adds a reminder before
	// the birthday itself; BirthdayAdvanceEveryDay makes the reminder repeat on
	// every day of the advance window instead of only on the first day.
	BirthdayAdvanceEnabled  bool
	BirthdayAdvanceDays     int
	BirthdayAdvanceEveryDay bool
	// VacationReminderDays is how many days before a vacation the reminder is
	// sent. Zero disables vacation reminders. VacationReminderEveryDay makes
	// the reminder repeat until the vacation starts.
	VacationReminderDays     int
	VacationReminderEveryDay bool
	// LastVacationDigestDate is the company-local date of the latest vacation
	// reminder run, "YYYY-MM-DD". It prevents sending twice on the same day.
	LastVacationDigestDate string

	// Per-organization Mattermost integration. MattermostTokenEnc is encrypted
	// and must never be shown to a user.
	MattermostURL      string
	MattermostTokenEnc string

	// Per-organization Telegram integration. TelegramTokenEnc is encrypted and
	// must never be shown to a user. When TelegramProxyURL is empty messages go
	// directly to api.telegram.org; otherwise it is the full HTTPS endpoint of
	// a webhook proxy (for example https://site.example/tbot/itsend.php).
	TelegramProxyURL string
	TelegramTokenEnc string
	// TelegramBotName is the bot username without @ used for the registration
	// link https://t.me/<bot>?start=<code>.
	TelegramBotName string
	// TelegramCodeTTLMinutes is the lifetime of a Telegram registration code in
	// minutes (10..30, default 15).
	TelegramCodeTTLMinutes int
}

// MattermostEnabled reports whether the organization has configured a
// Mattermost server URL. The Mattermost nickname field and links are shown
// only for organizations with a configured server.
func (s CompanySettings) MattermostEnabled() bool {
	return s.MattermostURL != ""
}

// MattermostTokenSet reports whether an encrypted bot token is stored.
func (s CompanySettings) MattermostTokenSet() bool {
	return s.MattermostTokenEnc != ""
}

// MattermostDeliveryConfigured reports whether notifications can be delivered
// to Mattermost: both the server URL and the bot token are saved.
func (s CompanySettings) MattermostDeliveryConfigured() bool {
	return s.MattermostURL != "" && s.MattermostTokenEnc != ""
}

// TelegramTokenSet reports whether an encrypted Telegram bot token is stored.
func (s CompanySettings) TelegramTokenSet() bool {
	return s.TelegramTokenEnc != ""
}

// TelegramDeliveryConfigured reports whether Telegram notifications can be
// sent: a bot token is saved, with either a webhook-proxy URL or directly to
// api.telegram.org.
func (s CompanySettings) TelegramDeliveryConfigured() bool {
	return s.TelegramTokenEnc != ""
}

// BirthdayWidgetHorizonDays is how many days ahead the sidebar birthday widget
// shows birthdays. It uses the same advance window as the birthday digest:
// zero when advance notifications are disabled, which means today only.
func (s CompanySettings) BirthdayWidgetHorizonDays() int {
	if s.BirthdayAdvanceEnabled && s.BirthdayAdvanceDays > 0 {
		return s.BirthdayAdvanceDays
	}

	return 0
}

// VacationWidgetHorizonDays is how many days ahead the sidebar vacation widget
// shows vacations. It uses the same window as vacation reminders; zero means
// only vacations that are ongoing today. Widgets do not depend on whether
// e-mail or Mattermost delivery is enabled.
func (s CompanySettings) VacationWidgetHorizonDays() int {
	if s.VacationReminderDays < 0 {
		return 0
	}

	return s.VacationReminderDays
}

func DefaultCompanySettings(companyID int) CompanySettings {
	return CompanySettings{
		CompanyID:                                companyID,
		SMTPPort:                                 587,
		SMTPSecurity:                             SMTPSecurityStartTLS,
		ImportMaxNew:                             ImportMaxNewDefault,
		DailyDigestTime:                          "09:00",
		BirthdayAdvanceDays:                      1,
		TelegramCodeTTLMinutes:                   15,
		CarBookingStartTime:                      FormatBookingMinutes(BookingDayStartMinutes),
		CarBookingEndTime:                        FormatBookingMinutes(BookingDayEndMinutes),
		CarBookingStepMinutes:                    BookingTimeStepMinutes,
		CarBookingDefaultDurationMinutes:         BookingDefaultDurationMinutes,
		MeetingRoomBookingStartTime:              FormatBookingMinutes(BookingDayStartMinutes),
		MeetingRoomBookingEndTime:                FormatBookingMinutes(BookingDayEndMinutes),
		MeetingRoomBookingStepMinutes:            BookingTimeStepMinutes,
		MeetingRoomBookingDefaultDurationMinutes: BookingDefaultDurationMinutes,
		CarBookingEnabled:                        true,
		MeetingRoomBookingEnabled:                true,
		DutiesEnabled:                            true,
	}
}

// BookingEnabled reports whether the booking resource is enabled for the
// organization.
func (s CompanySettings) BookingEnabled(resource string) bool {
	switch resource {
	case BookingResourceCar:
		return s.CarBookingEnabled
	case BookingResourceMeetingRoom:
		return s.MeetingRoomBookingEnabled
	default:
		return false
	}
}

// AnyBookingEnabled reports whether at least one booking resource is enabled.
func (s CompanySettings) AnyBookingEnabled() bool {
	return s.CarBookingEnabled || s.MeetingRoomBookingEnabled
}

func bookingClockMinutes(raw string, fallback int) int {
	minutes, ok := ParseBookingMinutes(raw)
	if !ok {
		return fallback
	}

	return minutes
}

// CarBookingScale returns the normalized booking scale of the car.
func (s CompanySettings) CarBookingScale() BookingScale {
	return BookingScale{
		StartMinutes:           bookingClockMinutes(s.CarBookingStartTime, BookingDayStartMinutes),
		EndMinutes:             bookingClockMinutes(s.CarBookingEndTime, BookingDayEndMinutes),
		StepMinutes:            s.CarBookingStepMinutes,
		DefaultDurationMinutes: s.CarBookingDefaultDurationMinutes,
	}.Normalize()
}

// MeetingRoomBookingScale returns the normalized scale of the meeting room.
func (s CompanySettings) MeetingRoomBookingScale() BookingScale {
	return BookingScale{
		StartMinutes:           bookingClockMinutes(s.MeetingRoomBookingStartTime, BookingDayStartMinutes),
		EndMinutes:             bookingClockMinutes(s.MeetingRoomBookingEndTime, BookingDayEndMinutes),
		StepMinutes:            s.MeetingRoomBookingStepMinutes,
		DefaultDurationMinutes: s.MeetingRoomBookingDefaultDurationMinutes,
	}.Normalize()
}

// BookingScaleFor returns the configured booking scale of a resource.
func (s CompanySettings) BookingScaleFor(resource string) BookingScale {
	if resource == BookingResourceMeetingRoom {
		return s.MeetingRoomBookingScale()
	}

	return s.CarBookingScale()
}

func (s CompanySettings) SMTPPasswordSet() bool {
	return s.SMTPPasswordEnc != ""
}
