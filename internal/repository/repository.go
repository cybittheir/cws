package repository

import (
	"context"
	"corporate-workspace/internal/domain"
	"errors"
	"time"
)

var (
	ErrUserNotFound         = errors.New("user not found")
	ErrAccountAlreadyLinked = errors.New("account already linked")
)

type Store interface {
	Authenticate(context.Context, string, string) (domain.User, error)
	UserByID(context.Context, int) (domain.User, error)

	SetActiveCompany(context.Context, int, int) error
	UpdateSessionCompany(context.Context, string, int) error
	DeleteExpiredSessions(context.Context) error

	Directory(context.Context, int, string) ([]domain.Employee, []domain.Department, int, int, error)
	Employee(context.Context, int, int) (domain.Employee, error)
	UpdateOwnContacts(context.Context, int, int, int, ContactUpdate) (domain.Employee, error)

	// Accounts returns user, employee and membership data scoped to one company.
	Accounts(context.Context, int) ([]domain.Account, error)
	Account(context.Context, int, int) (domain.Account, error)

	// CreateAccount creates a user, membership and employee record atomically.
	// passwordHash must be bcrypt output; plain-text passwords are never stored.
	CreateAccount(context.Context, int, int, domain.AccountInput, string) (domain.Account, error)

	// LinkAccount links an existing user to a company, creating a membership and
	// employee record when needed. It never changes the user's password.
	LinkAccount(context.Context, int, int, domain.AccountInput) (domain.Account, error)

	// UpdateAccount changes employee and membership data and records its actor.
	UpdateAccount(context.Context, int, int, int, domain.AccountInput) (domain.Account, error)

	// ResetAccountPassword replaces a bcrypt hash, revokes sessions and records its actor.
	ResetAccountPassword(context.Context, int, int, int, string) error

	// DeactivateAccount disables a membership, revokes company sessions and records its actor.
	DeactivateAccount(context.Context, int, int, int) error

	CreateSession(context.Context, int, int, string, string, time.Duration) error
	CSRFToken(context.Context, string) (string, error)
	Session(context.Context, string) (domain.User, error)
	DeleteSession(context.Context, string) error

	// Organizations manages company records.
	ListCompanies(context.Context) ([]domain.Company, error)
	GetCompany(context.Context, int) (domain.Company, error)
	CreateCompany(context.Context, int, domain.Company) (domain.Company, error)
	UpdateCompany(context.Context, domain.Company) error

	Close() error
}

type ContactUpdate struct {
	MobilePhone, PersonalEmail, TelegramUsername, MattermostUsername string
	ShowPersonalEmail                                                bool
	Version                                                          int
}
