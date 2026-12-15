package domain

type OffboardingSheetEmployee struct {
	ID       int
	FullName string
	Position string
}

type OffboardingSheetSignerOption struct {
	Position  Position
	Employees []OffboardingSheetEmployee
}

type OffboardingSheetServiceOption struct {
	ServiceID      int
	ServiceName    string
	SignerPosition Position
	Employees      []OffboardingSheetEmployee
}

type OffboardingSheetDraft struct {
	Template       OffboardingTemplate
	Employee       OffboardingSheetEmployee
	PrimarySigners []OffboardingSheetSignerOption
	Services       []OffboardingSheetServiceOption
}

type OffboardingSheetRow struct {
	EmployeeID   int
	EmployeeName string
	PositionName string
	Services     []string
}

type OffboardingSheet struct {
	TemplateName     string
	EmployeeName     string
	EmployeePosition string
	Rows             []OffboardingSheetRow
}

type EmployeeCard struct {
	Employee   Employee
	User       User
	Department string
}
