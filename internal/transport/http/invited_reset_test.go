package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"corporate-workspace/internal/domain"
)

// TestAccountResetPasswordForPromotedInvitedEmployee covers the reported case:
// an invited employee was promoted to company administrator and then the
// password reset failed with "account error".
func TestAccountResetPasswordForPromotedInvitedEmployee(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()

	positionID := 0
	positions, err := h.store.Positions(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, position := range positions {
		if position.Name == "Аналитик" {
			positionID = position.ID
			break
		}
	}
	if positionID == 0 {
		t.Fatal("test position is missing")
	}

	account, err := h.store.CreateInvitedAccount(ctx, 1, 1, domain.AccountInput{
		Email:           "promoted@alpha.example",
		WorkEmail:       "promoted@alpha.example",
		FirstName:       "Пётр",
		LastName:        "Повышенный",
		PositionID:      positionID,
		Role:            domain.RoleEmployee,
		Active:          true,
		ShowInDirectory: true,
	}, "invited-reset-token", time.Now().Add(time.Hour))
	if err != nil {
		t.Fatalf("CreateInvitedAccount() = %v", err)
	}

	if err := h.store.ActivateInvitedAccount(ctx, 1, 1, account.UserID); err != nil {
		t.Fatalf("ActivateInvitedAccount() = %v", err)
	}

	if _, err := h.store.UpdateAccount(ctx, 1, 1, account.UserID, domain.AccountInput{
		Email:      account.Email,
		FirstName:  "Пётр",
		LastName:   "Повышенный",
		PositionID: positionID,
		Role:       domain.RoleCompanyAdmin,
		Active:     true,
	}); err != nil {
		t.Fatalf("promote invited account: %v", err)
	}

	req := httptest.NewRequest(
		http.MethodPost,
		"/accounts/"+strconv.Itoa(account.UserID)+"/reset-password",
		strings.NewReader(""),
	)
	req.SetPathValue("id", strconv.Itoa(account.UserID))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = addTestUser(req, sessionForUser(testUser()), "valid-csrf")

	rec := httptest.NewRecorder()
	h.accountResetPassword(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body:\n%s", rec.Code, http.StatusOK, rec.Body.String())
	}

	password := temporaryPasswordFromPage(t, rec.Body.String())
	if password == "" {
		t.Fatal("temporary password was not rendered")
	}

	user, err := h.store.Authenticate(ctx, account.Email, password)
	if err != nil {
		t.Fatalf("Authenticate() with the temporary password = %v", err)
	}
	if user.ID != account.UserID {
		t.Errorf("authenticated user = %d, want %d", user.ID, account.UserID)
	}

	stored, err := h.store.Account(ctx, 1, account.UserID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Role != domain.RoleCompanyAdmin || !stored.Active {
		t.Errorf("account after reset = %+v, want active company_admin", stored)
	}
}

var temporaryPasswordPattern = regexp.MustCompile(
	`id="temporary-password"[\s\S]*?value="([^"]+)"`,
)

func temporaryPasswordFromPage(t *testing.T, body string) string {
	t.Helper()

	match := temporaryPasswordPattern.FindStringSubmatch(body)
	if len(match) != 2 {
		return ""
	}

	return match[1]
}
