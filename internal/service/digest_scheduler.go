package service

import (
	"context"
	"fmt"
	"html"
	"log"
	"sort"
	"strings"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/mailer"
	"corporate-workspace/internal/repository"
)

// DigestScheduler sends the daily birthday and vacation notifications of every
// company. The time, notification rules and the weekend rule are configured in
// the organization settings; each company uses its own time zone.
type DigestScheduler struct {
	store    repository.Store
	settings *SettingsService
	hosts    *HostService
	logger   *log.Logger
	now      func() time.Time
	interval time.Duration
	cancel   context.CancelFunc
	done     chan struct{}
}

// SetHosts lets the scheduler build absolute links in onboarding reminders.
func (s *DigestScheduler) SetHosts(hosts *HostService) {
	s.hosts = hosts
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

	if settings.SMTPEnabled {
		if err := s.sendOnboardingReminders(ctx, company, now.In(companyLocation(company))); err != nil {
			s.logger.Printf("onboarding reminder scheduler for %q: %v", company.Name, err)
		}
	}

	if !settings.SMTPEnabled && !settings.MattermostDeliveryConfigured() &&
		!settings.TelegramDeliveryConfigured() {
		return nil
	}

	local := now.In(companyLocation(company))
	today := local.Format("2006-01-02")

	if settings.DutiesEnabled {
		if err := s.sendDutyNotifications(ctx, company, settings, local); err != nil {
			s.logger.Printf("duty notification scheduler for %q: %v", company.Name, err)
		}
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

	if settings.LastBirthdayDigestDate != today {
		if err := s.sendBirthdayDigest(ctx, company, settings, local, today); err != nil {
			return err
		}
	}

	if settings.VacationReminderDays > 0 && settings.LastVacationDigestDate != today {
		if err := s.sendVacationDigest(ctx, company, settings, local, today); err != nil {
			return err
		}
	}

	return nil
}

func (s *DigestScheduler) sendBirthdayDigest(
	ctx context.Context,
	company domain.Company,
	settings domain.CompanySettings,
	local time.Time,
	today string,
) error {
	records, err := s.store.Birthdays(ctx, company.ID)
	if err != nil {
		return err
	}

	horizon := 0
	if settings.BirthdayAdvanceEnabled && settings.BirthdayAdvanceDays > 0 {
		horizon = settings.BirthdayAdvanceDays
	}

	all := UpcomingBirthdays(records, local, horizon)
	birthdays := make([]UpcomingBirthday, 0, len(all))
	for _, birthday := range all {
		if settings.BirthdayAdvanceEnabled && horizon > 0 && !settings.BirthdayAdvanceEveryDay {
			// "Once" mode sends the advance notification on the first day of
			// the window, and the regular digest on the birthday itself.
			if birthday.InDays != 0 && birthday.InDays != horizon {
				continue
			}
		}

		birthdays = append(birthdays, birthday)
	}

	if len(birthdays) == 0 {
		return s.store.MarkBirthdayDigestSent(ctx, company.ID, today)
	}

	template, err := s.settings.NotificationTemplate(
		ctx, company.ID, domain.NotificationTemplateBirthdays,
	)
	if err != nil {
		return err
	}

	title, listText, listHTML := birthdayDigestList(birthdays)
	extraText := map[string]string{"TITLE": title, "LIST": listText}
	extraHTML := map[string]string{"LIST": listHTML}

	if settings.SMTPEnabled {
		recipients, err := s.store.BirthdayDigestRecipients(ctx, company.ID)
		if err != nil {
			return err
		}

		for _, recipient := range recipients {
			subject, text, htmlBody := renderNotificationTemplate(
				template, company.Name, digestPerson(recipient), extraText, extraHTML,
			)
			message := mailer.Message{
				To:      recipient.Email,
				Subject: subject,
				Text:    text,
				HTML:    htmlBody,
			}

			if err := s.settings.Send(ctx, company.ID, message); err != nil {
				s.logger.Printf(
					"birthday digest for %q to %s: %v",
					company.Name, recipient.Email, err,
				)
			}
		}
	}

	if settings.MattermostDeliveryConfigured() {
		s.sendMattermostDigest(ctx, company, "birthdays", template, extraText, extraHTML)
	}

	if settings.TelegramDeliveryConfigured() {
		s.sendTelegramDigest(ctx, company, "birthdays", template, extraText, extraHTML)
	}

	return s.store.MarkBirthdayDigestSent(ctx, company.ID, today)
}

func (s *DigestScheduler) sendVacationDigest(
	ctx context.Context,
	company domain.Company,
	settings domain.CompanySettings,
	local time.Time,
	today string,
) error {
	periods, err := s.store.VacationPeriods(ctx, company.ID, 0, 0)
	if err != nil {
		return err
	}

	reminders := upcomingVacationReminders(
		periods,
		local,
		settings.VacationReminderDays,
		settings.VacationReminderEveryDay,
	)
	if len(reminders) == 0 {
		return s.store.MarkVacationDigestSent(ctx, company.ID, today)
	}

	template, err := s.settings.NotificationTemplate(
		ctx, company.ID, domain.NotificationTemplateVacations,
	)
	if err != nil {
		return err
	}

	title, listText, listHTML := vacationDigestList(reminders)
	extraText := map[string]string{"TITLE": title, "LIST": listText}
	extraHTML := map[string]string{"LIST": listHTML}

	if settings.SMTPEnabled {
		recipients, err := s.store.VacationDigestRecipients(ctx, company.ID)
		if err != nil {
			return err
		}

		for _, recipient := range recipients {
			subject, text, htmlBody := renderNotificationTemplate(
				template, company.Name, digestPerson(recipient), extraText, extraHTML,
			)
			message := mailer.Message{
				To:      recipient.Email,
				Subject: subject,
				Text:    text,
				HTML:    htmlBody,
			}

			if err := s.settings.Send(ctx, company.ID, message); err != nil {
				s.logger.Printf(
					"vacation digest for %q to %s: %v",
					company.Name, recipient.Email, err,
				)
			}
		}
	}

	if settings.MattermostDeliveryConfigured() {
		s.sendMattermostDigest(ctx, company, "vacations", template, extraText, extraHTML)
	}

	if settings.TelegramDeliveryConfigured() {
		s.sendTelegramDigest(ctx, company, "vacations", template, extraText, extraHTML)
	}

	return s.store.MarkVacationDigestSent(ctx, company.ID, today)
}

func (s *DigestScheduler) sendMattermostDigest(
	ctx context.Context,
	company domain.Company,
	layer string,
	template domain.NotificationTemplate,
	extraText, extraHTML map[string]string,
) {
	recipients, err := s.store.MattermostDigestRecipients(ctx, company.ID, layer)
	if err != nil {
		s.logger.Printf("mattermost %s digest for %q: load recipients: %v", layer, company.Name, err)
		return
	}

	for _, recipient := range recipients {
		subject, text, _ := renderNotificationTemplate(
			template, company.Name, mattermostPerson(recipient), extraText, extraHTML,
		)
		message := subject
		if body := strings.TrimSpace(text); body != "" {
			message += "\n\n" + body
		}

		if err := s.settings.SendMattermost(ctx, company.ID, recipient.Username, message); err != nil {
			s.logger.Printf(
				"mattermost %s digest for %q to %s: %v",
				layer, company.Name, recipient.Username, err,
			)
		}
	}
}

func (s *DigestScheduler) sendTelegramDigest(
	ctx context.Context,
	company domain.Company,
	layer string,
	template domain.NotificationTemplate,
	extraText, extraHTML map[string]string,
) {
	recipients, err := s.store.TelegramDigestRecipients(ctx, company.ID, layer)
	if err != nil {
		s.logger.Printf("telegram %s digest for %q: load recipients: %v", layer, company.Name, err)
		return
	}

	for _, recipient := range recipients {
		subject, text, _ := renderNotificationTemplate(
			template, company.Name, telegramPerson(recipient), extraText, extraHTML,
		)
		message := subject
		if body := strings.TrimSpace(text); body != "" {
			message += "\n\n" + body
		}

		if err := s.settings.SendTelegram(ctx, company.ID, recipient.ChatID, message); err != nil {
			s.logger.Printf(
				"telegram %s digest for %q to %s: %v",
				layer, company.Name, recipient.ChatID, err,
			)
		}
	}
}

// UpcomingVacation is a vacation that matches the organization reminder rule.
type UpcomingVacation struct {
	Period    domain.VacationPeriod
	DaysUntil int
}

func upcomingVacationReminders(
	periods []domain.VacationPeriod,
	local time.Time,
	daysBefore int,
	everyDay bool,
) []UpcomingVacation {
	if daysBefore <= 0 {
		return nil
	}

	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
	var reminders []UpcomingVacation

	for _, period := range periods {
		if !period.Published() {
			continue
		}

		start, err := time.Parse(domain.CalendarDateLayout, period.ScheduledStart())
		if err != nil {
			continue
		}

		end, err := time.Parse(domain.CalendarDateLayout, period.ScheduledEnd())
		if err != nil || end.Before(start) {
			continue
		}

		daysUntil := int(start.Sub(today).Hours() / 24)
		if daysUntil < 0 {
			continue
		}

		if everyDay {
			if daysUntil > daysBefore {
				continue
			}
		} else if daysUntil != daysBefore {
			continue
		}

		reminders = append(reminders, UpcomingVacation{
			Period:    period,
			DaysUntil: daysUntil,
		})
	}

	sort.Slice(reminders, func(i, j int) bool {
		if reminders[i].DaysUntil != reminders[j].DaysUntil {
			return reminders[i].DaysUntil < reminders[j].DaysUntil
		}

		return reminders[i].Period.FullName() < reminders[j].Period.FullName()
	})

	return reminders
}

func companyLocation(company domain.Company) *time.Location {
	if company.TimeZone != "" {
		if location, err := time.LoadLocation(company.TimeZone); err == nil {
			return location
		}
	}

	return time.UTC
}

var digestMonthsGenitive = [...]string{
	"", "января", "февраля", "марта", "апреля", "мая", "июня",
	"июля", "августа", "сентября", "октября", "ноября", "декабря",
}

func digestDateLabel(month, day int) string {
	if month < 1 || month > 12 {
		return fmt.Sprintf("%02d.%02d", day, month)
	}

	return fmt.Sprintf("%d %s", day, digestMonthsGenitive[month])
}

func digestDaysLabel(days int) string {
	return fmt.Sprintf("через %d дн.", days)
}

func birthdayDigestList(birthdays []UpcomingBirthday) (title, listText, listHTML string) {
	hasUpcoming := false
	for _, birthday := range birthdays {
		if birthday.InDays > 0 {
			hasUpcoming = true
			break
		}
	}

	var textBuilder strings.Builder
	var htmlBuilder strings.Builder

	if !hasUpcoming {
		title = "Дни рождения сегодня"
		textBuilder.WriteString("Сегодня день рождения:\n")
		htmlBuilder.WriteString("<p>Сегодня день рождения:</p><ul>")

		for _, birthday := range birthdays {
			textBuilder.WriteString("- " + birthday.Name + "\n")
			htmlBuilder.WriteString("<li>" + html.EscapeString(birthday.Name) + "</li>")
		}

		htmlBuilder.WriteString("</ul>")

		return title, textBuilder.String(), htmlBuilder.String()
	}

	title = "Скоро дни рождения"

	var today, upcoming []UpcomingBirthday
	for _, birthday := range birthdays {
		if birthday.InDays == 0 {
			today = append(today, birthday)
		} else {
			upcoming = append(upcoming, birthday)
		}
	}

	if len(today) > 0 {
		textBuilder.WriteString("Сегодня день рождения:\n")
		htmlBuilder.WriteString("<p>Сегодня день рождения:</p><ul>")

		for _, birthday := range today {
			textBuilder.WriteString("- " + birthday.Name + "\n")
			htmlBuilder.WriteString("<li>" + html.EscapeString(birthday.Name) + "</li>")
		}

		htmlBuilder.WriteString("</ul>")
	}

	if len(upcoming) > 0 {
		textBuilder.WriteString("Скоро день рождения:\n")
		htmlBuilder.WriteString("<p>Скоро день рождения:</p><ul>")

		for _, birthday := range upcoming {
			label := digestDateLabel(int(birthday.Month), birthday.Day)
			textBuilder.WriteString(fmt.Sprintf(
				"- %s — %s (%s)\n", label, birthday.Name, digestDaysLabel(birthday.InDays),
			))
			htmlBuilder.WriteString(fmt.Sprintf(
				"<li>%s — %s (%s)</li>",
				html.EscapeString(label),
				html.EscapeString(birthday.Name),
				html.EscapeString(digestDaysLabel(birthday.InDays)),
			))
		}

		htmlBuilder.WriteString("</ul>")
	}

	return title, textBuilder.String(), htmlBuilder.String()
}

func vacationDigestList(reminders []UpcomingVacation) (title, listText, listHTML string) {
	title = "Скоро отпуск"

	var textBuilder strings.Builder
	var htmlBuilder strings.Builder

	textBuilder.WriteString("Приближается отпуск:\n")
	htmlBuilder.WriteString("<p>Приближается отпуск:</p><ul>")

	for _, reminder := range reminders {
		start, _ := time.Parse(domain.CalendarDateLayout, reminder.Period.ScheduledStart())
		end, _ := time.Parse(domain.CalendarDateLayout, reminder.Period.ScheduledEnd())
		rangeLabel := digestDateLabel(int(start.Month()), start.Day())
		if !start.Equal(end) {
			rangeLabel += " — " + digestDateLabel(int(end.Month()), end.Day())
		}

		line := fmt.Sprintf(
			"%s: %s (%s)",
			reminder.Period.FullName(),
			rangeLabel,
			digestDaysLabel(reminder.DaysUntil),
		)
		textBuilder.WriteString("- " + line + "\n")
		htmlBuilder.WriteString("<li>" + html.EscapeString(line) + "</li>")
	}

	htmlBuilder.WriteString("</ul>")

	return title, textBuilder.String(), htmlBuilder.String()
}
