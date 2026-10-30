package domain

import "time"

type Role string

const (
	RoleSystemAdmin       Role = "system_admin"
	RoleCompanyAdmin      Role = "company_admin"
	RoleHR                Role = "hr"
	RoleDepartmentManager Role = "department_manager"
	RoleEmployee          Role = "employee"
)

type User struct {
	ID              int
	Email           string
	Name            string
	ActiveCompanyID int
	Theme           string
	Memberships     []Membership
}

type Membership struct {
	CompanyID   int
	CompanyName string
	Role        Role
	Active      bool
}

type Employee struct {
	ID                                                                                                                                          int
	CompanyID                                                                                                                                   int
	FirstName, LastName, MiddleName, Position, City, InternalPhone, MobilePhone, WorkEmail, PersonalEmail, TelegramUsername, MattermostUsername string
	ShowPersonalEmail                                                                                                                           bool
	PrimaryDepartmentID                                                                                                                         int
	Role                                                                                                                                        Role
	Version                                                                                                                                     int
	DateHired                                                                                                                                   time.Time
}

func (e Employee) FullName() string {
	if e.MiddleName == "" {
		return e.LastName + " " + e.FirstName
	}
	return e.LastName + " " + e.FirstName + " " + e.MiddleName
}

type Department struct {
	ID        int
	CompanyID int
	Path      string
	SortOrder int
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
	Position           string
	City               string
	WorkEmail          string
	InternalPhone      string
	MobilePhone        string
	PersonalEmail      string
	ShowPersonalEmail  bool
	TelegramUsername   string
	MattermostUsername string
	DepartmentID       int
	Department         string
	Role               Role
	Active             bool
}

// AccountInput contains the allowed administrator-managed fields.
// Password is accepted only while creating a user or resetting a password.
// It must be converted to a bcrypt hash before database storage.
type AccountInput struct {
	Email              string
	FirstName          string
	LastName           string
	MiddleName         string
	Position           string
	City               string
	WorkEmail          string
	InternalPhone      string
	MobilePhone        string
	PersonalEmail      string
	ShowPersonalEmail  bool
	TelegramUsername   string
	MattermostUsername string
	DepartmentID       int
	Role               Role
	Active             bool
	Password           string
}

// Company is an organization that can contain employees and memberships.
// Company is an organization available in the workspace.
type Company struct {
	ID           int
	Name         string
	LogoText     string
	TimeZone     string
	DefaultTheme string
}
