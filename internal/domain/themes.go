package domain

// Theme is a UI colour theme a user can pick.
type Theme struct {
	Code  string
	Title string
}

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
