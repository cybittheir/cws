package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"corporate-workspace/internal/service"
)

func TestOrganizationLoginPolicySave(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	save := func(maxAttempts, lockoutMinutes string) *httptest.ResponseRecorder {
		form := url.Values{
			"login_max_failed_attempts": {maxAttempts},
			"login_lockout_minutes":     {lockoutMinutes},
		}
		r := httptest.NewRequest(
			http.MethodPost,
			"/management/organizations/1/settings/login",
			strings.NewReader(form.Encode()),
		)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		rec := httptest.NewRecorder()
		h.organizationLoginPolicySave(rec, organizationSettingsRequest(
			withCompanyHost(r, 1),
			"1", sessionForUser(testUser()),
		))

		return rec
	}

	rec := save("3", "15")
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d; body:\n%s", rec.Code, http.StatusSeeOther, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); location != "/management/organizations/1/settings?status=login-saved" {
		t.Errorf("Location = %q", location)
	}

	policy, err := h.store.LoginPolicy(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if policy.MaxFailedAttempts != 3 || policy.LockoutMinutes != 15 {
		t.Fatalf("saved policy = %+v, want 3 attempts / 15 minutes", policy)
	}

	bad := save("0", "0")
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("invalid policy status = %d, want 400", bad.Code)
	}
	if !strings.Contains(bad.Body.String(), "неудачных попыток") {
		t.Error("invalid policy response does not show the validation message")
	}

	policy, err = h.store.LoginPolicy(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if policy.MaxFailedAttempts != 3 || policy.LockoutMinutes != 15 {
		t.Errorf("invalid policy changed stored values: %+v", policy)
	}

	page := httptest.NewRecorder()
	h.organizationSettings(page, organizationSettingsRequest(
		withCompanyHost(
			httptest.NewRequest(http.MethodGet, "/management/organizations/1/settings", nil), 1,
		),
		"1", sessionForUser(testUser()),
	))
	if page.Code != http.StatusOK {
		t.Fatalf("settings page status = %d, want 200", page.Code)
	}
	body := page.Body.String()
	for _, fragment := range []string{
		"settings/login",
		`name="login_max_failed_attempts"`,
		`name="login_lockout_minutes"`,
		`value="3"`,
		`value="15"`,
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("organization settings page does not contain %q", fragment)
		}
	}
}

func TestPasswordLoginLockoutAndEmailLink(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	current := time.Date(2027, 1, 10, 9, 0, 0, 0, time.UTC)
	h.now = func() time.Time { return current }
	h.linkLimiter = newRateLimiter(5, 10*time.Minute)
	h.loginLinks = service.NewLoginLinkService(h.store, h.settings, h.hosts)

	if err := h.settings.UpdateLoginPolicy(
		context.Background(),
		1,
		"Администратор",
		service.SecuritySettingsInput{MaxFailedAttempts: 3, LockoutMinutes: 15},
	); err != nil {
		t.Fatalf("UpdateLoginPolicy() error = %v", err)
	}

	const email = "ivan@alpha.example"

	login := func(password string) *httptest.ResponseRecorder {
		form := url.Values{"email": {email}, "password": {password}}
		r := httptest.NewRequest(
			http.MethodPost,
			"/login",
			strings.NewReader(form.Encode()),
		)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		rec := httptest.NewRecorder()
		h.login(rec, withCompanyHost(r, 1))

		return rec
	}

	hasSessionCookie := func(rec *httptest.ResponseRecorder) bool {
		for _, cookie := range rec.Result().Cookies() {
			if cookie.Name == "cw_session" && cookie.Value != "" {
				return true
			}
		}

		return false
	}

	for attempt := 1; attempt < 3; attempt++ {
		rec := login("wrong-password")
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: status = %d, want 401", attempt, rec.Code)
		}
		if strings.Contains(rec.Body.String(), "заблокирован") {
			t.Fatalf("attempt %d: locked too early", attempt)
		}
	}

	locked := login("wrong-password")
	if locked.Code != http.StatusTooManyRequests {
		t.Fatalf("threshold attempt status = %d, want 429; body:\n%s", locked.Code, locked.Body.String())
	}
	body := locked.Body.String()
	if !strings.Contains(body, "заблокирован") {
		t.Error("locked response does not explain the password lock")
	}
	if !strings.Contains(body, `formaction="/login/link"`) {
		t.Error("locked login page lost the e-mail link sign-in button")
	}
	if hasSessionCookie(locked) {
		t.Error("locked response created a session")
	}

	correctWhileLocked := login("demo")
	if correctWhileLocked.Code != http.StatusTooManyRequests {
		t.Fatalf("correct password during lock status = %d, want 429", correctWhileLocked.Code)
	}
	if hasSessionCookie(correctWhileLocked) {
		t.Error("correct password during lock created a session")
	}

	// The e-mail link request path stays available while password sign-in is locked.
	linkForm := url.Values{"email": {email}}
	linkReq := httptest.NewRequest(
		http.MethodPost,
		"/login/link",
		strings.NewReader(linkForm.Encode()),
	)
	linkReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	linkRec := httptest.NewRecorder()
	h.loginLinkRequest(linkRec, withCompanyHost(linkReq, 1))
	if linkRec.Code != http.StatusOK {
		t.Fatalf("login link request while locked status = %d, want 200", linkRec.Code)
	}
	if !strings.Contains(linkRec.Body.String(), linkRequestNotice) {
		t.Error("login link request while locked did not show the confirmation")
	}

	current = current.Add(14*time.Minute + 59*time.Second)
	if rec := login("demo"); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("before lock expiry status = %d, want 429", rec.Code)
	}

	current = current.Add(time.Second)
	afterLock := login("demo")
	if afterLock.Code != http.StatusSeeOther {
		t.Fatalf("after lock expiry status = %d, want 303; body:\n%s", afterLock.Code, afterLock.Body.String())
	}
	if !hasSessionCookie(afterLock) {
		t.Error("successful login after lock did not create a session")
	}

	status, err := h.store.PasswordLoginStatus(context.Background(), 1, email, current)
	if err != nil {
		t.Fatal(err)
	}
	if status.FailedAttempts != 0 || status.Locked(current) {
		t.Errorf("status after successful login = %+v", status)
	}
}

func TestPasswordLoginLockoutDoesNotAffectUnknownEmail(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	now := time.Date(2027, 1, 10, 9, 0, 0, 0, time.UTC)
	h.now = func() time.Time { return now }

	if err := h.settings.UpdateLoginPolicy(
		context.Background(),
		1,
		"Администратор",
		service.SecuritySettingsInput{MaxFailedAttempts: 2, LockoutMinutes: 15},
	); err != nil {
		t.Fatalf("UpdateLoginPolicy() error = %v", err)
	}

	for i := 0; i < 5; i++ {
		form := url.Values{"email": {"unknown@alpha.example"}, "password": {"wrong-password"}}
		r := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		h.login(rec, withCompanyHost(r, 1))

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("unknown email attempt %d status = %d, want 401", i+1, rec.Code)
		}
	}
}
