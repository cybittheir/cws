package repository

import (
	"context"
	"errors"
	"time"

	"corporate-workspace/internal/domain"
)

var (
	ErrUserNotFound            = errors.New("user not found")
	ErrAccountAlreadyLinked    = errors.New("account already linked")
	ErrDepartmentNotFound      = errors.New("department not found")
	ErrDepartmentInvalidParent = errors.New("invalid parent department")
	ErrDepartmentCycle         = errors.New("department cycle")
	ErrDepartmentNameInvalid   = errors.New("invalid department name")
	ErrDepartmentNameTaken     = errors.New("department name taken")
	ErrDepartmentHasChildren   = errors.New("department has children")
	ErrDepartmentHasEmployees  = errors.New("department has employees")
	ErrDepartmentDutyShift     = errors.New("invalid department duty shift")
	ErrPositionNotFound        = errors.New("position not found")
	ErrPositionNameInvalid     = errors.New("invalid position name")
	ErrPositionNameTaken       = errors.New("position name taken")
	ErrPositionRankInvalid     = errors.New("invalid position rank")
	ErrPositionInUse           = errors.New("position in use")
	ErrTagNotFound             = errors.New("tag not found")
	ErrTagNameInvalid          = errors.New("invalid tag name")
	ErrTagNameTaken            = errors.New("tag name taken")
	ErrEmployeeNotFound        = errors.New("employee not found")
	ErrLoginEmailTaken         = errors.New("login email already in use")
	ErrAccountNotInvited       = errors.New("account is not waiting for activation")
	ErrLinkInvalid             = errors.New("link is invalid, expired or already used")
	ErrLinkTooSoon             = errors.New("link was requested too recently")
	ErrLoginTargetNotFound     = errors.New("login target not found")
	ErrDepartmentHeadInvalid   = errors.New("department head must be an active employee of the same company")
	ErrServiceNotFound         = errors.New("service not found")
	ErrServiceNameInvalid      = errors.New("invalid service name")
	ErrServiceNameTaken        = errors.New("service name taken")
	ErrServiceKindInvalid      = errors.New("invalid service kind")
	ErrServiceSignersInvalid   = errors.New("invalid service signers")
	ErrServiceAccountInvalid   = errors.New("invalid service account")
	ErrServiceAccountNotFound  = errors.New("service account not found")
	ErrServiceAccountDuplicate = errors.New("service account already exists")
	ErrCalendarDayInvalid      = errors.New("invalid calendar day")
	ErrCalendarDayNotFound     = errors.New("calendar day not found")
	ErrCalendarEventInvalid    = errors.New("invalid calendar event")
	ErrCalendarEventNotFound   = errors.New("calendar event not found")
	ErrCalendarBookingInvalid  = errors.New("invalid calendar booking")
	ErrCalendarBookingNotFound = errors.New("calendar booking not found")
	ErrDutyAssignmentInvalid   = errors.New("invalid duty assignment")
	ErrDutyAssignmentNotFound  = errors.New("duty assignment not found")
	ErrVacationInvalid         = errors.New("invalid vacation period")
	ErrVacationNotFound        = errors.New("vacation period not found")
	ErrVacationTransition      = errors.New("vacation transition is not allowed")
	ErrVacationOverlap         = errors.New("vacation period overlaps another period")
	ErrVacationEmployee        = errors.New("vacation employee not found")
	ErrOnboardingNotFound      = errors.New("onboarding request not found")
	ErrOnboardingInvalid       = errors.New("invalid onboarding request")
	ErrOnboardingEmailTaken    = errors.New("onboarding email is already used")
	ErrOnboardingNoSysadmin    = errors.New("no active office system administrator")
	ErrOnboardingTokenInvalid  = errors.New("onboarding token is invalid or expired")
	ErrOnboardingTransition    = errors.New("onboarding action is not allowed in this state")
	ErrOnboardingForbidden     = errors.New("onboarding action is forbidden")
	ErrCompanyLinkNotFound     = errors.New("company link not found")
	ErrTelegramCodeInvalid     = errors.New("telegram registration code is invalid or expired")
)

type LoginTarget struct {
	UserID           int
	Email            string
	FullName         string
	FirstName        string
	LastName         string
	MiddleName       string
	UserStatus       string
	MembershipActive bool
}

type InvitationInfo struct {
	UserID    int
	CompanyID int
	Email     string
	FullName  string
}

// MattermostRecipient is an active company member with a Mattermost nickname.
type MattermostRecipient struct {
	UserID     int
	Username   string
	FirstName  string
	LastName   string
	MiddleName string
	FullName   string
}

// TelegramRecipient is an active company member with a Telegram chat id.
type TelegramRecipient struct {
	UserID     int
	ChatID     string
	Username   string
	FirstName  string
	LastName   string
	MiddleName string
	FullName   string
}

// TelegramRegistration is the result of a completed Telegram bot registration:
// the chat id is now stored for the employee and the confirmation can be sent.
type TelegramRegistration struct {
	UserID           int
	CompanyID        int
	ChatID           string
	Username         string
	FirstName        string
	LastName         string
	MiddleName       string
	FullName         string
	TelegramUsername string
}

// DigestRecipient is an active company member subscribed to an e-mail digest.
type DigestRecipient struct {
	Email      string
	FirstName  string
	LastName   string
	MiddleName string
	FullName   string
}

// BirthdayRecord is a birthday that the person agreed to show to colleagues.
type BirthdayRecord struct {
	UserID    int
	LastName  string
	FirstName string
	Month     int
	Day       int
}

type ContactUpdate struct {
	// UpdateName enables saving the personal name fields below. Older callers
	// that only update contacts leave it false and keep the stored name.
	FirstName  string
	LastName   string
	MiddleName string
	UpdateName bool

	MobilePhone, PersonalEmail, TelegramUsername, MattermostUsername string
	Birthday                                                         string // YYYY-MM-DD, пустая строка стирает дату
	ShowPersonalEmail                                                bool
	ShowBirthday                                                     bool
	Version                                                          int
}

type Store interface {
	Authenticate(context.Context, string, string) (domain.User, error)
	UserByID(context.Context, int) (domain.User, error)
	// UserAvatar returns the relative uploaded avatar path of a user, or ""
	// when no avatar was uploaded.
	UserAvatar(context.Context, int) (string, error)
	// UpdateUserAvatar stores the relative uploaded avatar path for the user.
	UpdateUserAvatar(ctx context.Context, userID int, avatarImage string) error

	// SearchUsers finds users by email, full name or employee work email.
	// It is intended for administrators selecting an existing user.
	SearchUsers(context.Context, string, int) ([]domain.UserSearchResult, error)

	SetActiveCompany(context.Context, int, int) error
	UpdateSessionCompany(context.Context, string, int) error
	//	DeleteExpiredSessions(context.Context, ...any) error
	DeleteExpiredSessions(context.Context) error
	// UpdateUserSettings saves personal UI settings of a user, digest layers and
	// digest delivery channels (e-mail, Telegram, Mattermost).
	UpdateUserSettings(
		ctx context.Context,
		userID int,
		theme string,
		digestBirthdays, digestHolidays, digestVacations bool,
		digestEmail, digestTelegram, digestMattermost bool,
		sidebarWidgetsEnabled bool,
		dutyNotifyDayBefore, dutyNotifyHourBefore, dutyNotifyDepartmentDaily bool,
	) error
	// UpdateUserCalendarLayers saves the comma-separated list of hidden
	// calendar layers selected by the user.
	UpdateUserCalendarLayers(ctx context.Context, userID int, hiddenLayers string) error
	// UpdateUserDutyDepartments stores the user's explicit choice of
	// departments whose duty shifts are shown in the calendar.
	UpdateUserDutyDepartments(ctx context.Context, userID int, departmentIDs []int) error
	// DutyNotificationSent reports whether a duty notification was already
	// processed for the user and reference.
	DutyNotificationSent(ctx context.Context, companyID, userID int, kind, reference string) (bool, error)
	// MarkDutyNotificationSent records a processed duty notification.
	MarkDutyNotificationSent(ctx context.Context, companyID, userID int, kind, reference string) error

	Directory(
		context.Context,
		int,
		string,
	) ([]domain.DirectoryEntry, []domain.Department, int, int, error)

	// PhonebookToken returns the remote phonebook token of a company,
	// or "" when the phonebook is disabled.
	PhonebookToken(ctx context.Context, companyID int) (string, error)
	// SetPhonebookToken stores a token; an empty token disables the phonebook.
	SetPhonebookToken(ctx context.Context, companyID int, token string) error

	Employee(context.Context, int, int) (domain.DirectoryEntry, error)
	EmployeeByUser(context.Context, int, int) (domain.DirectoryEntry, error)
	UpdateOwnContacts(
		context.Context,
		int,
		int,
		int,
		ContactUpdate,
	) (domain.DirectoryEntry, error)

	Services(ctx context.Context, companyID int) ([]domain.Service, error)
	CreateService(ctx context.Context, actorUserID, companyID int, name, description, kind string) (int, error)
	UpdateService(ctx context.Context, actorUserID, companyID, serviceID int, name, description, kind string, active bool) error
	SetServiceSigners(ctx context.Context, actorUserID, companyID, serviceID int, signers []domain.ServiceSigner) error
	AddServiceAccount(ctx context.Context, actorUserID, companyID, serviceID, employeeID int, login, note string) (int, error)
	CloseServiceAccount(ctx context.Context, actorUserID, companyID, serviceID, accountID int) error
	ResponsibleServiceIDs(ctx context.Context, companyID, userID int) ([]int, error)
	ServiceAccounts(ctx context.Context, companyID, serviceID int) ([]domain.ServiceAccount, error)
	ServiceAccountsByEmployee(ctx context.Context, companyID, employeeID int) ([]domain.ServiceAccount, error)
	ServiceSummaries(ctx context.Context, companyID int) (map[int]domain.ServiceSummary, error)
	// SetServiceEmailFlag marks one active service as the corporate email provider.
	SetServiceEmailFlag(ctx context.Context, actorUserID, companyID, serviceID int, isEmail bool) error

	// Onboarding requests
	CreateOnboardingRequest(ctx context.Context, actorUserID, companyID int, input domain.OnboardingInput) (domain.OnboardingRequest, error)
	OnboardingRequests(ctx context.Context, companyID int, archive bool) ([]domain.OnboardingRequest, error)
	OnboardingRequest(ctx context.Context, companyID, requestID int) (domain.OnboardingRequest, error)
	UpdateOnboardingSelection(ctx context.Context, actorUserID, companyID, requestID int, input domain.OnboardingSelectionInput) (domain.OnboardingRequest, error)
	AddOnboardingComment(ctx context.Context, actorUserID, companyID, requestID int, stage, body string) error
	SetOnboardingEmail(ctx context.Context, actorUserID, companyID, requestID int, email string) (domain.OnboardingRequest, error)
	OnboardingManagerRecipients(ctx context.Context, companyID, requestID int) ([]domain.OnboardingRecipient, error)
	OnboardingHRRecipients(ctx context.Context, companyID int) ([]domain.OnboardingRecipient, error)
	OnboardingHasSysadmin(ctx context.Context, companyID int) (bool, error)
	ReplaceOnboardingTokens(ctx context.Context, actorUserID, companyID, requestID int, tokens []domain.OnboardingTokenInput) error
	ConsumeOnboardingToken(ctx context.Context, tokenHash string, now time.Time) (domain.OnboardingTokenResult, error)
	OnboardingIsParticipant(ctx context.Context, companyID, requestID, userID int) (bool, error)
	OnboardingIsManagerRecipient(ctx context.Context, companyID, requestID, userID int) (bool, error)
	CompleteOnboardingService(ctx context.Context, actorUserID, companyID, requestServiceID int, action, login, note string) error
	UpdateOnboardingEquipment(ctx context.Context, actorUserID, companyID, requestID int, status, comment string) error
	ActivateOnboardingRequest(ctx context.Context, actorUserID, companyID, requestID int) (domain.OnboardingRequest, error)
	CancelOnboardingRequest(ctx context.Context, actorUserID, companyID, requestID int) (domain.OnboardingRequest, error)
	OnboardingNotificationPlan(ctx context.Context, companyID, requestID int) (domain.OnboardingNotificationPlan, error)
	MarkOnboardingNotificationsSent(ctx context.Context, companyID, requestID int, serviceIDs, deletionIDs []int, equipment bool) error
	MarkOnboardingInvitationSent(ctx context.Context, companyID, requestID int) error

	// Accounts returns user, employee and membership data scoped to one company.
	Accounts(context.Context, int) ([]domain.Account, error)
	Account(context.Context, int, int) (domain.Account, error)

	// CreateAccount creates a user, membership and employee record atomically.
	// passwordHash must be bcrypt output; plain-text passwords are never stored.
	CreateAccount(
		context.Context,
		int,
		int,
		domain.AccountInput,
		string,
	) (domain.Account, error)

	// LinkAccount links an existing user to a company, creating a membership and
	// employee record when needed. It never changes the user's password.
	LinkAccount(context.Context, int, int, domain.AccountInput) (domain.Account, error)

	// UpdateAccount changes employee and membership data and records its actor.
	UpdateAccount(
		context.Context,
		int,
		int,
		int,
		domain.AccountInput,
	) (domain.Account, error)

	// ResetAccountPassword replaces a bcrypt hash, revokes sessions and records its actor.
	ResetAccountPassword(context.Context, int, int, int, string) error

	// DeactivateAccount disables a membership, revokes company sessions and records its actor.
	DeactivateAccount(context.Context, int, int, int) error

	CreateSession(
		context.Context,
		int,
		int,
		string,
		string,
		time.Duration,
	) error

	Positions(ctx context.Context, companyID int) ([]domain.Position, error)
	CreatePosition(
		ctx context.Context,
		actorUserID, companyID int,
		name string,
		rank int,
	) (int, error)
	RenamePosition(
		ctx context.Context,
		actorUserID, companyID, positionID int,
		name string,
		rank int,
	) error
	DeletePosition(ctx context.Context, actorUserID, companyID, positionID int) error

	// Tags manages company-scoped labels assigned to employees.
	Tags(ctx context.Context, companyID int) ([]domain.Tag, error)
	CreateTag(ctx context.Context, actorUserID, companyID int, name string) (int, error)
	RenameTag(ctx context.Context, actorUserID, companyID, tagID int, name string) error
	DeleteTag(ctx context.Context, actorUserID, companyID, tagID int) error
	// EmployeeTags returns the tags assigned to one employee of a company.
	EmployeeTags(ctx context.Context, companyID, employeeID int) ([]domain.Tag, error)
	// EmployeeTagsByCompany returns tags keyed by employee ID for all
	// employees of a company that have at least one tag.
	EmployeeTagsByCompany(ctx context.Context, companyID int) (map[int][]domain.Tag, error)
	// SetEmployeeTags replaces all tags of an employee atomically.
	SetEmployeeTags(ctx context.Context, actorUserID, companyID, employeeID int, tagIDs []int) error

	Birthdays(ctx context.Context, companyID int) ([]BirthdayRecord, error)

	// BirthdayDigestRecipients returns active company members who subscribed
	// to the birthday digest.
	BirthdayDigestRecipients(ctx context.Context, companyID int) ([]DigestRecipient, error)
	// MarkBirthdayDigestSent remembers the company-local date of the latest
	// birthday digest, so the scheduler does not repeat it on the same day.
	MarkBirthdayDigestSent(ctx context.Context, companyID int, date string) error

	// VacationDigestRecipients returns active company members who subscribed
	// to the vacation digest.
	VacationDigestRecipients(ctx context.Context, companyID int) ([]DigestRecipient, error)
	// MattermostDigestRecipients returns Mattermost usernames of active
	// company members subscribed to the layer ("birthdays" or "vacations").
	MattermostDigestRecipients(ctx context.Context, companyID int, layer string) ([]MattermostRecipient, error)
	// TelegramDigestRecipients returns active company members subscribed to the
	// layer ("birthdays" or "vacations") who have a Telegram chat id in profile.
	TelegramDigestRecipients(ctx context.Context, companyID int, layer string) ([]TelegramRecipient, error)
	// SaveTelegramRegistrationCode replaces the pending Telegram registration
	// code of a user. Only the hash of the code is stored.
	SaveTelegramRegistrationCode(ctx context.Context, userID, companyID int, codeHash string, expiresAt time.Time) error
	// CompleteTelegramRegistration consumes a valid registration code, stores
	// the chat id for the employee and returns the binding details.
	CompleteTelegramRegistration(ctx context.Context, codeHash, chatID string, now time.Time) (TelegramRegistration, error)
	// SaveUserTelegramChatID stores a chat id entered manually by the employee
	// (for send-only deployments without an inbound webhook), marks the bot as
	// connected, enables the Telegram digest channel and removes any pending
	// registration code.
	SaveUserTelegramChatID(ctx context.Context, userID int, chatID string) error
	// ClearUserTelegramChatID removes the Telegram chat id and any pending
	// registration code of a user.
	ClearUserTelegramChatID(ctx context.Context, userID int) error
	// MarkVacationDigestSent remembers the company-local date of the latest
	// vacation digest, so the scheduler does not repeat it on the same day.
	MarkVacationDigestSent(ctx context.Context, companyID int, date string) error

	CSRFToken(context.Context, string) (string, error)
	Session(context.Context, string) (domain.SessionContext, error)
	DeleteSession(context.Context, string) error

	AuthenticateSuperAdmin(ctx context.Context, username, password string) (domain.SuperAdmin, error)
	CreateSuperAdminSession(ctx context.Context, adminID int, token, csrfToken string, ttl time.Duration) error
	SuperAdminSession(ctx context.Context, token string) (domain.SuperAdminSession, error)
	DeleteSuperAdminSession(ctx context.Context, token string) error
	DeleteExpiredSuperAdminSessions(ctx context.Context) error

	UserByEmail(ctx context.Context, email string) (domain.User, error)

	CreateCompanyAdminUser(ctx context.Context, actorUserID, companyID int, email, firstName, lastName, passwordHash string) (int, error)
	CompanyAdmins(ctx context.Context, companyID int) ([]domain.User, error)
	ResetCompanyAdminPassword(ctx context.Context, actorUserID, companyID, userID int, passwordHash string) error
	RemoveCompanyAdmin(ctx context.Context, actorUserID, companyID, userID int, newRole domain.Role) error

	Departments(ctx context.Context, companyID int) ([]domain.Department, error)
	CreateDepartment(ctx context.Context, actorUserID, companyID, parentID int, name string, sortOrder int, dutyShiftStart, dutyShiftEnd string) (int, error)
	UpdateDepartment(ctx context.Context, actorUserID, companyID, departmentID, parentID int, name string, sortOrder int, dutyShiftStart, dutyShiftEnd string) error
	DeleteDepartment(ctx context.Context, actorUserID, companyID, departmentID int) error
	SetDepartmentHead(ctx context.Context, actorUserID, companyID, departmentID, employeeID int) error
	IsSupervisorOf(ctx context.Context, companyID, viewerID, targetID int) (bool, error)
	DepartmentHeadID(ctx context.Context, companyID, departmentID int) (int, error)

	// Organizations manages company records.
	ListCompanies(context.Context) ([]domain.Company, error)
	GetCompany(context.Context, int) (domain.Company, error)
	UpdateCompanyLogo(context.Context, int, string) error
	CreateCompany(context.Context, int, domain.Company) (domain.Company, error)
	UpdateCompany(context.Context, domain.Company) error

	RecordAccountsExport(ctx context.Context, actorUserID, companyID, rows int) error

	// System administrators can manage companies and company access globally.
	AssignCompanyAdminByEmail(
		context.Context,
		int,
		int,
		string,
	) error

	// CreateInvitedAccount creates a passwordless user (status "invited") with an
	// inactive employee membership and a hashed invitation token. The role is
	// always "employee", whatever the input says.
	CreateInvitedAccount(
		ctx context.Context,
		actorUserID, companyID int,
		input domain.AccountInput,
		tokenHash string,
		expiresAt time.Time,
	) (domain.Account, error)

	// ActivateInvitedAccount activates the membership and employee card after
	// the invitation was delivered.
	ActivateInvitedAccount(ctx context.Context, actorUserID, companyID, userID int) error
	// ReactivateAccount turns an inactive membership of an existing user
	// (one who already has a password) back on.
	ReactivateAccount(ctx context.Context, actorUserID, companyID, userID int) error

	ImportLookup(ctx context.Context, companyID int, emails []string) (ImportLookup, error)
	SaveImportBatch(ctx context.Context, id string, companyID, actorUserID int, payload []byte, expiresAt time.Time) error
	ImportBatch(ctx context.Context, id string, companyID, actorUserID int) ([]byte, error)
	// ApplyImport claims the batch and applies all operations in one transaction.
	ApplyImport(
		ctx context.Context,
		actorUserID, companyID int,
		batchID string,
		ops []ImportOp,
	) ([]ImportApplied, error)

	CompanySettings(ctx context.Context, companyID int) (domain.CompanySettings, error)
	SaveCompanySettings(ctx context.Context, updatedBy string, settings domain.CompanySettings) error

	// Notification templates of a company. NotificationTemplate returns the
	// saved row and whether it exists; a missing row means the default text.
	NotificationTemplates(ctx context.Context, companyID int) ([]domain.NotificationTemplate, error)
	NotificationTemplate(ctx context.Context, companyID int, kind string) (domain.NotificationTemplate, bool, error)
	SaveNotificationTemplate(
		ctx context.Context,
		actorUserID, companyID int,
		kind, subject, body string,
	) error

	// CompanyLinks manages the internal websites shown in the sidebar Links
	// widget. Links are scoped to one company and ordered by creation.
	CompanyLinks(ctx context.Context, companyID int) ([]domain.CompanyLink, error)
	CreateCompanyLink(
		ctx context.Context,
		actorUserID, companyID int,
		title, linkURL string,
	) (domain.CompanyLink, error)
	UpdateCompanyLink(
		ctx context.Context,
		actorUserID, companyID, linkID int,
		title, linkURL string,
	) error
	DeleteCompanyLink(ctx context.Context, actorUserID, companyID, linkID int) error

	// LoginPolicy returns the company password-lockout policy (defaults when
	// the company has not saved one yet).
	LoginPolicy(ctx context.Context, companyID int) (domain.LoginPolicy, error)
	SaveLoginPolicy(ctx context.Context, companyID int, updatedBy string, policy domain.LoginPolicy) error
	// PasswordLoginStatus returns the failed-password state of an active
	// member of the company. LockedUntil is zero when not locked.
	PasswordLoginStatus(ctx context.Context, companyID int, email string, now time.Time) (domain.PasswordLoginStatus, error)
	// RegisterPasswordLoginFailure increments the failed-password counter and
	// starts a lock when maxAttempts is reached. Returned status is locked
	// when the threshold was reached or an existing lock is still active.
	RegisterPasswordLoginFailure(ctx context.Context, companyID int, email string, maxAttempts int, lockout time.Duration, now time.Time) (domain.PasswordLoginStatus, error)
	// ClearPasswordLoginFailures resets the counter after successful password
	// sign-in.
	ClearPasswordLoginFailures(ctx context.Context, companyID, userID int) error
	CompanyHostByName(ctx context.Context, host string) (domain.CompanyHost, bool, error)
	CompanyHosts(ctx context.Context, companyID int) ([]domain.CompanyHost, error)
	// SetCompanyHost replaces the host of the given kind; an empty host removes it.
	SetCompanyHost(ctx context.Context, companyID int, kind, host string) error

	LoginTarget(ctx context.Context, email string, companyID int) (LoginTarget, error)
	CreateLoginLink(ctx context.Context, userID, companyID int, tokenHash string, now, expiresAt time.Time, cooldown time.Duration) error
	LoginLinkValid(ctx context.Context, tokenHash string, now time.Time) error
	ConsumeLoginLink(ctx context.Context, tokenHash string, now time.Time) (userID, companyID int, err error)
	ReissueInvitation(ctx context.Context, companyID, userID int, tokenHash string, now, expiresAt time.Time, cooldown time.Duration) error
	PeekInvitation(ctx context.Context, tokenHash string, now time.Time) (InvitationInfo, error)
	AcceptInvitation(ctx context.Context, tokenHash, passwordHash string, now time.Time) (userID, companyID int, err error)
	MarkSessionViaLink(ctx context.Context, sessionToken string) error
	SessionViaLink(ctx context.Context, sessionToken string) (bool, error)
	SetOwnPassword(ctx context.Context, userID int, sessionToken, passwordHash string) error

	OffboardingTemplates(ctx context.Context, companyID int) ([]domain.OffboardingTemplate, error)
	OffboardingTemplate(ctx context.Context, companyID, templateID int) (domain.OffboardingTemplate, error)
	CreateOffboardingTemplate(ctx context.Context, actorUserID, companyID int, input domain.OffboardingTemplateInput) (domain.OffboardingTemplate, error)
	UpdateOffboardingTemplate(ctx context.Context, actorUserID, companyID, templateID int, input domain.OffboardingTemplateUpdate) (domain.OffboardingTemplate, error)
	DeleteOffboardingTemplate(ctx context.Context, companyID, templateID int) error

	MoveOffboardingTemplateSigner(
		ctx context.Context,
		companyID, templateID, positionID int,
		direction string,
	) error

	ActiveEmployeesByPosition(
		ctx context.Context,
		companyID, positionID int,
	) ([]domain.OffboardingSheetEmployee, error)

	ActiveServiceAccountsByEmployee(
		ctx context.Context,
		companyID, employeeID int,
	) ([]domain.OffboardingSheetServiceOption, error)

	ActiveEmployees(
		ctx context.Context,
		companyID int,
	) ([]domain.OffboardingSheetEmployee, error)

	OffboardingSheetEmployee(
		ctx context.Context,
		companyID, employeeID int,
	) (domain.OffboardingSheetEmployee, error)

	ServicePrimarySignerPosition(
		ctx context.Context,
		companyID, serviceID int,
	) (domain.Position, error)

	EmployeeCard(
		ctx context.Context,
		companyID, employeeID int,
	) (domain.EmployeeCard, error)

	UpdateEmployeeLastWorkDay(
		ctx context.Context,
		actorUserID, companyID, employeeID int,
		lastWorkDay string,
	) error

	// CalendarSettings returns company calendar options and whether they were
	// explicitly saved. The caller may apply a global default when found is false.
	CalendarSettings(ctx context.Context, companyID int) (domain.CalendarSettings, bool, error)
	SaveCalendarSettings(ctx context.Context, actorUserID int, settings domain.CalendarSettings) error

	// CalendarDays returns holidays and production-calendar overrides in the
	// inclusive [from, to] date range.
	CalendarDays(ctx context.Context, companyID int, from, to string) ([]domain.CalendarDay, error)
	CalendarDay(ctx context.Context, companyID, dayID int) (domain.CalendarDay, error)
	SaveCalendarDay(ctx context.Context, actorUserID, companyID int, input domain.CalendarDayInput) (domain.CalendarDay, error)
	DeleteCalendarDay(ctx context.Context, actorUserID, companyID, dayID int) error

	// CalendarEvents returns all company-wide and personal events of the
	// company in the inclusive [from, to] date range. Colleagues' personal
	// events are included so their presence is visible; callers must mask
	// hidden personal details before rendering them to another user.
	CalendarEvents(ctx context.Context, companyID, userID int, from, to string) ([]domain.CalendarEvent, error)
	CalendarEvent(ctx context.Context, companyID, userID, eventID int) (domain.CalendarEvent, error)
	// CreateCalendarEvent stores an event. Personal events belong to the
	// actor; company-wide layers have no owner.
	CreateCalendarEvent(
		ctx context.Context,
		actorUserID, companyID int,
		input domain.CalendarEventInput,
	) (domain.CalendarEvent, error)
	// UpdateCalendarEvent updates an event that currently belongs to
	// currentOwnerUserID (0 for company-wide events) and moves it to the owner
	// implied by the new kind.
	UpdateCalendarEvent(
		ctx context.Context,
		actorUserID, companyID, currentOwnerUserID, eventID int,
		input domain.CalendarEventInput,
	) (domain.CalendarEvent, error)
	DeleteCalendarEvent(ctx context.Context, actorUserID, companyID, userID, eventID int) error

	// CalendarBookings returns car and meeting-room bookings in the inclusive
	// [from, to] date range, ordered by date and start time.
	CalendarBookings(ctx context.Context, companyID int, from, to string) ([]domain.CalendarBooking, error)
	CalendarBooking(ctx context.Context, companyID, bookingID int) (domain.CalendarBooking, error)
	// CreateCalendarBooking stores a booking owned by actorUserID.
	CreateCalendarBooking(
		ctx context.Context,
		actorUserID, companyID int,
		input domain.CalendarBookingInput,
	) (domain.CalendarBooking, error)
	// UpdateCalendarBooking changes the resource, date, time, companion flag
	// and route of a booking; the original booker is preserved.
	UpdateCalendarBooking(
		ctx context.Context,
		actorUserID, companyID, bookingID int,
		input domain.CalendarBookingInput,
	) (domain.CalendarBooking, error)
	DeleteCalendarBooking(ctx context.Context, actorUserID, companyID, bookingID int) error

	// DutyAssignments returns duty shifts overlapping the inclusive [from, to]
	// date range, ordered by date and employee.
	DutyAssignments(ctx context.Context, companyID int, from, to string) ([]domain.DutyAssignment, error)
	// DutyAssignmentsManagement returns all duty shifts of a company ordered
	// by date for the management page.
	DutyAssignmentsManagement(ctx context.Context, companyID int) ([]domain.DutyAssignment, error)
	DutyAssignment(ctx context.Context, companyID, assignmentID int) (domain.DutyAssignment, error)
	// CreateDutyAssignment stores a duty shift and records its history and
	// audit entry atomically.
	CreateDutyAssignment(
		ctx context.Context,
		actorUserID, companyID int,
		input domain.DutyAssignmentInput,
	) (domain.DutyAssignment, error)
	// UpdateDutyAssignment changes EmployeeID, DateStart, DateEnd and Note of
	// a duty shift and records the previous and new values in the history.
	UpdateDutyAssignment(
		ctx context.Context,
		actorUserID, companyID, assignmentID int,
		input domain.DutyAssignmentInput,
	) (domain.DutyAssignment, error)
	DeleteDutyAssignment(ctx context.Context, actorUserID, companyID, assignmentID int) error
	// DutyHistory returns all duty history entries of a company, newest first.
	DutyHistory(ctx context.Context, companyID int) ([]domain.DutyHistoryEntry, error)

	// VacationSettings returns company planning options and whether they were
	// explicitly saved. The caller applies the global defaults when found is false.
	VacationSettings(ctx context.Context, companyID int) (domain.VacationSettings, bool, error)
	SaveVacationSettings(ctx context.Context, actorUserID int, settings domain.VacationSettings) error
	// VacationEmployees returns all active employees of a company.
	VacationEmployees(ctx context.Context, companyID int) ([]domain.VacationEmployee, error)
	// VacationEmployeeByUser resolves the active employee record of one user.
	VacationEmployeeByUser(ctx context.Context, companyID, userID int) (domain.VacationEmployee, error)
	// VacationPeriods returns periods of one company, optionally filtered by
	// year and employee (zero means all). Cancelled periods are included so
	// management screens and the history can show them.
	VacationPeriods(ctx context.Context, companyID, year, employeeID int) ([]domain.VacationPeriod, error)
	VacationPeriod(ctx context.Context, companyID, periodID int) (domain.VacationPeriod, error)
	// CreateVacationPeriod stores a planned period. Overlapping active periods
	// of the same employee are rejected.
	CreateVacationPeriod(
		ctx context.Context,
		actorUserID, companyID, employeeID int,
		input domain.VacationPeriodInput,
	) (domain.VacationPeriod, error)
	UpdateVacationPeriod(
		ctx context.Context,
		actorUserID, companyID, employeeID, periodID int,
		input domain.VacationPeriodInput,
	) (domain.VacationPeriod, error)
	DeleteVacationPeriod(ctx context.Context, actorUserID, companyID, employeeID, periodID int) error
	// DeleteVacationPeriodByAdmin cancels any non-cancelled period of a company
	// regardless of employee, year or workflow status. It is reserved for
	// administrators fixing import mistakes and preserves history and audit.
	DeleteVacationPeriodByAdmin(ctx context.Context, actorUserID, companyID, periodID int) error
	// FixVacationPeriods approves planned periods in one operation and returns
	// the number of fixed periods.
	FixVacationPeriods(ctx context.Context, actorUserID, companyID int, periodIDs []int) (int, error)
	RequestVacationChange(
		ctx context.Context,
		actorUserID, companyID, employeeID, periodID int,
		input domain.VacationChangeInput,
	) error
	RequestVacationCancel(
		ctx context.Context,
		actorUserID, companyID, employeeID, periodID int,
		comment string,
	) error
	// ResolveVacationRequest approves or rejects a pending change/cancel request.
	ResolveVacationRequest(
		ctx context.Context,
		actorUserID, companyID, periodID int,
		approve bool,
		comment string,
	) error
	// ConfirmVacationPeriod confirms an approved period and, when the dates were
	// not moved, copies the planned dates into the actual dates.
	ConfirmVacationPeriod(ctx context.Context, actorUserID, companyID, employeeID, periodID int) error
	VacationHistory(ctx context.Context, companyID, periodID int) ([]domain.VacationHistoryEntry, error)
	// VacationEmployeeRefsByEmail resolves active employees by login email or
	// work email. Both keys are lowercase; the returned map is keyed by every
	// email that matched.
	VacationEmployeeRefsByEmail(
		ctx context.Context,
		companyID int,
		emails []string,
	) (map[string]domain.VacationEmployee, error)

	// IsInitialized reports whether the database already contains at least one
	// user or company. It is used to prevent repeated first-run initialization.
	IsInitialized(context.Context) (bool, error)

	// InitializeWorkspace creates the first company, optional department,
	// system administrator and company administrator atomically.
	InitializeWorkspace(
		context.Context,
		domain.WorkspaceInitInput,
		string,
	) (int, error)

	Close() error
}
