package domain

import "testing"

func TestAvatarInitialsAndURL(t *testing.T) {
	user := User{
		ID:          2,
		FirstName:   "Иван",
		LastName:    "Петров",
		Name:        "Петров Иван Алексеевич",
		AvatarImage: "avatars/user-2-12345.png",
	}
	if initials := user.Initials(); initials != "ИП" {
		t.Errorf("User.Initials() = %q, want ИП", initials)
	}
	if url := user.AvatarURL(); url != "/avatars/2?v=user-2-12345" {
		t.Errorf("User.AvatarURL() = %q", url)
	}

	account := Account{
		UserID:      1,
		FirstName:   "Анна",
		LastName:    "Петрова",
		FullName:    "Петрова Анна",
		AvatarImage: "avatars/user-1-999.jpg",
	}
	if initials := account.Initials(); initials != "АП" {
		t.Errorf("Account.Initials() = %q, want АП", initials)
	}
	if url := account.AvatarURL(); url != "/avatars/1?v=user-1-999" {
		t.Errorf("Account.AvatarURL() = %q", url)
	}

	fallback := User{FirstName: "", LastName: "", Name: "Петров Иван"}
	if initials := fallback.Initials(); initials != "ПИ" {
		t.Errorf("fallback Initials() = %q, want ПИ", initials)
	}
	empty := User{}
	if initials := empty.Initials(); initials != "?" {
		t.Errorf("empty Initials() = %q, want ?", initials)
	}
	if url := empty.AvatarURL(); url != "" {
		t.Errorf("empty AvatarURL() = %q, want empty", url)
	}
}
