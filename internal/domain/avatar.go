package domain

import (
	"net/url"
	"strconv"
	"strings"
	"unicode"
)

// Initials returns up to two uppercase initials in "first name + last name"
// order for the fallback avatar in employee cards and lists.
func (u User) Initials() string {
	return avatarInitials(u.FirstName, u.LastName, u.Name)
}

// AvatarURL returns the authenticated route of the uploaded avatar. The image
// file name is used as a cache-busting query value, so replacing the avatar
// immediately changes the URL. An empty string means the user has no avatar.
func (u User) AvatarURL() string {
	return avatarURL(u.ID, u.AvatarImage)
}

// Initials returns the same fallback initials for account list rows.
func (a Account) Initials() string {
	return avatarInitials(a.FirstName, a.LastName, a.FullName)
}

// AvatarURL returns the avatar route for an account list row.
func (a Account) AvatarURL() string {
	return avatarURL(a.UserID, a.AvatarImage)
}

func avatarInitials(firstName, lastName, fallback string) string {
	initials := make([]rune, 0, 2)

	appendInitial := func(value string) {
		value = strings.TrimSpace(value)
		if value == "" || len(initials) >= 2 {
			return
		}
		initials = append(initials, unicode.ToUpper([]rune(value)[0]))
	}

	appendInitial(firstName)
	appendInitial(lastName)

	if len(initials) == 0 {
		for _, part := range strings.Fields(fallback) {
			appendInitial(part)
			if len(initials) >= 2 {
				break
			}
		}
	}

	if len(initials) == 0 {
		return "?"
	}

	return string(initials)
}

func avatarURL(userID int, image string) string {
	image = strings.TrimSpace(image)
	if userID <= 0 || image == "" {
		return ""
	}

	key := image
	if index := strings.LastIndexAny(key, `/\`); index >= 0 {
		key = key[index+1:]
	}
	if dot := strings.LastIndex(key, "."); dot > 0 {
		key = key[:dot]
	}
	if key == "" {
		return ""
	}

	return "/avatars/" + strconv.Itoa(userID) + "?v=" + url.QueryEscape(key)
}
