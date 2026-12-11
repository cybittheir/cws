package domain

import "time"

type OffboardingTemplate struct {
	ID              int
	CompanyID       int
	TemplateName    string
	Comment         string
	CreatedByUserID int
	UpdatedByUserID int
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Signers         []OffboardingTemplateSigner
}

type OffboardingTemplateSigner struct {
	ID         int
	TemplateID int
	PositionID int
	SortOrder  int
}

type OffboardingTemplateInput struct {
	TemplateName string
	Comment      string
	PositionIDs  []int
}

type OffboardingTemplateUpdate struct {
	TemplateName string
	Comment      string
	PositionIDs  []int
}
