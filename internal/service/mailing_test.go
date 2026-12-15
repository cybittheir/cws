package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/mailer"
	"corporate-workspace/internal/repository"
)

type fakeMailingStore struct {
	repository.Store

	entries []domain.DirectoryEntry
	err     error
}

func (f *fakeMailingStore) Directory(
	_ context.Context,
	_ int,
	_ string,
) ([]domain.DirectoryEntry, []domain.Department, int, int, error) {
	if f.err != nil {
		return nil, nil, 0, 0, f.err
	}

	return f.entries, nil, len(f.entries), 1, nil
}

func TestMailingSendsFromCompanyWithAuthorReplyTo(t *testing.T) {
	store := &fakeMailingStore{entries: []domain.DirectoryEntry{
		{
			User:     domain.User{ID: 2, Email: "ivan@alpha.example"},
			Employee: domain.Employee{ID: 2, WorkEmail: "ivan.work@alpha.example"},
		},
		{
			User:     domain.User{ID: 3, Email: "olga@alpha.example"},
			Employee: domain.Employee{ID: 3},
		},
	}}

	var messages []mailer.Message

	svc := &MailingService{
		store: store,
		send: func(_ context.Context, companyID int, message mailer.Message) error {
			if companyID != 1 {
				t.Errorf("company id = %d, want 1", companyID)
			}

			messages = append(messages, message)
			return nil
		},
	}

	actor := domain.User{ID: 1, Name: "Анна Петрова", Email: "admin@alpha.example"}

	report, err := svc.SendToEmployees(
		context.Background(),
		actor,
		1,
		[]int{2, 3, 2},
		"Важное сообщение",
		"Текст письма",
	)
	if err != nil {
		t.Fatalf("SendToEmployees() = %v", err)
	}

	if report.Sent != 2 || report.Failed != 0 || report.Skipped != 0 {
		t.Fatalf("report = %+v, want sent 2", report)
	}

	if len(messages) != 2 {
		t.Fatalf("messages = %d, want 2", len(messages))
	}

	if messages[0].To != "ivan.work@alpha.example" {
		t.Errorf("first recipient = %q, want the work email", messages[0].To)
	}

	if messages[1].To != "olga@alpha.example" {
		t.Errorf("second recipient = %q, want the login email fallback", messages[1].To)
	}

	for _, message := range messages {
		if message.ReplyTo != "admin@alpha.example" {
			t.Errorf("Reply-To = %q, want the author", message.ReplyTo)
		}

		if !strings.Contains(message.Text, "Ответы придут автору") ||
			!strings.Contains(message.Text, "admin@alpha.example") {
			t.Errorf("message does not explain Reply-To: %q", message.Text)
		}
	}
}

func TestMailingRejectsEmptyAndUnknownRecipients(t *testing.T) {
	store := &fakeMailingStore{entries: []domain.DirectoryEntry{
		{User: domain.User{ID: 2, Email: "ivan@alpha.example"}, Employee: domain.Employee{ID: 2}},
	}}

	svc := &MailingService{
		store: store,
		send: func(context.Context, int, mailer.Message) error {
			t.Fatal("send must not be called")
			return nil
		},
	}

	actor := domain.User{ID: 1, Name: "Анна", Email: "admin@alpha.example"}

	if _, err := svc.SendToEmployees(
		context.Background(), actor, 1, nil, "Тема", "Текст",
	); !errors.Is(err, ErrMailingNoRecipients) {
		t.Fatalf("empty recipients: %v, want ErrMailingNoRecipients", err)
	}

	if _, err := svc.SendToEmployees(
		context.Background(), actor, 1, []int{2}, "", "Текст",
	); !errors.Is(err, ErrMailingInvalid) {
		t.Fatalf("empty subject: %v, want ErrMailingInvalid", err)
	}

	invalidActor := actor
	invalidActor.Email = "not-an-email"

	if _, err := svc.SendToEmployees(
		context.Background(), invalidActor, 1, []int{2}, "Тема", "Текст",
	); !errors.Is(err, ErrMailingNoAuthor) {
		t.Fatalf("invalid author: %v, want ErrMailingNoAuthor", err)
	}

	report, err := svc.SendToEmployees(
		context.Background(), actor, 1, []int{99}, "Тема", "Текст",
	)
	if err != nil {
		t.Fatalf("unknown recipient: %v", err)
	}

	if report.Skipped != 1 {
		t.Fatalf("report = %+v, want one skipped recipient", report)
	}
}
