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
}

func DefaultCompanySettings(companyID int) CompanySettings {
	return CompanySettings{
		CompanyID:       companyID,
		SMTPPort:        587,
		SMTPSecurity:    SMTPSecurityStartTLS,
		ImportMaxNew:    ImportMaxNewDefault,
		DailyDigestTime: "09:00",
	}
}

func (s CompanySettings) SMTPPasswordSet() bool {
	return s.SMTPPasswordEnc != ""
}
