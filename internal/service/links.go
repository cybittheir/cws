package service

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"unicode/utf8"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

// CompanyLinks returns the internal websites of a company in display order.
func (s *SettingsService) CompanyLinks(
	ctx context.Context,
	companyID int,
) ([]domain.CompanyLink, error) {
	return s.store.CompanyLinks(ctx, companyID)
}

// AddCompanyLink validates and stores a new internal website of a company.
func (s *SettingsService) AddCompanyLink(
	ctx context.Context,
	actorUserID, companyID int,
	title, rawURL string,
) (domain.CompanyLink, error) {
	title, linkURL, err := validateCompanyLink(title, rawURL)
	if err != nil {
		return domain.CompanyLink{}, err
	}

	return s.store.CreateCompanyLink(ctx, actorUserID, companyID, title, linkURL)
}

// UpdateCompanyLink changes the title and address of a company website.
func (s *SettingsService) UpdateCompanyLink(
	ctx context.Context,
	actorUserID, companyID, linkID int,
	title, rawURL string,
) error {
	title, linkURL, err := validateCompanyLink(title, rawURL)
	if err != nil {
		return err
	}

	if err := s.store.UpdateCompanyLink(
		ctx, actorUserID, companyID, linkID, title, linkURL,
	); err != nil {
		if errors.Is(err, repository.ErrCompanyLinkNotFound) {
			return settingsError("Ссылка не найдена.")
		}

		return err
	}

	return nil
}

// DeleteCompanyLink removes a company website from the sidebar widget.
func (s *SettingsService) DeleteCompanyLink(
	ctx context.Context,
	actorUserID, companyID, linkID int,
) error {
	if err := s.store.DeleteCompanyLink(ctx, actorUserID, companyID, linkID); err != nil {
		if errors.Is(err, repository.ErrCompanyLinkNotFound) {
			return settingsError("Ссылка не найдена.")
		}

		return err
	}

	return nil
}

func validateCompanyLink(title, rawURL string) (string, string, error) {
	title = strings.Join(strings.Fields(title), " ")
	if title == "" {
		return "", "", settingsError("Укажите название ссылки.")
	}
	if utf8.RuneCountInString(title) > domain.CompanyLinkTitleMaxLen {
		return "", "", settingsError("Название ссылки не должно превышать 120 символов.")
	}

	linkURL := strings.TrimSpace(rawURL)
	if linkURL == "" {
		return "", "", settingsError("Укажите адрес сайта.")
	}
	if utf8.RuneCountInString(linkURL) > domain.CompanyLinkURLMaxLen {
		return "", "", settingsError("Адрес сайта слишком длинный.")
	}
	if strings.ContainsAny(linkURL, " \t\r\n") {
		return "", "", settingsError("Адрес сайта не должен содержать пробелы и переводы строк.")
	}

	parsed, err := url.ParseRequestURI(linkURL)
	if err != nil || parsed.Host == "" {
		return "", "", settingsError("Укажите полный адрес сайта с http:// или https://, например https://wiki.example.com.")
	}

	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", "", settingsError("Адрес сайта должен начинаться с http:// или https://.")
	}

	return title, linkURL, nil
}
