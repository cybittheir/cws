package service

import (
	"context"
	"fmt"
	"html"
	"strings"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/mailer"
)

type onboardingReminderStore interface {
	OnboardingDueReminderRequests(ctx context.Context, companyID int, targetDate string) ([]domain.OnboardingRequest, error)
	MarkOnboardingReminderSent(ctx context.Context, companyID, requestID int) error
}

func (s *DigestScheduler) sendOnboardingReminders(
	ctx context.Context,
	company domain.Company,
	local time.Time,
) error {
	store, ok := s.store.(onboardingReminderStore)
	if !ok {
		return nil
	}
	dueAt := time.Date(local.Year(), local.Month(), local.Day(), 9, 0, 0, 0, local.Location())
	if local.Before(dueAt) {
		return nil
	}

	targetDate := local.AddDate(0, 0, 1).Format("2006-01-02")
	requests, err := store.OnboardingDueReminderRequests(ctx, company.ID, targetDate)
	if err != nil {
		return err
	}
	for _, request := range requests {
		if err := s.sendOnboardingReminderForRequest(ctx, company, request); err != nil {
			s.logger.Printf("onboarding reminder for request %d: %v", request.ID, err)
		}
		if err := store.MarkOnboardingReminderSent(ctx, company.ID, request.ID); err != nil {
			return err
		}
	}
	return nil
}

func (s *DigestScheduler) sendOnboardingReminderForRequest(
	ctx context.Context,
	company domain.Company,
	request domain.OnboardingRequest,
) error {
	type recipientTasks struct {
		recipient domain.OnboardingRecipient
		lines     []string
	}
	byUser := make(map[int]*recipientTasks)
	order := make([]int, 0)

	ensure := func(userID int) *recipientTasks {
		if task, ok := byUser[userID]; ok {
			return task
		}
		var recipient domain.OnboardingRecipient
		if userID > 0 {
			user, err := s.store.UserByID(ctx, userID)
			if err != nil {
				return nil
			}
			recipient = domain.OnboardingRecipient{
				UserID: user.ID, Email: user.Email, FirstName: user.FirstName,
				LastName: user.LastName, FullName: user.Name,
			}
		}
		task := &recipientTasks{recipient: recipient}
		byUser[userID] = task
		order = append(order, userID)
		return task
	}

	hasPending := false
	for _, service := range request.Services {
		if service.Status != domain.OnboardingServicePending {
			continue
		}
		hasPending = true
		executorID := service.ExecutorUserID
		if executorID > 0 {
			if task := ensure(executorID); task != nil {
				task.lines = append(task.lines, "- "+service.ServiceName)
			}
		}
	}
	if request.EquipmentRequired && request.EquipmentStatus == domain.OnboardingEquipmentPending {
		hasPending = true
		if request.EquipmentExecutorUserID > 0 {
			if task := ensure(request.EquipmentExecutorUserID); task != nil {
				task.lines = append(task.lines, "- Оборудование рабочего места")
			}
		}
	}
	if !hasPending {
		return nil
	}

	hrRecipients, err := s.store.OnboardingHRRecipients(ctx, company.ID)
	if err != nil {
		return err
	}
	// Pool assignments and HR/Administrator oversight receive the full list.
	var allLines []string
	for _, service := range request.Services {
		if service.Status == domain.OnboardingServicePending ||
			service.Status == domain.OnboardingServicePendingEmail {
			allLines = append(allLines, "- "+service.ServiceName)
		}
	}
	if request.EquipmentRequired && request.EquipmentStatus == domain.OnboardingEquipmentPending {
		allLines = append(allLines, "- Оборудование рабочего места")
	}
	for _, hr := range hrRecipients {
		if task, ok := byUser[hr.UserID]; ok {
			task.lines = append([]string(nil), allLines...)
			continue
		}
		byUser[hr.UserID] = &recipientTasks{
			recipient: hr,
			lines:     append([]string(nil), allLines...),
		}
		order = append(order, hr.UserID)
	}

	baseURL := ""
	if s.hosts != nil {
		if base, err := s.hosts.AppBaseURL(ctx, company.ID); err == nil {
			baseURL = strings.TrimRight(base, "/")
		}
	}
	link := baseURL + "/management/onboarding/" + fmtInt(request.ID)

	template, err := s.settings.NotificationTemplate(
		ctx, company.ID, domain.NotificationTemplateOnboardingReminder,
	)
	if err != nil {
		template, _ = domain.DefaultNotificationTemplate(domain.NotificationTemplateOnboardingReminder)
	}

	for _, userID := range order {
		task := byUser[userID]
		if task == nil || len(task.lines) == 0 || strings.TrimSpace(task.recipient.Email) == "" {
			continue
		}
		extraText := map[string]string{
			"CANDIDATE":  request.FullName(),
			"START_DATE": request.StartDate,
			"EMAIL":      request.Email,
			"LINK":       link,
			"SERVICES":   strings.Join(task.lines, "\n"),
		}
		extraHTML := map[string]string{
			"CANDIDATE":  html.EscapeString(request.FullName()),
			"START_DATE": request.StartDate,
			"EMAIL":      html.EscapeString(request.Email),
			"LINK":       `<a href="` + html.EscapeString(link) + `">` + html.EscapeString(link) + `</a>`,
			"SERVICES":   strings.ReplaceAll(html.EscapeString(strings.Join(task.lines, "\n")), "\n", "<br>"),
		}
		subject, text, htmlBody := renderNotificationTemplate(
			template, company.Name,
			notificationPerson{
				FirstName: task.recipient.FirstName,
				LastName:  task.recipient.LastName,
				FullName:  task.recipient.FullName,
			},
			extraText, extraHTML,
		)
		if err := s.settings.Send(ctx, company.ID, mailer.Message{
			To: task.recipient.Email, Subject: subject, Text: text, HTML: htmlBody,
		}); err != nil {
			s.logger.Printf("onboarding reminder to %s: %v", task.recipient.Email, err)
		}
	}
	return nil
}

func fmtInt(value int) string {
	return fmt.Sprintf("%d", value)
}
