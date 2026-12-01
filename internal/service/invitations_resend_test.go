package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

type fakeLinkRequester struct {
	emails []string
	err    error
}

func (f *fakeLinkRequester) Request(_ context.Context, _ int, email string) error {
	f.emails = append(f.emails, email)

	return f.err
}

func resendStore() *fakeInviteStore {
	return &fakeInviteStore{account: domain.Account{
		UserID:    100,
		CompanyID: 1,
		Email:     "new@example.com",
		FullName:  "Тест Тестов",
		Role:      domain.RoleEmployee,
	}}
}

func TestCreateWithoutSendingKeepsAccountInactive(t *testing.T) {
	store := &fakeInviteStore{}
	sender := &fakeInviteSender{}
	svc := NewInvitationService(store, sender, StaticBaseURL("https://workspace.example"))

	result, err := svc.Create(context.Background(), sessionWithRole(domain.RoleHR), inviteInput(), false)
	if err != nil {
		t.Fatalf("Create() = %v", err)
	}

	if !store.created || store.activated || result.Sent || result.SendError != nil || len(sender.sent) != 0 {
		t.Errorf("account must be created, not activated, nothing sent: %+v activated=%v sent=%d",
			result, store.activated, len(sender.sent))
	}
}

func TestResendInvitedAccountSendsFreshInvitation(t *testing.T) {
	store := resendStore()
	sender := &fakeInviteSender{}
	svc := NewInvitationService(store, sender, StaticBaseURL("https://workspace.example"))

	result, err := svc.Resend(context.Background(), sessionWithRole(domain.RoleHR), 100)
	if err != nil {
		t.Fatalf("Resend() = %v", err)
	}

	if !store.reissued || !store.activated || store.reactivated || result.Reactivated || !result.Sent {
		t.Errorf("a pending account must get a new invitation: %+v store=%+v", result, store)
	}

	if len(sender.sent) != 1 || !strings.HasPrefix(sender.sent[0].Link, "https://workspace.example/invite/") {
		t.Errorf("one invitation with an /invite/ link expected: %+v", sender.sent)
	}
}

func TestResendTooSoonSendsNothing(t *testing.T) {
	store := resendStore()
	store.reissueErr = repository.ErrLinkTooSoon
	sender := &fakeInviteSender{}
	svc := NewInvitationService(store, sender, StaticBaseURL("https://workspace.example"))

	_, err := svc.Resend(context.Background(), sessionWithRole(domain.RoleHR), 100)
	if !errors.Is(err, repository.ErrLinkTooSoon) {
		t.Fatalf("err = %v, want ErrLinkTooSoon", err)
	}

	if len(sender.sent) != 0 || store.activated {
		t.Errorf("nothing must be sent or activated: sent=%d activated=%v", len(sender.sent), store.activated)
	}
}

func TestResendRequiresPermission(t *testing.T) {
	store := resendStore()
	svc := NewInvitationService(store, &fakeInviteSender{}, StaticBaseURL("https://workspace.example"))

	_, err := svc.Resend(context.Background(), sessionWithRole(domain.RoleEmployee), 100)
	if !errors.Is(err, ErrAccountForbidden) {
		t.Fatalf("err = %v, want ErrAccountForbidden", err)
	}

	if store.reissued || store.reactivated {
		t.Error("a forbidden actor must not change anything")
	}
}

func TestResendReactivatesUserWhoHasPassword(t *testing.T) {
	store := resendStore()
	store.reissueErr = repository.ErrAccountNotInvited
	sender := &fakeInviteSender{}
	links := &fakeLinkRequester{}
	svc := NewInvitationService(store, sender, StaticBaseURL("https://workspace.example"))
	svc.UseLoginLinks(links)

	result, err := svc.Resend(context.Background(), sessionWithRole(domain.RoleHR), 100)
	if err != nil {
		t.Fatalf("Resend() = %v", err)
	}

	if !result.Reactivated || !result.Sent || !store.reactivated {
		t.Errorf("account must be reactivated: %+v reactivated=%v", result, store.reactivated)
	}

	if len(links.emails) != 1 || links.emails[0] != "new@example.com" {
		t.Errorf("a login link must be requested for the login email: %v", links.emails)
	}

	if len(sender.sent) != 0 || store.activated {
		t.Error("no invitation must be sent to someone who already has a password")
	}
}

func TestResendWithoutLoginLinksDoesNotReactivate(t *testing.T) {
	store := resendStore()
	store.reissueErr = repository.ErrAccountNotInvited
	svc := NewInvitationService(store, &fakeInviteSender{}, StaticBaseURL("https://workspace.example"))

	if _, err := svc.Resend(context.Background(), sessionWithRole(domain.RoleHR), 100); err == nil {
		t.Fatal("expected an error when login links are not configured")
	}

	if store.reactivated {
		t.Error("the account must stay inactive when the link cannot be sent")
	}
}
