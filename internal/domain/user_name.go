package domain

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// ShortName is the label shown in the sidebar: the first name and the first
// letter of the last name, e.g. "Анна П.".
func (u User) ShortName() string {
	first := strings.TrimSpace(u.FirstName)
	last := strings.TrimSpace(u.LastName)

	switch {
	case first == "" && last == "":
		if name := strings.TrimSpace(u.Name); name != "" {
			return name
		}

		return u.Email
	case last == "":
		return first
	case first == "":
		return last
	}

	initial, _ := utf8.DecodeRuneInString(last)

	return first + " " + string(unicode.ToUpper(initial)) + "."
}
