package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

func newInvitedForTest(t *testing.T, s *Store, companyID int, email, hash string, expires time.Time) int {
	t.Helper()

	analystID := testPositionID(t, s, companyID, "Аналитик")

	account, err := s.CreateInvitedAccount(context.Background(), 0, companyID, domain.AccountInput{
		Email:           email,
		WorkEmail:       email,
		FirstName:       "Тест",
		LastName:        "Тестов",
		PositionID:      analystID,
		Role:            domain.RoleEmployee,
		Active:          true,
		ShowInDirectory: true,
	}, hash, expires)
	if err != nil {
		t.Fatal(err)
	}

	return account.UserID
}

func newActiveForTest(t *testing.T, s *Store, companyID int, email string, base time.Time) int {
	t.Helper()

	hash := "inv-" + email
	newInvitedForTest(t, s, companyID, email, hash, base.Add(time.Hour))

	userID, _, err := s.AcceptInvitation(context.Background(), hash, "pw-hash", base)
	if err != nil {
		t.Fatal(err)
	}

	return userID
}

func TestAcceptInvitation(t *testing.T) {
	ctx := context.Background()
	s := newSuperTestStore(t)
	base := time.Now().UTC()

	company, err := s.CreateCompany(ctx, 0, domain.Company{Name: "Accept Co"})
	if err != nil {
		t.Fatal(err)
	}

	userID := newInvitedForTest(t, s, company.ID, "accept@example.com", "inv-1", base.Add(time.Hour))

	info, err := s.PeekInvitation(ctx, "inv-1", base)
	if err != nil || info.UserID != userID || info.CompanyID != company.ID {
		t.Fatalf("PeekInvitation() = %+v, %v", info, err)
	}

	if _, err = s.PeekInvitation(ctx, "inv-1", base.Add(2*time.Hour)); !errors.Is(err, repository.ErrLinkInvalid) {
		t.Errorf("expired invitation: error = %v, want ErrLinkInvalid", err)
	}

	if _, _, err = s.AcceptInvitation(ctx, "unknown", "pw", base); !errors.Is(err, repository.ErrLinkInvalid) {
		t.Errorf("unknown token: error = %v, want ErrLinkInvalid", err)
	}

	if _, _, err = s.AcceptInvitation(ctx, "inv-1", "pw", base.Add(2*time.Hour)); !errors.Is(err, repository.ErrLinkInvalid) {
		t.Errorf("expired token: error = %v, want ErrLinkInvalid", err)
	}

	gotUser, gotCompany, err := s.AcceptInvitation(ctx, "inv-1", "new-hash", base)
	if err != nil || gotUser != userID || gotCompany != company.ID {
		t.Fatalf("AcceptInvitation() = %d, %d, %v", gotUser, gotCompany, err)
	}

	var userStatus, hash, membership, employee string

	if err = s.db.QueryRowContext(ctx, `
SELECT u.status, u.password_hash, m.status, e.status
FROM users u
JOIN company_memberships m ON m.user_id = u.id
JOIN employees e ON e.user_id = u.id
WHERE u.id = ?
`, userID).Scan(&userStatus, &hash, &membership, &employee); err != nil {
		t.Fatal(err)
	}

	if userStatus != "active" || hash != "new-hash" || membership != "active" || employee != "active" {
		t.Errorf("after accept: user=%s hash=%s membership=%s employee=%s", userStatus, hash, membership, employee)
	}

	if _, _, err = s.AcceptInvitation(ctx, "inv-1", "again", base); !errors.Is(err, repository.ErrLinkInvalid) {
		t.Errorf("second use: error = %v, want ErrLinkInvalid", err)
	}
}

func TestLoginLinkLifecycle(t *testing.T) {
	ctx := context.Background()
	s := newSuperTestStore(t)
	base := time.Now().UTC()

	company, err := s.CreateCompany(ctx, 0, domain.Company{Name: "Link Co"})
	if err != nil {
		t.Fatal(err)
	}

	userID := newActiveForTest(t, s, company.ID, "link@example.com", base)
	ttl := 15 * time.Minute

	if err = s.CreateLoginLink(ctx, userID, company.ID, "link-1", base, base.Add(ttl), time.Minute); err != nil {
		t.Fatal(err)
	}

	if err = s.LoginLinkValid(ctx, "link-1", base); err != nil {
		t.Errorf("fresh link must be valid: %v", err)
	}

	err = s.CreateLoginLink(ctx, userID, company.ID, "link-x", base.Add(10*time.Second), base.Add(ttl), time.Minute)
	if !errors.Is(err, repository.ErrLinkTooSoon) {
		t.Errorf("repeated request: error = %v, want ErrLinkTooSoon", err)
	}

	later := base.Add(2 * time.Minute)

	if err = s.CreateLoginLink(ctx, userID, company.ID, "link-2", later, later.Add(ttl), time.Minute); err != nil {
		t.Fatal(err)
	}

	if err = s.LoginLinkValid(ctx, "link-1", later); !errors.Is(err, repository.ErrLinkInvalid) {
		t.Errorf("a new link must void the previous one: %v", err)
	}

	gotUser, gotCompany, err := s.ConsumeLoginLink(ctx, "link-2", later)
	if err != nil || gotUser != userID || gotCompany != company.ID {
		t.Fatalf("ConsumeLoginLink() = %d, %d, %v", gotUser, gotCompany, err)
	}

	if _, _, err = s.ConsumeLoginLink(ctx, "link-2", later); !errors.Is(err, repository.ErrLinkInvalid) {
		t.Errorf("second use: error = %v, want ErrLinkInvalid", err)
	}

	third := base.Add(10 * time.Minute)

	if err = s.CreateLoginLink(ctx, userID, company.ID, "link-3", third, third.Add(ttl), time.Minute); err != nil {
		t.Fatal(err)
	}

	if _, _, err = s.ConsumeLoginLink(ctx, "link-3", third.Add(ttl+time.Minute)); !errors.Is(err, repository.ErrLinkInvalid) {
		t.Errorf("expired link: error = %v, want ErrLinkInvalid", err)
	}

	fourth := base.Add(40 * time.Minute)

	if err = s.CreateLoginLink(ctx, userID, company.ID, "link-4", fourth, fourth.Add(ttl), time.Minute); err != nil {
		t.Fatal(err)
	}

	if _, err = s.db.ExecContext(ctx,
		`UPDATE company_memberships SET status = 'inactive' WHERE user_id = ?`, userID); err != nil {
		t.Fatal(err)
	}

	if _, _, err = s.ConsumeLoginLink(ctx, "link-4", fourth); !errors.Is(err, repository.ErrLinkInvalid) {
		t.Errorf("deactivated membership: error = %v, want ErrLinkInvalid", err)
	}
}

func TestReissueInvitation(t *testing.T) {
	ctx := context.Background()
	s := newSuperTestStore(t)
	base := time.Now().UTC()

	company, err := s.CreateCompany(ctx, 0, domain.Company{Name: "Reissue Co"})
	if err != nil {
		t.Fatal(err)
	}

	invited := newInvitedForTest(t, s, company.ID, "reissue@example.com", "inv-old", base.Add(time.Hour))
	active := newActiveForTest(t, s, company.ID, "active@example.com", base)

	err = s.ReissueInvitation(ctx, company.ID, invited, "inv-new", base, base.Add(time.Hour), time.Minute)
	if !errors.Is(err, repository.ErrLinkTooSoon) {
		t.Errorf("right after creation: error = %v, want ErrLinkTooSoon", err)
	}

	later := base.Add(2 * time.Minute)

	if err = s.ReissueInvitation(ctx, company.ID, invited, "inv-new", later, later.Add(time.Hour), time.Minute); err != nil {
		t.Fatal(err)
	}

	if _, err = s.PeekInvitation(ctx, "inv-old", later); !errors.Is(err, repository.ErrLinkInvalid) {
		t.Errorf("old invitation must be void: %v", err)
	}

	if info, err := s.PeekInvitation(ctx, "inv-new", later); err != nil || info.UserID != invited {
		t.Errorf("new invitation: %+v, %v", info, err)
	}

	err = s.ReissueInvitation(ctx, company.ID, active, "inv-x", later, later.Add(time.Hour), time.Minute)
	if !errors.Is(err, repository.ErrAccountNotInvited) {
		t.Errorf("active user: error = %v, want ErrAccountNotInvited", err)
	}
}

func TestSetOwnPasswordEndsOtherSessions(t *testing.T) {
	ctx := context.Background()
	s := newSuperTestStore(t)
	base := time.Now().UTC()

	company, err := s.CreateCompany(ctx, 0, domain.Company{Name: "Session Co"})
	if err != nil {
		t.Fatal(err)
	}

	userID := newActiveForTest(t, s, company.ID, "session@example.com", base)

	for _, token := range []string{"tok-a", "tok-b"} {
		if err = s.CreateSession(ctx, userID, company.ID, token, "csrf-"+token, time.Hour); err != nil {
			t.Fatal(err)
		}
	}

	if err = s.MarkSessionViaLink(ctx, "tok-a"); err != nil {
		t.Fatal(err)
	}

	if viaLink, err := s.SessionViaLink(ctx, "tok-a"); err != nil || !viaLink {
		t.Fatalf("SessionViaLink() = %v, %v, want true", viaLink, err)
	}

	if err = s.SetOwnPassword(ctx, userID, "tok-a", "brand-new-hash"); err != nil {
		t.Fatal(err)
	}

	if _, err = s.Session(ctx, "tok-a"); err != nil {
		t.Errorf("current session must survive: %v", err)
	}

	if _, err = s.Session(ctx, "tok-b"); err == nil {
		t.Error("other sessions must be revoked")
	}

	if viaLink, _ := s.SessionViaLink(ctx, "tok-a"); viaLink {
		t.Error("the link mark must be cleared after setting a password")
	}

	var hash string

	if err = s.db.QueryRowContext(ctx, `SELECT password_hash FROM users WHERE id = ?`, userID).Scan(&hash); err != nil {
		t.Fatal(err)
	}

	if hash != "brand-new-hash" {
		t.Errorf("password hash = %q", hash)
	}
}
