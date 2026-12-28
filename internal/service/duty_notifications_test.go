package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/mailer"
)

func (s *digestTestStore) DutyAssignmentsManagement(context.Context, int) ([]domain.DutyAssignment, error) {
	return s.duties, nil
}

func (s *digestTestStore) VacationEmployees(context.Context, int) ([]domain.VacationEmployee, error) {
	return s.employees, nil
}

func (s *digestTestStore) Departments(context.Context, int) ([]domain.Department, error) {
	return s.departments, nil
}

func (s *digestTestStore) UserByID(_ context.Context, userID int) (domain.User, error) {
	user, ok := s.users[userID]
	if !ok {
		return domain.User{}, errors.New("user not found")
	}

	return user, nil
}

func (s *digestTestStore) EmployeeByUser(
	_ context.Context,
	_ int,
	userID int,
) (domain.DirectoryEntry, error) {
	if entry, ok := s.directory[userID]; ok {
		return entry, nil
	}

	return domain.DirectoryEntry{}, nil
}

func (s *digestTestStore) DutyNotificationSent(
	_ context.Context,
	companyID, userID int,
	kind, reference string,
) (bool, error) {
	return s.dutySent[fmt.Sprintf("%d|%d|%s|%s", companyID, userID, kind, reference)], nil
}

func (s *digestTestStore) MarkDutyNotificationSent(
	_ context.Context,
	companyID, userID int,
	kind, reference string,
) error {
	if s.dutySent == nil {
		s.dutySent = make(map[string]bool)
	}
	s.dutySent[fmt.Sprintf("%d|%d|%s|%s", companyID, userID, kind, reference)] = true

	return nil
}

func dutyNotificationUser(id int, firstName string) domain.User {
	return domain.User{
		ID:                    id,
		Email:                 fmt.Sprintf("user%d@example.com", id),
		FirstName:             firstName,
		CalendarDigestEmail:   true,
		SidebarWidgetsEnabled: true,
	}
}

func dutyNotificationDepartment(id, parentID, headEmployeeID int, name string) domain.Department {
	return domain.Department{
		ID:             id,
		ParentID:       parentID,
		Name:           name,
		HeadEmployeeID: headEmployeeID,
	}
}

func dutyNotificationEmployee(employeeID, userID, departmentID int, name string) domain.VacationEmployee {
	return domain.VacationEmployee{
		EmployeeID:     employeeID,
		UserID:         userID,
		DepartmentID:   departmentID,
		DepartmentName: name,
	}
}

func dutyNotificationFixture(t *testing.T) (*digestTestStore, *DigestScheduler, *[]mailer.Message) {
	t.Helper()

	store, scheduler, sent := digestFixture(t)
	store.birthdays = nil
	store.recipients = nil
	store.settings.DutiesEnabled = true
	store.settings.DailyDigestTime = "09:00"
	store.settings.BirthdayDigestWeekends = false
	store.users = map[int]domain.User{}
	store.directory = map[int]domain.DirectoryEntry{}
	store.dutySent = map[string]bool{}

	return store, scheduler, sent
}

func TestDutyNotificationsDisabledByDefault(t *testing.T) {
	store, scheduler, sent := dutyNotificationFixture(t)
	store.employees = []domain.VacationEmployee{
		dutyNotificationEmployee(2, 2, 1, "ИТ-служба"),
	}
	store.users[2] = dutyNotificationUser(2, "Иван")
	store.departments = []domain.Department{
		dutyNotificationDepartment(1, 0, 2, "ИТ-служба"),
	}
	store.duties = []domain.DutyAssignment{{
		ID: 1, EmployeeID: 2, EmployeeName: "Петров Иван", DepartmentID: 1,
		DepartmentName: "ИТ-служба", DateStart: "2026-12-15", DateEnd: "2026-12-15",
		DutyShiftStart: "07:00",
	}}

	scheduler.now = func() time.Time {
		return time.Date(2026, 12, 14, 7, 5, 0, 0, time.UTC)
	}
	scheduler.RunOnce(context.Background())

	if len(*sent) != 0 {
		t.Fatalf("notifications must be off by default, sent %d", len(*sent))
	}
}

func TestDutyNotificationOwnRemindersAndSingleMessage(t *testing.T) {
	store, scheduler, sent := dutyNotificationFixture(t)
	store.employees = []domain.VacationEmployee{
		dutyNotificationEmployee(2, 2, 1, "ИТ-служба"),
	}
	user := dutyNotificationUser(2, "Иван")
	user.DutyNotifyDayBefore = true
	user.DutyNotifyHourBefore = true
	store.users[2] = user
	store.departments = []domain.Department{
		dutyNotificationDepartment(1, 0, 0, "ИТ-служба"),
	}
	store.duties = []domain.DutyAssignment{
		{
			ID: 11, EmployeeID: 2, EmployeeName: "Петров Иван", DepartmentID: 1,
			DepartmentName: "ИТ-служба", DateStart: "2026-12-15", DateEnd: "2026-12-17",
			DutyShiftStart: "07:00", Note: "Офис",
		},
		{
			ID: 12, EmployeeID: 2, EmployeeName: "Петров Иван", DepartmentID: 1,
			DepartmentName: "ИТ-служба", DateStart: "2026-12-15", DateEnd: "2026-12-15",
			DutyShiftStart: "07:00",
		},
	}

	// 24 hours before the start: one combined message for both assignments.
	scheduler.now = func() time.Time {
		return time.Date(2026, 12, 14, 7, 5, 0, 0, time.UTC)
	}
	scheduler.RunOnce(context.Background())

	if len(*sent) != 1 {
		t.Fatalf("day-before messages = %d, want 1", len(*sent))
	}
	message := (*sent)[0]
	if message.To != "user2@example.com" || !strings.Contains(message.Subject, "Дежурство завтра") {
		t.Fatalf("day-before message = %+v", message)
	}
	if !strings.Contains(message.Text, "Дежурство") || !strings.Contains(message.Text, "ИТ-служба") ||
		!strings.Contains(message.Text, "круглосуточно, с 07:00") ||
		!strings.Contains(message.Text, "Офис") {
		t.Fatalf("day-before text = %q", message.Text)
	}
	if !store.dutySent["1|2|day_before|11"] || !store.dutySent["1|2|day_before|12"] {
		t.Fatalf("day-before markers = %v", store.dutySent)
	}

	// Repeating the same run must not send duplicates.
	*sent = nil
	scheduler.RunOnce(context.Background())
	if len(*sent) != 0 {
		t.Fatalf("repeated day-before sent %d messages", len(*sent))
	}

	// One hour before the start: one combined hourly message.
	scheduler.now = func() time.Time {
		return time.Date(2026, 12, 15, 6, 5, 0, 0, time.UTC)
	}
	scheduler.RunOnce(context.Background())

	if len(*sent) != 1 || !strings.Contains((*sent)[0].Subject, "Дежурство через час") {
		t.Fatalf("hour-before messages = %d, %+v", len(*sent), *sent)
	}
	if !store.dutySent["1|2|hour_before|11"] || !store.dutySent["1|2|hour_before|12"] {
		t.Fatalf("hour-before markers = %v", store.dutySent)
	}

	// After the duty starts, no more own reminders are sent.
	*sent = nil
	scheduler.now = func() time.Time {
		return time.Date(2026, 12, 15, 7, 0, 0, 0, time.UTC)
	}
	scheduler.RunOnce(context.Background())
	for _, message := range *sent {
		if strings.Contains(message.Subject, "Дежурство") && message.To == "user2@example.com" {
			t.Fatalf("reminder sent after duty start: %+v", message)
		}
	}
}

func TestDutyDepartmentDailyDigestGroupsAndHierarchy(t *testing.T) {
	store, scheduler, sent := dutyNotificationFixture(t)

	// Departments: root 4 -> child 1 -> child 10; separate root 5 -> child 2.
	store.departments = []domain.Department{
		dutyNotificationDepartment(4, 0, 1, "Дирекция"),
		dutyNotificationDepartment(1, 4, 4, "ИТ-служба"),
		dutyNotificationDepartment(10, 1, 0, "Сектор"),
		dutyNotificationDepartment(5, 0, 0, "Коммерческий блок"),
		dutyNotificationDepartment(2, 5, 0, "Отдел продаж"),
	}
	store.employees = []domain.VacationEmployee{
		dutyNotificationEmployee(1, 1, 4, "Дирекция"),     // head of root 4
		dutyNotificationEmployee(2, 2, 1, "ИТ-служба"),    // participant in 1, on duty tomorrow
		dutyNotificationEmployee(3, 3, 1, "ИТ-служба"),    // participant in 1, past duty only
		dutyNotificationEmployee(4, 4, 1, "ИТ-служба"),    // head of department 1
		dutyNotificationEmployee(5, 5, 2, "Отдел продаж"), // participant in 2, on duty tomorrow
		dutyNotificationEmployee(6, 6, 10, "Сектор"),      // participant in child 10, on duty tomorrow
	}
	for id := 1; id <= 6; id++ {
		user := dutyNotificationUser(id, fmt.Sprintf("User%d", id))
		user.DutyNotifyDepartmentDaily = true
		store.users[id] = user
	}

	store.duties = []domain.DutyAssignment{
		{
			ID: 21, EmployeeID: 2, EmployeeName: "Петров Иван", DepartmentID: 1,
			DepartmentName: "ИТ-служба", DateStart: "2026-12-16", DateEnd: "2026-12-16",
			DutyShiftStart: "09:00", DutyShiftEnd: "18:00",
		},
		{
			ID: 22, EmployeeID: 3, EmployeeName: "Соколова Мария", DepartmentID: 1,
			DepartmentName: "ИТ-служба", DateStart: "2026-12-16", DateEnd: "2026-12-16",
			DutyShiftStart: "07:00",
		},
		{
			ID: 23, EmployeeID: 6, EmployeeName: "Ким Сергей", DepartmentID: 10,
			DepartmentName: "Сектор", DateStart: "2026-12-16", DateEnd: "2026-12-16",
			DutyShiftStart: "09:00", DutyShiftEnd: "18:00",
		},
		{
			ID: 24, EmployeeID: 5, EmployeeName: "Ким Светлана", DepartmentID: 2,
			DepartmentName: "Отдел продаж", DateStart: "2026-12-16", DateEnd: "2026-12-16",
			DutyShiftStart: "09:00", DutyShiftEnd: "18:00",
		},
		{
			ID: 25, EmployeeID: 3, EmployeeName: "Соколова Мария", DepartmentID: 1,
			DepartmentName: "ИТ-служба", DateStart: "2026-12-01", DateEnd: "2026-12-01",
			DutyShiftStart: "09:00", DutyShiftEnd: "18:00",
		},
	}

	scheduler.now = func() time.Time {
		return time.Date(2026, 12, 15, 9, 5, 0, 0, time.UTC)
	}
	scheduler.RunOnce(context.Background())

	// One message per recipient: participants of department 1, heads of
	// department 1/root, participant of child department 10 and participant of
	// department 2.
	if len(*sent) != 6 {
		t.Fatalf("department daily messages = %d, want 6: %+v", len(*sent), *sent)
	}
	byEmail := map[string]mailer.Message{}
	for _, message := range *sent {
		if _, exists := byEmail[message.To]; exists {
			t.Fatalf("recipient %s received more than one message", message.To)
		}
		byEmail[message.To] = message
	}

	for _, email := range []string{
		"user1@example.com", "user2@example.com", "user3@example.com",
		"user4@example.com", "user5@example.com", "user6@example.com",
	} {
		message, ok := byEmail[email]
		if !ok {
			t.Fatalf("expected recipient %s missing", email)
		}
		if !strings.Contains(message.Subject, "Дежурства на 16 декабря 2026") {
			t.Errorf("%s subject = %q", email, message.Subject)
		}
	}

	// Heads of department 1 and its parent receive duties of department 1 and
	// its child department 10 in a single message.
	for _, email := range []string{"user1@example.com", "user4@example.com"} {
		message := byEmail[email]
		if !strings.Contains(message.Text, "ИТ-служба") ||
			!strings.Contains(message.Text, "Сектор") {
			t.Errorf("%s digest must include child department duties: %q", email, message.Text)
		}
	}
	for _, email := range []string{"user2@example.com", "user3@example.com"} {
		message := byEmail[email]
		if !strings.Contains(message.Text, "ИТ-служба") ||
			strings.Contains(message.Text, "Сектор") {
			t.Errorf("%s department 1 participant digest = %q", email, message.Text)
		}
	}
	if message := byEmail["user6@example.com"]; strings.Contains(message.Text, "ИТ-служба") ||
		!strings.Contains(message.Text, "Сектор") {
		t.Errorf("department 10 participant digest = %q", message.Text)
	}
	if message := byEmail["user5@example.com"]; strings.Contains(message.Text, "ИТ-служба") ||
		strings.Contains(message.Text, "Сектор") ||
		!strings.Contains(message.Text, "Отдел продаж") {
		t.Errorf("department 2 participant digest = %q", message.Text)
	}

	// Repeating the same digest day is idempotent.
	*sent = nil
	scheduler.RunOnce(context.Background())
	if len(*sent) != 0 {
		t.Fatalf("repeated department digest sent %d messages", len(*sent))
	}
}

func TestDutyNotificationsUseCustomTemplates(t *testing.T) {
	store, scheduler, sent := dutyNotificationFixture(t)
	store.employees = []domain.VacationEmployee{
		dutyNotificationEmployee(2, 2, 1, "ИТ-служба"),
	}
	user := dutyNotificationUser(2, "Иван")
	user.DutyNotifyDayBefore = true
	user.DutyNotifyHourBefore = true
	user.DutyNotifyDepartmentDaily = true
	store.users[2] = user
	store.departments = []domain.Department{
		dutyNotificationDepartment(1, 0, 2, "ИТ-служба"),
	}
	store.duties = []domain.DutyAssignment{{
		ID: 51, EmployeeID: 2, EmployeeName: "Петров Иван", DepartmentID: 1,
		DepartmentName: "ИТ-служба", DateStart: "2026-12-16", DateEnd: "2026-12-16",
		DutyShiftStart: "07:00",
	}}
	store.templates = map[string]domain.NotificationTemplate{
		domain.NotificationTemplateDutyDayBefore: {
			Subject: "СВОЁ-ЗАВТРА %TITLE% — %NAME%",
			Body:    "ТЕЛО-ЗАВТРА %FULLNAME%: %LIST% (%COMPANY%)",
		},
		domain.NotificationTemplateDutyHourBefore: {
			Subject: "СВОЁ-ЧАС %TITLE% — %NAME%",
			Body:    "ТЕЛО-ЧАС %LIST%",
		},
		domain.NotificationTemplateDutyDepartmentDaily: {
			Subject: "СВОДКА %TITLE%",
			Body:    "ТЕЛО-СВОДКА %NAME%: %LIST%",
		},
	}

	// Day before.
	scheduler.now = func() time.Time {
		return time.Date(2026, 12, 15, 7, 5, 0, 0, time.UTC)
	}
	scheduler.RunOnce(context.Background())
	if len(*sent) != 1 || !strings.Contains((*sent)[0].Subject, "СВОЁ-ЗАВТРА") ||
		!strings.Contains((*sent)[0].Text, "ТЕЛО-ЗАВТРА") ||
		!strings.Contains((*sent)[0].Text, "ИТ-служба") {
		t.Fatalf("custom day-before message = %+v", *sent)
	}

	// Daily department digest.
	*sent = nil
	scheduler.now = func() time.Time {
		return time.Date(2026, 12, 15, 9, 5, 0, 0, time.UTC)
	}
	scheduler.RunOnce(context.Background())
	if len(*sent) != 1 || !strings.Contains((*sent)[0].Subject, "СВОДКА") ||
		!strings.Contains((*sent)[0].Text, "ТЕЛО-СВОДКА") ||
		!strings.Contains((*sent)[0].Text, "Петров Иван") {
		t.Fatalf("custom department digest message = %+v", *sent)
	}

	// One hour before.
	*sent = nil
	scheduler.now = func() time.Time {
		return time.Date(2026, 12, 16, 6, 5, 0, 0, time.UTC)
	}
	scheduler.RunOnce(context.Background())
	if len(*sent) != 1 || !strings.Contains((*sent)[0].Subject, "СВОЁ-ЧАС") ||
		!strings.Contains((*sent)[0].Text, "ТЕЛО-ЧАС") {
		t.Fatalf("custom hour-before message = %+v", *sent)
	}
}

func TestDutyDepartmentDailyDigestWaitsForDigestTimeAndSkipsEmptyNextDay(t *testing.T) {
	store, scheduler, sent := dutyNotificationFixture(t)
	store.departments = []domain.Department{
		dutyNotificationDepartment(1, 0, 0, "ИТ-служба"),
	}
	store.employees = []domain.VacationEmployee{
		dutyNotificationEmployee(2, 2, 1, "ИТ-служба"),
	}
	user := dutyNotificationUser(2, "Иван")
	user.DutyNotifyDepartmentDaily = true
	store.users[2] = user
	store.duties = []domain.DutyAssignment{{
		ID: 31, EmployeeID: 2, EmployeeName: "Петров Иван", DepartmentID: 1,
		DepartmentName: "ИТ-служба", DateStart: "2026-12-16", DateEnd: "2026-12-16",
		DutyShiftStart: "09:00",
	}}

	scheduler.now = func() time.Time {
		return time.Date(2026, 12, 15, 8, 59, 0, 0, time.UTC)
	}
	scheduler.RunOnce(context.Background())
	if len(*sent) != 0 {
		t.Fatalf("digest before digest time sent %d messages", len(*sent))
	}

	// No duties for the next day: no digest.
	store.duties[0].DateStart = "2026-12-20"
	store.duties[0].DateEnd = "2026-12-20"
	scheduler.now = func() time.Time {
		return time.Date(2026, 12, 15, 9, 5, 0, 0, time.UTC)
	}
	scheduler.RunOnce(context.Background())
	if len(*sent) != 0 {
		t.Fatalf("digest with no duties next day sent %d messages", len(*sent))
	}

	// Weekend does not disable the duty digest ("каждый день, когда назначены дежурства").
	store.duties[0].DateStart = "2026-12-20"
	store.duties[0].DateEnd = "2026-12-20"
	scheduler.now = func() time.Time {
		return time.Date(2026, 12, 19, 9, 5, 0, 0, time.UTC)
	}
	scheduler.RunOnce(context.Background())
	if len(*sent) != 1 {
		t.Fatalf("weekend duty digest sent %d messages, want 1", len(*sent))
	}
}

func TestDutyDepartmentDailyDigestUsesDepartmentDutyEvenIfDutiesDisabledModule(t *testing.T) {
	store, scheduler, sent := dutyNotificationFixture(t)
	store.settings.DutiesEnabled = false
	store.departments = []domain.Department{
		dutyNotificationDepartment(1, 0, 0, "ИТ-служба"),
	}
	store.employees = []domain.VacationEmployee{
		dutyNotificationEmployee(2, 2, 1, "ИТ-служба"),
	}
	user := dutyNotificationUser(2, "Иван")
	user.DutyNotifyDepartmentDaily = true
	store.users[2] = user
	store.duties = []domain.DutyAssignment{{
		ID: 41, EmployeeID: 2, EmployeeName: "Петров Иван", DepartmentID: 1,
		DepartmentName: "ИТ-служба", DateStart: "2026-12-16", DateEnd: "2026-12-16",
		DutyShiftStart: "09:00",
	}}

	scheduler.now = func() time.Time {
		return time.Date(2026, 12, 15, 9, 5, 0, 0, time.UTC)
	}
	scheduler.RunOnce(context.Background())
	if len(*sent) != 0 {
		t.Fatalf("disabled duties module sent %d duty messages", len(*sent))
	}
}
