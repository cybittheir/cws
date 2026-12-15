package domain

// Theme is a UI colour theme a user can pick.
type Theme struct {
	Code  string
	Title string
}

const (
	// DefaultThemeCode is used when neither the user nor the company has a
	// usable theme. It must always be one of Themes.
	DefaultThemeCode = "light"

	// CompanyThemeCode is the special user choice meaning "use the company
	// theme". The users.theme column keeps an empty string in that case.
	CompanyThemeCode = ""
)

// Themes lists every available theme; the first one is the default.
var Themes = []Theme{
	{Code: "light", Title: "Светлая"},
	{Code: "dark", Title: "Тёмная"},
	{Code: "mono", Title: "Чёрно-белая"},
	{Code: "cyan", Title: "Циан"},
	{Code: "olive", Title: "Олива"},
	{Code: "peach", Title: "Персик"},
}

// ValidTheme reports whether code is a known theme.
func ValidTheme(code string) bool {
	for _, theme := range Themes {
		if theme.Code == code {
			return true
		}
	}

	return false
}

// ThemeTitle returns the human-readable title of a theme or an empty string.
func ThemeTitle(code string) string {
	for _, theme := range Themes {
		if theme.Code == code {
			return theme.Title
		}
	}

	return ""
}

// EffectiveTheme picks the theme to render for a user. A user's own valid
// choice wins; otherwise the company theme is used; otherwise light.
func EffectiveTheme(userTheme, companyTheme string) string {
	if ValidTheme(userTheme) {
		return userTheme
	}

	if ValidTheme(companyTheme) {
		return companyTheme
	}

	return DefaultThemeCode
}
