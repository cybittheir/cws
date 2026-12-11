package http

import (
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/service"
)

type OffboardingPositionOption struct {
	Position domain.Position
	Selected bool
}

type OffboardingTemplateSignerOption struct {
	PositionID   int
	PositionName string
	SortOrder    int
}

func (h *Handler) offboardingTemplatesList(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)
	if !h.canManage(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	notice := ""

	switch r.URL.Query().Get("status") {
	case "created":
		notice = "Шаблон создан."
	case "updated":
		notice = "Шаблон обновлён."
	case "deleted":
		notice = "Шаблон удалён."
	}

	templates, err := h.offboardingTemplates.List(r.Context(), session)
	if err != nil {
		h.logger.Printf("list offboarding templates: %v", err)
		http.Error(w, "offboarding templates error", http.StatusInternalServerError)
		return
	}

	h.render(w, r, http.StatusOK, "offboardingtemplates.html", Page{
		Title:                "Offboarding templates",
		ActivePage:           "management",
		OffboardingTemplates: templates,
		Notice:               notice,
	})
}

func (h *Handler) offboardingTemplateNew(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)
	if !h.canManage(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	positions, err := h.store.Positions(r.Context(), session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load positions for offboarding template form: %v", err)
		http.Error(w, "positions error", http.StatusInternalServerError)
		return
	}

	h.render(w, r, http.StatusOK, "offboardingtemplateform.html", Page{
		Title:      "New offboarding template",
		ActivePage: "management",
		OffboardingPositionOptions: offboardingPositionOptions(
			positions,
			nil,
		),
		OffboardingTemplate: domain.OffboardingTemplate{
			CompanyID: session.ActiveCompanyID,
		},
		FormAction:  "/management/offboarding-templates/new",
		SubmitLabel: "Create template",
	})
}

func (h *Handler) offboardingTemplateCreate(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)
	if !h.canManage(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	input := h.offboardingTemplateInputFromForm(r)

	_, err := h.offboardingTemplates.Create(r.Context(), session, input)
	if err != nil {
		h.offboardingTemplateFormError(
			w,
			r,
			session,
			domain.OffboardingTemplate{
				TemplateName: input.TemplateName,
				Comment:      input.Comment,
			},
			input.PositionIDs,
			err,
			"/management/offboarding-templates/new",
			"Create template",
		)
		return
	}

	http.Redirect(
		w,
		r,
		"/management/offboarding-templates?status=created",
		http.StatusSeeOther,
	)
}

func (h *Handler) offboardingTemplateEdit(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)
	if !h.canManage(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	templateID, err := offboardingTemplateIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	template, err := h.offboardingTemplates.Get(r.Context(), session, templateID)
	if err != nil {
		h.offboardingTemplateError(w, err)
		return
	}

	positions, err := h.store.Positions(r.Context(), session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load positions for offboarding template form: %v", err)
		http.Error(w, "positions error", http.StatusInternalServerError)
		return
	}

	selected := make([]int, 0, len(template.Signers))
	for _, signer := range template.Signers {
		selected = append(selected, signer.PositionID)
	}

	positionNames := make(map[int]string, len(positions))
	for _, position := range positions {
		positionNames[position.ID] = position.Name
	}

	signerOptions := make([]OffboardingTemplateSignerOption, 0, len(template.Signers))
	for _, signer := range template.Signers {
		signerOptions = append(signerOptions, OffboardingTemplateSignerOption{
			PositionID:   signer.PositionID,
			PositionName: positionNames[signer.PositionID],
			SortOrder:    signer.SortOrder,
		})
	}

	h.render(w, r, http.StatusOK, "offboardingtemplateform.html", Page{
		Title:      "Шаблон обходного листа",
		ActivePage: "management",
		OffboardingPositionOptions: offboardingPositionOptions(
			positions,
			selected,
		),
		OffboardingSignerOptions: signerOptions,
		OffboardingTemplate:      template,
		SelectedPositionIDs:      selected,
		FormAction: "/management/offboarding-templates/" +
			strconv.Itoa(template.ID) + "/edit",
		SubmitLabel: "Сохранить",
	})
}

func (h *Handler) offboardingTemplateUpdate(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)
	if !h.canManage(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	templateID, err := offboardingTemplateIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	input := h.offboardingTemplateUpdateFromForm(r)

	_, err = h.offboardingTemplates.Update(
		r.Context(),
		session,
		templateID,
		input,
	)

	if err != nil {
		h.offboardingTemplateFormError(
			w,
			r,
			session,
			domain.OffboardingTemplate{
				ID:           templateID,
				TemplateName: input.TemplateName,
				Comment:      input.Comment,
			},
			input.PositionIDs,
			err,
			"/management/offboarding-templates/"+strconv.Itoa(templateID)+"/edit",
			"Save template",
		)
		return
	}

	http.Redirect(
		w,
		r,
		"/management/offboarding-templates?status=updated",
		http.StatusSeeOther,
	)
}

func (h *Handler) offboardingTemplateDelete(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)
	if !h.canManage(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	templateID, err := offboardingTemplateIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	if err := h.offboardingTemplates.Delete(r.Context(), session, templateID); err != nil {
		h.offboardingTemplateError(w, err)
		return
	}

	http.Redirect(
		w,
		r,
		"/management/offboarding-templates?status=deleted",
		http.StatusSeeOther,
	)
}

func (h *Handler) offboardingTemplateInputFromForm(r *http.Request) domain.OffboardingTemplateInput {
	return domain.OffboardingTemplateInput{
		TemplateName: strings.TrimSpace(r.FormValue("template_name")),
		Comment:      strings.TrimSpace(r.FormValue("comment")),
		PositionIDs:  offboardingPositionIDsFromForm(r),
	}
}

func (h *Handler) offboardingTemplateUpdateFromForm(r *http.Request) domain.OffboardingTemplateUpdate {
	return domain.OffboardingTemplateUpdate{
		TemplateName: strings.TrimSpace(r.FormValue("template_name")),
		Comment:      strings.TrimSpace(r.FormValue("comment")),
		PositionIDs:  offboardingPositionIDsFromForm(r),
	}
}

func offboardingPositionIDsFromForm(r *http.Request) []int {
	values := r.Form["position_ids"]
	positionIDs := make([]int, 0, len(values))

	for _, value := range values {
		positionID, err := strconv.Atoi(value)
		if err != nil || positionID <= 0 {
			continue
		}
		positionIDs = append(positionIDs, positionID)
	}

	return positionIDs
}

func (h *Handler) offboardingTemplateFormError(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	template domain.OffboardingTemplate,
	selectedPositionIDs []int,
	err error,
	formAction, submitLabel string,
) {
	positions, positionsErr := h.store.Positions(r.Context(), session.ActiveCompanyID)
	if positionsErr != nil {
		h.logger.Printf("load positions for offboarding template form error: %v", positionsErr)
		http.Error(w, "positions error", http.StatusInternalServerError)
		return
	}

	message := err.Error()
	if errors.Is(err, service.ErrOffboardingTemplateInvalid) {
		message = "Select each signer position only once"
	}

	h.render(w, r, http.StatusBadRequest, "offboardingtemplateform.html", Page{
		Title:      "Шаблон обходного листа",
		ActivePage: "management",
		OffboardingPositionOptions: offboardingPositionOptions(
			positions,
			selectedPositionIDs,
		),
		OffboardingTemplate: template,
		SelectedPositionIDs: selectedPositionIDs,
		FormAction:          formAction,
		SubmitLabel:         submitLabel,
		Error:               message,
	})

}

func (h *Handler) offboardingTemplateError(w http.ResponseWriter, err error) {
	if errors.Is(err, service.ErrOffboardingTemplateInvalid) {
		http.Error(w, "invalid offboarding template", http.StatusBadRequest)
		return
	}

	h.logger.Printf("offboarding template handler: %v", err)
	http.Error(w, "offboarding template error", http.StatusInternalServerError)
}

func offboardingTemplateIDFromPath(r *http.Request) (int, error) {
	templateID, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || templateID <= 0 {
		return 0, errors.New("invalid offboarding template id")
	}

	return templateID, nil
}

func offboardingPositionOptions(
	positions []domain.Position,
	selected []int,
) []OffboardingPositionOption {
	selectedIDs := make(map[int]bool, len(selected))
	for _, id := range selected {
		selectedIDs[id] = true
	}

	sorted := make([]domain.Position, len(positions))
	copy(sorted, positions)

	sort.Slice(sorted, func(i, j int) bool {
		return strings.ToLower(sorted[i].Name) < strings.ToLower(sorted[j].Name)
	})

	options := make([]OffboardingPositionOption, 0, len(sorted))
	for _, position := range sorted {
		options = append(options, OffboardingPositionOption{
			Position: position,
			Selected: selectedIDs[position.ID],
		})
	}

	return options
}

func (h *Handler) offboardingTemplateSignerMove(
	w http.ResponseWriter,
	r *http.Request,
) {
	session := h.currentUser(r)
	if !h.canManage(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	templateID, err := offboardingTemplateIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	positionID, err := strconv.Atoi(r.PathValue("positionID"))
	if err != nil || positionID <= 0 {
		http.NotFound(w, r)
		return
	}

	direction := r.FormValue("direction")
	if direction != "up" && direction != "down" {
		http.Error(w, "invalid move direction", http.StatusBadRequest)
		return
	}

	if err := h.store.MoveOffboardingTemplateSigner(
		r.Context(),
		session.ActiveCompanyID,
		templateID,
		positionID,
		direction,
	); err != nil {
		h.offboardingTemplateError(w, err)
		return
	}

	http.Redirect(
		w,
		r,
		"/management/offboarding-templates/"+strconv.Itoa(templateID)+"/edit",
		http.StatusSeeOther,
	)
}
