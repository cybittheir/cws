package service

import (
	"context"
	"errors"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

var ErrOffboardingTemplateInvalid = errors.New("invalid offboarding template")

type OffboardingTemplateService struct {
	store repository.Store
}

func NewOffboardingTemplateService(store repository.Store) *OffboardingTemplateService {
	return &OffboardingTemplateService{store: store}
}

func (s *OffboardingTemplateService) List(
	ctx context.Context,
	session domain.SessionContext,
) ([]domain.OffboardingTemplate, error) {
	return s.store.OffboardingTemplates(ctx, session.ActiveCompanyID)
}

func (s *OffboardingTemplateService) Get(
	ctx context.Context,
	session domain.SessionContext,
	templateID int,
) (domain.OffboardingTemplate, error) {
	return s.store.OffboardingTemplate(
		ctx,
		session.ActiveCompanyID,
		templateID,
	)
}

func (s *OffboardingTemplateService) Create(
	ctx context.Context,
	session domain.SessionContext,
	input domain.OffboardingTemplateInput,
) (domain.OffboardingTemplate, error) {
	if err := validateOffboardingTemplateInput(input.PositionIDs); err != nil {
		return domain.OffboardingTemplate{}, err
	}

	return s.store.CreateOffboardingTemplate(
		ctx,
		session.User.ID,
		session.ActiveCompanyID,
		input,
	)
}

func (s *OffboardingTemplateService) Update(
	ctx context.Context,
	session domain.SessionContext,
	templateID int,
	input domain.OffboardingTemplateUpdate,
) (domain.OffboardingTemplate, error) {
	if err := validateOffboardingTemplateInput(input.PositionIDs); err != nil {
		return domain.OffboardingTemplate{}, err
	}

	return s.store.UpdateOffboardingTemplate(
		ctx,
		session.User.ID,
		session.ActiveCompanyID,
		templateID,
		input,
	)
}

func (s *OffboardingTemplateService) Delete(
	ctx context.Context,
	session domain.SessionContext,
	templateID int,
) error {
	return s.store.DeleteOffboardingTemplate(
		ctx,
		session.ActiveCompanyID,
		templateID,
	)
}

func validateOffboardingTemplateInput(positionIDs []int) error {
	seen := make(map[int]bool)

	for _, positionID := range positionIDs {
		if positionID <= 0 {
			return ErrOffboardingTemplateInvalid
		}
		if seen[positionID] {
			return ErrOffboardingTemplateInvalid
		}
		seen[positionID] = true
	}

	return nil
}
