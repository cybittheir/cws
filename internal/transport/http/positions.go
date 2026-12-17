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

func (h *Handler) canManagePositions(session domain.SessionContext) bool {
	return session.Membership != nil &&
		access.CanManagePositions(session.Membership.Role)
}

func (h *Handler) requirePositionManager(
	w http.ResponseWriter,
	r *http.Request,
) (domain.SessionContext, bool) {
	session := h.currentUser(r)

	if !h.canManagePositions(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return session, false
	}

	return session, true
}

func (h *Handler) positionPage(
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
		CanManagePositions:   true,
		MattermostEnabled:    h.cfg.MattermostEnabled(),
	}
}

func (h *Handler) positionsList(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requirePositionManager(w, r)
	if !ok {
		return
	}

	h.renderPositionList(
		w, r, session, http.StatusOK,
		positionNotice(r.URL.Query().Get("status")), "",
	)
}

func (h *Handler) renderPositionList(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	status int,
	notice, message string,
) {
	positions, err := h.store.Positions(r.Context(), session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("list positions: %v", err)
		http.Error(w, "positions error", http.StatusInternalServerError)
		return
	}

	tags, err := h.store.Tags(r.Context(), session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("list tags: %v", err)
		http.Error(w, "tags error", http.StatusInternalServerError)
		return
	}

	page := h.positionPage(r, session, msgPositionsTitle)
	page.Positions = positions
	page.Tags = tags
	page.Notice = notice
	page.Error = message

	h.render(w, r, status, "positions.html", page)
}

func (h *Handler) renderPositionForm(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	status int,
	title, action, submit string,
	position *domain.Position,
	message string,
) {
	page := h.positionPage(r, session, title)
	page.Position = position
	page.FormAction = action
	page.SubmitLabel = submit
	page.Error = message

	h.render(w, r, status, "position_form.html", page)
}

func (h *Handler) positionNew(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requirePositionManager(w, r)
	if !ok {
		return
	}

	h.renderPositionForm(
		w, r, session, http.StatusOK,
		msgPositionNewTitle,
		"/management/positions/new",
		msgPositionCreateSubmit,
		&domain.Position{Rank: domain.PositionRankDefault},
		"",
	)
}

func (h *Handler) positionCreate(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requirePositionManager(w, r)
	if !ok {
		return
	}

	name := positionNameFromForm(r)
	rank, ok := positionRankFromForm(r, domain.PositionRankDefault)
	position := &domain.Position{Name: name, Rank: rank}

	renderForm := func(status int, message string) {
		h.renderPositionForm(
			w, r, session, status,
			msgPositionNewTitle,
			"/management/positions/new",
			msgPositionCreateSubmit,
			position,
			message,
		)
	}

	if name == "" {
		renderForm(http.StatusBadRequest, msgPositionNameInvalid)
		return
	}
	if !ok || !domain.ValidPositionRank(rank) {
		renderForm(http.StatusBadRequest, msgPositionRankInvalid)
		return
	}

	_, err := h.store.CreatePosition(
		r.Context(), session.User.ID, session.ActiveCompanyID, name, rank,
	)
	if err != nil {
		message, known := positionUserMessage(err)
		status := http.StatusBadRequest

		if !known {
			h.logger.Printf("create position: %v", err)
			status = http.StatusInternalServerError
		}

		renderForm(status, message)
		return
	}

	http.Redirect(w, r, "/management/positions?status=created", http.StatusSeeOther)
}

func (h *Handler) positionEdit(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requirePositionManager(w, r)
	if !ok {
		return
	}

	id, err := positionIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	position, found, err := h.findPosition(r, session.ActiveCompanyID, id)
	if err != nil {
		h.logger.Printf("find position: %v", err)
		http.Error(w, "positions error", http.StatusInternalServerError)
		return
	}
	if !found {
		http.NotFound(w, r)
		return
	}

	h.renderPositionForm(
		w, r, session, http.StatusOK,
		msgPositionEditTitle,
		positionEditAction(id),
		msgPositionUpdateSubmit,
		&position,
		"",
	)
}

func (h *Handler) positionUpdate(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requirePositionManager(w, r)
	if !ok {
		return
	}

	id, err := positionIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	position, found, err := h.findPosition(r, session.ActiveCompanyID, id)
	if err != nil {
		h.logger.Printf("find position: %v", err)
		http.Error(w, "positions error", http.StatusInternalServerError)
		return
	}
	if !found {
		http.NotFound(w, r)
		return
	}

	name := positionNameFromForm(r)
	rank, ok := positionRankFromForm(r, position.Rank)
	position.Name = name
	position.Rank = rank

	renderForm := func(status int, message string) {
		h.renderPositionForm(
			w, r, session, status,
			msgPositionEditTitle,
			positionEditAction(id),
			msgPositionUpdateSubmit,
			&position,
			message,
		)
	}

	if name == "" {
		renderForm(http.StatusBadRequest, msgPositionNameInvalid)
		return
	}
	if !ok || !domain.ValidPositionRank(rank) {
		renderForm(http.StatusBadRequest, msgPositionRankInvalid)
		return
	}

	err = h.store.RenamePosition(
		r.Context(), session.User.ID, session.ActiveCompanyID, id, name, rank,
	)
	if err != nil {
		message, known := positionUserMessage(err)
		status := http.StatusBadRequest

		if !known {
			h.logger.Printf("rename position: %v", err)
			status = http.StatusInternalServerError
		}

		renderForm(status, message)
		return
	}

	http.Redirect(w, r, "/management/positions?status=updated", http.StatusSeeOther)
}

func (h *Handler) positionDelete(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requirePositionManager(w, r)
	if !ok {
		return
	}

	id, err := positionIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	err = h.store.DeletePosition(
		r.Context(), session.User.ID, session.ActiveCompanyID, id,
	)
	if err != nil {
		message, known := positionUserMessage(err)
		status := http.StatusConflict

		if !known {
			h.logger.Printf("delete position: %v", err)
			status = http.StatusInternalServerError
		}

		h.renderPositionList(w, r, session, status, "", message)
		return
	}

	http.Redirect(w, r, "/management/positions?status=deleted", http.StatusSeeOther)
}

func (h *Handler) findPosition(
	r *http.Request,
	companyID, id int,
) (domain.Position, bool, error) {
	positions, err := h.store.Positions(r.Context(), companyID)
	if err != nil {
		return domain.Position{}, false, err
	}

	for _, position := range positions {
		if position.ID == id {
			return position, true, nil
		}
	}

	return domain.Position{}, false, nil
}

func positionNameFromForm(r *http.Request) string {
	return strings.Join(strings.Fields(r.FormValue("name")), " ")
}

func positionRankFromForm(r *http.Request, fallback int) (int, bool) {
	raw := strings.TrimSpace(r.FormValue("rank"))
	if raw == "" {
		return fallback, true
	}

	rank, err := strconv.Atoi(raw)
	if err != nil {
		return 0, false
	}

	return rank, true
}

func positionIDFromPath(r *http.Request) (int, error) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		return 0, errors.New("invalid position id")
	}

	return id, nil
}

func positionEditAction(id int) string {
	return "/management/positions/" + strconv.Itoa(id) + "/edit"
}

func positionNotice(status string) string {
	switch status {
	case "created":
		return msgPositionCreated
	case "updated":
		return msgPositionUpdated
	case "deleted":
		return msgPositionDeleted
	case "tag_created":
		return msgTagCreated
	case "tag_renamed":
		return msgTagRenamed
	case "tag_deleted":
		return msgTagDeleted
	default:
		return ""
	}
}

func positionUserMessage(err error) (string, bool) {
	switch {
	case errors.Is(err, repository.ErrPositionNameInvalid):
		return msgPositionNameInvalid, true
	case errors.Is(err, repository.ErrPositionNameTaken):
		return msgPositionNameTaken, true
	case errors.Is(err, repository.ErrPositionRankInvalid):
		return msgPositionRankInvalid, true
	case errors.Is(err, repository.ErrPositionNotFound):
		return msgPositionNotFound, true
	case errors.Is(err, repository.ErrPositionInUse):
		return msgPositionInUse, true
	default:
		return msgPositionSaveFailed, false
	}
}
