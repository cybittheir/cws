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
