package domain

import "testing"

func TestUserBirthdayText(t *testing.T) {
	if got := (User{Birthday: "1990-12-05"}).BirthdayText(); got != "05.12.1990" {
		t.Errorf("got %q", got)
	}

	if got := (User{}).BirthdayText(); got != "" {
		t.Errorf("empty birthday must give an empty string, got %q", got)
	}
}
