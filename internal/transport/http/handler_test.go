package http

import (
	"context"
	"corporate-workspace/internal/config"
	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type fakeStore struct {
	repository.Store

	user    domain.User
	session bool
	csrf    string
}

func (f *fakeStore) Session(
	_ context.Context,
	token string,
) (domain.SessionContext, error) {
	if !f.session || token != "valid-session" {
		return domain.SessionContext{}, errors.New("session not found")
	}

	return domain.SessionContext{
		User:            f.user,
		ActiveCompanyID: 1,
		Membership: &domain.Membership{
			CompanyID: 1,
			Role:      domain.RoleCompanyAdmin,
			Active:    true,
		},
	}, nil
}

func (f *fakeStore) CSRFToken(
	_ context.Context,
	token string,
) (string, error) {
	if !f.session || token != "valid-session" {
		return "", errors.New("session not found")
	}
	return f.csrf, nil
}

func (f *fakeStore) SetActiveCompany(
	_ context.Context,
	_, _ int,
) error {
	return nil
}

func (f *fakeStore) UpdateSessionCompany(
	_ context.Context,
	_ string,
	_ int,
) error {
	return nil
}

func testUser() domain.User {
	return domain.User{
		ID:    1,
		Email: "admin@example.com",
		Name:  "Админ",
		Memberships: []domain.Membership{
			{CompanyID: 1, Role: domain.RoleCompanyAdmin, Active: true},
		},
	}
}

func testSession() domain.SessionContext {
	return domain.SessionContext{
		User:            testUser(),
		ActiveCompanyID: 1,
		Membership: &domain.Membership{
			CompanyID: 1,
			Role:      domain.RoleCompanyAdmin,
			Active:    true,
		},
	}
}

func newTestHandler(store repository.Store) *Handler {
	return &Handler{
		logger: log.New(io.Discard, "", 0),
		store:  store,
	}
}

func TestAuthRedirectsWithoutSessionCookie(t *testing.T) {
	store := &fakeStore{}
	handler := newTestHandler(store).auth(func(
		w http.ResponseWriter,
		_ *http.Request,
	) {
		t.Fatal("protected handler must not run without a session cookie")
	})

	request := httptest.NewRequest(http.MethodGet, "/accounts", nil)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusFound {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusFound)
	}
	if location := recorder.Header().Get("Location"); location != "/login" {
		t.Errorf("Location = %q, want %q", location, "/login")
	}
}

func TestAuthRejectsInvalidSession(t *testing.T) {
	store := &fakeStore{session: false}
	handler := newTestHandler(store).auth(func(
		w http.ResponseWriter,
		_ *http.Request,
	) {
		t.Fatal("protected handler must not run with an invalid session")
	})

	request := httptest.NewRequest(http.MethodGet, "/accounts", nil)
	request.AddCookie(&http.Cookie{Name: "cw_session", Value: "invalid-session"})
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusFound {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusFound)
	}
	if location := recorder.Header().Get("Location"); location != "/login" {
		t.Errorf("Location = %q, want %q", location, "/login")
	}
}

func TestAuthLoadsCSRFToken(t *testing.T) {
	store := &fakeStore{
		user:    testUser(),
		session: true,
		csrf:    "valid-csrf",
	}

	var gotSession domain.SessionContext
	var gotCSRF string

	handler := newTestHandler(store).auth(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		gotSession = r.Context().Value(userKey{}).(domain.SessionContext)
		gotCSRF = r.Context().Value(csrfKey{}).(string)
		w.WriteHeader(http.StatusOK)
	})

	request := httptest.NewRequest(http.MethodGet, "/accounts", nil)
	request = withCompanyHost(request, 1)
	request.AddCookie(&http.Cookie{Name: "cw_session", Value: "valid-session"})
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	if gotSession.User.ID != 1 {
		t.Errorf("user ID = %d, want 1", gotSession.User.ID)
	}
	if gotSession.ActiveCompanyID != 1 {
		t.Errorf(
			"active company ID = %d, want 1",
			gotSession.ActiveCompanyID,
		)
	}
	if gotSession.Membership == nil || !gotSession.Membership.Active {
		t.Error("active membership must be loaded")
	}
	if gotCSRF != "valid-csrf" {
		t.Errorf("CSRF token = %q, want %q", gotCSRF, "valid-csrf")
	}
}

func TestCSRFRejectsMissingToken(t *testing.T) {
	handler := newTestHandler(&fakeStore{}).csrf(func(
		w http.ResponseWriter,
		_ *http.Request,
	) {
		t.Fatal("handler must not run without a CSRF token")
	})

	request := httptest.NewRequest(
		http.MethodPost,
		"/accounts/new",
		strings.NewReader(""),
	)
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request = request.WithContext(
		context.WithValue(request.Context(), csrfKey{}, "valid-csrf"),
	)

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusForbidden)
	}
}

func TestCSRFRejectsInvalidToken(t *testing.T) {
	handler := newTestHandler(&fakeStore{}).csrf(func(
		w http.ResponseWriter,
		_ *http.Request,
	) {
		t.Fatal("handler must not run with an invalid CSRF token")
	})

	request := httptest.NewRequest(
		http.MethodPost,
		"/accounts/new",
		strings.NewReader("csrf_token=wrong-token"),
	)
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request = request.WithContext(
		context.WithValue(request.Context(), csrfKey{}, "valid-csrf"),
	)

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusForbidden)
	}
}

func TestCSRFAllowsValidToken(t *testing.T) {
	handler := newTestHandler(&fakeStore{}).csrf(func(
		w http.ResponseWriter,
		_ *http.Request,
	) {
		w.WriteHeader(http.StatusOK)
	})

	request := httptest.NewRequest(
		http.MethodPost,
		"/accounts/new",
		strings.NewReader("csrf_token=valid-csrf"),
	)
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request = request.WithContext(
		context.WithValue(request.Context(), csrfKey{}, "valid-csrf"),
	)

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
}

func TestAuthAndCSRFTogether(t *testing.T) {
	store := &fakeStore{
		user:    testUser(),
		session: true,
		csrf:    "valid-csrf",
	}

	reached := false
	h := newTestHandler(store)

	handler := h.auth(h.csrf(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		reached = true

		session := r.Context().Value(userKey{}).(domain.SessionContext)
		if session.User.ID != 1 {
			t.Errorf("user ID = %d, want 1", session.User.ID)
		}
		if session.ActiveCompanyID != 1 {
			t.Errorf(
				"active company ID = %d, want 1",
				session.ActiveCompanyID,
			)
		}

		w.WriteHeader(http.StatusSeeOther)
	}))

	request := httptest.NewRequest(
		http.MethodPost,
		"/switch-company",
		strings.NewReader("company_id=1&csrf_token=valid-csrf"),
	)
	request = withCompanyHost(request, 1)
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(&http.Cookie{Name: "cw_session", Value: "valid-session"})

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusSeeOther)
	}
	if !reached {
		t.Fatal("protected handler was not reached")
	}
}

func h_testProtected(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusSeeOther)
}

var _ = time.Second

func configureCompanyMattermost(t *testing.T, h *Handler, url string) {
	t.Helper()

	settings, err := h.store.CompanySettings(context.Background(), 1)
	if err != nil {
		t.Fatalf("CompanySettings() = %v", err)
	}

	settings.MattermostURL = url

	if err := h.store.SaveCompanySettings(context.Background(), "test", settings); err != nil {
		t.Fatalf("SaveCompanySettings() = %v", err)
	}
}

func TestProfileEditHidesMattermostWhenDisabled(t *testing.T) {
	// The global config value must not enable Mattermost for an organization
	// that has not configured its own server.
	h := newFormTestHandler(t, testConfig(t, func(c *config.Config) {
		c.Integrations.MattermostBaseURL = "https://global.example.com"
	}))

	req := httptest.NewRequest(http.MethodGet, "/profile/edit", nil)
	req = addTestUser(req, testSession(), "valid-csrf")

	rec := httptest.NewRecorder()
	h.edit(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf(
			"status = %d, want %d; body:\n%s",
			rec.Code, http.StatusOK, rec.Body.String(),
		)
	}

	if strings.Contains(rec.Body.String(), `name="mattermost_username"`) {
		t.Fatalf("Mattermost field must be hidden:\n%s", rec.Body.String())
	}
}

func TestProfileEditHasNoMattermostFieldEvenWhenConfigured(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, func(c *config.Config) {
		c.Integrations.MattermostBaseURL = ""
	}))
	configureCompanyMattermost(t, h, "https://mattermost.example.com")

	req := httptest.NewRequest(http.MethodGet, "/profile/edit", nil)
	req = addTestUser(req, testSession(), "valid-csrf")

	rec := httptest.NewRecorder()
	h.edit(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf(
			"status = %d, want %d; body:\n%s",
			rec.Code, http.StatusOK, rec.Body.String(),
		)
	}

	body := rec.Body.String()
	if strings.Contains(body, `name="mattermost_username"`) {
		t.Fatalf("Mattermost is managed in the account card, not the profile:\n%s", body)
	}
	for _, fragment := range []string{
		"Личные данные",
		"Контакты",
		"не обязательно",
		`name="show_birthday"`,
		`name="show_personal_email"`,
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("profile edit page does not contain %q", fragment)
		}
	}
}

func TestAccountNewHidesMattermostWhenDisabled(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, func(c *config.Config) {
		c.Integrations.MattermostBaseURL = "https://global.example.com"
	}))

	req := httptest.NewRequest(http.MethodGet, "/accounts/new", nil)
	req = addTestUser(req, testSession(), "valid-csrf")

	rec := httptest.NewRecorder()
	h.accountNew(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf(
			"status = %d, want %d; body:\n%s",
			rec.Code, http.StatusOK, rec.Body.String(),
		)
	}

	if strings.Contains(rec.Body.String(), `name="mattermost_username"`) {
		t.Fatalf("Mattermost field must be hidden:\n%s", rec.Body.String())
	}
}

func TestAccountNewShowsMattermostWhenEnabled(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, func(c *config.Config) {
		c.Integrations.MattermostBaseURL = ""
	}))
	configureCompanyMattermost(t, h, "https://mattermost.example.com")

	req := httptest.NewRequest(http.MethodGet, "/accounts/new", nil)
	req = addTestUser(req, testSession(), "valid-csrf")

	rec := httptest.NewRecorder()
	h.accountNew(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf(
			"status = %d, want %d; body:\n%s",
			rec.Code, http.StatusOK, rec.Body.String(),
		)
	}

	if !strings.Contains(rec.Body.String(), `name="mattermost_username"`) {
		t.Fatalf("Mattermost field must be visible:\n%s", rec.Body.String())
	}
}
