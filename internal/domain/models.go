package domain

import (
	"strings"
	"time"
)

type Role string

const (
	RoleSystemAdmin       Role = "system_admin"
	RoleCompanyAdmin      Role = "company_admin"
	RoleHR                Role = "hr"
	RoleDepartmentManager Role = "department_manager"
	RoleEmployee          Role = "employee"
	ServiceKindExternal        = "external"
	ServiceKindInternal        = "internal"

	ServiceAccountActive = "active"
	ServiceAccountClosed = "closed"
)

// Service is a system for which employees get separate accounts.
type Service struct {
	ID          int
	CompanyID   int
	Name        string
	Description string
	Kind        string
	Active      bool
	// ServiceSigners order responsible positions and their priority.
	Signers        []ServiceSigner
	IsEmailService bool
}

// ServiceSigner links a service to a position; the lower Priority wins.
type ServiceSigner struct {
	ServiceID    int
	PositionID   int
	PositionName string
	Priority     int
}

// ServiceAccount records one account of an employee in a service.
type ServiceAccount struct {
	ID              int
	CompanyID       int
	ServiceID       int
	ServiceName     string
	EmployeeID      int
	Login           string
	Note            string
	EmployeeName    string
	DepartmentID    int
	DepartmentName  string
	CreatedByName   string
	Status          string
	CreatedByUserID int
	CreatedAt       string
	ClosedAt        string
}

// DepartmentOption is a department entry for filter dropdowns.
type DepartmentOption struct {
	ID   int
	Name string
}

// ServiceSummary holds the catalog figures shown next to a service.
type ServiceSummary struct {
	ActiveAccounts  int
	PrimarySigner   string
	PrimaryPosition string
}

// User is a global account and personal profile. It is not scoped to one company.
type User struct {
	ID               int
	Email            string
	PasswordHash     string
	Name             string
	AvatarImage      string
	FirstName        string
	LastName         string
	MiddleName       string
	City             string
	MobilePhone      string
	PersonalEmail    string
	TelegramUsername string
	TelegramChatID   string
	Birthday         string
	ShowBirthday     bool
	Theme            string
	// Calendar digest subscriptions are split by layer and are off by default.
	CalendarDigestBirthdays bool
	CalendarDigestHolidays  bool
	CalendarDigestVacations bool
	// Delivery channels of the calendar digests. All channels are off by
	// default; Telegram may turn on after the bot is connected.
	CalendarDigestEmail      bool
	CalendarDigestTelegram   bool
	CalendarDigestMattermost bool
	// TelegramRegisteredAt is set only when the employee completed Telegram
	// bot registration. A legacy chat id without this timestamp is not treated
	// as a connected bot.
	TelegramRegisteredAt string
	// CalendarHiddenLayers is a comma-separated list of hidden calendar layers.
	CalendarHiddenLayers string
	// SidebarWidgetsEnabled shows the sidebar widgets (birthdays, vacations,
	// links). It is a personal setting independent of the calendar layers and
	// is enabled by default.
	SidebarWidgetsEnabled bool
	// DutyDepartmentFilterSet reports whether the user explicitly chose which
	// departments' duties to show. Until then the user's own department is
	// selected by default.
	DutyDepartmentFilterSet bool
	// DutyDepartmentIDs are the selected department IDs of the duty calendar
	// filter when DutyDepartmentFilterSet is true.
	DutyDepartmentIDs []int
	// Duty notification subscriptions. All are off by default.
	DutyNotifyDayBefore       bool
	DutyNotifyHourBefore      bool
	DutyNotifyDepartmentDaily bool
	Memberships               []Membership
}

// TelegramBotConnected reports whether the employee completed the Telegram
// bot registration and the chat id is stored.
func (u User) TelegramBotConnected() bool {
	return strings.TrimSpace(u.TelegramChatID) != "" &&
		strings.TrimSpace(u.TelegramRegisteredAt) != ""
}

// Membership describes a user's access and role in one company.
type Membership struct {
	CompanyID   int    `json:"company_id"`
	CompanyName string `json:"company_name"`
	Role        Role   `json:"role"`
	Active      bool   `json:"active"`
}

// UserSearchResult is a user found by the account-linking search.
type UserSearchResult struct {
	ID          int          `json:"id"`
	Email       string       `json:"email"`
	Name        string       `json:"name"`
	FirstName   string       `json:"first_name"`
	LastName    string       `json:"last_name"`
	MiddleName  string       `json:"middle_name"`
	Memberships []Membership `json:"memberships"`
}

// Employee is a company-scoped work profile. Personal profile data belongs to User.
type Employee struct {
	ID                  int
	UserID              int
	CompanyID           int
	Position            string
	PositionID          int
	PositionRank        int
	WorkEmail           string
	InternalPhone       string
	MattermostUsername  string
	ShowPersonalEmail   bool
	ShowInDirectory     bool
	PrimaryDepartmentID int
	Role                Role
	Status              string
	Version             int
	DateHired           time.Time
	LastWorkDay         string
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

// BirthdayText returns the birthday as ДД.ММ.ГГГГ for forms and pages.
// It never includes anything but the stored date; empty when no date is set.
func (u User) BirthdayText() string {
	date, err := time.Parse("2006-01-02", u.Birthday)
	if err != nil {
		return ""
	}

	return date.Format("02.01.2006")
}

// FullName builds a display name from the user's personal profile.
func (e Employee) FullName(u User) string {
	if u.MiddleName == "" {
		return u.LastName + " " + u.FirstName
	}

	return u.LastName + " " + u.FirstName + " " + u.MiddleName
}

// Department is a company-scoped organizational unit.
// Department is a company-scoped organizational unit.
type Department struct {
	ID             int
	CompanyID      int
	ParentID       int
	Name           string
	Path           string
	Depth          int
	SortOrder      int
	HeadEmployeeID int
	// DutyShiftStart and DutyShiftEnd configure the duty shift time of the
	// department. Both are optional, see DutyShift.
	DutyShiftStart string
	DutyShiftEnd   string
}

// Account is the administrative representation of a user in one company.
// A user can have a different membership role and status in another company.
type Account struct {
	UserID             int
	EmployeeID         int
	CompanyID          int
	Email              string
	FirstName          string
	LastName           string
	MiddleName         string
	FullName           string
	AvatarImage        string
	IsSysadmin         bool
	Position           string
	PositionID         int
	City               string
	WorkEmail          string
	InternalPhone      string
	MobilePhone        string
	PersonalEmail      string
	ShowPersonalEmail  bool
	ShowInDirectory    bool
	TelegramUsername   string
	MattermostUsername string
	DepartmentID       int
	Department         string
	Role               Role
	Active             bool
}

// AccountInput contains the fields an administrator can manage for one company.
// Password is accepted only while creating a user or resetting a password.
// It must be converted to a bcrypt hash before database storage.
type AccountInput struct {
	Email              string
	FirstName          string
	LastName           string
	MiddleName         string
	PositionID         int
	City               string
	WorkEmail          string
	InternalPhone      string
	MobilePhone        string
	PersonalEmail      string
	ShowPersonalEmail  bool
	ShowInDirectory    bool
	IsSysadmin         bool
	TelegramUsername   string
	MattermostUsername string
	DepartmentID       int
	Role               Role
	Active             bool
	Password           string
}

// Company is an organization that can contain employees and memberships.
type Company struct {
	ID       int
	Name     string
	LogoText string
	// LogoImage is a path relative to the configured uploads directory. It is
	// empty when the organization uses the text mark instead of a PNG logo.
	LogoImage    string
	TimeZone     string
	DefaultTheme string
	HasAdmin     bool
}

// SessionContext contains the authenticated user and the company selected
// in the current session. The active company is owned by the session, not User.
type SessionContext struct {
	User            User
	ActiveCompanyID int
	Company         *Company
	Membership      *Membership
	IsSystemAdmin   bool
}

// DirectoryEntry combines a global user profile with a company-scoped
// employee record for directory and profile views.
type DirectoryEntry struct {
	User     User
	Employee Employee
}

// WorkspaceInitInput contains data collected during first-run initialization.
type WorkspaceInitInput struct {
	CompanyName    string
	CompanyLogo    string
	TimeZone       string
	DepartmentName string
	AdminEmail     string
	AdminFirstName string
	AdminLastName  string
	AdminPassword  string
}

// Label is the role name shown in the interface.
func (r Role) Label() string {
	switch r {
	case RoleSystemAdmin:
		return "Системный администратор"
	case RoleCompanyAdmin:
		return "Администратор"
	case RoleHR:
		return "Менеджер"
	case RoleDepartmentManager:
		return "Координатор"
	case RoleEmployee:
		return "Пользователь"
	default:
		return string(r)
	}
}

// Description explains the access granted by the role for hints in the
// account form.
func (r Role) Description() string {
	switch r {
	case RoleSystemAdmin:
		return "Полный доступ к управлению установкой, компаниями, доменами и системными настройками."
	case RoleCompanyAdmin:
		return "Управление сотрудниками, подразделениями, ролями, доступом, календарями и настройками своей компании."
	case RoleHR:
		return "Кадровые данные сотрудников, приглашения, учётные записи, теги, справочник и график дежурств."
	case RoleDepartmentManager:
		return "Руководство назначенными подразделениями: график отпусков, согласование отпусков подчинённых и дежурства сотрудников этих подразделений."
	case RoleEmployee:
		return "Свой профиль, справочник, календарь, личные события, отпуска и рассылки."
	default:
		return ""
	}
}
