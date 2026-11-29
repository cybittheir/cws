package domain

import "errors"

const (
	SMTPSecurityStartTLS = "starttls"
	SMTPSecurityTLS      = "tls"
	SMTPSecurityNone     = "none"

	HostKindApp = "app"
	HostKindAPI = "api"
)

var ErrHostTaken = errors.New("host is already used by another company")

// CompanyHost binds a domain name to a company. Only the hostname is stored;
// the port is a server-wide setting.
type CompanyHost struct {
	Host      string
	CompanyID int
	Kind      string
}

// CompanySettings are per-company mail settings and import limits.
// SMTPPasswordEnc is encrypted and must never be shown to a user.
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
}

func DefaultCompanySettings(companyID int) CompanySettings {
	return CompanySettings{
		CompanyID:    companyID,
		SMTPPort:     587,
		SMTPSecurity: SMTPSecurityStartTLS,
		ImportMaxNew: 100,
	}
}

func (s CompanySettings) SMTPPasswordSet() bool {
	return s.SMTPPasswordEnc != ""
}
