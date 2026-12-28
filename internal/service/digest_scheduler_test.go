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

	companies          []domain.Company
	settings           domain.CompanySettings
	birthdays          []repository.BirthdayRecord
	recipients         []repository.DigestRecipient
	marked             string
	periods            []domain.VacationPeriod
	vacationRecipients []repository.DigestRecipient
	mattermost         map[string][]repository.MattermostRecipient
	telegram           map[string][]repository.TelegramRecipient
	markedVacation     string
	templates          map[string]domain.NotificationTemplate

	duties      []domain.DutyAssignment
	employees   []domain.VacationEmployee
	departments []domain.Department
	users       map[int]domain.User
	directory   map[int]domain.DirectoryEntry
	dutySent    map[string]bool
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

func (s *digestTestStore) BirthdayDigestRecipients(context.Context, int) ([]repository.DigestRecipient, error) {
	return s.recipients, nil
}

func (s *digestTestStore) MarkBirthdayDigestSent(_ context.Context, _ int, date string) error {
	s.marked = date

	return nil
}

func (s *digestTestStore) VacationPeriods(context.Context, int, int, int) ([]domain.VacationPeriod, error) {
	return s.periods, nil
}

func (s *digestTestStore) VacationDigestRecipients(context.Context, int) ([]repository.DigestRecipient, error) {
	return s.vacationRecipients, nil
}

func (s *digestTestStore) NotificationTemplate(
	_ context.Context,
	companyID int,
	kind string,
) (domain.NotificationTemplate, bool, error) {
	if template, ok := s.templates[kind]; ok {
		template.CompanyID = companyID
		template.Kind = kind

		return template, true, nil
	}

	template, _ := domain.DefaultNotificationTemplate(kind)
	template.CompanyID = companyID

	return template, false, nil
}

func (s *digestTestStore) MattermostDigestRecipients(
	_ context.Context,
	_ int,
	layer string,
) ([]repository.MattermostRecipient, error) {
	return s.mattermost[layer], nil
}

func (s *digestTestStore) TelegramDigestRecipients(
	_ context.Context,
	_ int,
	layer string,
) ([]repository.TelegramRecipient, error) {
	return s.telegram[layer], nil
}

func (s *digestTestStore) MarkVacationDigestSent(_ context.Context, _ int, date string) error {
	s.markedVacation = date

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
		recipients: []repository.DigestRecipient{
			{Email: "one@example.com", FirstName: "Иван", LastName: "Петров"},
			{Email: "two@example.com", FirstName: "Анна", LastName: "Петрова"},
		},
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

func TestDigestSchedulerBirthdayAdvanceOnce(t *testing.T) {
	store, scheduler, sent := digestFixture(t)
	store.settings.BirthdayAdvanceEnabled = true
	store.settings.BirthdayAdvanceDays = 3
	store.settings.BirthdayAdvanceEveryDay = false
	store.birthdays[0].Day = 17

	scheduler.RunOnce(context.Background())

	if len(*sent) != 2 {
		t.Fatalf("advance digest sent %d messages, want 2", len(*sent))
	}
	if !strings.Contains((*sent)[0].Subject, "Скоро дни рождения") {
		t.Errorf("advance subject = %q", (*sent)[0].Subject)
	}
	if !strings.Contains((*sent)[0].Text, "17 декабря — Петров И. (через 3 дн.)") {
		t.Errorf("advance text = %q", (*sent)[0].Text)
	}
	if store.marked != "2026-12-14" {
		t.Errorf("marked = %q", store.marked)
	}

	// Inside the advance window but not on the first day: "once" is silent.
	*sent = nil
	store.marked = ""
	scheduler.now = func() time.Time {
		return time.Date(2026, 12, 15, 9, 5, 0, 0, time.UTC)
	}

	scheduler.RunOnce(context.Background())

	if len(*sent) != 0 {
		t.Fatalf("once mode must not repeat inside the window, sent %d", len(*sent))
	}
	if store.marked != "2026-12-15" {
		t.Errorf("marked on quiet day = %q", store.marked)
	}

	// The birthday itself is always sent.
	store.marked = ""
	scheduler.now = func() time.Time {
		return time.Date(2026, 12, 17, 9, 5, 0, 0, time.UTC)
	}

	scheduler.RunOnce(context.Background())

	if len(*sent) != 2 {
		t.Fatalf("birthday digest sent %d messages, want 2", len(*sent))
	}
	if !strings.Contains((*sent)[0].Subject, "Дни рождения сегодня") {
		t.Errorf("birthday subject = %q", (*sent)[0].Subject)
	}
	if !strings.Contains((*sent)[0].Text, "Петров И.") {
		t.Errorf("birthday text = %q", (*sent)[0].Text)
	}
}

func TestDigestSchedulerBirthdayAdvanceEveryDay(t *testing.T) {
	store, scheduler, sent := digestFixture(t)
	store.settings.BirthdayAdvanceEnabled = true
	store.settings.BirthdayAdvanceDays = 3
	store.settings.BirthdayAdvanceEveryDay = true
	store.birthdays[0].Day = 17

	cases := []struct {
		day  int
		want string
	}{
		{14, "(через 3 дн.)"},
		{15, "(через 2 дн.)"},
		{16, "(через 1 дн.)"},
		{17, "Петров И."},
	}

	for _, tc := range cases {
		*sent = nil
		store.marked = ""
		scheduler.now = func() time.Time {
			return time.Date(2026, 12, tc.day, 9, 5, 0, 0, time.UTC)
		}

		scheduler.RunOnce(context.Background())

		if len(*sent) != 2 {
			t.Fatalf("day %d: sent %d messages, want 2", tc.day, len(*sent))
		}
		if !strings.Contains((*sent)[0].Text, tc.want) {
			t.Errorf("day %d: text = %q, want fragment %q", tc.day, (*sent)[0].Text, tc.want)
		}
	}
}

func vacationReminderFixture(t *testing.T) (*digestTestStore, *DigestScheduler, *[]mailer.Message) {
	t.Helper()

	store, scheduler, sent := digestFixture(t)
	store.birthdays = nil
	store.settings.VacationReminderDays = 3
	store.settings.VacationReminderEveryDay = false
	store.vacationRecipients = []repository.DigestRecipient{
		{Email: "vacation@example.com", FirstName: "Ольга", LastName: "Соколова"},
	}
	store.periods = []domain.VacationPeriod{
		{
			ID:           1,
			LastName:     "Петров",
			FirstName:    "Иван",
			Status:       domain.VacationStatusApproved,
			PlannedStart: "2026-12-17",
			PlannedEnd:   "2026-12-20",
		},
		{
			ID:           2,
			LastName:     "Отменённый",
			FirstName:    "Сотрудник",
			Status:       domain.VacationStatusCancelled,
			PlannedStart: "2026-12-17",
			PlannedEnd:   "2026-12-20",
		},
	}

	return store, scheduler, sent
}

func TestDigestSchedulerVacationReminderOnce(t *testing.T) {
	store, scheduler, sent := vacationReminderFixture(t)

	scheduler.RunOnce(context.Background())

	if len(*sent) != 1 {
		t.Fatalf("vacation digest sent %d messages, want 1", len(*sent))
	}
	message := (*sent)[0]
	if !strings.Contains(message.Subject, "Скоро отпуск") {
		t.Errorf("vacation subject = %q", message.Subject)
	}
	if !strings.Contains(message.Text, "Петров Иван") ||
		!strings.Contains(message.Text, "17 декабря — 20 декабря (через 3 дн.)") {
		t.Errorf("vacation text = %q", message.Text)
	}
	if strings.Contains(message.Text, "Отменённый") {
		t.Errorf("cancelled vacation must not be reminded: %q", message.Text)
	}
	if store.markedVacation != "2026-12-14" {
		t.Errorf("marked vacation = %q", store.markedVacation)
	}

	*sent = nil
	store.markedVacation = ""
	scheduler.now = func() time.Time {
		return time.Date(2026, 12, 15, 9, 5, 0, 0, time.UTC)
	}

	scheduler.RunOnce(context.Background())

	if len(*sent) != 0 {
		t.Fatalf("once reminder must not repeat, sent %d", len(*sent))
	}
	if store.markedVacation != "2026-12-15" {
		t.Errorf("marked quiet vacation day = %q", store.markedVacation)
	}

	store.markedVacation = ""
	scheduler.now = func() time.Time {
		return time.Date(2026, 12, 17, 9, 5, 0, 0, time.UTC)
	}

	scheduler.RunOnce(context.Background())

	if len(*sent) != 0 {
		t.Fatalf("once mode does not remind on the start day, sent %d", len(*sent))
	}
}

func TestDigestSchedulerVacationReminderEveryDay(t *testing.T) {
	store, scheduler, sent := vacationReminderFixture(t)
	store.settings.VacationReminderEveryDay = true

	for _, tc := range []struct {
		day  int
		want bool
	}{
		{14, true},
		{15, true},
		{16, true},
		{17, true},
		{18, false},
	} {
		*sent = nil
		store.markedVacation = ""
		scheduler.now = func() time.Time {
			return time.Date(2026, 12, tc.day, 9, 5, 0, 0, time.UTC)
		}

		scheduler.RunOnce(context.Background())

		if got := len(*sent) == 1; got != tc.want {
			t.Errorf("day %d: sent %d messages, want reminder=%v", tc.day, len(*sent), tc.want)
		}
	}
}

func TestDigestSchedulerVacationReminderDisabledByZero(t *testing.T) {
	store, scheduler, sent := vacationReminderFixture(t)
	store.settings.VacationReminderDays = 0

	scheduler.RunOnce(context.Background())

	if len(*sent) != 0 {
		t.Fatalf("zero days must disable vacation reminders, sent %d", len(*sent))
	}
	if store.markedVacation != "" {
		t.Errorf("disabled vacation digest must not be marked: %q", store.markedVacation)
	}
}

func TestDigestSchedulerUsesCustomNotificationTemplates(t *testing.T) {
	t.Run("birthdays", func(t *testing.T) {
		store, scheduler, sent := digestFixture(t)
		store.templates = map[string]domain.NotificationTemplate{
			domain.NotificationTemplateBirthdays: {
				Subject: "Для %NAME%: %TITLE% (%COMPANY%)",
				Body:    "%FULLNAME%, сегодня праздник!\n%LIST%",
			},
		}

		scheduler.RunOnce(context.Background())

		if len(*sent) != 2 {
			t.Fatalf("sent %d messages, want 2", len(*sent))
		}
		if (*sent)[0].Subject != "Для Иван: Дни рождения сегодня (Альфа)" {
			t.Errorf("first subject = %q", (*sent)[0].Subject)
		}
		if !strings.Contains((*sent)[0].Text, "Иван Петров, сегодня праздник!") ||
			!strings.Contains((*sent)[0].Text, "Петров И.") {
			t.Errorf("first text = %q", (*sent)[0].Text)
		}
		if (*sent)[1].Subject != "Для Анна: Дни рождения сегодня (Альфа)" {
			t.Errorf("second subject = %q", (*sent)[1].Subject)
		}
		if !strings.Contains((*sent)[1].Text, "Анна Петрова, сегодня праздник!") {
			t.Errorf("second text = %q", (*sent)[1].Text)
		}
	})

	t.Run("vacations", func(t *testing.T) {
		store, scheduler, sent := vacationReminderFixture(t)
		store.templates = map[string]domain.NotificationTemplate{
			domain.NotificationTemplateVacations: {
				Subject: "Отпуск для %NAME% — %COMPANY%",
				Body:    "%FULLNAME%, %LIST%",
			},
		}

		scheduler.RunOnce(context.Background())

		if len(*sent) != 1 {
			t.Fatalf("sent %d messages, want 1", len(*sent))
		}
		if (*sent)[0].Subject != "Отпуск для Ольга — Альфа" {
			t.Errorf("subject = %q", (*sent)[0].Subject)
		}
		if !strings.Contains((*sent)[0].Text, "Ольга Соколова, Приближается отпуск:") ||
			!strings.Contains((*sent)[0].Text, "17 декабря — 20 декабря (через 3 дн.)") {
			t.Errorf("text = %q", (*sent)[0].Text)
		}
	})

	t.Run("mattermost", func(t *testing.T) {
		store, scheduler, _ := digestFixture(t)
		box, err := NewSecretBox(testSecretKey)
		if err != nil {
			t.Fatal(err)
		}
		tokenEnc, err := box.Encrypt("bot-token")
		if err != nil {
			t.Fatal(err)
		}

		store.settings.SMTPEnabled = false
		store.settings.MattermostURL = "https://mm.example.com"
		store.settings.MattermostTokenEnc = tokenEnc
		store.templates = map[string]domain.NotificationTemplate{
			domain.NotificationTemplateBirthdays: {
				Subject: "Для %NAME% — %COMPANY%",
				Body:    "%FULLNAME%, %LIST%",
			},
		}
		store.mattermost = map[string][]repository.MattermostRecipient{
			"birthdays": {{UserID: 1, Username: "ivan", FirstName: "Иван", LastName: "Петров"}},
		}

		var messages []string
		scheduler.settings = NewSettingsService(store, box)
		scheduler.settings.mattermostSend = func(
			_ context.Context, _ MattermostConfig, username, message string,
		) error {
			if username != "ivan" {
				t.Errorf("mattermost username = %q", username)
			}
			messages = append(messages, message)

			return nil
		}

		scheduler.RunOnce(context.Background())

		if len(messages) != 1 {
			t.Fatalf("mattermost messages = %d, want 1", len(messages))
		}
		if !strings.Contains(messages[0], "Для Иван — Альфа") ||
			!strings.Contains(messages[0], "Иван Петров, Сегодня день рождения:") {
			t.Errorf("mattermost message = %q", messages[0])
		}
	})
}

func TestDigestSchedulerDeliversToTelegram(t *testing.T) {
	store, scheduler, sent := digestFixture(t)
	box, err := NewSecretBox(testSecretKey)
	if err != nil {
		t.Fatal(err)
	}
	tokenEnc, err := box.Encrypt("tg-token")
	if err != nil {
		t.Fatal(err)
	}

	store.settings.SMTPEnabled = false
	store.settings.TelegramProxyURL = "https://proxy.example/itsend.php"
	store.settings.TelegramTokenEnc = tokenEnc
	store.settings.VacationReminderDays = 2
	store.vacationRecipients = nil
	store.periods = []domain.VacationPeriod{
		{
			ID:           1,
			LastName:     "Сидоров",
			FirstName:    "Пётр",
			Status:       domain.VacationStatusApproved,
			PlannedStart: "2026-12-16",
			PlannedEnd:   "2026-12-18",
		},
	}
	store.telegram = map[string][]repository.TelegramRecipient{
		"birthdays": {{UserID: 1, ChatID: "111", FirstName: "Иван", LastName: "Петров"}},
		"vacations": {{UserID: 2, ChatID: "222", FirstName: "Пётр", LastName: "Сидоров"}},
	}

	type delivery struct {
		config TelegramConfig
		chatID string
		text   string
	}
	var deliveries []delivery

	scheduler.settings = NewSettingsService(store, box)
	scheduler.settings.telegramSend = func(
		_ context.Context,
		config TelegramConfig,
		chatID, message string,
	) error {
		deliveries = append(deliveries, delivery{config: config, chatID: chatID, text: message})

		return nil
	}

	scheduler.RunOnce(context.Background())

	if len(*sent) != 0 {
		t.Fatalf("SMTP is disabled, sent %d emails", len(*sent))
	}
	if len(deliveries) != 2 {
		t.Fatalf("telegram deliveries = %d, want 2: %+v", len(deliveries), deliveries)
	}

	byChat := map[string]delivery{}
	for _, item := range deliveries {
		byChat[item.chatID] = item
		if item.config.ProxyURL != "https://proxy.example/itsend.php" || item.config.Token != "tg-token" {
			t.Errorf("telegram config = %+v", item.config)
		}
	}

	birthday, ok := byChat["111"]
	if !ok || !strings.Contains(birthday.text, "Дни рождения сегодня — Альфа") ||
		!strings.Contains(birthday.text, "Добрый день, Иван!") ||
		!strings.Contains(birthday.text, "Петров И.") {
		t.Errorf("birthday telegram message = %+v", birthday)
	}
	vacation, ok := byChat["222"]
	if !ok || !strings.Contains(vacation.text, "Скоро отпуск — Альфа") ||
		!strings.Contains(vacation.text, "Добрый день, Пётр!") ||
		!strings.Contains(vacation.text, "Сидоров Пётр") {
		t.Errorf("vacation telegram message = %+v", vacation)
	}
	if store.marked != "2026-12-14" || store.markedVacation != "2026-12-14" {
		t.Errorf("digest markers = %q / %q", store.marked, store.markedVacation)
	}
}

func TestDigestSchedulerDeliversToMattermost(t *testing.T) {
	store, scheduler, sent := digestFixture(t)
	box, err := NewSecretBox(testSecretKey)
	if err != nil {
		t.Fatal(err)
	}
	tokenEnc, err := box.Encrypt("bot-token")
	if err != nil {
		t.Fatal(err)
	}

	store.settings.SMTPEnabled = false
	store.settings.MattermostURL = "https://mm.example.com"
	store.settings.MattermostTokenEnc = tokenEnc
	store.settings.VacationReminderDays = 2
	store.vacationRecipients = nil
	store.periods = []domain.VacationPeriod{
		{
			ID:           1,
			LastName:     "Сидоров",
			FirstName:    "Пётр",
			Status:       domain.VacationStatusApproved,
			PlannedStart: "2026-12-16",
			PlannedEnd:   "2026-12-18",
		},
	}
	store.mattermost = map[string][]repository.MattermostRecipient{
		"birthdays": {{UserID: 1, Username: "ivan", FirstName: "Иван", LastName: "Петров"}},
		"vacations": {{UserID: 2, Username: "petr", FirstName: "Пётр", LastName: "Сидоров"}},
	}

	type delivery struct {
		config   MattermostConfig
		username string
		message  string
	}
	var deliveries []delivery

	scheduler.settings = NewSettingsService(store, box)
	scheduler.settings.mattermostSend = func(
		_ context.Context,
		config MattermostConfig,
		username, message string,
	) error {
		deliveries = append(deliveries, delivery{config: config, username: username, message: message})

		return nil
	}

	scheduler.RunOnce(context.Background())

	if len(*sent) != 0 {
		t.Fatalf("SMTP is disabled, sent %d emails", len(*sent))
	}
	if len(deliveries) != 2 {
		t.Fatalf("mattermost deliveries = %d, want 2: %+v", len(deliveries), deliveries)
	}

	byUser := map[string]delivery{}
	for _, item := range deliveries {
		byUser[item.username] = item
		if item.config.BaseURL != "https://mm.example.com" || item.config.Token != "bot-token" {
			t.Errorf("mattermost config = %+v", item.config)
		}
	}

	birthday, ok := byUser["ivan"]
	if !ok || !strings.Contains(birthday.message, "Дни рождения сегодня") ||
		!strings.Contains(birthday.message, "Добрый день, Иван!") ||
		!strings.Contains(birthday.message, "Петров И.") {
		t.Errorf("birthday mattermost message = %+v", birthday)
	}
	vacation, ok := byUser["petr"]
	if !ok || !strings.Contains(vacation.message, "Скоро отпуск") ||
		!strings.Contains(vacation.message, "Добрый день, Пётр!") ||
		!strings.Contains(vacation.message, "Сидоров Пётр") {
		t.Errorf("vacation mattermost message = %+v", vacation)
	}
	if store.marked != "2026-12-14" || store.markedVacation != "2026-12-14" {
		t.Errorf("digest markers = %q / %q", store.marked, store.markedVacation)
	}
}
