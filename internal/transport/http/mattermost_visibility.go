package http

import (
	"context"
	"net/url"
	"strings"

	"corporate-workspace/internal/domain"
)

// companyMattermostSettings returns the Mattermost integration of a company.
// Errors are logged and treated as not configured so a broken settings row
// never hides the rest of the page.
func (h *Handler) companyMattermostSettings(
	ctx context.Context,
	companyID int,
) domain.CompanySettings {
	if companyID <= 0 {
		return domain.CompanySettings{}
	}

	if h.settings != nil {
		settings, err := h.settings.Get(ctx, companyID)
		if err != nil {
			h.logger.Printf("load mattermost settings for company %d: %v", companyID, err)

			return domain.CompanySettings{}
		}

		return settings
	}

	if h.store != nil {
		settings, err := h.store.CompanySettings(ctx, companyID)
		if err != nil {
			h.logger.Printf("load mattermost settings for company %d: %v", companyID, err)

			return domain.CompanySettings{}
		}

		return settings
	}

	return domain.CompanySettings{}
}

// mattermostEnabled reports whether the organization configured its own
// Mattermost server URL. The global config setting is not used: each
// organization manages its own integration.
func (h *Handler) mattermostEnabled(ctx context.Context, companyID int) bool {
	return h.companyMattermostSettings(ctx, companyID).MattermostEnabled()
}

// mattermostDeepLinkBase converts the configured HTTPS server URL of an
// organization into the host and path part of the Mattermost app deep link
// for employee direct messages. Templates prepend the literal "mattermost://"
// scheme (allowed by html/template without URL sanitization) and append
// "/@username", producing mattermost://<host>/dc/messages/@username.
func mattermostDeepLinkBase(rawURL string) string {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return ""
	}

	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Host == "" {
		return ""
	}

	return parsed.Host + "/dc/messages"
}
