package http

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"corporate-workspace/internal/access"
	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

const serviceSignerSlots = 5

// SignerSlot is one row of the signer form; Number is the priority.
type SignerSlot struct {
	Number     int
	PositionID int
}

func (h *Handler) canManageServices(session domain.SessionContext) bool {
	return session.Membership != nil &&
		access.CanManageServices(session.Membership.Role)
}

func (h *Handler) requireServiceManager(
	w http.ResponseWriter,
	r *http.Request,
) (domain.SessionContext, bool) {
	session := h.currentUser(r)

	if !h.canManageServices(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return session, false
	}

	return session, true
}

func (h *Handler) servicePage(
	r *http.Request,
	session domain.SessionContext,
	title string,
) Page {
	return Page{
		Title:                title,
		ActivePage:           "management",
		User:                 session.User,
		ActiveCompanyID:      session.ActiveCompanyID,
		CSRFToken:            h.csrfToken(r),
		CanManage:            h.canManage(session),
		CanManageAccounts:    h.canManageAccounts(session),
		CanManageDepartments: h.canManageDepartments(session),
		CanManagePositions:   h.canManagePositions(session),
		CanManageServices:    true,
	}
}

func (h *Handler) servicesList(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireServiceManager(w, r)
	if !ok {
		return
	}

	services, err := h.store.Services(r.Context(), session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("list services: %v", err)
		http.Error(w, "services error", http.StatusInternalServerError)
		return
	}

	page := h.servicePage(r, session, msgServicesTitle)
	page.Services = services
	page.Notice = serviceNotice(r.URL.Query().Get("status"))

	h.render(w, r, http.StatusOK, "services.html", page)
}

func (h *Handler) renderServiceForm(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	status int,
	title, action, submit string,
	service *domain.Service,
	message string,
) {
	page := h.servicePage(r, session, title)
	page.Service = service
	page.FormAction = action
	page.SubmitLabel = submit
	page.Error = message

	if service.ID > 0 {
		positions, err := h.store.Positions(r.Context(), session.ActiveCompanyID)
		if err != nil {
			h.logger.Printf("list positions: %v", err)
			http.Error(w, "services error", http.StatusInternalServerError)
			return
		}

		page.Positions = positions
		page.SignerSlots = signerSlots(service.Signers)
	}

	h.render(w, r, status, "service_form.html", page)
}

func (h *Handler) serviceNew(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireServiceManager(w, r)
	if !ok {
		return
	}

	h.renderServiceForm(
		w, r, session, http.StatusOK,
		msgServiceNewTitle,
		"/management/services/new",
		msgServiceCreateSubmit,
		&domain.Service{Kind: domain.ServiceKindExternal, Active: true},
		"",
	)
}

func (h *Handler) serviceCreate(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireServiceManager(w, r)
	if !ok {
		return
	}

	name, description, kind, _ := serviceFromForm(r)
	service := &domain.Service{
		Name: name, Description: description, Kind: kind, Active: true,
		IsEmailService: r.FormValue("is_email_service") != "",
	}

	serviceID, err := h.store.CreateService(
		r.Context(), session.User.ID, session.ActiveCompanyID,
		name, description, kind,
	)
	if err == nil && service.IsEmailService {
		err = h.store.SetServiceEmailFlag(
			r.Context(), session.User.ID, session.ActiveCompanyID, serviceID, true,
		)
	}
	if err != nil {
		message, known := serviceUserMessage(err)
		status := http.StatusBadRequest

		if !known {
			h.logger.Printf("create service: %v", err)
			status = http.StatusInternalServerError
		}

		h.renderServiceForm(
			w, r, session, status,
			msgServiceNewTitle,
			"/management/services/new",
			msgServiceCreateSubmit,
			service,
			message,
		)
		return
	}

	http.Redirect(w, r, "/management/services?status=created", http.StatusSeeOther)
}

func (h *Handler) serviceEdit(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireServiceManager(w, r)
	if !ok {
		return
	}

	id, err := serviceIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	service, found, err := h.findService(r, session.ActiveCompanyID, id)
	if err != nil {
		h.logger.Printf("find service: %v", err)
		http.Error(w, "services error", http.StatusInternalServerError)
		return
	}
	if !found {
		http.NotFound(w, r)
		return
	}

	h.renderServiceForm(
		w, r, session, http.StatusOK,
		msgServiceEditTitle,
		serviceEditAction(id),
		msgServiceUpdateSubmit,
		&service,
		serviceNotice(r.URL.Query().Get("status")),
	)
}

func (h *Handler) serviceUpdate(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireServiceManager(w, r)
	if !ok {
		return
	}

	id, err := serviceIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	service, found, err := h.findService(r, session.ActiveCompanyID, id)
	if err != nil {
		h.logger.Printf("find service: %v", err)
		http.Error(w, "services error", http.StatusInternalServerError)
		return
	}
	if !found {
		http.NotFound(w, r)
		return
	}

	name, description, kind, active := serviceFromForm(r)
	service.Name, service.Description = name, description
	service.Kind, service.Active = kind, active
	service.IsEmailService = r.FormValue("is_email_service") != ""

	err = h.store.UpdateService(
		r.Context(), session.User.ID, session.ActiveCompanyID, id,
		name, description, kind, active,
	)
	if err == nil {
		err = h.store.SetServiceEmailFlag(
			r.Context(), session.User.ID, session.ActiveCompanyID, id,
			service.IsEmailService,
		)
	}
	if err != nil {
		message, known := serviceUserMessage(err)
		status := http.StatusBadRequest

		if !known {
			h.logger.Printf("update service: %v", err)
			status = http.StatusInternalServerError
		}

		h.renderServiceForm(
			w, r, session, status,
			msgServiceEditTitle,
			serviceEditAction(id),
			msgServiceUpdateSubmit,
			&service,
			message,
		)
		return
	}

	http.Redirect(w, r, "/management/services?status=updated", http.StatusSeeOther)
}

func (h *Handler) serviceSignersSet(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireServiceManager(w, r)
	if !ok {
		return
	}

	id, err := serviceIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	var signers []domain.ServiceSigner

	for i := 1; i <= serviceSignerSlots; i++ {
		positionID, _ := strconv.Atoi(
			strings.TrimSpace(r.PostFormValue("position_" + strconv.Itoa(i))),
		)
		if positionID > 0 {
			signers = append(signers, domain.ServiceSigner{
				PositionID: positionID,
				Priority:   len(signers) + 1,
			})
		}
	}

	err = h.store.SetServiceSigners(
		r.Context(), session.User.ID, session.ActiveCompanyID, id, signers,
	)
	if err != nil {
		message, known := serviceUserMessage(err)
		status := http.StatusBadRequest

		if !known {
			h.logger.Printf("set service signers: %v", err)
			status = http.StatusInternalServerError
		}

		service, found, findErr := h.findService(r, session.ActiveCompanyID, id)
		if findErr != nil || !found {
			http.NotFound(w, r)
			return
		}

		h.renderServiceForm(
			w, r, session, status,
			msgServiceEditTitle,
			serviceEditAction(id),
			msgServiceUpdateSubmit,
			&service,
			message,
		)
		return
	}

	http.Redirect(
		w, r,
		serviceEditAction(id)+"?status=signers",
		http.StatusSeeOther,
	)
}

func (h *Handler) findService(
	r *http.Request,
	companyID, id int,
) (domain.Service, bool, error) {
	services, err := h.store.Services(r.Context(), companyID)
	if err != nil {
		return domain.Service{}, false, err
	}

	for _, service := range services {
		if service.ID == id {
			return service, true, nil
		}
	}

	return domain.Service{}, false, nil
}

func signerSlots(signers []domain.ServiceSigner) []SignerSlot {
	slots := make([]SignerSlot, serviceSignerSlots)

	for i := range slots {
		slots[i].Number = i + 1
		if i < len(signers) {
			slots[i].PositionID = signers[i].PositionID
		}
	}

	return slots
}

func serviceFromForm(r *http.Request) (name, description, kind string, active bool) {
	name = strings.Join(strings.Fields(r.FormValue("name")), " ")
	description = strings.TrimSpace(r.FormValue("description"))
	kind = r.FormValue("kind")
	active = r.FormValue("active") == "1"

	return name, description, kind, active
}

func serviceIDFromPath(r *http.Request) (int, error) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		return 0, errors.New("invalid service id")
	}

	return id, nil
}

func serviceEditAction(id int) string {
	return "/management/services/" + strconv.Itoa(id) + "/edit"
}

func serviceNotice(status string) string {
	switch status {
	case "created":
		return msgServiceCreated
	case "updated":
		return msgServiceUpdated
	case "signers":
		return msgServiceSignersSaved
	case "added":
		return msgServiceAccountAdded
	case "closed":
		return msgServiceAccountClosed
	default:
		return ""
	}
}

func serviceUserMessage(err error) (string, bool) {
	switch {
	case errors.Is(err, repository.ErrServiceNameInvalid):
		return msgServiceNameInvalid, true
	case errors.Is(err, repository.ErrServiceNameTaken):
		return msgServiceNameTaken, true
	case errors.Is(err, repository.ErrServiceKindInvalid):
		return msgServiceKindInvalid, true
	case errors.Is(err, repository.ErrServiceNotFound):
		return msgServiceNotFound, true
	case errors.Is(err, repository.ErrServiceSignersInvalid):
		return msgServiceSignersInvalid, true
	case errors.Is(err, repository.ErrServiceAccountInvalid):
		return msgServiceAccountInvalid, true
	case errors.Is(err, repository.ErrServiceAccountDuplicate):
		return msgServiceAccountDuplicate, true
	case errors.Is(err, repository.ErrServiceAccountNotFound):
		return msgServiceAccountNotFound, true
	default:
		return msgServiceSaveFailed, false
	}
}
