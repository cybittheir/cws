package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

var ErrOrganizationInvalid = errors.New("organization data is invalid")

// OrganizationError explains which organization field is invalid. The message
// is safe to show to the administrator; errors.Is still matches
// ErrOrganizationInvalid through Unwrap.
type OrganizationError struct {
	Message string
}

func (e *OrganizationError) Error() string { return e.Message }

func (e *OrganizationError) Unwrap() error { return ErrOrganizationInvalid }

func organizationError(message string) error {
	return &OrganizationError{Message: message}
}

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

	// Names and logo letters are user-visible text, so the limits are counted
	// in characters rather than bytes: a Cyrillic letter takes two bytes and
	// must not count as two characters.
	if nameLength := utf8.RuneCountInString(c.Name); nameLength < 2 || nameLength > 120 {
		return organizationError("название организации: от 2 до 120 символов")
	}
	if utf8.RuneCountInString(c.LogoText) > 4 {
		return organizationError("буква логотипа: не больше 4 символов")
	}
	if _, err := time.LoadLocation(c.TimeZone); err != nil {
		return organizationError(fmt.Sprintf(
			"неизвестный часовой пояс %q: укажите, например, Europe/Moscow",
			c.TimeZone,
		))
	}
	if !domain.ValidTheme(c.DefaultTheme) {
		return organizationError("выберите тему оформления из списка")
	}

	return nil
}
