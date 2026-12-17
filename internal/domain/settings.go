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
}

func DefaultCompanySettings(companyID int) CompanySettings {
	return CompanySettings{
		CompanyID:                                companyID,
		SMTPPort:                                 587,
		SMTPSecurity:                             SMTPSecurityStartTLS,
		ImportMaxNew:                             ImportMaxNewDefault,
		DailyDigestTime:                          "09:00",
		CarBookingStartTime:                      FormatBookingMinutes(BookingDayStartMinutes),
		CarBookingEndTime:                        FormatBookingMinutes(BookingDayEndMinutes),
		CarBookingStepMinutes:                    BookingTimeStepMinutes,
		CarBookingDefaultDurationMinutes:         BookingDefaultDurationMinutes,
		MeetingRoomBookingStartTime:              FormatBookingMinutes(BookingDayStartMinutes),
		MeetingRoomBookingEndTime:                FormatBookingMinutes(BookingDayEndMinutes),
		MeetingRoomBookingStepMinutes:            BookingTimeStepMinutes,
		MeetingRoomBookingDefaultDurationMinutes: BookingDefaultDurationMinutes,
	}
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
