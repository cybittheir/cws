package sqlite

import (
	"context"
	"testing"
	"time"

	"corporate-workspace/internal/domain"
)

func TestBirthdaysOnlyVisibleAndValid(t *testing.T) {
	ctx := context.Background()
	s := newSuperTestStore(t)
	base := time.Now().UTC()

	company, err := s.CreateCompany(ctx, 0, domain.Company{Name: "Birthday Co"})
	if err != nil {
		t.Fatal(err)
	}

	shown := newActiveForTest(t, s, company.ID, "shown@example.com", base)
	hidden := newActiveForTest(t, s, company.ID, "hidden@example.com", base)
	bad := newActiveForTest(t, s, company.ID, "bad@example.com", base)
	none := newActiveForTest(t, s, company.ID, "none@example.com", base)
	left := newActiveForTest(t, s, company.ID, "left@example.com", base)

	exec := func(query string, args ...any) {
		t.Helper()

		if _, err := s.db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}

	exec(`UPDATE users SET birthday = '1990-12-05', show_birthday = 1 WHERE id = ?`, shown)
	exec(`UPDATE users SET birthday = '1985-01-20', show_birthday = 0 WHERE id = ?`, hidden)
	exec(`UPDATE users SET birthday = '05.12.1990', show_birthday = 1 WHERE id = ?`, bad)
	exec(`UPDATE users SET show_birthday = 1 WHERE id = ?`, none)
	exec(`UPDATE users SET birthday = '1992-03-04', show_birthday = 1 WHERE id = ?`, left)
	exec(`UPDATE company_memberships SET status = 'inactive' WHERE user_id = ?`, left)

	got, err := s.Birthdays(ctx, company.ID)
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 1 || got[0].UserID != shown || got[0].Month != 12 || got[0].Day != 5 {
		t.Fatalf("only the opted-in user with a valid date must be returned: %+v", got)
	}

	other, err := s.CreateCompany(ctx, 0, domain.Company{Name: "Other Co"})
	if err != nil {
		t.Fatal(err)
	}

	if got, err = s.Birthdays(ctx, other.ID); err != nil || len(got) != 0 {
		t.Errorf("another company must not see these birthdays: %+v, %v", got, err)
	}
}
