package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/mailer"
)

func TestNotificationTemplatesDefaultsAndCustomization(t *testing.T) {
	ctx := context.Background()
	_, svc := newSettingsFixture(t)

	for _, kind := range []string{
		domain.NotificationTemplateBirthdays,
		domain.NotificationTemplateVacations,
		domain.NotificationTemplateInvitation,
		domain.NotificationTemplateBooking,
		domain.NotificationTemplateEvent,
		domain.NotificationTemplateDutyDayBefore,
		domain.NotificationTemplateDutyHourBefore,
		domain.NotificationTemplateDutyDepartmentDaily,
	} {
		template, err := svc.NotificationTemplate(ctx, 1, kind)
		if err != nil {
			t.Fatalf("NotificationTemplate(%q) = %v", kind, err)
		}
		if template.Kind != kind || template.CompanyID != 1 ||
			template.Subject == "" || template.Body == "" {
			t.Errorf("default template %q = %+v", kind, template)
		}
	}

	if err := svc.UpdateNotificationTemplate(
		ctx, 1, 1,
		domain.NotificationTemplateVacations,
		"  Отпуск у %NAME% — %COMPANY%  ",
		"  %FULLNAME%, скоро отпуск!\n%LIST%  ",
	); err != nil {
		t.Fatalf("UpdateNotificationTemplate() = %v", err)
	}

	saved, err := svc.NotificationTemplate(ctx, 1, domain.NotificationTemplateVacations)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Subject != "Отпуск у %NAME% — %COMPANY%" ||
		saved.Body != "%FULLNAME%, скоро отпуск!\n%LIST%" {
		t.Fatalf("saved vacation template = %+v", saved)
	}

	// Other kinds and other companies keep their defaults.
	otherKind, err := svc.NotificationTemplate(ctx, 1, domain.NotificationTemplateBirthdays)
	if err != nil {
		t.Fatal(err)
	}
	if otherKind.Subject == saved.Subject {
		t.Fatal("vacation template leaked into the birthday template")
	}
	otherCompany, err := svc.NotificationTemplate(ctx, 2, domain.NotificationTemplateVacations)
	if err != nil {
		t.Fatal(err)
	}
	if otherCompany.Subject == saved.Subject {
		t.Fatal("template leaked into another company")
	}

	longSubject := strings.Repeat("Т", 201)
	longBody := strings.Repeat("Т", 10001)

	invalid := map[string]struct {
		kind, subject, body string
	}{
		"unknown kind":       {"unknown", "Тема", "Текст"},
		"empty subject":      {domain.NotificationTemplateBooking, "   ", "Текст"},
		"empty body":         {domain.NotificationTemplateBooking, "Тема", "   "},
		"subject line break": {domain.NotificationTemplateEvent, "Тема\r\nBcc: x@y", "Текст"},
		"subject too long":   {domain.NotificationTemplateEvent, longSubject, "Текст"},
		"body too long":      {domain.NotificationTemplateEvent, "Тема", longBody},
	}

	for name, tc := range invalid {
		var settingsErr *SettingsError
		err := svc.UpdateNotificationTemplate(ctx, 1, 1, tc.kind, tc.subject, tc.body)
		if !errors.As(err, &settingsErr) {
			t.Errorf("%s: error = %v, want *SettingsError", name, err)
		}
	}
}

func TestNotificationPersonNamesAndVariableSubstitution(t *testing.T) {
	name, fullName := notificationPersonNames("  Николай ", "Смирнов", "", "")
	if name != "Николай" || fullName != "Николай Смирнов" {
		t.Fatalf("names = %q / %q", name, fullName)
	}

	name, fullName = notificationPersonNames("", "", "", "Николай Смирнов")
	if name != "Николай" || fullName != "Николай Смирнов" {
		t.Fatalf("fallback names = %q / %q", name, fullName)
	}

	name, fullName = notificationPersonNames("Пётр\r\n", "Иванов", "Сергеевич", "ignored")
	if name != "Пётр" || fullName != "Пётр Сергеевич Иванов" {
		t.Fatalf("middle name handling = %q / %q", name, fullName)
	}

	rendered := substituteNotificationVars(
		"Добрый день, %NAME%! %FULLNAME%, довожу до вашего сведения... %UNKNOWN%",
		map[string]string{"NAME": "Николай", "FULLNAME": "Николай Смирнов"},
	)
	if rendered != "Добрый день, Николай! Николай Смирнов, довожу до вашего сведения... %UNKNOWN%" {
		t.Fatalf("substituted text = %q", rendered)
	}

	subject, text, htmlBody := renderNotificationTemplate(
		domain.NotificationTemplate{
			Subject: "Для %NAME% — %COMPANY%",
			Body:    "%FULLNAME%, новости из «%COMPANY%»!\n%LIST%",
		},
		"Альфа & Ко",
		notificationPerson{FirstName: "Николай", LastName: "Смирнов"},
		map[string]string{"LIST": "Список"},
		map[string]string{"LIST": "<ul><li>Пункт</li></ul>"},
	)
	if subject != "Для Николай — Альфа & Ко" || text != "Николай Смирнов, новости из «Альфа & Ко»!\nСписок" {
		t.Fatalf("rendered = %q / %q", subject, text)
	}
	if !strings.Contains(htmlBody, "Альфа &amp; Ко") ||
		!strings.Contains(htmlBody, "Николай Смирнов, новости из «Альфа &amp; Ко»!") ||
		!strings.Contains(htmlBody, "<ul><li>Пункт</li></ul>") {
		t.Fatalf("html = %q", htmlBody)
	}
}

func TestBuildInvitationMessageUsesCustomTemplate(t *testing.T) {
	message := buildInvitationMessage(
		domain.NotificationTemplate{
			Subject: "Привет, %NAME%! Приглашение в %COMPANY%",
			Body:    "%FULLNAME%, добро пожаловать в «%COMPANY%».\nСсылка: %LINK%\nДействует до %EXPIRES%.",
		},
		Invitation{
			Email:       "nick@alpha.example",
			FirstName:   "Николай",
			LastName:    "Смирнов",
			CompanyName: "Альфа & Ко",
			Link:        "https://workspace.example/invite/abc",
			TimeZone:    "Asia/Vladivostok",
			ExpiresAt:   time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC),
		},
	)

	if message.To != "nick@alpha.example" ||
		message.Subject != "Привет, Николай! Приглашение в Альфа & Ко" {
		t.Fatalf("envelope: %+v", message)
	}
	if !strings.Contains(message.Text, "Николай Смирнов, добро пожаловать в «Альфа & Ко».") ||
		!strings.Contains(message.Text, "https://workspace.example/invite/abc") ||
		!strings.Contains(message.Text, "06.12.2026 10:00") ||
		strings.Contains(message.Text, "%NAME%") || strings.Contains(message.Text, "%FULLNAME%") {
		t.Fatalf("text = %q", message.Text)
	}
	if !strings.Contains(message.HTML, "Альфа &amp; Ко") ||
		!strings.Contains(message.HTML, `href="https://workspace.example/invite/abc"`) {
		t.Fatalf("html = %q", message.HTML)
	}
}

func TestCalendarEventAndBookingTemplateVariables(t *testing.T) {
	event := domain.CalendarEvent{
		ID:          5,
		Title:       "Встреча",
		Description: "Обсудить проект",
		DateStart:   "2026-12-20",
		DateEnd:     "2026-12-20",
		StartTime:   "10:00",
		EndTime:     "11:30",
	}

	textVars, htmlVars := CalendarEventTemplateVariables("https://workspace.example/", event)
	wantEventText := "Встреча — 20 декабря 2026, 10:00-11:30\nОбсудить проект"
	wantEventURL := "https://workspace.example/calendar?view=week&date=2026-12-20#event-5"
	if textVars["EVENT"] != wantEventText || textVars["EVENT_URL"] != wantEventURL {
		t.Fatalf("event vars = %+v", textVars)
	}

	template, _ := domain.DefaultNotificationTemplate(domain.NotificationTemplateEvent)
	subject, text, htmlBody := renderNotificationTemplate(
		template,
		"Альфа",
		notificationPerson{FirstName: "Николай", LastName: "Смирнов"},
		textVars,
		htmlVars,
	)
	if subject != "Напоминание о событии — Альфа" {
		t.Errorf("event subject = %q", subject)
	}
	if !strings.Contains(text, "Добрый день, Николай!") ||
		!strings.Contains(text, wantEventText) ||
		!strings.Contains(text, "Открыть в календаре: "+wantEventURL) ||
		strings.Contains(text, "%EVENT%") || strings.Contains(text, "%EVENT_URL%") {
		t.Errorf("event text = %q", text)
	}
	for _, fragment := range []string{
		"Встреча — 20 декабря 2026, 10:00-11:30<br>Обсудить проект",
		`href="https://workspace.example/calendar?view=week&amp;date=2026-12-20#event-5"`,
		`>https://workspace.example/calendar?view=week&amp;date=2026-12-20#event-5</a>`,
	} {
		if !strings.Contains(htmlBody, fragment) {
			t.Errorf("event html does not contain %q: %q", fragment, htmlBody)
		}
	}

	allDay := domain.CalendarEvent{
		Title:     "Конференция",
		DateStart: "2026-12-20",
		DateEnd:   "2026-12-22",
		AllDay:    true,
	}
	if got := CalendarEventTemplateText(allDay); got != "Конференция — 20 декабря 2026 — 22 декабря 2026, весь день" {
		t.Errorf("all-day event text = %q", got)
	}
	if got := CalendarEventTemplateURL("", allDay); got != "/calendar?view=week&date=2026-12-20" {
		t.Errorf("all-day event URL = %q", got)
	}

	booking := domain.CalendarBooking{
		ID:        7,
		Resource:  domain.BookingResourceCar,
		Date:      "2026-12-20",
		StartTime: "10:00",
		EndTime:   "11:30",
		Goal:      "Офис",
	}
	textVars, htmlVars = BookingTemplateVariables("https://workspace.example", booking)
	wantBookingText := "Корпоративное авто — 20 декабря 2026, 10:00-11:30\nМаршрут: Офис"
	wantBookingURL := "https://workspace.example/calendar?view=week&date=2026-12-20#booking-7"
	if textVars["EVENT"] != wantBookingText || textVars["EVENT_URL"] != wantBookingURL {
		t.Fatalf("booking vars = %+v", textVars)
	}

	bookingTemplate, _ := domain.DefaultNotificationTemplate(domain.NotificationTemplateBooking)
	subject, text, htmlBody = renderNotificationTemplate(
		bookingTemplate,
		"Альфа",
		notificationPerson{FirstName: "Николай", LastName: "Смирнов"},
		textVars,
		htmlVars,
	)
	if subject != "Уведомление о бронировании — Альфа" {
		t.Errorf("booking subject = %q", subject)
	}
	if !strings.Contains(text, "Добрый день, Николай!") ||
		!strings.Contains(text, wantBookingText) ||
		!strings.Contains(text, "Открыть в календаре: "+wantBookingURL) ||
		strings.Contains(text, "%EVENT%") || strings.Contains(text, "%EVENT_URL%") {
		t.Errorf("booking text = %q", text)
	}
	if !strings.Contains(htmlBody, `href="https://workspace.example/calendar?view=week&amp;date=2026-12-20#booking-7"`) ||
		!strings.Contains(htmlBody, "Маршрут: Офис") {
		t.Errorf("booking html = %q", htmlBody)
	}

	room := domain.CalendarBooking{
		ID:        8,
		Resource:  domain.BookingResourceMeetingRoom,
		Date:      "2026-12-20",
		StartTime: "12:00",
		EndTime:   "13:00",
		Goal:      "Совещание",
	}
	if got := BookingTemplateText(room); got != "Переговорная комната — 20 декабря 2026, 12:00-13:00\nЦель: Совещание" {
		t.Errorf("room booking text = %q", got)
	}
}

func TestSMTPInvitationSenderUsesSavedTemplate(t *testing.T) {
	ctx := context.Background()
	store, svc := newSettingsFixture(t)

	if err := svc.Update(ctx, 1, "root", validSettingsInput()); err != nil {
		t.Fatalf("Update() = %v", err)
	}
	if err := svc.UpdateNotificationTemplate(
		ctx, 1, 1,
		domain.NotificationTemplateInvitation,
		"Привет, %NAME%!",
		"%FULLNAME%, ждём вас в «%COMPANY%»: %LINK%",
	); err != nil {
		t.Fatalf("UpdateNotificationTemplate() = %v", err)
	}

	var got mailer.Message
	svc.send = func(_ context.Context, _ mailer.Config, message mailer.Message) error {
		got = message
		return nil
	}

	sender := NewSMTPInvitationSender(svc)
	err := sender.Send(ctx, Invitation{
		CompanyID:   1,
		Email:       "nick@alpha.example",
		FirstName:   "Николай",
		LastName:    "Смирнов",
		CompanyName: "Альфа",
		Link:        "https://workspace.example/invite/xyz",
		TimeZone:    "UTC",
		ExpiresAt:   time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("Send() = %v", err)
	}
	if got.Subject != "Привет, Николай!" ||
		!strings.Contains(got.Text, "Николай Смирнов, ждём вас в «Альфа»: https://workspace.example/invite/xyz") {
		t.Fatalf("sent invitation = %+v", got)
	}

	if err := svc.Update(ctx, 2, "root", validSettingsInput()); err != nil {
		t.Fatalf("Update(company 2) = %v", err)
	}
	if err := svc.UpdateNotificationTemplate(
		ctx, 1, 2, domain.NotificationTemplateInvitation, "Другой шаблон", "Другой текст",
	); err != nil {
		t.Fatalf("UpdateNotificationTemplate(company 2) = %v", err)
	}
	if err := sender.Send(ctx, Invitation{
		CompanyID:   2,
		Email:       "other@beta.example",
		CompanyName: "Бета",
		Link:        "https://workspace.example/invite/2",
		TimeZone:    "UTC",
		ExpiresAt:   time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatalf("Send(company 2) = %v", err)
	}
	if got.Subject != "Другой шаблон" || !strings.Contains(got.Text, "Другой текст") {
		t.Fatalf("company 2 invitation = %+v", got)
	}
	if len(store.templates) != 2 {
		t.Fatalf("stored templates = %+v", store.templates)
	}
}
