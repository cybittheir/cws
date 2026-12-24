package http

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/service"
)

func newOnboardingTestHandler(t *testing.T) *Handler {
	t.Helper()
	h := newFormTestHandler(t, testConfig(t, nil))
	h.loginLinks = service.NewLoginLinkService(h.store, h.settings, h.hosts)
	return h
}

func onboardingFormRequest(
	t *testing.T,
	method, target string,
	form url.Values,
	session domain.SessionContext,
	path map[string]string,
) *http.Request {
	t.Helper()
	var body *strings.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	} else {
		body = strings.NewReader("")
	}
	req := httptest.NewRequest(method, target, body)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for key, value := range path {
		req.SetPathValue(key, value)
	}
	return addTestUser(req, session, "csrf-token")
}

func TestOnboardingCreateManagerSelectionEmailAndActivation(t *testing.T) {
	h := newOnboardingTestHandler(t)
	ctx := context.Background()

	emailServiceID, err := h.store.CreateService(ctx, 1, 1, "Почта", "", domain.ServiceKindInternal)
	if err != nil {
		t.Fatal(err)
	}
	if err = h.store.SetServiceEmailFlag(ctx, 1, 1, emailServiceID, true); err != nil {
		t.Fatal(err)
	}
	secondServiceID, err := h.store.CreateService(ctx, 1, 1, "CRM", "", domain.ServiceKindExternal)
	if err != nil {
		t.Fatal(err)
	}
	for _, serviceID := range []int{emailServiceID, secondServiceID} {
		if err = h.store.SetServiceSigners(ctx, 1, 1, serviceID, []domain.ServiceSigner{
			{PositionID: 1, Priority: 1},
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err = h.store.SetDepartmentHead(ctx, 1, 1, 1, 2); err != nil {
		t.Fatal(err)
	}
	if err = h.store.SetDepartmentHead(ctx, 1, 1, 4, 1); err != nil {
		t.Fatal(err)
	}

	// Create the request through the HR/Administrator HTTP handler.
	adminUser, err := h.store.UserByID(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	adminSession := sessionForUser(adminUser)
	form := url.Values{
		"last_name":     {"Иванов"},
		"first_name":    {"Пётр"},
		"middle_name":   {"Сергеевич"},
		"department_id": {"1"},
		"position_id":   {"2"},
		"start_date":    {"2027-02-01"},
		"comment":       {"Комментарий этапа 1"},
	}
	rec := httptest.NewRecorder()
	h.onboardingCreate(rec, onboardingFormRequest(
		t, http.MethodPost, "/management/onboarding/new", form, adminSession, nil,
	))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}

	requests, err := h.store.OnboardingRequests(ctx, 1, false)
	if err != nil || len(requests) != 1 {
		t.Fatalf("OnboardingRequests() = %+v, %v", requests, err)
	}
	request := requests[0]

	// Manager access through a one-time magic link.
	hash := sha256.Sum256([]byte("manager-token"))
	if err = h.store.ReplaceOnboardingTokens(ctx, 1, 1, request.ID, []domain.OnboardingTokenInput{{
		RecipientUserID: 2,
		Email:           "ivan@alpha.example",
		TokenHash:       hex.EncodeToString(hash[:]),
		ExpiresAt:       time.Now().UTC().Add(2 * time.Hour),
	}}); err != nil {
		t.Fatal(err)
	}
	linkReq := httptest.NewRequest(http.MethodGet, "/onboarding/link/manager-token", nil)
	linkReq.SetPathValue("token", "manager-token")
	linkRec := httptest.NewRecorder()
	h.onboardingMagicLink(linkRec, linkReq)
	if linkRec.Code != http.StatusSeeOther ||
		linkRec.Header().Get("Location") != "/management/onboarding/"+strconv.Itoa(request.ID) {
		t.Fatalf("magic link response = %d %q", linkRec.Code, linkRec.Header().Get("Location"))
	}
	if len(linkRec.Result().Cookies()) == 0 {
		t.Fatal("magic link did not set a session cookie")
	}
	secondRec := httptest.NewRecorder()
	h.onboardingMagicLink(secondRec, linkReq)
	if secondRec.Code != http.StatusForbidden {
		t.Errorf("second magic link use = %d, want 403", secondRec.Code)
	}

	employeeUser, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	managerSession := sessionForUser(employeeUser)
	rec = httptest.NewRecorder()
	h.onboardingCard(rec, onboardingFormRequest(
		t, http.MethodGet, "/management/onboarding/"+strconv.Itoa(request.ID), nil,
		managerSession, map[string]string{"id": strconv.Itoa(request.ID)},
	))
	if rec.Code != http.StatusOK {
		t.Fatalf("manager card status = %d; body: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `name="service_ids"`) ||
		!strings.Contains(body, `id="wait-for-email"`) ||
		!strings.Contains(body, "Требуется оборудовать рабочее место") {
		t.Error("manager card does not contain the stage 2 form")
	}
	if strings.Contains(body, "Вышел на работу") {
		t.Error("manager must not see the activation action")
	}

	// Save stage 2 as manager.
	selection := url.Values{
		"service_ids":        {strconv.Itoa(emailServiceID), strconv.Itoa(secondServiceID)},
		"wait_for_email":     {"1"},
		"additional_comment": {"Дополнение руководителя"},
		"confirm_change":     {"1"},
	}
	rec = httptest.NewRecorder()
	h.onboardingSelectionUpdate(rec, onboardingFormRequest(
		t, http.MethodPost, "/management/onboarding/"+strconv.Itoa(request.ID)+"/selection",
		selection, managerSession, map[string]string{"id": strconv.Itoa(request.ID)},
	))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("selection status = %d; body: %s", rec.Code, rec.Body.String())
	}
	request, err = h.store.OnboardingRequest(ctx, 1, request.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(request.Services) != 2 {
		t.Fatalf("request services = %+v", request.Services)
	}
	for _, service := range request.Services {
		if service.Status != domain.OnboardingServicePendingEmail {
			t.Errorf("service %s status = %q, want pending_email", service.ServiceName, service.Status)
		}
		if service.ExecutorUserID != 1 {
			t.Errorf("service %s executor = %d, want 1", service.ServiceName, service.ExecutorUserID)
		}
	}
	if len(request.Comments) != 2 {
		t.Errorf("comments = %+v, want stage1 + stage2 comment", request.Comments)
	}

	// Manager updates email; waiting service tasks become pending.
	rec = httptest.NewRecorder()
	h.onboardingEmailUpdate(rec, onboardingFormRequest(
		t, http.MethodPost, "/management/onboarding/"+strconv.Itoa(request.ID)+"/email",
		url.Values{"email": {"petr.ivanov@example.com"}}, managerSession,
		map[string]string{"id": strconv.Itoa(request.ID)},
	))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("email update status = %d; body: %s", rec.Code, rec.Body.String())
	}
	request, err = h.store.OnboardingRequest(ctx, 1, request.ID)
	if err != nil {
		t.Fatal(err)
	}
	if request.Email != "petr.ivanov@example.com" {
		t.Fatalf("request email = %q", request.Email)
	}
	for _, service := range request.Services {
		if service.Status != domain.OnboardingServicePending {
			t.Errorf("service after email status = %q, want pending", service.Status)
		}
	}

	// Responsible executor completes one service via the service task endpoint.
	serviceRequestID := request.Services[0].ID
	rec = httptest.NewRecorder()
	h.onboardingServiceComplete(rec, onboardingFormRequest(
		t, http.MethodPost,
		"/management/onboarding/"+strconv.Itoa(request.ID)+"/services/"+strconv.Itoa(serviceRequestID),
		url.Values{"action": {"done"}, "login": {"p.ivanov"}, "note": {"основной"}},
		adminSession,
		map[string]string{"id": strconv.Itoa(request.ID), "serviceID": strconv.Itoa(serviceRequestID)},
	))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("service complete status = %d; body: %s", rec.Code, rec.Body.String())
	}

	// Employee 2 is not the executor of service 1 so cannot complete service 2.
	secondRequestID := request.Services[1].ID
	rec = httptest.NewRecorder()
	h.onboardingServiceComplete(rec, onboardingFormRequest(
		t, http.MethodPost,
		"/management/onboarding/"+strconv.Itoa(request.ID)+"/services/"+strconv.Itoa(secondRequestID),
		url.Values{"action": {"done"}, "login": {"hack"}},
		managerSession,
		map[string]string{"id": strconv.Itoa(request.ID), "serviceID": strconv.Itoa(secondRequestID)},
	))
	if rec.Code != http.StatusForbidden {
		t.Errorf("non-executor service completion status = %d, want 403", rec.Code)
	}

	// Administrator activates the employee.
	rec = httptest.NewRecorder()
	h.onboardingActivate(rec, onboardingFormRequest(
		t, http.MethodPost, "/management/onboarding/"+strconv.Itoa(request.ID)+"/activate",
		url.Values{}, adminSession, map[string]string{"id": strconv.Itoa(request.ID)},
	))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("activation status = %d; body: %s", rec.Code, rec.Body.String())
	}
	request, err = h.store.OnboardingRequest(ctx, 1, request.ID)
	if err != nil {
		t.Fatal(err)
	}
	if request.Status != domain.OnboardingStatusActive || request.ActivatedAt == "" {
		t.Fatalf("activated request = %+v", request)
	}
}

func TestOnboardingPermissionsAndArchive(t *testing.T) {
	h := newOnboardingTestHandler(t)
	ctx := context.Background()

	employeeUser, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	employeeSession := sessionForUser(employeeUser)

	rec := httptest.NewRecorder()
	h.onboardingList(rec, onboardingFormRequest(
		t, http.MethodGet, "/management/onboarding", nil, employeeSession, nil,
	))
	if rec.Code != http.StatusForbidden {
		t.Errorf("employee onboarding list = %d, want 403", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.onboardingNewPage(rec, onboardingFormRequest(
		t, http.MethodGet, "/management/onboarding/new", nil, employeeSession, nil,
	))
	if rec.Code != http.StatusForbidden {
		t.Errorf("employee onboarding new page = %d, want 403", rec.Code)
	}

	adminUser, err := h.store.UserByID(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	adminSession := sessionForUser(adminUser)
	form := url.Values{
		"last_name": {"Сидоров"}, "first_name": {"Олег"},
		"department_id": {"1"}, "position_id": {"2"}, "start_date": {"2027-03-01"},
	}
	rec = httptest.NewRecorder()
	h.onboardingCreate(rec, onboardingFormRequest(
		t, http.MethodPost, "/management/onboarding/new", form, adminSession, nil,
	))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("admin create = %d; body: %s", rec.Code, rec.Body.String())
	}
	requests, err := h.store.OnboardingRequests(ctx, 1, false)
	if err != nil || len(requests) != 1 {
		t.Fatalf("requests = %+v, %v", requests, err)
	}
	request := requests[0]

	// Without a sysadmin the equipment checkbox is disabled on the card.
	rec = httptest.NewRecorder()
	h.onboardingCard(rec, onboardingFormRequest(
		t, http.MethodGet, "/management/onboarding/"+strconv.Itoa(request.ID), nil,
		adminSession, map[string]string{"id": strconv.Itoa(request.ID)},
	))
	if rec.Code != http.StatusOK {
		t.Fatalf("admin card status = %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `name="equipment_required"`) ||
		!strings.Contains(body, "disabled") ||
		!strings.Contains(body, "не назначен системный администратор офиса") {
		t.Error("equipment checkbox must be disabled when no office sysadmin exists")
	}

	// Cancel and verify archive visibility only for HR/Admin.
	rec = httptest.NewRecorder()
	h.onboardingCancel(rec, onboardingFormRequest(
		t, http.MethodPost, "/management/onboarding/"+strconv.Itoa(request.ID)+"/cancel",
		url.Values{}, adminSession, map[string]string{"id": strconv.Itoa(request.ID)},
	))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("cancel status = %d; body: %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	h.onboardingList(rec, onboardingFormRequest(
		t, http.MethodGet, "/management/onboarding", nil, adminSession, nil,
	))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "Сидоров") {
		t.Error("cancelled request must not be in the active list")
	}
	rec = httptest.NewRecorder()
	h.onboardingList(rec, onboardingFormRequest(
		t, http.MethodGet, "/management/onboarding?archive=1", nil, adminSession, nil,
	))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Сидоров") {
		t.Errorf("cancelled request must be visible in the HR/Admin archive: status=%d body=%s", rec.Code, rec.Body.String())
	}
}
