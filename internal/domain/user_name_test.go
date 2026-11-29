package domain

import "testing"

func TestUserShortName(t *testing.T) {
	cases := []struct {
		user User
		want string
	}{
		{User{FirstName: "Анна", LastName: "петрова"}, "Анна П."},
		{User{FirstName: " Анна ", LastName: " Ёлкина "}, "Анна Ё."},
		{User{FirstName: "Анна"}, "Анна"},
		{User{LastName: "Петрова"}, "Петрова"},
		{User{Name: "Админ", Email: "a@example.com"}, "Админ"},
		{User{Email: "a@example.com"}, "a@example.com"},
	}

	for _, tc := range cases {
		if got := tc.user.ShortName(); got != tc.want {
			t.Errorf("ShortName(%+v) = %q, want %q", tc.user, got, tc.want)
		}
	}
}
