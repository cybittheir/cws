package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"corporate-workspace/internal/access"
	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

const defaultInvitationTTL = 1 * 24 * time.Hour

// Invitation is what a sender needs to deliver an invitation message.
type Invitation struct {
	UserID      int
	CompanyID   int
	Email       string
	FullName    string
	FirstName   string
	LastName    string
	MiddleName  string
	CompanyName string
	Link        string
	TimeZone    string
	ExpiresAt   time.Time
}

// InvitationSender delivers invitations. Replace LogInvitationSender with a
// real e-mail or messenger implementation in a later stage.
type InvitationSender interface {
	Send(context.Context, Invitation) error
}

// loginLinkRequester is what Resend needs from LoginLinkService.
type loginLinkRequester interface {
	Request(ctx context.Context, companyID int, email string) error
}

func (s *InvitationService) UseLoginLinks(links loginLinkRequester) {
	s.links = links
}

// LogInvitationSender is an emulation: it only writes to the log. The link
// carries a secret token, so do not keep this sender in production.
type LogInvitationSender struct {
	Logger *log.Logger
}

// BaseURLResolver returns the public address of a company's workspace.
type BaseURLResolver interface {
	AppBaseURL(ctx context.Context, companyID int) (string, error)
}

// StaticBaseURL is a fixed address, handy in tests.
type StaticBaseURL string

func (b StaticBaseURL) AppBaseURL(context.Context, int) (string, error) {
	return strings.TrimRight(string(b), "/"), nil
}

func (s LogInvitationSender) Send(_ context.Context, invitation Invitation) error {
	if s.Logger == nil {
		return nil
	}

	s.Logger.Printf(
		"invitation emulated: email=%s company=%q expires=%s link=%s",
		invitation.Email,
		invitation.CompanyName,
		invitation.ExpiresAt.Format(time.RFC3339),
		invitation.Link,
	)

	return nil
}

type InvitationService struct {
	store    repository.Store
	accounts *AccountService
	sender   InvitationSender
	urls     BaseURLResolver
	ttl      time.Duration
	now      func() time.Time
	links    loginLinkRequester
}

func NewInvitationService(
	store repository.Store,
	sender InvitationSender,
	urls BaseURLResolver,
) *InvitationService {
	return &InvitationService{
		store:    store,
		accounts: NewAccountService(store),
		sender:   sender,
		urls:     urls,
		ttl:      defaultInvitationTTL,
		now:      time.Now,
	}
}

type InviteResult struct {
	Account     domain.Account
	Sent        bool
	SendError   error
	Reactivated bool
}

// CreateAndInvite creates an invited account and sends the invitation at once.
func (s *InvitationService) CreateAndInvite(
	ctx context.Context,
	actor domain.SessionContext,
	input domain.AccountInput,
) (InviteResult, error) {
	return s.Create(ctx, actor, input, true)
}

// Create creates one passwordless employee (role "employee", inactive until
// the invitation is delivered). With sendNow=false nothing is sent and the
// account stays inactive; send the invitation later with Resend.
func (s *InvitationService) Create(
	ctx context.Context,
	actor domain.SessionContext,
	input domain.AccountInput,
	sendNow bool,
) (InviteResult, error) {
	role, ok := effectiveRole(actor)
	if !ok || !access.CanCreateAccounts(role) || !access.CanAssignRole(role, domain.RoleEmployee) {
		return InviteResult{}, ErrAccountForbidden
	}

	input.Role = domain.RoleEmployee
	input.Active = false
	input.Password = ""
	input.WorkEmail = strings.ToLower(strings.TrimSpace(input.WorkEmail))
	input.Email = input.WorkEmail

	if input.Email == "" {
		input.Email = input.WorkEmail
	}

	if err := validateAccountInput(&input, true); err != nil {
		return InviteResult{}, err
	}

	token, tokenHash, err := newInvitationToken()
	if err != nil {
		return InviteResult{}, err
	}

	expiresAt := s.now().Add(s.ttl).UTC()

	account, err := s.store.CreateInvitedAccount(
		ctx,
		actor.User.ID,
		actor.ActiveCompanyID,
		input,
		tokenHash,
		expiresAt,
	)
	if err != nil {
		return InviteResult{}, err
	}

	if !sendNow {
		return InviteResult{Account: account}, nil
	}

	sendErr := s.Deliver(ctx, actor, account, token, expiresAt)

	return InviteResult{Account: account, Sent: sendErr == nil, SendError: sendErr}, nil
}

// Deliver sends the invitation and, on success, activates the account.
func (s *InvitationService) Deliver(
	ctx context.Context,
	actor domain.SessionContext,
	account domain.Account,
	token string,
	expiresAt time.Time,
) error {
	company, err := s.store.GetCompany(ctx, actor.ActiveCompanyID)
	if err != nil {
		return fmt.Errorf("load company for invitation: %w", err)
	}

	baseURL, err := s.urls.AppBaseURL(ctx, actor.ActiveCompanyID)
	if err != nil {
		return fmt.Errorf("resolve company address: %w", err)
	}

	err = s.sender.Send(ctx, Invitation{
		UserID:      account.UserID,
		CompanyID:   account.CompanyID,
		Email:       account.Email,
		FullName:    account.FullName,
		FirstName:   account.FirstName,
		LastName:    account.LastName,
		MiddleName:  account.MiddleName,
		CompanyName: company.Name,
		Link:        baseURL + "/invite/" + token,
		ExpiresAt:   expiresAt,
		TimeZone:    company.TimeZone,
	})
	if err != nil {
		return fmt.Errorf("send invitation: %w", err)
	}

	return s.store.ActivateInvitedAccount(
		ctx,
		actor.User.ID,
		actor.ActiveCompanyID,
		account.UserID,
	)
}

// Resend issues a fresh invitation for an account that has not accepted one
// yet and delivers it. Successful delivery activates the account.
func (s *InvitationService) Resend(
	ctx context.Context,
	actor domain.SessionContext,
	userID int,
) (InviteResult, error) {
	role, ok := effectiveRole(actor)
	if !ok || !access.CanCreateAccounts(role) {
		return InviteResult{}, ErrAccountForbidden
	}

	account, err := s.store.Account(ctx, actor.ActiveCompanyID, userID)
	if err != nil {
		return InviteResult{}, err
	}

	if !access.CanAssignRole(role, account.Role) {
		return InviteResult{}, ErrAccountForbidden
	}

	token, hash, err := newInvitationToken()
	if err != nil {
		return InviteResult{}, err
	}

	now := s.now().UTC()
	expiresAt := now.Add(s.ttl)

	err = s.store.ReissueInvitation(
		ctx, actor.ActiveCompanyID, userID, hash, now, expiresAt, loginLinkCooldown,
	)
	if errors.Is(err, repository.ErrAccountNotInvited) {
		return s.reactivate(ctx, actor, account)
	}

	if err != nil {
		return InviteResult{}, err
	}

	sendErr := s.Deliver(ctx, actor, account, token, expiresAt)

	return InviteResult{Account: account, Sent: sendErr == nil, SendError: sendErr}, nil
}

// reactivate handles accounts that already have a password: it turns the
// membership back on and mails a login link. The password is not touched.
func (s *InvitationService) reactivate(
	ctx context.Context,
	actor domain.SessionContext,
	account domain.Account,
) (InviteResult, error) {
	if s.links == nil {
		return InviteResult{}, errors.New("login links are not configured")
	}

	if err := s.store.ReactivateAccount(ctx, actor.User.ID, actor.ActiveCompanyID, account.UserID); err != nil {
		return InviteResult{}, err
	}

	sendErr := s.links.Request(ctx, actor.ActiveCompanyID, account.Email)

	return InviteResult{
		Account:     account,
		Sent:        sendErr == nil,
		SendError:   sendErr,
		Reactivated: true,
	}, nil
}

func newInvitationToken() (token, hash string, err error) {
	raw := make([]byte, 32)

	if _, err = rand.Read(raw); err != nil {
		return "", "", fmt.Errorf("generate invitation token: %w", err)
	}

	token = base64.RawURLEncoding.EncodeToString(raw)

	return token, HashInvitationToken(token), nil
}

// HashInvitationToken is the only form of the token that is stored.
func HashInvitationToken(token string) string {
	sum := sha256.Sum256([]byte(token))

	return hex.EncodeToString(sum[:])
}
