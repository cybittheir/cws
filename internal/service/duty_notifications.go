package service

import (
	"context"
	"fmt"
	"html"
	"sort"
	"strconv"
	"strings"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/mailer"
)

const (
	// DutyNotificationDayBefore and DutyNotificationHourBefore are personal
	// reminders of a duty participant about their own duty.
	DutyNotificationDayBefore  = "day_before"
	DutyNotificationHourBefore = "hour_before"
	// DutyNotificationDepartmentDaily is the daily next-day schedule digest for
	// duty participants and department heads.
	DutyNotificationDepartmentDaily = "department_daily"
)

type dutyNotificationRun struct {
	scheduler *DigestScheduler
	ctx       context.Context
	company   domain.Company
	settings  domain.CompanySettings
	local     time.Time
	location  *time.Location

	users     map[int]*domain.User
	userSeen  map[int]bool
	usernames map[int]string
	userNames map[int]bool
	employees map[int]domain.VacationEmployee
}

type ownDutyNotificationItem struct {
	assignment domain.DutyAssignment
	kind       string
	heading    string
}

// sendDutyNotifications sends personal duty reminders and the daily next-day
// duty digest. It does not depend on the birthday weekend switch and uses the
// same personal delivery channels as the calendar digests.
func (s *DigestScheduler) sendDutyNotifications(
	ctx context.Context,
	company domain.Company,
	settings domain.CompanySettings,
	local time.Time,
) error {
	if !settings.DutiesEnabled {
		return nil
	}
	if !settings.SMTPEnabled && !settings.MattermostDeliveryConfigured() &&
		!settings.TelegramDeliveryConfigured() {
		return nil
	}

	assignments, err := s.store.DutyAssignmentsManagement(ctx, company.ID)
	if err != nil {
		return err
	}
	if len(assignments) == 0 {
		return nil
	}

	employees, err := s.store.VacationEmployees(ctx, company.ID)
	if err != nil {
		return err
	}
	departments, err := s.store.Departments(ctx, company.ID)
	if err != nil {
		return err
	}

	run := &dutyNotificationRun{
		scheduler: s,
		ctx:       ctx,
		company:   company,
		settings:  settings,
		local:     local,
		location:  companyLocation(company),
		users:     make(map[int]*domain.User),
		userSeen:  make(map[int]bool),
		usernames: make(map[int]string),
		userNames: make(map[int]bool),
		employees: make(map[int]domain.VacationEmployee, len(employees)),
	}
	for _, employee := range employees {
		run.employees[employee.EmployeeID] = employee
	}

	if err := run.sendOwnReminders(assignments); err != nil {
		return err
	}
	if err := run.sendDepartmentDaily(assignments, departments); err != nil {
		return err
	}

	return nil
}

func (r *dutyNotificationRun) user(userID int) *domain.User {
	if user, ok := r.users[userID]; ok {
		return user
	}
	if r.userSeen[userID] {
		return nil
	}
	r.userSeen[userID] = true

	user, err := r.scheduler.store.UserByID(r.ctx, userID)
	if err != nil {
		r.scheduler.logger.Printf("duty notification: load user %d: %v", userID, err)
		return nil
	}
	r.users[userID] = &user

	return &user
}

func (r *dutyNotificationRun) mattermostUsername(userID int) string {
	if r.userNames[userID] {
		return r.usernames[userID]
	}
	r.userNames[userID] = true

	entry, err := r.scheduler.store.EmployeeByUser(r.ctx, r.company.ID, userID)
	if err != nil {
		return ""
	}
	r.usernames[userID] = strings.TrimSpace(entry.Employee.MattermostUsername)

	return r.usernames[userID]
}

func (r *dutyNotificationRun) canDeliver(user domain.User) bool {
	if r.settings.SMTPEnabled && user.CalendarDigestEmail &&
		strings.TrimSpace(user.Email) != "" {
		return true
	}
	if r.settings.TelegramDeliveryConfigured() && user.CalendarDigestTelegram &&
		user.TelegramBotConnected() {
		return true
	}
	if r.settings.MattermostDeliveryConfigured() && user.CalendarDigestMattermost &&
		r.mattermostUsername(user.ID) != "" {
		return true
	}

	return false
}

func (r *dutyNotificationRun) deliver(user domain.User, subject, text, htmlBody string) bool {
	attempted := false

	if r.settings.SMTPEnabled && user.CalendarDigestEmail &&
		strings.TrimSpace(user.Email) != "" {
		attempted = true
		if htmlBody == "" {
			escaped := html.EscapeString(text)
			htmlBody = "<div>" + strings.ReplaceAll(escaped, "\n", "<br>") + "</div>"
		}
		if err := r.scheduler.settings.Send(r.ctx, r.company.ID, mailer.Message{
			To:      user.Email,
			Subject: subject,
			Text:    text,
			HTML:    htmlBody,
		}); err != nil {
			r.scheduler.logger.Printf(
				"duty notification for %q to %s: %v", r.company.Name, user.Email, err,
			)
		}
	}

	if r.settings.MattermostDeliveryConfigured() && user.CalendarDigestMattermost {
		if username := r.mattermostUsername(user.ID); username != "" {
			attempted = true
			message := subject
			if body := strings.TrimSpace(text); body != "" {
				message += "\n\n" + body
			}
			if err := r.scheduler.settings.SendMattermost(
				r.ctx, r.company.ID, username, message,
			); err != nil {
				r.scheduler.logger.Printf(
					"duty notification for %q to %s: %v", r.company.Name, username, err,
				)
			}
		}
	}

	if r.settings.TelegramDeliveryConfigured() && user.CalendarDigestTelegram &&
		user.TelegramBotConnected() {
		attempted = true
		message := subject
		if body := strings.TrimSpace(text); body != "" {
			message += "\n\n" + body
		}
		if err := r.scheduler.settings.SendTelegram(
			r.ctx, r.company.ID, user.TelegramChatID, message,
		); err != nil {
			r.scheduler.logger.Printf(
				"duty notification for %q to chat %s: %v",
				r.company.Name, user.TelegramChatID, err,
			)
		}
	}

	return attempted
}

func dutyStartDateTime(
	assignment domain.DutyAssignment,
	location *time.Location,
) (time.Time, bool) {
	date, err := time.ParseInLocation(domain.CalendarDateLayout, assignment.DateStart, location)
	if err != nil {
		return time.Time{}, false
	}

	shift := assignment.Shift()
	return time.Date(
		date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, location,
	).Add(time.Duration(shift.StartMinutes()) * time.Minute), true
}

func dutyReminderDue(now, start time.Time, lead time.Duration) bool {
	trigger := start.Add(-lead)

	return !now.Before(trigger) && now.Before(start)
}

func (r *dutyNotificationRun) sendOwnReminders(
	assignments []domain.DutyAssignment,
) error {
	deliveries := make(map[int][]ownDutyNotificationItem)

	for _, assignment := range assignments {
		employee, ok := r.employees[assignment.EmployeeID]
		if !ok || employee.UserID <= 0 {
			continue
		}

		user := r.user(employee.UserID)
		if user == nil || (!user.DutyNotifyDayBefore && !user.DutyNotifyHourBefore) {
			continue
		}
		if !r.canDeliver(*user) {
			continue
		}

		start, ok := dutyStartDateTime(assignment, r.location)
		if !ok || !r.local.Before(start) {
			continue
		}

		reference := strconv.Itoa(assignment.ID)
		if user.DutyNotifyDayBefore &&
			dutyReminderDue(r.local, start, 24*time.Hour) {
			sent, err := r.scheduler.store.DutyNotificationSent(
				r.ctx, r.company.ID, user.ID, DutyNotificationDayBefore, reference,
			)
			if err != nil {
				return err
			}
			if !sent {
				deliveries[user.ID] = append(deliveries[user.ID], ownDutyNotificationItem{
					assignment: assignment,
					kind:       DutyNotificationDayBefore,
					heading:    "Дежурство завтра",
				})
			}
		}

		if user.DutyNotifyHourBefore &&
			dutyReminderDue(r.local, start, time.Hour) {
			sent, err := r.scheduler.store.DutyNotificationSent(
				r.ctx, r.company.ID, user.ID, DutyNotificationHourBefore, reference,
			)
			if err != nil {
				return err
			}
			if !sent {
				deliveries[user.ID] = append(deliveries[user.ID], ownDutyNotificationItem{
					assignment: assignment,
					kind:       DutyNotificationHourBefore,
					heading:    "Дежурство через час",
				})
			}
		}
	}

	userIDs := make([]int, 0, len(deliveries))
	for userID := range deliveries {
		userIDs = append(userIDs, userID)
	}
	sort.Ints(userIDs)

	for _, userID := range userIDs {
		user := r.user(userID)
		if user == nil {
			continue
		}
		items := deliveries[userID]
		if len(items) == 0 {
			continue
		}
		sort.SliceStable(items, func(i, j int) bool {
			if items[i].heading != items[j].heading {
				return items[i].heading < items[j].heading
			}
			if items[i].assignment.DateStart != items[j].assignment.DateStart {
				return items[i].assignment.DateStart < items[j].assignment.DateStart
			}

			return items[i].assignment.ID < items[j].assignment.ID
		})

		hasDay, hasHour := false, false
		for _, item := range items {
			switch item.kind {
			case DutyNotificationDayBefore:
				hasDay = true
			case DutyNotificationHourBefore:
				hasHour = true
			}
		}

		templateKind := domain.NotificationTemplateDutyDayBefore
		title := "Дежурство завтра"
		switch {
		case hasHour && !hasDay:
			templateKind = domain.NotificationTemplateDutyHourBefore
			title = "Дежурство через час"
		case hasDay && hasHour:
			title = "Напоминание о дежурстве"
		}

		template, err := r.scheduler.settings.NotificationTemplate(
			r.ctx, r.company.ID, templateKind,
		)
		if err != nil {
			return err
		}

		var listText, listHTML strings.Builder
		previousHeading := ""
		grouped := hasDay && hasHour
		for _, item := range items {
			if grouped && item.heading != previousHeading {
				if previousHeading != "" {
					listText.WriteString("\n")
					listHTML.WriteString("</ul>")
				}
				listText.WriteString(item.heading + ":\n")
				listHTML.WriteString("<p><strong>" + html.EscapeString(item.heading) + ":</strong></p><ul>")
				previousHeading = item.heading
			} else if !grouped && previousHeading == "" {
				listHTML.WriteString("<ul>")
				previousHeading = item.heading
			}
			listText.WriteString(dutyAssignmentLine(item.assignment) + "\n")
			listHTML.WriteString("<li>" + html.EscapeString(
				strings.TrimPrefix(dutyAssignmentLine(item.assignment), "- "),
			) + "</li>")
		}
		if listHTML.Len() > 0 {
			listHTML.WriteString("</ul>")
		}

		extraText := map[string]string{
			"TITLE": title,
			"LIST":  strings.TrimRight(listText.String(), "\n"),
		}
		extraHTML := map[string]string{
			"TITLE": html.EscapeString(title),
			"LIST":  listHTML.String(),
		}
		subject, text, htmlBody := renderNotificationTemplate(
			template, r.company.Name, userPerson(*user), extraText, extraHTML,
		)

		if !r.deliver(*user, subject, text, htmlBody) {
			continue
		}
		for _, item := range items {
			if err := r.scheduler.store.MarkDutyNotificationSent(
				r.ctx, r.company.ID, user.ID, item.kind, strconv.Itoa(item.assignment.ID),
			); err != nil {
				r.scheduler.logger.Printf(
					"mark own duty notification: company=%d user=%d: %v",
					r.company.ID, user.ID, err,
				)
			}
		}
	}

	return nil
}

func (r *dutyNotificationRun) sendDepartmentDaily(
	assignments []domain.DutyAssignment,
	departments []domain.Department,
) error {
	due, err := time.Parse("15:04", r.settings.DailyDigestTime)
	if err != nil {
		return fmt.Errorf("invalid daily digest time %q: %w", r.settings.DailyDigestTime, err)
	}
	dueAt := time.Date(
		r.local.Year(), r.local.Month(), r.local.Day(),
		due.Hour(), due.Minute(), 0, 0, r.local.Location(),
	)
	if r.local.Before(dueAt) {
		return nil
	}

	today := time.Date(r.local.Year(), r.local.Month(), r.local.Day(), 0, 0, 0, 0, r.location)
	tomorrow := today.AddDate(0, 0, 1)
	tomorrowKey := domain.CalendarDateKey(tomorrow)

	byDepartment := make(map[int][]domain.DutyAssignment)
	for _, assignment := range assignments {
		if assignment.DateStart == "" || assignment.DateEnd == "" {
			continue
		}
		if assignment.DateStart > tomorrowKey || assignment.DateEnd < tomorrowKey {
			continue
		}
		if assignment.DepartmentID <= 0 {
			continue
		}
		byDepartment[assignment.DepartmentID] = append(byDepartment[assignment.DepartmentID], assignment)
	}
	if len(byDepartment) == 0 {
		return nil
	}

	departmentByID := make(map[int]domain.Department, len(departments))
	for _, department := range departments {
		departmentByID[department.ID] = department
	}

	// Participants are active users who have at least one duty assignment in
	// the department.
	participants := make(map[int]map[int]bool)
	for _, assignment := range assignments {
		if assignment.DepartmentID <= 0 {
			continue
		}
		employee, ok := r.employees[assignment.EmployeeID]
		if !ok || employee.UserID <= 0 {
			continue
		}
		if participants[assignment.DepartmentID] == nil {
			participants[assignment.DepartmentID] = make(map[int]bool)
		}
		participants[assignment.DepartmentID][employee.UserID] = true
	}

	deliveries := make(map[int]map[int]domain.DutyAssignment)
	for departmentID, departmentDuties := range byDepartment {
		recipients := make(map[int]bool)
		for userID := range participants[departmentID] {
			recipients[userID] = true
		}
		for userID := range r.departmentHeadUserIDs(departmentID, departmentByID) {
			recipients[userID] = true
		}

		for userID := range recipients {
			user := r.user(userID)
			if user == nil || !user.DutyNotifyDepartmentDaily || !r.canDeliver(*user) {
				continue
			}
			if deliveries[userID] == nil {
				deliveries[userID] = make(map[int]domain.DutyAssignment)
			}
			for _, assignment := range departmentDuties {
				deliveries[userID][assignment.ID] = assignment
			}
		}
	}

	userIDs := make([]int, 0, len(deliveries))
	for userID := range deliveries {
		userIDs = append(userIDs, userID)
	}
	sort.Ints(userIDs)

	dateLabel := dutyDateLabel(tomorrowKey)
	for _, userID := range userIDs {
		user := r.user(userID)
		if user == nil {
			continue
		}

		sent, err := r.scheduler.store.DutyNotificationSent(
			r.ctx, r.company.ID, user.ID, DutyNotificationDepartmentDaily, tomorrowKey,
		)
		if err != nil {
			return err
		}
		if sent {
			continue
		}

		list := make([]domain.DutyAssignment, 0, len(deliveries[userID]))
		for _, assignment := range deliveries[userID] {
			list = append(list, assignment)
		}
		sort.SliceStable(list, func(i, j int) bool {
			if list[i].DepartmentName != list[j].DepartmentName {
				return list[i].DepartmentName < list[j].DepartmentName
			}
			if list[i].DateStart != list[j].DateStart {
				return list[i].DateStart < list[j].DateStart
			}
			if list[i].EmployeeName != list[j].EmployeeName {
				return list[i].EmployeeName < list[j].EmployeeName
			}

			return list[i].ID < list[j].ID
		})

		template, err := r.scheduler.settings.NotificationTemplate(
			r.ctx, r.company.ID, domain.NotificationTemplateDutyDepartmentDaily,
		)
		if err != nil {
			return err
		}

		title := "Дежурства на " + dateLabel
		var listText strings.Builder
		var listHTML strings.Builder
		listHTML.WriteString("<ul>")
		for _, assignment := range list {
			line := dutyAssignmentLine(assignment)
			listText.WriteString(line + "\n")
			listHTML.WriteString("<li>" + html.EscapeString(
				strings.TrimPrefix(line, "- "),
			) + "</li>")
		}
		listHTML.WriteString("</ul>")

		extraText := map[string]string{
			"TITLE": title,
			"LIST":  strings.TrimRight(listText.String(), "\n"),
		}
		extraHTML := map[string]string{
			"TITLE": html.EscapeString(title),
			"LIST":  listHTML.String(),
		}
		subject, text, htmlBody := renderNotificationTemplate(
			template, r.company.Name, userPerson(*user), extraText, extraHTML,
		)

		if !r.deliver(*user, subject, text, htmlBody) {
			continue
		}
		if err := r.scheduler.store.MarkDutyNotificationSent(
			r.ctx, r.company.ID, user.ID, DutyNotificationDepartmentDaily, tomorrowKey,
		); err != nil {
			r.scheduler.logger.Printf(
				"mark department duty digest: company=%d user=%d: %v",
				r.company.ID, user.ID, err,
			)
		}
	}

	return nil
}

// departmentHeadUserIDs returns user IDs of the department head and heads of
// all parent departments. A head of a parent department therefore receives
// duties of its child departments as well.
func (r *dutyNotificationRun) departmentHeadUserIDs(
	departmentID int,
	departmentByID map[int]domain.Department,
) map[int]bool {
	result := make(map[int]bool)
	seen := make(map[int]bool)
	current := departmentID

	for current > 0 && !seen[current] {
		seen[current] = true
		department, ok := departmentByID[current]
		if !ok {
			break
		}
		if department.HeadEmployeeID > 0 {
			if employee, ok := r.employees[department.HeadEmployeeID]; ok && employee.UserID > 0 {
				result[employee.UserID] = true
			}
		}
		current = department.ParentID
	}

	return result
}

func (r *dutyNotificationRun) greeting(user domain.User) string {
	name := strings.TrimSpace(user.FirstName)
	if name == "" {
		name = strings.TrimSpace(user.Name)
	}
	if name == "" {
		return "Добрый день!"
	}

	return "Добрый день, " + name + "!"
}

func dutyDateLabel(date string) string {
	parsed, err := time.Parse(domain.CalendarDateLayout, date)
	if err != nil {
		return date
	}

	return fmt.Sprintf("%d %s %d", parsed.Day(), digestMonthsGenitive[parsed.Month()], parsed.Year())
}

func dutyAssignmentLine(assignment domain.DutyAssignment) string {
	employee := strings.TrimSpace(assignment.EmployeeName)
	if employee == "" {
		employee = "Сотрудник"
	}

	parts := []string{employee}
	if department := strings.TrimSpace(assignment.DepartmentName); department != "" {
		parts = append(parts, department)
	}

	period := dutyDateLabel(assignment.DateStart)
	if assignment.DateEnd != "" && assignment.DateEnd != assignment.DateStart {
		period += " — " + dutyDateLabel(assignment.DateEnd)
	}
	parts = append(parts, period, assignment.DutyShiftLabel())
	if note := strings.TrimSpace(assignment.Note); note != "" {
		parts = append(parts, "примечание: "+note)
	}

	return "- " + strings.Join(parts, " — ")
}
