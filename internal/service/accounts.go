package service

import (
	"context"
	"corporate-workspace/internal/access"
	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/mail"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

var (
	ErrAccountForbidden = errors.New("account action forbidden")
	ErrAccountInvalid   = errors.New("invalid account input")
)

type AccountService struct {
	store repository.Store
}

func NewAccountService(store repository.Store) *AccountService {
	return &AccountService{store: store}
}

// List returns company-scoped accounts only after checking the actor membership.
func (s *AccountService) List(ctx context.Context, actor domain.SessionContext) ([]domain.Account, error) {
	role, ok := effectiveRole(actor)
	if !ok || !access.CanViewAccounts(role) {
		return nil, ErrAccountForbidden
	}
	return s.store.Accounts(ctx, actor.ActiveCompanyID)
}

// Get returns one company-scoped account after checking the actor membership.
func (s *AccountService) Get(ctx context.Context, actor domain.SessionContext, userID int) (domain.Account, error) {
	role, ok := effectiveRole(actor)
	if !ok || !access.CanViewAccounts(role) {
		return domain.Account{}, ErrAccountForbidden
	}
	return s.store.Account(ctx, actor.ActiveCompanyID, userID)
}

// Create generates a temporary password, hashes it and creates an account.
// The returned password must be displayed once and must never be logged or audited.
func (s *AccountService) Create(
	ctx context.Context,
	actor domain.SessionContext,
	input domain.AccountInput,
) (domain.Account, string, error) {
	role, ok := effectiveRole(actor)
	if !ok || !access.CanCreateAccounts(role) || !access.CanAssignRole(role, input.Role) {
		return domain.Account{}, "", ErrAccountForbidden
	}

	if err := validateAccountInput(&input, true); err != nil {
		return domain.Account{}, "", err
	}

	if err := s.resolvePosition(ctx, actor.ActiveCompanyID, &input); err != nil {
		return domain.Account{}, "", err
	}

	temporaryPassword, err := newTemporaryPassword()
	if err != nil {
		return domain.Account{}, "", fmt.Errorf("generate temporary password: %w", err)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(temporaryPassword), bcrypt.DefaultCost)
	if err != nil {
		return domain.Account{}, "", fmt.Errorf("hash temporary password: %w", err)
	}

	input.Password = ""
	account, err := s.store.CreateAccount(
		ctx,
		actor.User.ID,
		actor.ActiveCompanyID,
		input,
		string(hash),
	)
	if err != nil {
		return domain.Account{}, "", err
	}

	return account, temporaryPassword, nil
}

// Link connects an existing user to the active company without changing
// the user's password or global profile.
func (s *AccountService) Link(
	ctx context.Context,
	actor domain.SessionContext,
	input domain.AccountInput,
) (domain.Account, error) {
	role, ok := effectiveRole(actor)
	if !ok || !access.CanCreateAccounts(role) || !access.CanAssignRole(role, input.Role) {
		return domain.Account{}, ErrAccountForbidden
	}

	if err := validateAccountInput(&input, false); err != nil {
		return domain.Account{}, err
	}

	if err := s.resolvePosition(ctx, actor.ActiveCompanyID, &input); err != nil {
		return domain.Account{}, err
	}

	input.Password = ""
	return s.store.LinkAccount(
		ctx,
		actor.User.ID,
		actor.ActiveCompanyID,
		input,
	)
}

// Update changes one account inside the active company.
// Role changes are checked before repository access to prevent privilege escalation.
func (s *AccountService) Update(
	ctx context.Context,
	actor domain.SessionContext,
	targetUserID int,
	input domain.AccountInput,
) (domain.Account, error) {
	role, ok := effectiveRole(actor)
	if !ok || !access.CanEditAccounts(role) || !access.CanAssignRole(role, input.Role) {
		return domain.Account{}, ErrAccountForbidden
	}

	target, err := s.store.Account(ctx, actor.ActiveCompanyID, targetUserID)
	if err != nil {
		return domain.Account{}, err
	}
	if !access.CanAssignRole(role, target.Role) {
		return domain.Account{}, ErrAccountForbidden
	}
	if !target.Active && input.Role != target.Role {
		return domain.Account{}, ErrAccountForbidden
	}

	if targetUserID == actor.User.ID && !input.Active {
		return domain.Account{}, ErrAccountForbidden
	}

	if err := validateAccountInput(&input, false); err != nil {
		return domain.Account{}, err
	}

	if err := s.resolvePosition(ctx, actor.ActiveCompanyID, &input); err != nil {
		return domain.Account{}, err
	}

	input.Password = ""
	return s.store.UpdateAccount(
		ctx,
		actor.User.ID,
		actor.ActiveCompanyID,
		targetUserID,
		input,
	)
}

// ResetPassword generates a new temporary password, hashes it and revokes sessions.
func (s *AccountService) ResetPassword(
	ctx context.Context,
	actor domain.SessionContext,
	targetUserID int,
) (string, error) {
	role, ok := effectiveRole(actor)
	if !ok || !access.CanViewAccounts(role) {
		return "", ErrAccountForbidden
	}

	target, err := s.store.Account(ctx, actor.ActiveCompanyID, targetUserID)
	if err != nil {
		return "", err
	}
	if !access.CanResetPassword(role, target.Role) {
		return "", ErrAccountForbidden
	}

	temporaryPassword, err := newTemporaryPassword()
	if err != nil {
		return "", fmt.Errorf("generate temporary password: %w", err)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(temporaryPassword), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hash temporary password: %w", err)
	}

	if err := s.store.ResetAccountPassword(
		ctx,
		actor.User.ID,
		actor.ActiveCompanyID,
		targetUserID,
		string(hash),
	); err != nil {
		return "", err
	}

	return temporaryPassword, nil
}

// Deactivate disables the target membership in the active company.
// An actor cannot remove their own active access through this workflow.
func (s *AccountService) Deactivate(
	ctx context.Context,
	actor domain.SessionContext,
	targetUserID int,
) error {
	role, ok := effectiveRole(actor)
	if !ok || !access.CanViewAccounts(role) || targetUserID == actor.User.ID {
		return ErrAccountForbidden
	}

	target, err := s.store.Account(ctx, actor.ActiveCompanyID, targetUserID)
	if err != nil {
		return err
	}
	if !access.CanDeactivateAccount(role, target.Role) {
		return ErrAccountForbidden
	}

	return s.store.DeactivateAccount(
		ctx,
		actor.User.ID,
		actor.ActiveCompanyID,
		targetUserID,
	)
}

func validateAccountInput(input *domain.AccountInput, creating bool) error {
	input.Email = strings.TrimSpace(input.Email)
	input.FirstName = strings.TrimSpace(input.FirstName)
	input.LastName = strings.TrimSpace(input.LastName)
	input.Position = strings.TrimSpace(input.Position)
	input.WorkEmail = strings.TrimSpace(input.WorkEmail)

	input.MiddleName = strings.TrimSpace(input.MiddleName)
	input.City = strings.TrimSpace(input.City)
	input.InternalPhone = strings.TrimSpace(input.InternalPhone)
	input.MobilePhone = strings.TrimSpace(input.MobilePhone)
	input.PersonalEmail = strings.TrimSpace(input.PersonalEmail)
	input.TelegramUsername = strings.TrimSpace(input.TelegramUsername)
	input.MattermostUsername = strings.TrimSpace(input.MattermostUsername)

	if input.Email == "" || input.FirstName == "" || input.LastName == "" || input.Position == "" {
		return fmt.Errorf("%w: email, first name, last name and position are required", ErrAccountInvalid)
	}

	if _, err := mail.ParseAddress(input.Email); err != nil {
		return fmt.Errorf("%w: invalid login email", ErrAccountInvalid)
	}
	if input.WorkEmail != "" {
		if _, err := mail.ParseAddress(input.WorkEmail); err != nil {
			return fmt.Errorf("%w: invalid work email", ErrAccountInvalid)
		}
	}
	if input.DepartmentID < 0 {
		return fmt.Errorf("%w: invalid department", ErrAccountInvalid)
	}
	if !isKnownRole(input.Role) {
		return fmt.Errorf("%w: invalid role", ErrAccountInvalid)
	}
	if creating && input.Password != "" {
		return fmt.Errorf("%w: password is generated by the server", ErrAccountInvalid)
	}
	if err := validateAccountUsername(input.TelegramUsername, false); err != nil {
		return fmt.Errorf("%w: invalid Telegram username", ErrAccountInvalid)
	}
	if err := validateAccountUsername(input.MattermostUsername, true); err != nil {
		return fmt.Errorf("%w: invalid Mattermost username", ErrAccountInvalid)
	}

	return nil
}

func isKnownRole(role domain.Role) bool {
	switch role {
	case domain.RoleSystemAdmin,
		domain.RoleCompanyAdmin,
		domain.RoleHR,
		domain.RoleDepartmentManager,
		domain.RoleEmployee:
		return true
	default:
		return false
	}
}

func newTemporaryPassword() (string, error) {
	// 18 random bytes provide 144 bits before Base64 URL encoding.
	// The value is safe for form display and avoids ambiguous whitespace.
	bytes := make([]byte, 18)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(bytes), nil
}

func validateAccountUsername(value string, mattermost bool) error {
	if value == "" {
		return nil
	}

	if strings.HasPrefix(value, "@") {
		return errors.New("username must not start with @")
	}
	if strings.ContainsAny(value, " \t\r\n/") {
		return errors.New("username must not contain whitespace or slash")
	}

	if len(value) < 2 || len(value) > 64 {
		return errors.New("username length must be between 2 and 64 characters")
	}

	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9':
		case r == '.' || r == '_' || r == '-':
		default:
			return errors.New("username contains unsupported character")
		}
	}

	if mattermost {
		// Mattermost username validation will also depend on
		// integrations.mattermost_base_url being configured.
	}

	return nil
}

func activeRole(session domain.SessionContext) (domain.Role, bool) {
	if session.Membership == nil || !session.Membership.Active {
		return "", false
	}

	return session.Membership.Role, true
}

func effectiveRole(session domain.SessionContext) (domain.Role, bool) {
	if session.IsSystemAdmin {
		return domain.RoleSystemAdmin, true
	}

	return activeRole(session)
}

// resolvePosition accepts only positions from the company directory and
// replaces the input with the canonical spelling stored there.
func (s *AccountService) resolvePosition(
	ctx context.Context,
	companyID int,
	input *domain.AccountInput,
) error {
	wanted := strings.Join(strings.Fields(input.Position), " ")

	positions, err := s.store.Positions(ctx, companyID)
	if err != nil {
		return err
	}

	for _, position := range positions {
		if strings.EqualFold(position.Name, wanted) {
			input.Position = position.Name
			return nil
		}
	}

	return repository.ErrPositionNotFound
}
