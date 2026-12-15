package service

import (
	"context"
	"io"
	"log"
	"strings"
	"testing"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/mailer"
	"corporate-workspace/internal/repository"
)

type digestTestStore struct {
	repository.Store

	companies  []domain.Company
	settings   domain.CompanySettings
	birthdays  []repository.BirthdayRecord
	recipients []string
	marked     string
}

func (s *digestTestStore) ListCompanies(context.Context) ([]domain.Company, error) {
	return s.companies, nil
}

func (s *digestTestStore) CompanySettings(_ context.Context, id int) (domain.CompanySettings, error) {
	settings := s.settings
	settings.CompanyID = id

	return settings, nil
}

func (s *digestTestStore) Birthdays(context.Context, int) ([]repository.BirthdayRecord, error) {
	return s.birthdays, nil
}

func (s *digestTestStore) BirthdayDigestRecipients(context.Context, int) ([]string, error) {
	return s.recipients, nil
}

func (s *digestTestStore) MarkBirthdayDigestSent(_ context.Context, _ int, date string) error {
	s.marked = date

	return nil
}

func digestFixture(t *testing.T) (*digestTestStore, *DigestScheduler, *[]mailer.Message) {
	t.Helper()

	store := &digestTestStore{
		companies: []domain.Company{{ID: 1, Name: "Альфа", TimeZone: "UTC"}},
		settings: domain.CompanySettings{
			SMTPEnabled:     true,
			DailyDigestTime: "09:00",
		},
		birthdays: []repository.BirthdayRecord{
			{UserID: 1, LastName: "Петров", FirstName: "Иван", Month: 12, Day: 14},
		},
		recipients: []string{"one@example.com", "two@example.com"},
	}

	settings := NewSettingsService(store, nil)

	var sent []mailer.Message

	settings.send = func(_ context.Context, _ mailer.Config, message mailer.Message) error {
		sent = append(sent, message)

		return nil
	}

	scheduler := NewDigestScheduler(store, settings, log.New(io.Discard, "", 0))
	scheduler.now = func() time.Time {
		return time.Date(2026, 12, 14, 9, 5, 0, 0, time.UTC)
	}

	return store, scheduler, &sent
}

func TestDigestSchedulerSendsBirthdayDigest(t *testing.T) {
	store, scheduler, sent := digestFixture(t)

	scheduler.RunOnce(context.Background())

	if len(*sent) != 2 {
		t.Fatalf("sent %d messages, want 2", len(*sent))
	}

	if email := (*sent)[0].To; email != "one@example.com" {
		t.Errorf("first recipient = %q", email)
	}

	if !strings.Contains((*sent)[0].Text, "Петров И.") {
		t.Errorf("digest text = %q", (*sent)[0].Text)
	}

	if store.marked != "2026-12-14" {
		t.Errorf("marked date = %q, want 2026-12-14", store.marked)
	}
}

func TestDigestSchedulerSkipsWeekendWhenDisabled(t *testing.T) {
	store, scheduler, sent := digestFixture(t)
	scheduler.now = func() time.Time {
		return time.Date(2026, 12, 19, 9, 5, 0, 0, time.UTC) // Saturday
	}
	store.birthdays[0].Day = 19

	scheduler.RunOnce(context.Background())

	if len(*sent) != 0 || store.marked != "" {
		t.Fatalf("weekend digest must be skipped: sent=%d marked=%q", len(*sent), store.marked)
	}

	store.settings.BirthdayDigestWeekends = true
	scheduler.settings = NewSettingsService(store, nil)
	scheduler.settings.send = func(_ context.Context, _ mailer.Config, message mailer.Message) error {
		*sent = append(*sent, message)
		return nil
	}

	scheduler.RunOnce(context.Background())

	if len(*sent) != 2 || store.marked != "2026-12-19" {
		t.Fatalf("enabled weekend digest: sent=%d marked=%q", len(*sent), store.marked)
	}
}

func TestDigestSchedulerWaitsForTimeAndSkipsRepeatedDay(t *testing.T) {
	store, scheduler, sent := digestFixture(t)
	scheduler.now = func() time.Time {
		return time.Date(2026, 12, 14, 8, 59, 0, 0, time.UTC)
	}

	scheduler.RunOnce(context.Background())

	if len(*sent) != 0 {
		t.Fatalf("digest must wait until 09:00, sent %d", len(*sent))
	}

	store.settings.LastBirthdayDigestDate = "2026-12-14"
	scheduler.now = func() time.Time {
		return time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	}

	scheduler.RunOnce(context.Background())

	if len(*sent) != 0 {
		t.Fatalf("digest must not repeat on the same day, sent %d", len(*sent))
	}
}
