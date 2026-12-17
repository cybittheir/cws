package domain

// Tag is a company-scoped label that can be assigned to employees.
// The position counters are kept for a possible future assignment to
// positions, the schema already supports position links.
type Tag struct {
	ID        int
	CompanyID int
	Name      string
	Employees int
	Positions int
}
