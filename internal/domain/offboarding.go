package domain

import "time"

type OffboardingTemplate struct {
	ID              int
	CompanyID       int
	Name            string
	CreatedByUserID int
	UpdatedByUserID int
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Items           []OffboardingTemplateItem
}

type OffboardingTemplateItem struct {
	ID           int
	TemplateID   int
	PositionID   int
	PositionName string
	SortOrder    int
}

type OffboardingTemplateInput struct {
	Name        string
	PositionIDs []int
}

type OffboardingTemplateUpdate struct {
	Name        string
	PositionIDs []int
}
