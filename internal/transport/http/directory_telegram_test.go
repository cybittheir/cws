package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"corporate-workspace/internal/repository"
)

func TestDirectoryTelegramLinkUsesTGAndPaperPlaneIcon(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()

	if _, err := h.store.UpdateOwnContacts(
		ctx, 2, 1, 1,
		repository.ContactUpdate{
			TelegramUsername: "ivan",
			Version:          1,
		},
	); err != nil {
		t.Fatalf("UpdateOwnContacts() = %v", err)
	}

	session := tagTestSession(t, h, 2)
	req := httptest.NewRequest(http.MethodGet, "/directory", nil)
	req = addTestUser(req, session, "csrf-token")
	rec := httptest.NewRecorder()
	h.directory(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("directory status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}

	body := rec.Body.String()
	for _, fragment := range []string{
		`href="tg://resolve?domain=ivan"`,
		`class="chat chat-telegram"`,
		`<svg`,
		`viewBox="0 0 24 24"`,
		`fill="#229ED9"`,
		`M11.944 0A12 12`,
		`aria-label="Написать в Telegram"`,
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("directory page does not contain %q", fragment)
		}
	}
	if strings.Contains(body, ">TG</a>") {
		t.Error("directory still shows the TG text label")
	}
	if strings.Contains(body, "https://t.me/ivan") {
		t.Error("directory still uses the https://t.me link")
	}
}

func TestDirectoryMattermostLinkUsesOfficialLogo(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()

	if _, err := h.store.UpdateOwnContacts(
		ctx, 2, 1, 1,
		repository.ContactUpdate{
			MattermostUsername: "ivan_mm",
			Version:            1,
		},
	); err != nil {
		t.Fatalf("UpdateOwnContacts() = %v", err)
	}

	configureCompanyMattermost(t, h, "https://mm.primorsky.online")
	session := tagTestSession(t, h, 2)

	req := httptest.NewRequest(http.MethodGet, "/directory", nil)
	req = addTestUser(req, session, "csrf-token")
	rec := httptest.NewRecorder()
	h.directory(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("directory status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}

	body := rec.Body.String()
	for _, fragment := range []string{
		`href="mattermost://mm.primorsky.online/dc/messages/@ivan_mm"`,
		`class="chat chat-mattermost"`,
		`viewBox="0 0 24 24"`,
		`M12.081 0C7.048`,
		`aria-label="Написать в Mattermost"`,
		`<svg`,
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("directory page does not contain %q", fragment)
		}
	}
	if strings.Contains(body, ">MM</a>") {
		t.Error("directory still shows the MM text label instead of the Mattermost logo")
	}
}

func TestMattermostDeepLinkBase(t *testing.T) {
	cases := map[string]string{
		"https://mm.primorsky.online":         "mm.primorsky.online/dc/messages",
		"https://mm.primorsky.online/":        "mm.primorsky.online/dc/messages",
		"https://mattermost.example.com:8443": "mattermost.example.com:8443/dc/messages",
		"":                                    "",
		"not a url":                           "",
	}
	for raw, want := range cases {
		if got := mattermostDeepLinkBase(raw); got != want {
			t.Errorf("mattermostDeepLinkBase(%q) = %q, want %q", raw, got, want)
		}
	}
}
