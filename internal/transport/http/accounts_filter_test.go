package http

import (
	"strings"
	"testing"

	"corporate-workspace/internal/domain"
)

func TestFilterAccountsByQuery(t *testing.T) {
	accounts := []domain.Account{
		{
			UserID:    1,
			LastName:  "Петров",
			FirstName: "Иван",
			FullName:  "Петров Иван",
			Email:     "ivan@alpha.example",
		},
		{
			UserID:    2,
			LastName:  "Сидорова",
			FirstName: "Анна",
			FullName:  "Сидорова Анна",
			Email:     "anna@beta.example",
		},
	}

	cases := []struct {
		name  string
		query string
		want  []int
	}{
		{"empty query keeps everything", "", []int{1, 2}},
		{"blank query keeps everything", "   ", []int{1, 2}},
		{"last name is case-insensitive", "петров", []int{1}},
		{"name words can come in any order", "иван петров", []int{1}},
		{"email fragment", "beta.example", []int{2}},
		{"every word must match", "петров beta", nil},
		{"no matches", "никто", nil},
	}

	for _, tc := range cases {
		got := filterAccountsByQuery(accounts, tc.query)

		if len(got) != len(tc.want) {
			t.Errorf("%s: filterAccountsByQuery(%q) returned %d accounts, want %d",
				tc.name, tc.query, len(got), len(tc.want))
			continue
		}

		for i, want := range tc.want {
			if got[i].UserID != want {
				t.Errorf("%s: account %d = %d, want %d",
					tc.name, i, got[i].UserID, want)
			}
		}
	}
}

func TestAccountsPageURLKeepsSearchAndDepartment(t *testing.T) {
	pageURL := accountsPageURL("Иван", 2, 3, 20)

	for _, fragment := range []string{
		"q=%D0%98%D0%B2%D0%B0%D0%BD",
		"department=2",
		"page=3",
		"size=20",
	} {
		if !strings.Contains(pageURL, fragment) {
			t.Errorf("URL %q does not contain %q", pageURL, fragment)
		}
	}
}

func TestAccountsExportURL(t *testing.T) {
	if got := accountsExportURL("", 0); got != "/accounts/export.csv" {
		t.Errorf("accountsExportURL(\"\", 0) = %q, want /accounts/export.csv", got)
	}

	got := accountsExportURL("Иван", 2)

	for _, fragment := range []string{"q=%D0%98%D0%B2%D0%B0%D0%BD", "department=2"} {
		if !strings.Contains(got, fragment) {
			t.Errorf("URL %q does not contain %q", got, fragment)
		}
	}
}
