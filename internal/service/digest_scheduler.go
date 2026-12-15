package service

import (
	"context"
	"fmt"
	"html"
	"log"
	"strings"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/mailer"
	"corporate-workspace/internal/repository"
)

// DigestScheduler sends the daily birthday digest of every company. The time
// and the weekend rule are configured in the organization settings; each
// company uses its own time zone.
type DigestScheduler struct {
	store    repository.Store
	settings *SettingsService
	logger   *log.Logger
	now      func() time.Time
	interval time.Duration
	cancel   context.CancelFunc
	done     chan struct{}
}

func NewDigestScheduler(
	store repository.Store,
	settings *SettingsService,
	logger *log.Logger,
) *DigestScheduler {
	return &DigestScheduler{
		store:    store,
		settings: settings,
		logger:   logger,
		now:      time.Now,
		interval: time.Minute,
	}
}

// Start runs the scheduler in the background until Stop is called. The first
// check happens immediately, so a missed digest is sent after a restart.
func (s *DigestScheduler) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.done = make(chan struct{})

	go func() {
		defer close(s.done)

		ticker := time.NewTicker(s.interval)
		defer ticker.Stop()

		s.RunOnce(ctx)

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.RunOnce(ctx)
			}
		}
	}()
}

func (s *DigestScheduler) Stop() {
	if s.cancel == nil {
		return
	}

	s.cancel()
	<-s.done
	s.cancel = nil
	s.done = nil
}

// RunOnce performs one scheduler pass at the current time.
func (s *DigestScheduler) RunOnce(ctx context.Context) {
	s.runAt(ctx, s.now())
}

func (s *DigestScheduler) runAt(ctx context.Context, now time.Time) {
	companies, err := s.store.ListCompanies(ctx)
	if err != nil {
		s.logger.Printf("digest scheduler: list companies: %v", err)
		return
	}

	for _, company := range companies {
		if err := s.sendCompanyDigest(ctx, company, now); err != nil {
			s.logger.Printf("digest scheduler for %q: %v", company.Name, err)
		}
	}
}

func (s *DigestScheduler) sendCompanyDigest(
	ctx context.Context,
	company domain.Company,
	now time.Time,
) error {
	settings, err := s.settings.Get(ctx, company.ID)
	if err != nil {
		return err
	}

	if !settings.SMTPEnabled {
		return nil
	}

	local := now.In(companyLocation(company))
	today := local.Format("2006-01-02")

	if settings.LastBirthdayDigestDate == today {
		return nil
	}

	weekend := local.Weekday() == time.Saturday || local.Weekday() == time.Sunday
	if weekend && !settings.BirthdayDigestWeekends {
		return nil
	}

	sendAt, err := time.Parse("15:04", settings.DailyDigestTime)
	if err != nil {
		return fmt.Errorf("invalid daily digest time %q: %w", settings.DailyDigestTime, err)
	}

	due := time.Date(
		local.Year(), local.Month(), local.Day(),
		sendAt.Hour(), sendAt.Minute(), 0, 0, local.Location(),
	)
	if local.Before(due) {
		return nil
	}

	records, err := s.store.Birthdays(ctx, company.ID)
	if err != nil {
		return err
	}

	birthdays := UpcomingBirthdays(records, local, 0)
	if len(birthdays) == 0 {
		return s.store.MarkBirthdayDigestSent(ctx, company.ID, today)
	}

	recipients, err := s.store.BirthdayDigestRecipients(ctx, company.ID)
	if err != nil {
		return err
	}

	if len(recipients) == 0 {
		return s.store.MarkBirthdayDigestSent(ctx, company.ID, today)
	}

	subject, text, htmlBody := birthdayDigestContent(company.Name, birthdays)

	for _, email := range recipients {
		message := mailer.Message{
			To:      email,
			Subject: subject,
			Text:    text,
			HTML:    htmlBody,
		}

		if err := s.settings.Send(ctx, company.ID, message); err != nil {
			s.logger.Printf(
				"birthday digest for %q to %s: %v",
				company.Name, email, err,
			)
		}
	}

	return s.store.MarkBirthdayDigestSent(ctx, company.ID, today)
}

func companyLocation(company domain.Company) *time.Location {
	if company.TimeZone != "" {
		if location, err := time.LoadLocation(company.TimeZone); err == nil {
			return location
		}
	}

	return time.UTC
}

func birthdayDigestContent(
	companyName string,
	birthdays []UpcomingBirthday,
) (subject, text, htmlBody string) {
	subject = "Дни рождения сегодня"
	if companyName != "" {
		subject += " — " + companyName
	}

	var textBuilder strings.Builder
	var htmlBuilder strings.Builder

	textBuilder.WriteString("Добрый день!\n\nСегодня день рождения:\n")
	htmlBuilder.WriteString("<p>Добрый день!</p><p>Сегодня день рождения:</p><ul>")

	for _, birthday := range birthdays {
		textBuilder.WriteString("- " + birthday.Name + "\n")
		htmlBuilder.WriteString("<li>" + html.EscapeString(birthday.Name) + "</li>")
	}

	htmlBuilder.WriteString("</ul>")

	return subject, textBuilder.String(), htmlBuilder.String()
}
