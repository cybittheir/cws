package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

func employeeSession(userID int) domain.SessionContext {
	return domain.SessionContext{
		User: domain.User{
			ID:        userID,
			Email:     "ivan@alpha.example",
			FirstName: "Иван",
			LastName:  "Петров",
		},
		ActiveCompanyID: 1,
		Membership: &domain.Membership{
			CompanyID: 1,
			Role:      domain.RoleEmployee,
			Active:    true,
		},
	}
}

func employeeCardRequest(id string, session domain.SessionContext) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/directory/employees/"+id, nil)
	req.SetPathValue("id", id)

	return addTestUser(req, session, "valid-csrf")
}

func TestEmployeeCardOpensForColleagueAndRespectsPrivacy(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	colleague := employeeSession(99)

	rec := httptest.NewRecorder()
	h.employeeCard(rec, employeeCardRequest("2", colleague))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body:\n%s", rec.Code, rec.Body.String())
	}

	body := rec.Body.String()

	if strings.Count(body, "Senior Go-разработчик") != 1 {
		t.Fatal("card must show the position once in the header")
	}
	if strings.Contains(body, "ДОЛЖНОСТЬ") {
		t.Fatal("position must not be repeated in the profile grid")
	}
	if !strings.Contains(body, "ivan@alpha.example") {
		t.Fatal("card must show the work email")
	}
	if strings.Contains(body, "ЛИЧНЫЙ EMAIL") {
		t.Fatal("hidden personal email must not be shown to a colleague")
	}
	if strings.Contains(body, "ДЕНЬ РОЖДЕНИЯ") {
		t.Fatal("hidden birthday must not be shown to a colleague")
	}
	if strings.Contains(body, "ПОСЛЕДНИЙ РАБОЧИЙ ДЕНЬ") {
		t.Fatal("last work day must not be shown to a colleague")
	}
	if strings.Contains(body, "ДАТА ПРИЁМА") || strings.Contains(body, "01.03.2021") {
		t.Fatal("hire date must always be hidden from a colleague")
	}
	if strings.Contains(body, "Сохранить") {
		t.Fatal("colleague must not see the last work day form")
	}
	if strings.Contains(body, `href="/vacations">Отпуск</a>`) ||
		strings.Contains(body, `href="/management/vacations">Отпуск</a>`) {
		t.Fatal("colleague must not get the vacation action on someone else's card")
	}
	if strings.Contains(body, "Раздел в разработке") {
		t.Fatal("the vacation action must not be a disabled placeholder")
	}

	ctx := context.Background()

	_, err := h.store.UpdateOwnContacts(
		ctx, 2, 1, 1,
		repository.ContactUpdate{
			MobilePhone:       "+7 900 000-00-02",
			PersonalEmail:     "ivan.personal@example.com",
			TelegramUsername:  "ivan",
			Birthday:          "1990-05-15",
			ShowPersonalEmail: true,
			ShowBirthday:      true,
			Version:           1,
		},
	)
	if err != nil {
		t.Fatalf("UpdateOwnContacts() = %v", err)
	}
	if err := h.store.UpdateEmployeeLastWorkDay(ctx, 1, 1, 2, "2026-12-31"); err != nil {
		t.Fatalf("UpdateEmployeeLastWorkDay() = %v", err)
	}

	rec = httptest.NewRecorder()
	h.employeeCard(rec, employeeCardRequest("2", colleague))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body:\n%s", rec.Code, rec.Body.String())
	}

	body = rec.Body.String()

	if !strings.Contains(body, "ЛИЧНЫЙ EMAIL") ||
		!strings.Contains(body, "ivan.personal@example.com") {
		t.Fatal("allowed personal email must be shown to a colleague")
	}
	if !strings.Contains(body, "ДЕНЬ РОЖДЕНИЯ") ||
		!strings.Contains(body, "15.05.1990") {
		t.Fatal("allowed birthday must be shown to a colleague")
	}
	if strings.Contains(body, "ПОСЛЕДНИЙ РАБОЧИЙ ДЕНЬ") ||
		strings.Contains(body, "2026-12-31") {
		t.Fatal("last work day must stay hidden from a colleague")
	}
	if strings.Contains(body, "ДАТА ПРИЁМА") || strings.Contains(body, "01.03.2021") {
		t.Fatal("hire date must stay hidden from a colleague even when filled")
	}
	if !strings.Contains(body, "tg://resolve?domain=ivan") {
		t.Fatal("Telegram link must be shown from the directory contact")
	}
	if strings.Contains(body, "https://t.me/ivan") {
		t.Fatal("Telegram link must use the tg:// scheme")
	}
}

func TestEmployeeCardOwnerAndAdminSeeFullCard(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	owner := employeeSession(2)
	rec := httptest.NewRecorder()
	h.employeeCard(rec, employeeCardRequest("2", owner))

	if rec.Code != http.StatusOK {
		t.Fatalf("owner status = %d, want 200; body:\n%s", rec.Code, rec.Body.String())
	}

	body := rec.Body.String()

	if !strings.Contains(body, "ДАТА ПРИЁМА") || !strings.Contains(body, "01.03.2021") {
		t.Fatal("owner must see the hire date")
	}
	if strings.Contains(body, "ЛИЧНЫЙ EMAIL") {
		t.Fatal("empty personal email must not be shown even to the owner")
	}
	if strings.Contains(body, "ДЕНЬ РОЖДЕНИЯ") {
		t.Fatal("empty birthday must not be shown even to the owner")
	}
	if strings.Contains(body, "ПОСЛЕДНИЙ РАБОЧИЙ ДЕНЬ") {
		t.Fatal("empty last work day must not be shown even to the owner")
	}
	if !strings.Contains(body, `href="/vacations">Отпуск</a>`) {
		t.Fatal("owner card must link to the vacations page")
	}
	if strings.Contains(body, "Раздел в разработке") {
		t.Fatal("the vacation action must not be a disabled placeholder")
	}
	if strings.Contains(body, "Сохранить") {
		t.Fatal("employee must not get the last work day edit form")
	}

	ctx := context.Background()

	if _, err := h.store.UpdateOwnContacts(
		ctx, 2, 1, 1,
		repository.ContactUpdate{
			MobilePhone:       "+7 900 000-00-02",
			PersonalEmail:     "ivan.personal@example.com",
			TelegramUsername:  "ivan",
			Birthday:          "1990-05-15",
			ShowPersonalEmail: false,
			ShowBirthday:      false,
			Version:           1,
		},
	); err != nil {
		t.Fatalf("UpdateOwnContacts() = %v", err)
	}
	if err := h.store.UpdateEmployeeLastWorkDay(ctx, 1, 1, 2, "2026-12-31"); err != nil {
		t.Fatalf("UpdateEmployeeLastWorkDay() = %v", err)
	}

	owner = employeeSession(2)
	rec = httptest.NewRecorder()
	h.employeeCard(rec, employeeCardRequest("2", owner))
	if rec.Code != http.StatusOK {
		t.Fatalf("owner status = %d, want 200; body:\n%s", rec.Code, rec.Body.String())
	}

	body = rec.Body.String()

	if !strings.Contains(body, "ЛИЧНЫЙ EMAIL") ||
		!strings.Contains(body, "ivan.personal@example.com") ||
		!strings.Contains(body, "ДЕНЬ РОЖДЕНИЯ") ||
		!strings.Contains(body, "15.05.1990") ||
		!strings.Contains(body, "ПОСЛЕДНИЙ РАБОЧИЙ ДЕНЬ") ||
		!strings.Contains(body, "2026-12-31") {
		t.Fatal("owner must see their own filled personal fields regardless of visibility settings")
	}
	if strings.Contains(body, "Сохранить") {
		t.Fatal("employee must not get the last work day edit form")
	}

	admin := sessionForUser(testUser())
	rec = httptest.NewRecorder()
	h.employeeCard(rec, employeeCardRequest("2", admin))

	if rec.Code != http.StatusOK {
		t.Fatalf("admin status = %d, want 200; body:\n%s", rec.Code, rec.Body.String())
	}

	body = rec.Body.String()

	if !strings.Contains(body, "ЛИЧНЫЙ EMAIL") ||
		!strings.Contains(body, "ДЕНЬ РОЖДЕНИЯ") ||
		!strings.Contains(body, "ПОСЛЕДНИЙ РАБОЧИЙ ДЕНЬ") ||
		!strings.Contains(body, "Сохранить") {
		t.Fatal("administrator must see the full card and the edit form")
	}
	if !strings.Contains(body, `href="/management/vacations">Отпуск</a>`) {
		t.Fatal("administrator card must link to vacation management")
	}
}

func TestEmployeeCardRejectsForeignEmployee(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	rec := httptest.NewRecorder()
	h.employeeCard(rec, employeeCardRequest("unknown", employeeSession(2)))

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestServiceResponsibleGetsCatalogLink(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	session := employeeSession(2)
	ctx := context.Background()

	catalog := func() string {
		req := httptest.NewRequest(http.MethodGet, "/services", nil)
		req = addTestUser(req, session, "valid-csrf")

		rec := httptest.NewRecorder()
		h.serviceCatalog(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("catalog status = %d, want 200; body:\n%s", rec.Code, rec.Body.String())
		}

		return rec.Body.String()
	}

	if body := catalog(); strings.Contains(body, `href="/services"`) {
		t.Fatal("employee without responsible services must not get the catalog link")
	}

	serviceID, err := h.store.CreateService(
		ctx, 1, 1, "VPN", "Доступ к корпоративной сети", domain.ServiceKindInternal,
	)
	if err != nil {
		t.Fatalf("CreateService() = %v", err)
	}

	if err := h.store.SetServiceSigners(
		ctx, 1, 1, serviceID,
		[]domain.ServiceSigner{{PositionID: 2, Priority: 1}},
	); err != nil {
		t.Fatalf("SetServiceSigners() = %v", err)
	}

	body := catalog()

	if !strings.Contains(body, `href="/services"`) {
		t.Fatal("responsible employee must get a sidebar link to the service catalog")
	}

	if !strings.Contains(body, `href="/services/`+strconv.Itoa(serviceID)+`/accounts"`) {
		t.Fatal("catalog must contain the button to the service accounts registry")
	}
}
