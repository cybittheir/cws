package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/mailer"
	"corporate-workspace/internal/repository"
)

const (
	loginLinkTTL      = 15 * time.Minute
	loginLinkCooldown = time.Minute
)

// MessageSender is implemented by SettingsService.
type MessageSender interface {
	Send(ctx context.Context, companyID int, message mailer.Message) error
}

// notificationTemplateProvider is optionally implemented by MessageSender to
// let the login-link service reuse the organization's invitation template.
type notificationTemplateProvider interface {
	NotificationTemplate(ctx context.Context, companyID int, kind string) (domain.NotificationTemplate, error)
}

type LoginLinkService struct {
	store repository.Store
	mail  MessageSender
	urls  BaseURLResolver
	now   func() time.Time
}

func NewLoginLinkService(
	store repository.Store,
	mail MessageSender,
	urls BaseURLResolver,
) *LoginLinkService {
	return &LoginLinkService{store: store, mail: mail, urls: urls, now: time.Now}
}

// Request sends a one-time sign-in link. Unknown, disabled and throttled
// addresses return nil too, so the caller can always show the same answer.
// A user who has not accepted the invitation yet gets a fresh invitation.
func (s *LoginLinkService) Request(ctx context.Context, companyID int, email string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if !strings.Contains(email, "@") {
		return nil
	}

	target, err := s.store.LoginTarget(ctx, email, companyID)
	if errors.Is(err, repository.ErrLoginTargetNotFound) {
		return nil
	}

	if err != nil {
		return err
	}

	token, hash, err := newInvitationToken()
	if err != nil {
		return err
	}

	now := s.now().UTC()

	var (
		path    string
		expires time.Time
	)

	switch {
	case target.UserStatus == "active" && target.MembershipActive:
		path = "/login/link/"
		expires = now.Add(loginLinkTTL)
		err = s.store.CreateLoginLink(ctx, target.UserID, companyID, hash, now, expires, loginLinkCooldown)
	case target.UserStatus == "invited":
		path = "/invite/"
		expires = now.Add(defaultInvitationTTL)
		err = s.store.ReissueInvitation(ctx, companyID, target.UserID, hash, now, expires, loginLinkCooldown)
	default:
		return nil
	}

	if errors.Is(err, repository.ErrLinkTooSoon) {
		return nil
	}

	if err != nil {
		return err
	}

	company, err := s.store.GetCompany(ctx, companyID)
	if err != nil {
		return fmt.Errorf("load company for link: %w", err)
	}

	baseURL, err := s.urls.AppBaseURL(ctx, companyID)
	if err != nil {
		return fmt.Errorf("resolve company address: %w", err)
	}

	link := baseURL + path + token

	var message mailer.Message

	if path == "/invite/" {
		template, _ := domain.DefaultNotificationTemplate(domain.NotificationTemplateInvitation)
		if provider, ok := s.mail.(notificationTemplateProvider); ok {
			if loaded, err := provider.NotificationTemplate(
				ctx, companyID, domain.NotificationTemplateInvitation,
			); err == nil {
				template = loaded
			}
		}

		message = buildInvitationMessage(template, Invitation{
			UserID:      target.UserID,
			CompanyID:   companyID,
			Email:       target.Email,
			FullName:    target.FullName,
			FirstName:   target.FirstName,
			LastName:    target.LastName,
			MiddleName:  target.MiddleName,
			CompanyName: company.Name,
			Link:        link,
			TimeZone:    company.TimeZone,
			ExpiresAt:   expires,
		})
	} else {
		message = buildLoginLinkMessage(
			target.Email, target.FullName, company.Name, link, company.TimeZone, expires,
		)
	}

	return s.mail.Send(ctx, companyID, message)
}

// SendLoginInvitation sends the onboarding welcome/login link using the
// editable onboarding invitation template after the account is activated.
func (s *LoginLinkService) SendLoginInvitation(
	ctx context.Context,
	companyID int,
	email string,
) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if !strings.Contains(email, "@") {
		return nil
	}

	target, err := s.store.LoginTarget(ctx, email, companyID)
	if errors.Is(err, repository.ErrLoginTargetNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if target.UserStatus != "active" || !target.MembershipActive {
		return nil
	}

	token, hash, err := newInvitationToken()
	if err != nil {
		return err
	}

	now := s.now().UTC()
	expires := now.Add(loginLinkTTL)
	if err := s.store.CreateLoginLink(ctx, target.UserID, companyID, hash, now, expires, loginLinkCooldown); err != nil {
		if errors.Is(err, repository.ErrLinkTooSoon) {
			return nil
		}
		return err
	}

	company, err := s.store.GetCompany(ctx, companyID)
	if err != nil {
		return fmt.Errorf("load company for onboarding link: %w", err)
	}
	baseURL, err := s.urls.AppBaseURL(ctx, companyID)
	if err != nil {
		return fmt.Errorf("resolve company address: %w", err)
	}
	link := strings.TrimRight(baseURL, "/") + "/login/link/" + token

	template, _ := domain.DefaultNotificationTemplate(domain.NotificationTemplateOnboardingInvitation)
	if provider, ok := s.mail.(notificationTemplateProvider); ok {
		if loaded, err := provider.NotificationTemplate(
			ctx, companyID, domain.NotificationTemplateOnboardingInvitation,
		); err == nil {
			template = loaded
		}
	}

	textVars := map[string]string{"LINK": link}
	htmlVars := map[string]string{
		"LINK": fmt.Sprintf(`<a href="%s">%s</a>`, link, link),
	}
	subject, text, htmlBody := renderNotificationTemplate(
		template, company.Name,
		notificationPerson{
			FirstName: target.FirstName, LastName: target.LastName,
			MiddleName: target.MiddleName, FullName: target.FullName,
		},
		textVars, htmlVars,
	)

	return s.mail.Send(ctx, companyID, mailer.Message{
		To: target.Email, Subject: subject, Text: text, HTML: htmlBody,
	})
}

// Check reports whether the link can still be used, without spending it.
func (s *LoginLinkService) Check(ctx context.Context, token string) error {
	return s.store.LoginLinkValid(ctx, HashInvitationToken(token), s.now().UTC())
}

// Consume spends the link and returns who signs in and to which company.
func (s *LoginLinkService) Consume(ctx context.Context, token string) (userID, companyID int, err error) {
	return s.store.ConsumeLoginLink(ctx, HashInvitationToken(token), s.now().UTC())
}

// SetOwnPassword is used by the banner shown after a link sign-in.
func (s *LoginLinkService) SetOwnPassword(
	ctx context.Context,
	userID int,
	sessionToken, password string,
) error {
	hash, err := hashSelfPassword(password)
	if err != nil {
		return err
	}

	return s.store.SetOwnPassword(ctx, userID, sessionToken, hash)
}
