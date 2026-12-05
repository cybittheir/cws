package repository

import (
	"errors"
	"fmt"
	"time"
)

var ErrImportBatchNotFound = errors.New("import batch not found or expired")

type ImportEmployeeRef struct {
	EmployeeID int
	UserID     int // 0 when the employee card has no account
}

// ImportLookup tells the import planner what already exists. Keys are lower-cased.
type ImportLookup struct {
	UsersByLogin         map[string]int
	EmployeesByWorkEmail map[string]ImportEmployeeRef
}

type ImportOpKind string

const (
	ImportOpCreate ImportOpKind = "create"
	ImportOpUpdate ImportOpKind = "update"
	ImportOpLink   ImportOpKind = "link"
)

// ImportOp is one confirmed import operation. For updates, empty strings mean
// "keep the current value"; the department changes only when SetDepartment is set.
type ImportOp struct {
	Kind   ImportOpKind
	Line   int
	UserID int

	LastName      string
	FirstName     string
	MiddleName    string
	Position      string
	WorkEmail     string
	InternalPhone string
	MobilePhone   string
	City          string

	DepartmentID  int
	SetDepartment bool

	TokenHash string
	ExpiresAt time.Time
}

type ImportApplied struct {
	Line     int
	Kind     ImportOpKind
	UserID   int
	Warnings []string
}

// ImportApplyError points to the import line that made the transaction fail.
type ImportApplyError struct {
	Line int
	Err  error
}

func (e *ImportApplyError) Error() string {
	return fmt.Sprintf("import line %d: %v", e.Line, e.Err)
}

func (e *ImportApplyError) Unwrap() error { return e.Err }
