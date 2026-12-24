package http

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"html"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/mailer"
	"corporate-workspace/internal/repository"
	sqlstore "corporate-workspace/internal/repository/sqlite"
)

const onboardingTokenTTL = 2 * time.Hour

func (h *Handler) canManageOnboarding(session domain.SessionContext) bool {
	if session.IsSystemAdmin {
		return true
	}
	if session.Membership == nil || !session.Membership.Active {
		return false
	}
	return session.Membership.Role == domain.RoleCompanyAdmin || session.Membership.Role == domain.RoleHR
}

func onboardingIDFromPath(r *http.Request, key string) (int, error) {
	id, err := strconv.Atoi(r.PathValue(key))
	if err != nil || id <= 0 {
		return 0, errors.New("invalid onboarding id")
	}
	return id, nil
}

func onboardingStatusLabel(status string) string {
	switch status {
	case domain.OnboardingStatusAwaitingServices:
		return "Ожидает выбора сервисов"
	case domain.OnboardingStatusWaitingStart:
		return "Ожидает выхода"
	case domain.OnboardingStatusActive:
		return "Вышел на работу"
	case domain.OnboardingStatusCancelled:
		return "Отменена"
	default:
		return status
	}
}

func onboardingServiceStatusLabel(status string) string {
	switch status {
	case domain.OnboardingServicePendingEmail:
		return "Ожидает email"
	case domain.OnboardingServicePending:
		return "Ожидает исполнителя"
	case domain.OnboardingServiceDone:
		return "Учётная запись создана"
	case domain.OnboardingServiceDeletion:
		return "Требуется удаление"
	case domain.OnboardingServiceDeletionDone:
		return "Удалено"
	case domain.OnboardingServiceNotConnected:
		return "Не был подключён"
	case domain.OnboardingServiceCancelled:
		return "Отменён"
	default:
		return status
	}
}

func onboardingEquipmentStatusLabel(status string) string {
	switch status {
	case domain.OnboardingEquipmentPending:
		return "Ожидает выполнения"
	case domain.OnboardingEquipmentDone:
		return "Выполнено"
	case domain.OnboardingEquipmentNotRequired:
		return "Не требуется"
	case domain.OnboardingEquipmentDeletion:
		return "Требуется удаление/возврат"
	case domain.OnboardingEquipmentDeleted:
		return "Удалено"
	case domain.OnboardingEquipmentNotInstalled:
		return "Не устанавливалось"
	default:
		return status
	}
}

func onboardingUserMessage(err error) string {
	switch {
	case errors.Is(err, repository.ErrOnboardingInvalid):
		return "Проверьте заполнение полей заявки."
	case errors.Is(err, repository.ErrOnboardingEmailTaken):
		return "Этот email уже используется другим пользователем или сотрудником."
	case errors.Is(err, repository.ErrOnboardingNoSysadmin):
		return "В компании не назначен системный администратор офиса."
	case errors.Is(err, repository.ErrOnboardingTransition):
		return "Действие недоступно в текущем статусе заявки."
	case errors.Is(err, repository.ErrOnboardingNotFound):
		return "Заявка не найдена."
	default:
		return "Не удалось сохранить изменения."
	}
}

func (h *Handler) onboardingList(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)
	if !h.canManageOnboarding(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	archive := r.URL.Query().Get("archive") == "1"
	requests, err := h.store.OnboardingRequests(r.Context(), session.ActiveCompanyID, archive)
	if err != nil {
		h.logger.Printf("list onboarding requests: %v", err)
		http.Error(w, "onboarding error", http.StatusInternalServerError)
		return
	}
	title := "Заявки на рабочие места"
	if archive {
		title = "Архив заявок на рабочие места"
	}
	notice := ""
	if r.URL.Query().Get("created") == "1" {
		notice = "Заявка создана."
	}
	h.render(w, r, http.StatusOK, "onboarding_list.html", Page{
		Title:               title,
		ActivePage:          "management",
		User:                session.User,
		ActiveCompanyID:     session.ActiveCompanyID,
		CSRFToken:           h.csrfToken(r),
		CanManage:           h.canManage(session),
		CanManageAccounts:   h.canManageAccounts(session),
		OnboardingRequests:  requests,
		OnboardingArchive:   archive,
		OnboardingCanManage: true,
		Notice:              notice,
	})
}

func (h *Handler) renderOnboardingNew(
	w http.ResponseWriter, r *http.Request, session domain.SessionContext,
	status int, form domain.OnboardingInput, message string,
) {
	departments, err := h.departments(r.Context(), session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load departments for onboarding form: %v", err)
		http.Error(w, "onboarding error", http.StatusInternalServerError)
		return
	}
	positions, err := h.store.Positions(r.Context(), session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load positions for onboarding form: %v", err)
		http.Error(w, "onboarding error", http.StatusInternalServerError)
		return
	}
	h.render(w, r, status, "onboarding_new.html", Page{
		Title:             "Новая заявка на рабочее место",
		ActivePage:        "management",
		User:              session.User,
		ActiveCompanyID:   session.ActiveCompanyID,
		CSRFToken:         h.csrfToken(r),
		CanManage:         h.canManage(session),
		CanManageAccounts: h.canManageAccounts(session),
		OnboardingForm:    form,
		Departments:       departments,
		Positions:         positions,
		Error:             message,
	})
}

func (h *Handler) onboardingNewPage(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)
	if !h.canManageOnboarding(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	h.renderOnboardingNew(w, r, session, http.StatusOK, domain.OnboardingInput{}, "")
}

func onboardingInputFromForm(r *http.Request) domain.OnboardingInput {
	departmentID, _ := strconv.Atoi(r.FormValue("department_id"))
	positionID, _ := strconv.Atoi(r.FormValue("position_id"))
	return domain.OnboardingInput{
		LastName:     strings.TrimSpace(r.FormValue("last_name")),
		FirstName:    strings.TrimSpace(r.FormValue("first_name")),
		MiddleName:   strings.TrimSpace(r.FormValue("middle_name")),
		DepartmentID: departmentID,
		PositionID:   positionID,
		StartDate:    strings.TrimSpace(r.FormValue("start_date")),
		Comment:      strings.TrimSpace(r.FormValue("comment")),
	}
}

func (h *Handler) onboardingCreate(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)
	if !h.canManageOnboarding(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	form := onboardingInputFromForm(r)
	request, err := h.store.CreateOnboardingRequest(
		r.Context(), session.User.ID, session.ActiveCompanyID, form,
	)
	if err != nil {
		h.renderOnboardingNew(w, r, session, http.StatusBadRequest, form, onboardingUserMessage(err))
		return
	}
	if err := h.issueOnboardingLinks(r.Context(), session.User.ID, session.ActiveCompanyID, request.ID); err != nil {
		h.logger.Printf("issue onboarding links: %v", err)
	}
	http.Redirect(w, r, "/management/onboarding/"+strconv.Itoa(request.ID)+"?created=1", http.StatusSeeOther)
}

func (h *Handler) onboardingSession() (domain.SessionContext, bool) {
	return domain.SessionContext{}, false
}

func (h *Handler) onboardingCard(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)
	requestID, err := onboardingIDFromPath(r, "id")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	h.renderOnboardingCard(w, r, session, requestID, http.StatusOK, "", "")
}

func (h *Handler) onboardingCanAccess(
	ctx context.Context, session domain.SessionContext, request domain.OnboardingRequest,
) (bool, bool, error) {
	if h.canManageOnboarding(session) {
		return true, true, nil
	}
	ok, err := h.store.OnboardingIsParticipant(ctx, request.CompanyID, request.ID, session.User.ID)
	if err != nil || !ok {
		return false, false, err
	}
	manager, err := h.store.OnboardingIsManagerRecipient(ctx, request.CompanyID, request.ID, session.User.ID)
	return true, manager, err
}

func (h *Handler) onboardingCanEditEmail(
	ctx context.Context, session domain.SessionContext, request domain.OnboardingRequest,
	manager bool,
) bool {
	if h.canManageOnboarding(session) || manager {
		return true
	}
	for _, service := range request.Services {
		if service.IsEmailService && service.ExecutorUserID == session.User.ID {
			return true
		}
	}
	return false
}

func (h *Handler) onboardingCanCompleteService(
	session domain.SessionContext, request domain.OnboardingRequest, service domain.OnboardingServiceRequest,
) bool {
	if h.canManageOnboarding(session) {
		return true
	}
	return service.ExecutorUserID > 0 && service.ExecutorUserID == session.User.ID
}

func (h *Handler) onboardingCanEditEquipment(
	session domain.SessionContext, request domain.OnboardingRequest,
) bool {
	if h.canManageOnboarding(session) {
		return true
	}
	return request.EquipmentExecutorUserID > 0 && request.EquipmentExecutorUserID == session.User.ID
}

func (h *Handler) renderOnboardingCard(
	w http.ResponseWriter, r *http.Request, session domain.SessionContext,
	requestID, status int, message, notice string,
) {
	request, err := h.store.OnboardingRequest(r.Context(), session.ActiveCompanyID, requestID)
	if errors.Is(err, repository.ErrOnboardingNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		h.logger.Printf("load onboarding request: %v", err)
		http.Error(w, "onboarding error", http.StatusInternalServerError)
		return
	}
	canAccess, manager, err := h.onboardingCanAccess(r.Context(), session, request)
	if err != nil {
		h.logger.Printf("check onboarding access: %v", err)
		http.Error(w, "onboarding error", http.StatusInternalServerError)
		return
	}
	if !canAccess {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if notice == "" {
		switch r.URL.Query().Get("updated") {
		case "1":
			notice = "Изменения сохранены."
		}
	}
	if notice == "" && r.URL.Query().Get("created") == "1" {
		notice = "Заявка создана."
	}
	if notice == "" && r.URL.Query().Get("cancelled") == "1" {
		notice = "Заявка отменена и перенесена в архив."
	}
	if notice == "" && r.URL.Query().Get("links") == "1" {
		notice = "Ссылки руководителям перевыпущены."
	}
	services, err := h.store.Services(r.Context(), session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load services for onboarding card: %v", err)
		http.Error(w, "onboarding error", http.StatusInternalServerError)
		return
	}

	canManage := h.canManageOnboarding(session)
	canEditSelection := (canManage || manager) &&
		(request.Status == domain.OnboardingStatusAwaitingServices ||
			request.Status == domain.OnboardingStatusWaitingStart)
	canEditEmail := request.Status != domain.OnboardingStatusCancelled &&
		h.onboardingCanEditEmail(r.Context(), session, request, manager)
	canManageStatus := canManage && request.Status != domain.OnboardingStatusActive &&
		request.Status != domain.OnboardingStatusCancelled
	canCompleteEquipment := request.EquipmentRequired &&
		(request.EquipmentStatus == domain.OnboardingEquipmentPending ||
			request.EquipmentStatus == domain.OnboardingEquipmentDeletion) &&
		h.onboardingCanEditEquipment(session, request)

	h.render(w, r, status, "onboarding_card.html", Page{
		Title:                          "Заявка: " + request.FullName(),
		ActivePage:                     "management",
		User:                           session.User,
		ActiveCompanyID:                session.ActiveCompanyID,
		CSRFToken:                      h.csrfToken(r),
		CanManage:                      h.canManage(session),
		CanManageAccounts:              h.canManageAccounts(session),
		OnboardingRequest:              &request,
		OnboardingRequests:             nil,
		OnboardingCanManage:            canManage,
		OnboardingCanEditSelection:     canEditSelection,
		OnboardingCanEditEmail:         canEditEmail,
		OnboardingCanActivate:          canManageStatus,
		OnboardingCanCancel:            canManageStatus,
		OnboardingCanCompleteEquipment: canCompleteEquipment,
		OnboardingUserID:               session.User.ID,
		Services:                       services,
		Notice:                         notice,
		Error:                          message,
	})
}

func (h *Handler) onboardingSelectionUpdate(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)
	requestID, err := onboardingIDFromPath(r, "id")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	request, err := h.store.OnboardingRequest(r.Context(), session.ActiveCompanyID, requestID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	manager := false
	if !h.canManageOnboarding(session) {
		manager, _ = h.store.OnboardingIsManagerRecipient(
			r.Context(), session.ActiveCompanyID, requestID, session.User.ID,
		)
		if !manager {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	var serviceIDs []int
	for _, raw := range r.PostForm["service_ids"] {
		if id, err := strconv.Atoi(raw); err == nil && id > 0 {
			serviceIDs = append(serviceIDs, id)
		}
	}
	input := domain.OnboardingSelectionInput{
		ServiceIDs:          serviceIDs,
		ServicesNotRequired: r.FormValue("services_not_required") != "",
		WaitForEmail:        r.FormValue("wait_for_email") != "",
		EquipmentRequired:   r.FormValue("equipment_required") != "",
		AdditionalComment:   strings.TrimSpace(r.FormValue("additional_comment")),
		ConfirmChange:       r.FormValue("confirm_change") != "",
	}
	if request.Status != domain.OnboardingStatusAwaitingServices && !input.ConfirmChange {
		h.renderOnboardingCard(
			w, r, session, requestID, http.StatusBadRequest,
			"Подтвердите изменение выбора сервисов.", "",
		)
		return
	}
	if _, err := h.store.UpdateOnboardingSelection(
		r.Context(), session.User.ID, session.ActiveCompanyID, requestID, input,
	); err != nil {
		h.logger.Printf("update onboarding selection: %v", err)
		h.renderOnboardingCard(
			w, r, session, requestID, http.StatusBadRequest, onboardingUserMessage(err), "",
		)
		return
	}
	h.dispatchOnboardingNotifications(r.Context(), session.ActiveCompanyID, requestID)
	http.Redirect(w, r, "/management/onboarding/"+strconv.Itoa(requestID)+"?updated=1", http.StatusSeeOther)
}

func (h *Handler) onboardingEmailUpdate(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)
	requestID, err := onboardingIDFromPath(r, "id")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	request, err := h.store.OnboardingRequest(r.Context(), session.ActiveCompanyID, requestID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	canAccess, manager, err := h.onboardingCanAccess(r.Context(), session, request)
	if err != nil || !canAccess {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if !h.onboardingCanEditEmail(r.Context(), session, request, manager) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	email := strings.TrimSpace(r.FormValue("email"))
	updated, err := h.store.SetOnboardingEmail(
		r.Context(), session.User.ID, session.ActiveCompanyID, requestID, email,
	)
	if err != nil {
		h.renderOnboardingCard(w, r, session, requestID, http.StatusBadRequest, onboardingUserMessage(err), "")
		return
	}
	h.dispatchOnboardingNotifications(r.Context(), session.ActiveCompanyID, requestID)
	if updated.Status == domain.OnboardingStatusActive &&
		updated.Email != "" && updated.InvitationSentAt == "" {
		if err := h.loginLinks.SendLoginInvitation(
			r.Context(), session.ActiveCompanyID, updated.Email,
		); err != nil {
			h.logger.Printf("send onboarding invitation: %v", err)
		} else {
			_ = h.store.MarkOnboardingInvitationSent(r.Context(), session.ActiveCompanyID, requestID)
		}
	}
	http.Redirect(w, r, "/management/onboarding/"+strconv.Itoa(requestID)+"?updated=1", http.StatusSeeOther)
}

func (h *Handler) onboardingCommentAdd(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)
	requestID, err := onboardingIDFromPath(r, "id")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	request, err := h.store.OnboardingRequest(r.Context(), session.ActiveCompanyID, requestID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	canAccess, _, err := h.onboardingCanAccess(r.Context(), session, request)
	if err != nil || !canAccess {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	stage := strings.TrimSpace(r.FormValue("stage"))
	if stage != domain.OnboardingStageServices && stage != domain.OnboardingStageEquipment {
		stage = domain.OnboardingStage2
	}
	if err := h.store.AddOnboardingComment(
		r.Context(), session.User.ID, session.ActiveCompanyID, requestID,
		stage, strings.TrimSpace(r.FormValue("comment")),
	); err != nil {
		h.renderOnboardingCard(w, r, session, requestID, http.StatusBadRequest, onboardingUserMessage(err), "")
		return
	}
	http.Redirect(w, r, "/management/onboarding/"+strconv.Itoa(requestID)+"?updated=1", http.StatusSeeOther)
}

func (h *Handler) onboardingActivate(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)
	if !h.canManageOnboarding(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	requestID, err := onboardingIDFromPath(r, "id")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	before, err := h.store.OnboardingRequest(r.Context(), session.ActiveCompanyID, requestID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	updated, err := h.store.ActivateOnboardingRequest(
		r.Context(), session.User.ID, session.ActiveCompanyID, requestID,
	)
	if err != nil {
		h.renderOnboardingCard(w, r, session, requestID, http.StatusBadRequest, onboardingUserMessage(err), "")
		return
	}
	h.dispatchOnboardingNotifications(r.Context(), session.ActiveCompanyID, requestID)
	if before.Email != "" && updated.Email != "" && updated.InvitationSentAt == "" {
		if err := h.loginLinks.SendLoginInvitation(
			r.Context(), session.ActiveCompanyID, updated.Email,
		); err != nil {
			h.logger.Printf("send onboarding invitation: %v", err)
		} else {
			_ = h.store.MarkOnboardingInvitationSent(r.Context(), session.ActiveCompanyID, requestID)
		}
	}
	http.Redirect(w, r, "/management/onboarding/"+strconv.Itoa(requestID)+"?updated=1", http.StatusSeeOther)
}

func (h *Handler) onboardingCancel(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)
	if !h.canManageOnboarding(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	requestID, err := onboardingIDFromPath(r, "id")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if _, err := h.store.CancelOnboardingRequest(
		r.Context(), session.User.ID, session.ActiveCompanyID, requestID,
	); err != nil {
		h.renderOnboardingCard(w, r, session, requestID, http.StatusBadRequest, onboardingUserMessage(err), "")
		return
	}
	h.dispatchOnboardingNotifications(r.Context(), session.ActiveCompanyID, requestID)
	http.Redirect(w, r, "/management/onboarding/"+strconv.Itoa(requestID)+"?cancelled=1", http.StatusSeeOther)
}

func (h *Handler) onboardingLinksReissue(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)
	if !h.canManageOnboarding(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	requestID, err := onboardingIDFromPath(r, "id")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := h.issueOnboardingLinks(
		r.Context(), session.User.ID, session.ActiveCompanyID, requestID,
	); err != nil {
		h.logger.Printf("reissue onboarding links: %v", err)
		h.renderOnboardingCard(w, r, session, requestID, http.StatusBadRequest, "Не удалось перевыпустить ссылки.", "")
		return
	}
	http.Redirect(w, r, "/management/onboarding/"+strconv.Itoa(requestID)+"?links=1", http.StatusSeeOther)
}

func (h *Handler) onboardingEquipmentUpdate(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)
	requestID, err := onboardingIDFromPath(r, "id")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	request, err := h.store.OnboardingRequest(r.Context(), session.ActiveCompanyID, requestID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if !h.canManageOnboarding(session) &&
		!h.onboardingCanEditEquipment(session, request) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if err := h.store.UpdateOnboardingEquipment(
		r.Context(), session.User.ID, session.ActiveCompanyID, requestID,
		strings.TrimSpace(r.FormValue("status")),
		strings.TrimSpace(r.FormValue("comment")),
	); err != nil {
		h.renderOnboardingCard(w, r, session, requestID, http.StatusBadRequest, onboardingUserMessage(err), "")
		return
	}
	http.Redirect(w, r, "/management/onboarding/"+strconv.Itoa(requestID)+"?updated=1", http.StatusSeeOther)
}

func (h *Handler) onboardingServiceComplete(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)
	requestID, err := onboardingIDFromPath(r, "id")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	serviceRequestID, err := onboardingIDFromPath(r, "serviceID")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	request, err := h.store.OnboardingRequest(r.Context(), session.ActiveCompanyID, requestID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	var target *domain.OnboardingServiceRequest
	for i := range request.Services {
		if request.Services[i].ID == serviceRequestID {
			target = &request.Services[i]
			break
		}
	}
	if target == nil {
		http.NotFound(w, r)
		return
	}
	if !h.onboardingCanCompleteService(session, request, *target) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if err := h.store.CompleteOnboardingService(
		r.Context(), session.User.ID, session.ActiveCompanyID, serviceRequestID,
		strings.TrimSpace(r.FormValue("action")),
		strings.TrimSpace(r.FormValue("login")),
		strings.TrimSpace(r.FormValue("note")),
	); err != nil {
		h.renderOnboardingCard(w, r, session, requestID, http.StatusBadRequest, onboardingUserMessage(err), "")
		return
	}
	http.Redirect(w, r, "/management/onboarding/"+strconv.Itoa(requestID)+"?updated=1", http.StatusSeeOther)
}

func (h *Handler) onboardingMagicLink(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(r.PathValue("token"))
	if token == "" {
		http.NotFound(w, r)
		return
	}
	hash := sha256Hex(token)
	result, err := h.store.ConsumeOnboardingToken(r.Context(), hash, time.Now().UTC())
	if errors.Is(err, repository.ErrOnboardingTokenInvalid) {
		http.Error(w, "Ссылка недействительна или истекла.", http.StatusForbidden)
		return
	}
	if err != nil {
		h.logger.Printf("consume onboarding token: %v", err)
		http.Error(w, "onboarding error", http.StatusInternalServerError)
		return
	}
	if _, err := h.startSession(w, r, result.UserID, result.CompanyID); err != nil {
		h.logger.Printf("start onboarding session: %v", err)
		http.Error(w, "session error", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/management/onboarding/"+strconv.Itoa(result.RequestID), http.StatusSeeOther)
}

func sha256Hex(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func (h *Handler) onboardingBaseURL(ctx context.Context, companyID int) string {
	base, err := h.hosts.AppBaseURL(ctx, companyID)
	if err != nil {
		return ""
	}
	return strings.TrimRight(base, "/")
}

func (h *Handler) issueOnboardingLinks(
	ctx context.Context, actorUserID, companyID, requestID int,
) error {
	request, err := h.store.OnboardingRequest(ctx, companyID, requestID)
	if err != nil {
		return err
	}
	recipients, err := h.store.OnboardingManagerRecipients(ctx, companyID, requestID)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	tokenInputs := make([]domain.OnboardingTokenInput, 0, len(recipients))
	rawTokens := make([]string, 0, len(recipients))
	for _, recipient := range recipients {
		raw, err := sqlstore.NewToken()
		if err != nil {
			return err
		}
		rawTokens = append(rawTokens, raw)
		tokenInputs = append(tokenInputs, domain.OnboardingTokenInput{
			RecipientUserID: recipient.UserID,
			Email:           recipient.Email,
			TokenHash:       sha256Hex(raw),
			ExpiresAt:       now.Add(onboardingTokenTTL),
		})
	}
	if err := h.store.ReplaceOnboardingTokens(
		ctx, actorUserID, companyID, requestID, tokenInputs,
	); err != nil {
		return err
	}
	base := h.onboardingBaseURL(ctx, companyID)
	for i, recipient := range recipients {
		link := base + "/onboarding/link/" + rawTokens[i]
		h.sendOnboardingMail(ctx, companyID, domain.NotificationTemplateOnboardingManager, recipient, map[string]string{
			"CANDIDATE":  request.FullName(),
			"START_DATE": request.StartDate,
			"EMAIL":      request.Email,
			"LINK":       link,
		})
	}
	return nil
}

func (h *Handler) sendOnboardingMail(
	ctx context.Context,
	companyID int,
	kind string,
	recipient domain.OnboardingRecipient,
	extra map[string]string,
) {
	if strings.TrimSpace(recipient.Email) == "" {
		return
	}
	company, err := h.store.GetCompany(ctx, companyID)
	if err != nil {
		log.Printf("onboarding mail: load company: %v", err)
		return
	}
	template, err := h.settings.NotificationTemplate(ctx, companyID, kind)
	if err != nil {
		if fallback, ok := domain.DefaultNotificationTemplate(kind); ok {
			template = fallback
		} else {
			return
		}
	}

	name := recipient.FirstName
	if strings.TrimSpace(name) == "" {
		name = recipient.FullName
		if strings.TrimSpace(name) == "" {
			name = recipient.LastName
		}
	}
	fullName := recipient.FullName
	if strings.TrimSpace(fullName) == "" {
		fullName = strings.TrimSpace(recipient.LastName + " " + recipient.FirstName)
	}

	vars := map[string]string{
		"NAME":       name,
		"FULLNAME":   fullName,
		"COMPANY":    company.Name,
		"CANDIDATE":  "",
		"START_DATE": "",
		"EMAIL":      "",
		"LINK":       "",
		"SERVICES":   "",
	}
	for key, value := range extra {
		vars[key] = value
	}
	pairs := make([]string, 0, len(vars)*2)
	for key, value := range vars {
		pairs = append(pairs, "%"+key+"%", value)
	}
	replacer := strings.NewReplacer(pairs...)
	subject := replacer.Replace(template.Subject)
	text := replacer.Replace(template.Body)
	htmlBody := "<div>" + strings.ReplaceAll(html.EscapeString(text), "\n", "<br>") + "</div>"

	if err := h.settings.Send(ctx, companyID, mailer.Message{
		To:      recipient.Email,
		Subject: subject,
		Text:    text,
		HTML:    htmlBody,
	}); err != nil {
		log.Printf("onboarding mail %s to %s: %v", kind, recipient.Email, err)
	}
}

func (h *Handler) onboardingFeature() {}

func (h *Handler) dispatchOnboardingNotifications(ctx context.Context, companyID, requestID int) {
	plan, err := h.store.OnboardingNotificationPlan(ctx, companyID, requestID)
	if err != nil {
		h.logger.Printf("onboarding notification plan: %v", err)
		return
	}
	base := h.onboardingBaseURL(ctx, companyID)
	cardLink := base + "/management/onboarding/" + strconv.Itoa(requestID)
	request := plan.Request

	hrRecipients, err := h.store.OnboardingHRRecipients(ctx, companyID)
	if err != nil {
		h.logger.Printf("onboarding HR recipients: %v", err)
		return
	}

	for _, task := range plan.ServiceTasks {
		var pending, deletion []domain.OnboardingNotificationService
		for _, service := range task.Services {
			if service.Deletion {
				deletion = append(deletion, service)
			} else {
				pending = append(pending, service)
			}
		}
		var recipients []domain.OnboardingRecipient
		if task.Pool {
			recipients = hrRecipients
		} else {
			user, err := h.store.UserByID(ctx, task.ExecutorUserID)
			if err != nil {
				h.logger.Printf("onboarding executor %d: %v", task.ExecutorUserID, err)
				continue
			}
			recipients = []domain.OnboardingRecipient{{
				UserID: user.ID, Email: user.Email, FirstName: user.FirstName,
				LastName: user.LastName, FullName: user.Name,
			}}
		}
		for _, recipient := range recipients {
			if len(pending) > 0 {
				h.sendOnboardingMail(ctx, companyID, domain.NotificationTemplateOnboardingExecutor, recipient, map[string]string{
					"CANDIDATE":  request.FullName(),
					"START_DATE": request.StartDate,
					"EMAIL":      request.Email,
					"LINK":       cardLink,
					"SERVICES":   formatOnboardingServiceLines(pending),
				})
			}
			if len(deletion) > 0 {
				h.sendOnboardingMail(ctx, companyID, domain.NotificationTemplateOnboardingDeletion, recipient, map[string]string{
					"CANDIDATE":  request.FullName(),
					"START_DATE": request.StartDate,
					"EMAIL":      request.Email,
					"LINK":       cardLink,
					"SERVICES":   formatOnboardingServiceLines(deletion),
				})
			}
		}
	}

	if plan.EquipmentTask != nil {
		var recipients []domain.OnboardingRecipient
		if plan.EquipmentTask.Pool {
			recipients = hrRecipients
		} else if plan.EquipmentTask.ExecutorEmail != "" {
			recipients = []domain.OnboardingRecipient{{
				UserID:   plan.EquipmentTask.ExecutorUserID,
				Email:    plan.EquipmentTask.ExecutorEmail,
				FullName: plan.EquipmentTask.ExecutorName,
			}}
		} else if plan.EquipmentTask.ExecutorUserID > 0 {
			if user, err := h.store.UserByID(ctx, plan.EquipmentTask.ExecutorUserID); err == nil {
				recipients = []domain.OnboardingRecipient{{
					UserID: user.ID, Email: user.Email, FirstName: user.FirstName,
					LastName: user.LastName, FullName: user.Name,
				}}
			}
		}
		kind := domain.NotificationTemplateOnboardingSysadmin
		if plan.EquipmentDeletion {
			kind = domain.NotificationTemplateOnboardingDeletion
		}
		servicesText := "- Оборудование рабочего места"
		for _, recipient := range recipients {
			h.sendOnboardingMail(ctx, companyID, kind, recipient, map[string]string{
				"CANDIDATE":  request.FullName(),
				"START_DATE": request.StartDate,
				"EMAIL":      request.Email,
				"LINK":       cardLink,
				"SERVICES":   servicesText,
			})
		}
	}

	if err := h.store.MarkOnboardingNotificationsSent(
		ctx, companyID, requestID, plan.ServiceIDs, plan.DeletionIDs,
		plan.EquipmentTask != nil,
	); err != nil {
		h.logger.Printf("mark onboarding notifications: %v", err)
	}
}

func formatOnboardingServiceLines(items []domain.OnboardingNotificationService) string {
	lines := make([]string, 0, len(items))
	for _, item := range items {
		lines = append(lines, "- "+item.ServiceName)
	}
	return strings.Join(lines, "\n")
}
