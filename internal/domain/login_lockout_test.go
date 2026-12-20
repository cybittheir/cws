package domain

import (
	"testing"
	"time"
)

func TestLoginPolicyNormalize(t *testing.T) {
	cases := []struct {
		name string
		in   LoginPolicy
		want LoginPolicy
	}{
		{
			name: "zero value gets defaults",
			in:   LoginPolicy{CompanyID: 7},
			want: DefaultLoginPolicy(7),
		},
		{
			name: "out of range gets defaults",
			in:   LoginPolicy{CompanyID: 7, MaxFailedAttempts: 1000, LockoutMinutes: -5},
			want: DefaultLoginPolicy(7),
		},
		{
			name: "valid custom values stay",
			in:   LoginPolicy{CompanyID: 7, MaxFailedAttempts: 3, LockoutMinutes: 15},
			want: LoginPolicy{CompanyID: 7, MaxFailedAttempts: 3, LockoutMinutes: 15},
		},
		{
			name: "boundaries stay",
			in: LoginPolicy{
				CompanyID:         7,
				MaxFailedAttempts: LoginMaxFailedAttemptsMax,
				LockoutMinutes:    LoginLockoutMinutesMax,
			},
			want: LoginPolicy{
				CompanyID:         7,
				MaxFailedAttempts: LoginMaxFailedAttemptsMax,
				LockoutMinutes:    LoginLockoutMinutesMax,
			},
		},
	}

	for _, tc := range cases {
		if got := tc.in.Normalize(); got != tc.want {
			t.Errorf("%s: Normalize() = %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

func TestPasswordLoginStatusLocked(t *testing.T) {
	now := time.Date(2027, 1, 10, 9, 0, 0, 0, time.UTC)

	if (PasswordLoginStatus{UserID: 2, LockedUntil: now.Add(time.Minute)}).Locked(now) != true {
		t.Error("future lock should be locked")
	}
	if (PasswordLoginStatus{UserID: 2, LockedUntil: now}).Locked(now) {
		t.Error("expired lock should not be locked")
	}
	if (PasswordLoginStatus{LockedUntil: now.Add(time.Minute)}).Locked(now) {
		t.Error("status without user should not be locked")
	}
}
