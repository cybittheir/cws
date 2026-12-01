package service

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/xml"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"corporate-workspace/internal/domain"
)

// PhonebookContact is one line of a remote phonebook.
type PhonebookContact struct {
	Name  string
	Phone string
}

// NewPhonebookToken returns a random URL-safe secret for phonebook links.
func NewPhonebookToken() (string, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}

	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// PhonebookTokenMatches compares tokens in constant time; an empty stored
// token (phonebook disabled) never matches.
func PhonebookTokenMatches(stored, given string) bool {
	if stored == "" || given == "" {
		return false
	}

	return subtle.ConstantTimeCompare([]byte(stored), []byte(given)) == 1
}

// PhonebookName is the surname followed by initials: "Иванов П.С.".
func PhonebookName(user domain.User) string {
	last := strings.TrimSpace(user.LastName)
	initials := initialOf(user.FirstName) + initialOf(user.MiddleName)

	switch {
	case last == "" && initials == "":
		return strings.TrimSpace(user.Name)
	case initials == "":
		return last
	case last == "":
		return initials
	default:
		return last + " " + initials
	}
}

func initialOf(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}

	first, _ := utf8.DecodeRuneInString(name)

	return string(unicode.ToUpper(first)) + "."
}

// SortPhonebook orders contacts alphabetically, treating "ё" as "е".
func SortPhonebook(contacts []PhonebookContact) {
	key := func(name string) string {
		return strings.ReplaceAll(strings.ToLower(name), "ё", "е")
	}

	sort.SliceStable(contacts, func(i, j int) bool {
		a, b := key(contacts[i].Name), key(contacts[j].Name)
		if a != b {
			return a < b
		}

		return contacts[i].Phone < contacts[j].Phone
	})
}

type phonebookEntry struct {
	Name      string `xml:"Name"`
	Telephone string `xml:"Telephone"`
}

type yealinkPhonebook struct {
	XMLName xml.Name         `xml:"YealinkIPPhoneDirectory"`
	Entries []phonebookEntry `xml:"DirectoryEntry"`
}

type fanvilPhonebook struct {
	XMLName xml.Name         `xml:"FanvilIPPhoneDirectory"`
	Title   string           `xml:"Title,omitempty"`
	Entries []phonebookEntry `xml:"DirectoryEntry"`
}

func phonebookEntries(contacts []PhonebookContact) []phonebookEntry {
	entries := make([]phonebookEntry, 0, len(contacts))
	for _, contact := range contacts {
		entries = append(entries, phonebookEntry{Name: contact.Name, Telephone: contact.Phone})
	}

	return entries
}

// BuildYealinkPhonebook renders the Yealink remote phone book format.
func BuildYealinkPhonebook(contacts []PhonebookContact) ([]byte, error) {
	return marshalPhonebook(yealinkPhonebook{Entries: phonebookEntries(contacts)})
}

// BuildFanvilPhonebook renders the Fanvil remote phone book format.
func BuildFanvilPhonebook(title string, contacts []PhonebookContact) ([]byte, error) {
	return marshalPhonebook(fanvilPhonebook{Title: title, Entries: phonebookEntries(contacts)})
}

func marshalPhonebook(value any) ([]byte, error) {
	body, err := xml.MarshalIndent(value, "", "  ")
	if err != nil {
		return nil, err
	}

	out := append([]byte(xml.Header), body...)

	return append(out, '\n'), nil
}

// PhonebookContacts turns directory entries into sorted phonebook lines.
// People without an internal phone or without any name are skipped.
func PhonebookContacts(entries []domain.DirectoryEntry) []PhonebookContact {
	contacts := make([]PhonebookContact, 0, len(entries))

	for _, entry := range entries {
		phone := strings.TrimSpace(entry.Employee.InternalPhone)
		name := PhonebookName(entry.User)

		if phone == "" || name == "" {
			continue
		}

		contacts = append(contacts, PhonebookContact{Name: name, Phone: phone})
	}

	SortPhonebook(contacts)

	return contacts
}
