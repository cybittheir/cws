package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

type fakeInviteStore struct {
	repository.Store

	created      bool
	createdInput domain.AccountInput
	tokenHash    string
	activated    bool
	account      domain.Account
	reissueErr   error
	reissued     bool
	reactivated  bool
}

func (f *fakeInviteStore) Positions(_ context.Context, companyID int) ([]domain.Position, error) {
	return []domain.Position{{ID: 1, CompanyID: companyID, Name: "Разработчик"}}, nil
}

func (f *fakeInviteStore) GetCompany(_ context.Context, id int) (domain.Company, error) {
	return domain.Company{ID: id, Name: "Альфа"}, nil
}

func (f *fakeInviteStore) CreateInvitedAccount(
	_ context.Context,
	_, companyID int,
	input domain.AccountInput,
	tokenHash string,
	_ time.Time,
) (domain.Account, error) {
	f.created = true
	f.createdInput = input
	f.tokenHash = tokenHash

	return domain.Account{
		UserID:    100,
		CompanyID: companyID,
		Email:     input.Email,
		FullName:  "Тест Тестов",
		Role:      input.Role,
	}, nil
}

func (f *fakeInviteStore) ActivateInvitedAccount(_ context.Context, _, _, _ int) error {
	f.activated = true

	return nil
}

func (f *fakeInviteStore) Account(_ context.Context, _, _ int) (domain.Account, error) {
	return f.account, nil
}

func (f *fakeInviteStore) ReissueInvitation(
	_ context.Context, _, _ int, _ string, _, _ time.Time, _ time.Duration,
) error {
	if f.reissueErr != nil {
		return f.reissueErr
	}

	f.reissued = true

	return nil
}

func (f *fakeInviteStore) ReactivateAccount(_ context.Context, _, _, _ int) error {
	f.reactivated = true

	return nil
}

type fakeInviteSender struct {
	sent []Invitation
	err  error
}

func (f *fakeInviteSender) Send(_ context.Context, invitation Invitation) error {
	f.sent = append(f.sent, invitation)

	return f.err
}

func inviteInput() domain.AccountInput {
	input := validAccountInput()
	input.WorkEmail = "  New@Example.com "
	input.Position = "разработчик"
	input.Role = domain.RoleCompanyAdmin
	input.Active = true

	return input
}

func TestCreateAndInviteSuccess(t *testing.T) {
	store := &fakeInviteStore{}
	sender := &fakeInviteSender{}
	svc := NewInvitationService(store, sender, StaticBaseURL("https://workspace.example"))

	result, err := svc.CreateAndInvite(
		context.Background(), sessionWithRole(domain.RoleHR), inviteInput(),
	)
	if err != nil {
		t.Fatalf("CreateAndInvite() = %v", err)
	}

	if !result.Sent || result.SendError != nil || !store.activated {
		t.Fatalf("invitation must be delivered and account activated: %+v", result)
	}

	got := store.createdInput
	if got.Email != "new@example.com" || got.WorkEmail != "new@example.com" {
		t.Errorf("login must equal lower-cased work email: %q / %q", got.Email, got.WorkEmail)
	}
	if got.Role != domain.RoleEmployee || got.Active {
		t.Errorf("role/active must be forced: %s %v", got.Role, got.Active)
	}
	if got.Position != "Разработчик" {
		t.Errorf("position = %q, want canonical spelling", got.Position)
	}

	if len(sender.sent) != 1 {
		t.Fatalf("sent = %d, want 1", len(sender.sent))
	}

	prefix := "https://workspace.example/invite/"
	link := sender.sent[0].Link

	if !strings.HasPrefix(link, prefix) {
		t.Fatalf("link = %q", link)
	}
	if HashInvitationToken(strings.TrimPrefix(link, prefix)) != store.tokenHash {
		t.Error("stored hash must match the token in the link")
	}
	if strings.Contains(store.tokenHash, strings.TrimPrefix(link, prefix)) {
		t.Error("the token itself must not be stored")
	}
}

func TestCreateAndInviteSendFailureLeavesAccountInactive(t *testing.T) {
	store := &fakeInviteStore{}
	sender := &fakeInviteSender{err: errors.New("smtp down")}
	svc := NewInvitationService(store, sender, StaticBaseURL("https://workspace.example"))

	result, err := svc.CreateAndInvite(
		context.Background(), sessionWithRole(domain.RoleHR), inviteInput(),
	)
	if err != nil {
		t.Fatalf("CreateAndInvite() = %v, want nil (failure goes to the result)", err)
	}

	if result.Sent || result.SendError == nil {
		t.Fatalf("send failure must be reported: %+v", result)
	}
	if !store.created || store.activated {
		t.Errorf("account must exist but stay inactive: created=%v activated=%v", store.created, store.activated)
	}
}

func TestCreateAndInviteForbiddenAndUnknownPosition(t *testing.T) {
	store := &fakeInviteStore{}
	svc := NewInvitationService(store, &fakeInviteSender{}, StaticBaseURL("https://workspace.example"))

	_, err := svc.CreateAndInvite(
		context.Background(), sessionWithRole(domain.RoleEmployee), inviteInput(),
	)
	if !errors.Is(err, ErrAccountForbidden) || store.created {
		t.Fatalf("employee must not invite: err=%v created=%v", err, store.created)
	}

	input := inviteInput()
	input.Position = "Космонавт"

	_, err = svc.CreateAndInvite(
		context.Background(), sessionWithRole(domain.RoleHR), input,
	)
	if !errors.Is(err, repository.ErrPositionNotFound) || store.created {
		t.Fatalf("unknown position: err=%v created=%v", err, store.created)
	}
}
