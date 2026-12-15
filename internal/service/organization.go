package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

var ErrOrganizationInvalid = errors.New("organization data is invalid")

type OrganizationService struct {
	store repository.Store
}

func NewOrganizationService(store repository.Store) *OrganizationService {
	return &OrganizationService{store: store}
}

func (s *OrganizationService) List(ctx context.Context) ([]domain.Company, error) {
	return s.store.ListCompanies(ctx)
}

func (s *OrganizationService) Get(ctx context.Context, id int) (domain.Company, error) {
	return s.store.GetCompany(ctx, id)
}

func (s *OrganizationService) Create(ctx context.Context, creatorUserID int, c domain.Company) (domain.Company, error) {
	c = normalizeCompany(c)
	if err := validateCompany(c); err != nil {
		return domain.Company{}, err
	}

	return s.store.CreateCompany(ctx, creatorUserID, c)
}

func (s *OrganizationService) Update(ctx context.Context, c domain.Company) error {
	c = normalizeCompany(c)
	if err := validateCompany(c); err != nil {
		return err
	}

	return s.store.UpdateCompany(ctx, c)
}

func normalizeCompany(c domain.Company) domain.Company {
	c.Name = strings.TrimSpace(c.Name)
	c.LogoText = strings.TrimSpace(c.LogoText)
	c.TimeZone = strings.TrimSpace(c.TimeZone)
	c.DefaultTheme = strings.TrimSpace(c.DefaultTheme)

	if c.LogoText == "" && c.Name != "" {
		c.LogoText = strings.ToUpper(string([]rune(c.Name)[0:1]))
	}
	if c.TimeZone == "" {
		c.TimeZone = "UTC"
	}
	if c.DefaultTheme == "" {
		c.DefaultTheme = domain.DefaultThemeCode
	}

	return c
}

func validateCompany(c domain.Company) error {
	if c.ID < 0 {
		return ErrOrganizationInvalid
	}
	if len(c.Name) < 2 || len(c.Name) > 120 {
		return ErrOrganizationInvalid
	}
	if len(c.LogoText) > 4 {
		return ErrOrganizationInvalid
	}
	if _, err := time.LoadLocation(c.TimeZone); err != nil {
		return ErrOrganizationInvalid
	}
	if !domain.ValidTheme(c.DefaultTheme) {
		return ErrOrganizationInvalid
	}

	return nil
}
