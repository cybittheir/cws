package sqlite

import (
	"context"
	"testing"
	"time"

	"corporate-workspace/internal/domain"
)

func TestLoginPolicyDefaultsAndSave(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	got, err := s.LoginPolicy(ctx, 1)
	if err != nil {
		t.Fatalf("LoginPolicy() error = %v", err)
	}
	if got != domain.DefaultLoginPolicy(1) {
		t.Fatalf("default policy = %+v, want %+v", got, domain.DefaultLoginPolicy(1))
	}
	if got.MaxFailedAttempts != 5 || got.LockoutMinutes != 60 {
		t.Fatalf("default lockout = %d attempts / %d minutes, want 5 / 60", got.MaxFailedAttempts, got.LockoutMinutes)
	}

	custom := domain.LoginPolicy{CompanyID: 1, MaxFailedAttempts: 3, LockoutMinutes: 15}
	if err := s.SaveLoginPolicy(ctx, 1, "Администратор", custom); err != nil {
		t.Fatalf("SaveLoginPolicy() error = %v", err)
	}

	got, err = s.LoginPolicy(ctx, 1)
	if err != nil {
		t.Fatalf("LoginPolicy() after save error = %v", err)
	}
	if got != custom {
		t.Errorf("saved policy = %+v, want %+v", got, custom)
	}

	other, err := s.LoginPolicy(ctx, 2)
	if err != nil {
		t.Fatalf("LoginPolicy(other) error = %v", err)
	}
	if other != domain.DefaultLoginPolicy(2) {
		t.Errorf("other company policy = %+v, want default %+v", other, domain.DefaultLoginPolicy(2))
	}
}

func TestPasswordLoginLockoutLifecycle(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	base := time.Date(2027, 1, 10, 9, 0, 0, 0, time.UTC)
	lockout := 10 * time.Minute

	status, err := s.RegisterPasswordLoginFailure(ctx, 1, "ivan@alpha.example", 3, lockout, base)
	if err != nil {
		t.Fatalf("first failure error = %v", err)
	}
	if status.UserID != 2 || status.FailedAttempts != 1 || status.Locked(base) {
		t.Fatalf("first failure status = %+v", status)
	}

	status, err = s.RegisterPasswordLoginFailure(ctx, 1, "ivan@alpha.example", 3, lockout, base.Add(time.Minute))
	if err != nil {
		t.Fatalf("second failure error = %v", err)
	}
	if status.FailedAttempts != 2 || status.Locked(base.Add(time.Minute)) {
		t.Fatalf("second failure status = %+v", status)
	}

	lockedAt := base.Add(2 * time.Minute)
	status, err = s.RegisterPasswordLoginFailure(ctx, 1, "ivan@alpha.example", 3, lockout, lockedAt)
	if err != nil {
		t.Fatalf("third failure error = %v", err)
	}
	wantUntil := lockedAt.Add(lockout)
	if status.FailedAttempts != 3 || !status.Locked(lockedAt) || !status.LockedUntil.Equal(wantUntil) {
		t.Fatalf("third failure status = %+v, want locked until %v", status, wantUntil)
	}

	checked, err := s.PasswordLoginStatus(ctx, 1, "ivan@alpha.example", lockedAt.Add(5*time.Minute))
	if err != nil {
		t.Fatalf("PasswordLoginStatus() error = %v", err)
	}
	if !checked.Locked(lockedAt.Add(5*time.Minute)) || !checked.LockedUntil.Equal(wantUntil) {
		t.Fatalf("locked status = %+v, want locked until %v", checked, wantUntil)
	}

	// A lock in one company does not affect the same user in another company.
	otherCompany, err := s.PasswordLoginStatus(ctx, 2, "admin@alpha.example", lockedAt)
	if err != nil {
		t.Fatalf("PasswordLoginStatus(other company) error = %v", err)
	}
	if otherCompany.Locked(lockedAt) {
		t.Errorf("lock leaked to another company: %+v", otherCompany)
	}

	// After the lock expires, the series of failures starts from zero.
	afterLock := lockedAt.Add(lockout)
	status, err = s.RegisterPasswordLoginFailure(ctx, 1, "ivan@alpha.example", 3, lockout, afterLock)
	if err != nil {
		t.Fatalf("failure after lock error = %v", err)
	}
	if status.FailedAttempts != 1 || status.Locked(afterLock) {
		t.Fatalf("failure after lock status = %+v", status)
	}

	if err := s.ClearPasswordLoginFailures(ctx, 1, status.UserID); err != nil {
		t.Fatalf("ClearPasswordLoginFailures() error = %v", err)
	}

	cleared, err := s.PasswordLoginStatus(ctx, 1, "ivan@alpha.example", afterLock)
	if err != nil {
		t.Fatalf("PasswordLoginStatus() after clear error = %v", err)
	}
	if cleared.FailedAttempts != 0 || cleared.Locked(afterLock) {
		t.Fatalf("status after clear = %+v", cleared)
	}
}

func TestPasswordLoginLockoutUnknownEmailIsIgnored(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	base := time.Date(2027, 1, 10, 9, 0, 0, 0, time.UTC)
	for i := 0; i < 10; i++ {
		status, err := s.RegisterPasswordLoginFailure(
			ctx, 1, "unknown@alpha.example", 3, time.Minute, base.Add(time.Duration(i)*time.Second),
		)
		if err != nil {
			t.Fatalf("failure %d error = %v", i, err)
		}
		if status.UserID != 0 || status.Locked(base.Add(time.Duration(i)*time.Second)) {
			t.Fatalf("unknown email status %d = %+v", i, status)
		}
	}
}
