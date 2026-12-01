package service

import (
	"encoding/xml"
	"strings"
	"testing"

	"corporate-workspace/internal/domain"
)

func TestPhonebookName(t *testing.T) {
	cases := []struct {
		user domain.User
		want string
	}{
		{domain.User{LastName: "Иванов", FirstName: "Пётр", MiddleName: "Сергеевич"}, "Иванов П.С."},
		{domain.User{LastName: "Иванов", FirstName: "пётр"}, "Иванов П."},
		{domain.User{LastName: "Иванов"}, "Иванов"},
		{domain.User{Name: "Админ"}, "Админ"},
	}

	for _, tc := range cases {
		if got := PhonebookName(tc.user); got != tc.want {
			t.Errorf("PhonebookName(%+v) = %q, want %q", tc.user, got, tc.want)
		}
	}
}

func TestSortPhonebookTreatsYoAsYe(t *testing.T) {
	contacts := []PhonebookContact{
		{Name: "Жуков А.", Phone: "3"},
		{Name: "Ёлкин А.", Phone: "2"},
		{Name: "Егоров А.", Phone: "1"},
	}

	SortPhonebook(contacts)

	got := contacts[0].Name + "|" + contacts[1].Name + "|" + contacts[2].Name
	if got != "Егоров А.|Ёлкин А.|Жуков А." {
		t.Errorf("order = %s", got)
	}
}

func TestBuildPhonebooks(t *testing.T) {
	contacts := []PhonebookContact{
		{Name: "Иванов & Ко", Phone: "101"},
		{Name: "Петров П.", Phone: "102"},
	}

	yealink, err := BuildYealinkPhonebook(contacts)
	if err != nil {
		t.Fatal(err)
	}

	fanvil, err := BuildFanvilPhonebook("Альфа", contacts)
	if err != nil {
		t.Fatal(err)
	}

	for name, data := range map[string][]byte{"yealink": yealink, "fanvil": fanvil} {
		text := string(data)
		if !strings.HasPrefix(text, `<?xml version="1.0" encoding="UTF-8"?>`) {
			t.Errorf("%s: missing UTF-8 declaration", name)
		}

		if !strings.Contains(text, "Иванов &amp; Ко") {
			t.Errorf("%s: name must be escaped: %s", name, text)
		}
	}

	var parsed yealinkPhonebook
	if err := xml.Unmarshal(yealink, &parsed); err != nil {
		t.Fatalf("yealink output must be valid XML: %v", err)
	}

	if len(parsed.Entries) != 2 || parsed.Entries[0].Name != "Иванов & Ко" || parsed.Entries[1].Telephone != "102" {
		t.Errorf("entries = %+v", parsed.Entries)
	}

	if !strings.Contains(string(fanvil), "<FanvilIPPhoneDirectory>") ||
		!strings.Contains(string(fanvil), "<Title>Альфа</Title>") {
		t.Errorf("fanvil root/title missing: %s", fanvil)
	}
}

func TestPhonebookTokenMatches(t *testing.T) {
	if !PhonebookTokenMatches("secret", "secret") {
		t.Error("equal tokens must match")
	}

	for _, given := range []string{"", "other", "secre"} {
		if PhonebookTokenMatches("secret", given) {
			t.Errorf("%q must not match", given)
		}
	}

	if PhonebookTokenMatches("", "") || PhonebookTokenMatches("", "x") {
		t.Error("a disabled phonebook must never match")
	}

	token, err := NewPhonebookToken()
	if err != nil || len(token) < 30 {
		t.Errorf("token = %q, err = %v", token, err)
	}
}

func TestPhonebookContactsSkipsAndSorts(t *testing.T) {
	entries := []domain.DirectoryEntry{
		{
			User:     domain.User{LastName: "Яковлев", FirstName: "Антон"},
			Employee: domain.Employee{InternalPhone: " 203 "},
		},
		{
			User:     domain.User{LastName: "Иванов", FirstName: "Пётр", MiddleName: "Сергеевич"},
			Employee: domain.Employee{InternalPhone: "101"},
		},
		{
			User:     domain.User{LastName: "Без", FirstName: "Номера"},
			Employee: domain.Employee{InternalPhone: "  "},
		},
		{
			Employee: domain.Employee{InternalPhone: "999"},
		},
	}

	got := PhonebookContacts(entries)

	if len(got) != 2 || got[0].Name != "Иванов П.С." || got[0].Phone != "101" ||
		got[1].Name != "Яковлев А." || got[1].Phone != "203" {
		t.Errorf("contacts = %+v", got)
	}
}
