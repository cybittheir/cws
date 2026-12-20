package domain

import "time"

// Password login lockout defaults. An organization can change both values in
// its settings: after MaxFailedAttempts wrong passwords, password sign-in is
// blocked for LockoutMinutes. Sign-in by e-mail link is independent.
const (
	LoginLockoutMinutesDefault = 60
	LoginLockoutMinutesMin     = 1
	LoginLockoutMinutesMax     = 7 * 24 * 60

	LoginMaxFailedAttemptsDefault = 5
	LoginMaxFailedAttemptsMin     = 1
	LoginMaxFailedAttemptsMax     = 100
)

// LoginPolicy is the per-company password sign-in lockout policy.
type LoginPolicy struct {
	CompanyID         int
	MaxFailedAttempts int
	LockoutMinutes    int
}

// DefaultLoginPolicy returns the default policy for an organization that has
// not saved one yet: 5 failed attempts lock password sign-in for 60 minutes.
func DefaultLoginPolicy(companyID int) LoginPolicy {
	return LoginPolicy{
		CompanyID:         companyID,
		MaxFailedAttempts: LoginMaxFailedAttemptsDefault,
		LockoutMinutes:    LoginLockoutMinutesDefault,
	}
}

// Normalize replaces missing or out-of-range values with the defaults so old
// rows and zero-value policies behave safely.
func (p LoginPolicy) Normalize() LoginPolicy {
	defaults := DefaultLoginPolicy(p.CompanyID)

	if p.MaxFailedAttempts < LoginMaxFailedAttemptsMin ||
		p.MaxFailedAttempts > LoginMaxFailedAttemptsMax {
		p.MaxFailedAttempts = defaults.MaxFailedAttempts
	}
	if p.LockoutMinutes < LoginLockoutMinutesMin ||
		p.LockoutMinutes > LoginLockoutMinutesMax {
		p.LockoutMinutes = defaults.LockoutMinutes
	}

	return p
}

// PasswordLoginStatus describes the failed-password counter of one user in
// one company.
type PasswordLoginStatus struct {
	UserID         int
	FailedAttempts int
	LockedUntil    time.Time
}

// Locked reports whether password sign-in is still blocked at now.
func (s PasswordLoginStatus) Locked(now time.Time) bool {
	return s.UserID != 0 && s.LockedUntil.After(now)
}
