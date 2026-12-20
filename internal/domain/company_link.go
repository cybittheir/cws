package domain

const (
	// CompanyLinkTitleMaxLen is the maximum length of a company website name.
	CompanyLinkTitleMaxLen = 120
	// CompanyLinkURLMaxLen is the maximum length of a company website address.
	CompanyLinkURLMaxLen = 2048
)

// CompanyLink is an internal company website shown in the sidebar Links widget.
// Titles and URLs are managed by the organization administrator.
type CompanyLink struct {
	ID        int
	CompanyID int
	Title     string
	URL       string
}
