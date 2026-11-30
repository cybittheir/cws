package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/mailer"
	"corporate-workspace/internal/repository"
)

type fakeLinkStore struct {
	repository.Store

	target     repository.LoginTarget
	targetErr  error
	createErr  error
	linkHash   string
	inviteHash string
}

func (f *fakeLinkStore) LoginTarget(context.Context, string, int) (repository.LoginTarget, error) {
	return f.target, f.targetErr
}

func (f *fakeLinkStore) CreateLoginLink(
	_ context.Context, _, _ int, hash string, _, _ time.Time, _ time.Duration,
) error {
	if f.createErr != nil {
		return f.createErr
	}

	f.linkHash = hash

	return nil
}

func (f *fakeLinkStore) ReissueInvitation(
	_ context.Context, _, _ int, hash string, _, _ time.Time, _ time.Duration,
) error {
	if f.createErr != nil {
		return f.createErr
	}

	f.inviteHash = hash

	return nil
}

func (f *fakeLinkStore) GetCompany(_ context.Context, id int) (domain.Company, error) {
	return domain.Company{ID: id, Name: "Альфа", TimeZone: "Asia/Vladivostok"}, nil
}

type fakeMessageSender struct {
	sent []mailer.Message
	err  error
}

func (f *fakeMessageSender) Send(_ context.Context, _ int, message mailer.Message) error {
	f.sent = append(f.sent, message)

	return f.err
}

func newLinkService(store *fakeLinkStore, sender *fakeMessageSender) *LoginLinkService {
	return NewLoginLinkService(store, sender, StaticBaseURL("https://workspace.example"))
}

func activeTarget() repository.LoginTarget {
	return repository.LoginTarget{
		UserID: 7, Email: "ivan@alpha.example", FullName: "Иван Петров",
		UserStatus: "active", MembershipActive: true,
	}
}

func TestRequestLoginLinkSendsOneTimeLink(t *testing.T) {
	store := &fakeLinkStore{target: activeTarget()}
	sender := &fakeMessageSender{}

	if err := newLinkService(store, sender).Request(context.Background(), 1, "  Ivan@Alpha.example "); err != nil {
		t.Fatalf("Request() = %v", err)
	}

	if len(sender.sent) != 1 || sender.sent[0].To != "ivan@alpha.example" {
		t.Fatalf("sent: %+v", sender.sent)
	}

	prefix := "https://workspace.example/login/link/"
	text := sender.sent[0].Text

	start := strings.Index(text, prefix)
	if start < 0 {
		t.Fatalf("link not found in %q", text)
	}

	token := strings.Fields(text[start+len(prefix):])[0]

	if HashInvitationToken(token) != store.linkHash || store.linkHash == token {
		t.Error("only the hash of the token may be stored, and it must match the link")
	}
}

func TestRequestLoginLinkHidesWhetherAddressExists(t *testing.T) {
	cases := map[string]*fakeLinkStore{
		"unknown":   {targetErr: repository.ErrLoginTargetNotFound},
		"throttled": {target: activeTarget(), createErr: repository.ErrLinkTooSoon},
		"disabled": {target: repository.LoginTarget{
			UserID: 8, Email: "x@alpha.example", UserStatus: "disabled", MembershipActive: true,
		}},
		"no membership": {target: repository.LoginTarget{
			UserID: 9, Email: "y@alpha.example", UserStatus: "active",
		}},
	}

	for name, store := range cases {
		sender := &fakeMessageSender{}

		if err := newLinkService(store, sender).Request(context.Background(), 1, "a@alpha.example"); err != nil {
			t.Errorf("%s: error = %v, want nil", name, err)
		}

		if len(sender.sent) != 0 {
			t.Errorf("%s: no message must be sent, got %d", name, len(sender.sent))
		}
	}

	sender := &fakeMessageSender{}
	if err := newLinkService(&fakeLinkStore{}, sender).Request(context.Background(), 1, "not-an-email"); err != nil || len(sender.sent) != 0 {
		t.Errorf("malformed address: err=%v sent=%d", err, len(sender.sent))
	}
}

func TestRequestLoginLinkReissuesInvitationForInvitedUser(t *testing.T) {
	store := &fakeLinkStore{target: repository.LoginTarget{
		UserID: 12, Email: "new@alpha.example", FullName: "Новый", UserStatus: "invited",
	}}
	sender := &fakeMessageSender{}

	if err := newLinkService(store, sender).Request(context.Background(), 1, "new@alpha.example"); err != nil {
		t.Fatalf("Request() = %v", err)
	}

	if store.linkHash != "" || store.inviteHash == "" {
		t.Fatalf("an invitation must be issued instead of a login link: link=%q invite=%q", store.linkHash, store.inviteHash)
	}

	if len(sender.sent) != 1 || !strings.Contains(sender.sent[0].Text, "/invite/") {
		t.Fatalf("sent: %+v", sender.sent)
	}
}

func TestRequestLoginLinkReportsSendFailure(t *testing.T) {
	store := &fakeLinkStore{target: activeTarget()}
	sender := &fakeMessageSender{err: errors.New("smtp down")}

	if err := newLinkService(store, sender).Request(context.Background(), 1, "ivan@alpha.example"); err == nil {
		t.Fatal("a delivery failure must be returned so the handler can log it")
	}
}

func TestBuildLoginLinkMessageEscapesUserData(t *testing.T) {
	message := buildLoginLinkMessage(
		"ivan@alpha.example", "Иван <b>Петров</b>", "Альфа & Ко",
		"https://workspace.example/login/link/abc", "Asia/Vladivostok",
		time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC),
	)

	if !strings.Contains(message.Text, "06.12.2026 10:00") ||
		!strings.Contains(message.Text, "https://workspace.example/login/link/abc") {
		t.Errorf("text body: %q", message.Text)
	}

	if strings.Contains(message.HTML, "<b>") || !strings.Contains(message.HTML, "Альфа &amp; Ко") {
		t.Errorf("html body must escape user data: %q", message.HTML)
	}
}

func TestHashSelfPassword(t *testing.T) {
	for _, bad := range []string{"", "коротко", "1234567", strings.Repeat("a", 73)} {
		if _, err := hashSelfPassword(bad); !errors.Is(err, ErrSelfPasswordInvalid) {
			t.Errorf("%q: error = %v, want ErrSelfPasswordInvalid", bad, err)
		}
	}

	if _, err := hashSelfPassword(strings.Repeat("я", 40)); !errors.Is(err, ErrSelfPasswordInvalid) {
		t.Errorf("40 cyrillic letters are 80 bytes, must be rejected: %v", err)
	}

	hash, err := hashSelfPassword("correct horse")
	if err != nil || hash == "" || hash == "correct horse" {
		t.Fatalf("hashSelfPassword() = %q, %v", hash, err)
	}
}
