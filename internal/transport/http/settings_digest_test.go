package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

type settingsCaptureStore struct {
	repository.Store

	called                         bool
	userID                         int
	theme                          string
	birthdays, holidays, vacations bool
}

func (s *settingsCaptureStore) UpdateUserSettings(
	_ context.Context,
	userID int,
	theme string,
	digestBirthdays, digestHolidays, digestVacations bool,
) error {
	s.called = true
	s.userID = userID
	s.theme = theme
	s.birthdays = digestBirthdays
	s.holidays = digestHolidays
	s.vacations = digestVacations

	return nil
}

func TestSettingsSaveStoresDigestLayers(t *testing.T) {
	store := &settingsCaptureStore{}
	h := newTestHandler(store)

	form := url.Values{
		"theme":                     {"dark"},
		"calendar_digest_birthdays": {"on"},
		"calendar_digest_vacations": {"on"},
	}

	req := httptest.NewRequest(
		http.MethodPost,
		"/settings",
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = addTestUser(req, testSession(), "valid-csrf")

	rec := httptest.NewRecorder()
	h.settingsSave(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}

	if !store.called || store.userID != 1 || store.theme != "dark" {
		t.Fatalf("settings were not saved: %+v", store)
	}

	if !store.birthdays || store.holidays || !store.vacations {
		t.Fatalf("digest layers = %v/%v/%v, want true/false/true",
			store.birthdays, store.holidays, store.vacations)
	}
}

func TestSettingsSaveAcceptsCompanyTheme(t *testing.T) {
	store := &settingsCaptureStore{}
	h := newTestHandler(store)

	form := url.Values{"theme": {domain.CompanyThemeCode}}

	req := httptest.NewRequest(
		http.MethodPost,
		"/settings",
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	session := testSession()
	session.Company = &domain.Company{DefaultTheme: "olive"}
	req = addTestUser(req, session, "valid-csrf")

	rec := httptest.NewRecorder()
	h.settingsSave(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}

	if !store.called || store.theme != domain.CompanyThemeCode {
		t.Fatalf("company theme choice was not saved: %+v", store)
	}
}
