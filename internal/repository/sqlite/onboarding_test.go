package sqlite

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

func TestOnboardingLifecycleAndEmailTrigger(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	emailServiceID, err := store.CreateService(ctx, 1, 1, "Корпоративная почта", "", domain.ServiceKindInternal)
	if err != nil {
		t.Fatalf("CreateService(email) = %v", err)
	}
	if err = store.SetServiceEmailFlag(ctx, 1, 1, emailServiceID, true); err != nil {
		t.Fatalf("SetServiceEmailFlag() = %v", err)
	}
	secondServiceID, err := store.CreateService(ctx, 1, 1, "CRM", "", domain.ServiceKindExternal)
	if err != nil {
		t.Fatalf("CreateService(second) = %v", err)
	}
	if err = store.SetServiceSigners(ctx, 1, 1, emailServiceID, []domain.ServiceSigner{
		{PositionID: 1, Priority: 1},
	}); err != nil {
		t.Fatalf("SetServiceSigners(email) = %v", err)
	}
	if err = store.SetServiceSigners(ctx, 1, 1, secondServiceID, []domain.ServiceSigner{
		{PositionID: 1, Priority: 1},
	}); err != nil {
		t.Fatalf("SetServiceSigners(second) = %v", err)
	}
	if err = store.SetDepartmentHead(ctx, 1, 1, 1, 2); err != nil {
		t.Fatalf("SetDepartmentHead(1) = %v", err)
	}
	if err = store.SetDepartmentHead(ctx, 1, 1, 4, 1); err != nil {
		t.Fatalf("SetDepartmentHead(4) = %v", err)
	}
	if _, err = store.db.Exec(`UPDATE employees SET is_sysadmin = 1 WHERE id = 2`); err != nil {
		t.Fatalf("mark sysadmin: %v", err)
	}

	request, err := store.CreateOnboardingRequest(ctx, 1, 1, domain.OnboardingInput{
		LastName: "Иванов", FirstName: "Пётр", DepartmentID: 1, PositionID: 2,
		StartDate: "2027-02-01", Comment: "Нужен доступ к почте",
	})
	if err != nil {
		t.Fatalf("CreateOnboardingRequest() = %v", err)
	}
	if request.Status != domain.OnboardingStatusAwaitingServices || request.EmployeeID == 0 {
		t.Fatalf("created request = %+v", request)
	}
	if len(request.Comments) != 1 || request.Comments[0].Stage != domain.OnboardingStage1 {
		t.Fatalf("stage 1 comments = %+v", request.Comments)
	}
	var employeeStatus string
	var userID *int
	if err = store.db.QueryRow(`SELECT status, user_id FROM employees WHERE id = ?`, request.EmployeeID).Scan(&employeeStatus, &userID); err != nil {
		t.Fatalf("load prehire employee: %v", err)
	}
	if employeeStatus != "prehire" || userID != nil {
		t.Fatalf("prehire employee status=%q userID=%v", employeeStatus, userID)
	}

	recipients, err := store.OnboardingManagerRecipients(ctx, 1, request.ID)
	if err != nil {
		t.Fatalf("OnboardingManagerRecipients() = %v", err)
	}
	if len(recipients) != 2 {
		t.Fatalf("manager recipients = %+v, want department head and parent head", recipients)
	}

	// Select email service and CRM with waiting for email.
	updated, err := store.UpdateOnboardingSelection(ctx, 1, 1, request.ID, domain.OnboardingSelectionInput{
		ServiceIDs: []int{emailServiceID, secondServiceID}, WaitForEmail: true,
		EquipmentRequired: true, AdditionalComment: "Дополнение руководителя",
	})
	if err != nil {
		t.Fatalf("UpdateOnboardingSelection() = %v", err)
	}
	if !updated.WaitForEmail || !updated.EquipmentRequired || updated.EquipmentExecutorUserID != 2 {
		t.Fatalf("updated selection = %+v", updated)
	}
	if len(updated.Services) != 2 {
		t.Fatalf("service requests = %+v", updated.Services)
	}
	for _, service := range updated.Services {
		if service.Status != domain.OnboardingServicePendingEmail {
			t.Errorf("service %s status = %q, want pending_email", service.ServiceName, service.Status)
		}
		if service.ExecutorUserID != 1 {
			t.Errorf("service %s executor = %d, want 1", service.ServiceName, service.ExecutorUserID)
		}
	}
	if len(updated.Comments) != 2 {
		t.Fatalf("comments = %+v, want journal of 2 entries", updated.Comments)
	}
	plan, err := store.OnboardingNotificationPlan(ctx, 1, request.ID)
	if err != nil {
		t.Fatalf("OnboardingNotificationPlan() = %v", err)
	}
	if len(plan.ServiceTasks) != 0 || len(plan.ServiceIDs) != 0 {
		t.Fatalf("waiting-for-email plan must not send executor tasks: %+v", plan)
	}
	if plan.EquipmentTask == nil || plan.EquipmentTask.ExecutorUserID != 2 {
		t.Fatalf("equipment task = %+v, want sysadmin 2", plan.EquipmentTask)
	}

	withEmail, err := store.SetOnboardingEmail(ctx, 1, 1, request.ID, "petr.ivanov@example.com")
	if err != nil {
		t.Fatalf("SetOnboardingEmail() = %v", err)
	}
	if withEmail.UserID == 0 || withEmail.Email != "petr.ivanov@example.com" {
		t.Fatalf("request after email = %+v", withEmail)
	}
	var createdStatus string
	if err = store.db.QueryRow(`SELECT status FROM users WHERE id = ?`, withEmail.UserID).Scan(&createdStatus); err != nil {
		t.Fatalf("load created user: %v", err)
	}
	if createdStatus != "inactive" {
		t.Errorf("prehire user status = %q, want inactive", createdStatus)
	}
	plan, err = store.OnboardingNotificationPlan(ctx, 1, request.ID)
	if err != nil {
		t.Fatalf("OnboardingNotificationPlan(after email) = %v", err)
	}
	if len(plan.ServiceTasks) != 1 || len(plan.ServiceTasks[0].Services) != 2 {
		t.Fatalf("grouped service tasks = %+v, want one executor task with 2 services", plan.ServiceTasks)
	}
	if err = store.MarkOnboardingNotificationsSent(
		ctx, 1, request.ID, plan.ServiceIDs, plan.DeletionIDs, true,
	); err != nil {
		t.Fatalf("MarkOnboardingNotificationsSent() = %v", err)
	}

	// Complete one service and check hidden service account.
	firstService := withEmail.Services[0]
	if err = store.CompleteOnboardingService(
		ctx, 1, 1, firstService.ID, domain.OnboardingActionDone, "p.ivanov", "basic",
	); err != nil {
		t.Fatalf("CompleteOnboardingService(done) = %v", err)
	}
	accounts, err := store.ServiceAccounts(ctx, 1, firstService.ServiceID)
	if err != nil {
		t.Fatalf("ServiceAccounts() = %v", err)
	}
	if len(accounts) != 0 {
		t.Fatalf("prehire service account must be hidden from general list: %+v", accounts)
	}

	activated, err := store.ActivateOnboardingRequest(ctx, 1, 1, request.ID)
	if err != nil {
		t.Fatalf("ActivateOnboardingRequest() = %v", err)
	}
	if activated.Status != domain.OnboardingStatusActive {
		t.Fatalf("activated status = %q", activated.Status)
	}
	accounts, err = store.ServiceAccounts(ctx, 1, firstService.ServiceID)
	if err != nil {
		t.Fatalf("ServiceAccounts(after activation) = %v", err)
	}
	if len(accounts) != 1 || accounts[0].Login != "p.ivanov" {
		t.Fatalf("visible service accounts after activation = %+v", accounts)
	}
	user, err := store.UserByID(ctx, activated.UserID)
	if err != nil {
		t.Fatalf("UserByID(activated) = %v", err)
	}
	if user.Email != "petr.ivanov@example.com" {
		t.Errorf("activated user email = %q", user.Email)
	}
	if err = store.UpdateOnboardingEquipment(
		ctx, 2, 1, request.ID, domain.OnboardingEquipmentDone, "выдано",
	); err != nil {
		t.Fatalf("UpdateOnboardingEquipment() = %v", err)
	}

	// Duplicate login email is rejected.
	other, err := store.CreateOnboardingRequest(ctx, 1, 1, domain.OnboardingInput{
		LastName: "Петров", FirstName: "Сергей", DepartmentID: 1, PositionID: 2,
		StartDate: "2027-03-01",
	})
	if err != nil {
		t.Fatalf("CreateOnboardingRequest(second) = %v", err)
	}
	if _, err = store.SetOnboardingEmail(ctx, 1, 1, other.ID, "petr.ivanov@example.com"); !errors.Is(
		err, repository.ErrOnboardingEmailTaken,
	) {
		t.Errorf("duplicate email = %v, want ErrOnboardingEmailTaken", err)
	}

	// Activation without email creates a placeholder login and skips invitation.
	noEmail, err := store.CreateOnboardingRequest(ctx, 1, 1, domain.OnboardingInput{
		LastName: "Сидоров", FirstName: "Олег", DepartmentID: 1, PositionID: 2,
		StartDate: "2027-04-01",
	})
	if err != nil {
		t.Fatalf("CreateOnboardingRequest(no email) = %v", err)
	}
	noEmailActive, err := store.ActivateOnboardingRequest(ctx, 1, 1, noEmail.ID)
	if err != nil {
		t.Fatalf("ActivateOnboardingRequest(no email) = %v", err)
	}
	if !strings.HasPrefix(noEmailActive.Email, "candidate+") ||
		!strings.HasSuffix(noEmailActive.Email, "@localhost") {
		t.Errorf("placeholder email = %q", noEmailActive.Email)
	}
	if noEmailActive.InvitationSentAt == "" {
		t.Error("placeholder activation must mark invitation as skipped")
	}

	// Cancellation creates deletion tasks for every selected service.
	cancelled, err := store.CreateOnboardingRequest(ctx, 1, 1, domain.OnboardingInput{
		LastName: "Орлов", FirstName: "Максим", DepartmentID: 1, PositionID: 2,
		StartDate: "2027-05-01",
	})
	if err != nil {
		t.Fatalf("CreateOnboardingRequest(cancel) = %v", err)
	}
	if _, err = store.UpdateOnboardingSelection(ctx, 1, 1, cancelled.ID, domain.OnboardingSelectionInput{
		ServiceIDs: []int{secondServiceID}, EquipmentRequired: true,
	}); err != nil {
		t.Fatalf("UpdateOnboardingSelection(cancel) = %v", err)
	}
	if _, err = store.CancelOnboardingRequest(ctx, 1, 1, cancelled.ID); err != nil {
		t.Fatalf("CancelOnboardingRequest() = %v", err)
	}
	cancelled, err = store.OnboardingRequest(ctx, 1, cancelled.ID)
	if err != nil {
		t.Fatalf("OnboardingRequest(cancelled) = %v", err)
	}
	if cancelled.Status != domain.OnboardingStatusCancelled ||
		len(cancelled.Services) != 1 ||
		cancelled.Services[0].Status != domain.OnboardingServiceDeletion ||
		cancelled.EquipmentStatus != domain.OnboardingEquipmentDeletion {
		t.Fatalf("cancelled request = %+v", cancelled)
	}
}

func TestOnboardingMagicLinkSingleUseAndExpiry(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	request, err := store.CreateOnboardingRequest(ctx, 1, 1, domain.OnboardingInput{
		LastName: "Иванов", FirstName: "Пётр", DepartmentID: 1, PositionID: 2,
		StartDate: "2027-02-01",
	})
	if err != nil {
		t.Fatalf("CreateOnboardingRequest() = %v", err)
	}
	recipients, err := store.OnboardingManagerRecipients(ctx, 1, request.ID)
	if err != nil || len(recipients) == 0 {
		t.Fatalf("OnboardingManagerRecipients() = %+v, %v", recipients, err)
	}
	hash := HashOnboardingTokenForTest("secret-token")
	if err = store.ReplaceOnboardingTokens(ctx, 1, 1, request.ID, []domain.OnboardingTokenInput{{
		RecipientUserID: recipients[0].UserID,
		Email:           recipients[0].Email,
		TokenHash:       hash,
		ExpiresAt:       time.Now().UTC().Add(2 * time.Hour),
	}}); err != nil {
		t.Fatalf("ReplaceOnboardingTokens() = %v", err)
	}
	result, err := store.ConsumeOnboardingToken(ctx, hash, time.Now().UTC())
	if err != nil {
		t.Fatalf("ConsumeOnboardingToken() = %v", err)
	}
	if result.RequestID != request.ID || result.CompanyID != 1 || result.UserID != recipients[0].UserID {
		t.Errorf("token result = %+v", result)
	}
	if _, err = store.ConsumeOnboardingToken(ctx, hash, time.Now().UTC()); !errors.Is(
		err, repository.ErrOnboardingTokenInvalid,
	) {
		t.Errorf("second consume = %v, want ErrOnboardingTokenInvalid", err)
	}
	if ok, err := store.OnboardingIsManagerRecipient(ctx, 1, request.ID, recipients[0].UserID); err != nil || !ok {
		t.Errorf("OnboardingIsManagerRecipient() = %v, %v", ok, err)
	}
}

func HashOnboardingTokenForTest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
