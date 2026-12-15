package domain

import "testing"

func TestValidTheme(t *testing.T) {
	for _, theme := range Themes {
		if !ValidTheme(theme.Code) {
			t.Errorf("%q must be valid", theme.Code)
		}
	}

	for _, bad := range []string{"", "neon", "LIGHT", "light "} {
		if ValidTheme(bad) {
			t.Errorf("%q must be rejected", bad)
		}
	}
}

func TestEffectiveTheme(t *testing.T) {
	cases := []struct {
		name         string
		userTheme    string
		companyTheme string
		want         string
	}{
		{"user choice wins", "dark", "olive", "dark"},
		{"company theme is inherited", "", "cyan", "cyan"},
		{"removed theme inherits company", "mist", "peach", "peach"},
		{"bad company theme falls back", "", "sage", DefaultThemeCode},
		{"no choices fall back", "", "", DefaultThemeCode},
	}

	for _, tc := range cases {
		if got := EffectiveTheme(tc.userTheme, tc.companyTheme); got != tc.want {
			t.Errorf("%s: EffectiveTheme(%q, %q) = %q, want %q",
				tc.name, tc.userTheme, tc.companyTheme, got, tc.want)
		}
	}
}
