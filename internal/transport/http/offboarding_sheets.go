package http

import (
	"context"
	"net/http"
	"strconv"

	"corporate-workspace/internal/domain"
)

func (h *Handler) offboardingTemplateSheet(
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

	template, err := h.offboardingTemplates.Get(r.Context(), session, templateID)
	if err != nil {
		h.offboardingTemplateError(w, err)
		return
	}

	employees, err := h.store.ActiveEmployees(
		r.Context(),
		session.ActiveCompanyID,
	)
	if err != nil {
		h.logger.Printf("load employees for offboarding sheet: %v", err)
		http.Error(w, "employees error", http.StatusInternalServerError)
		return
	}

	employeeID, _ := strconv.Atoi(r.URL.Query().Get("employee_id"))

	if employeeID == 0 {
		h.render(w, r, http.StatusOK, "offboardingsheetsetup.html", Page{
			Title:                           "Обходной лист",
			ActivePage:                      "management",
			OffboardingTemplate:             template,
			OffboardingSheetEmployeeOptions: employees,
			CSRFToken:                       h.csrfToken(r),
			FormAction: "/management/offboarding-templates/" +
				strconv.Itoa(templateID) + "/sheet",
			SubmitLabel: "Продолжить",
		})
		return
	}

	employee, err := h.offboardingSheetEmployee(
		r.Context(),
		session.ActiveCompanyID,
		employeeID,
	)
	if err != nil {
		h.offboardingTemplateError(w, err)
		return
	}

	draft, err := h.offboardingSheetDraft(
		r.Context(),
		session,
		template,
		employee,
	)
	if err != nil {
		h.logger.Printf("build offboarding sheet draft: %v", err)
		http.Error(w, "offboarding sheet error", http.StatusInternalServerError)
		return
	}

	h.render(w, r, http.StatusOK, "offboardingsheetsetup.html", Page{
		Title:                           "Обходной лист",
		ActivePage:                      "management",
		OffboardingTemplate:             template,
		OffboardingSheetEmployeeOptions: employees,
		OffboardingSheetDraft:           draft,
		CSRFToken:                       h.csrfToken(r),
		FormAction: "/management/offboarding-templates/" +
			strconv.Itoa(templateID) + "/sheet",
		SubmitLabel: "Сформировать лист",
	})
}

func (h *Handler) offboardingTemplateSheetGenerate(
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

	template, err := h.offboardingTemplates.Get(r.Context(), session, templateID)
	if err != nil {
		h.offboardingTemplateError(w, err)
		return
	}

	positionNames, err := h.offboardingPositionNames(
		r.Context(),
		session.ActiveCompanyID,
	)
	if err != nil {
		h.offboardingTemplateError(w, err)
		return
	}

	employeeID, err := strconv.Atoi(r.FormValue("employee_id"))
	if err != nil || employeeID <= 0 {
		http.Error(w, "выберите сотрудника", http.StatusBadRequest)
		return
	}

	employee, err := h.offboardingSheetEmployee(
		r.Context(),
		session.ActiveCompanyID,
		employeeID,
	)
	if err != nil {
		h.offboardingTemplateError(w, err)
		return
	}

	sheet := &domain.OffboardingSheet{
		TemplateName:     template.TemplateName,
		EmployeeName:     employee.FullName,
		EmployeePosition: employee.Position,
	}

	rows := make(map[int]*domain.OffboardingSheetRow)
	orderedRows := make([]*domain.OffboardingSheetRow, 0)

	for _, signer := range template.Signers {
		selectedID, _ := strconv.Atoi(
			r.FormValue("primary_signer_" + strconv.Itoa(signer.PositionID)),
		)

		var signerEmployee domain.OffboardingSheetEmployee

		if selectedID > 0 {
			signerEmployee, err = h.offboardingSheetEmployee(
				r.Context(),
				session.ActiveCompanyID,
				selectedID,
			)
			if err != nil {
				h.offboardingTemplateError(w, err)
				return
			}
		}

		row := &domain.OffboardingSheetRow{
			EmployeeID:   selectedID,
			EmployeeName: signerEmployee.FullName,
			PositionName: positionNames[signer.PositionID],
		}

		rows[selectedID] = row
		orderedRows = append(orderedRows, row)
	}

	accounts, err := h.store.ActiveServiceAccountsByEmployee(
		r.Context(),
		session.ActiveCompanyID,
		employeeID,
	)
	if err != nil {
		h.offboardingTemplateError(w, err)
		return
	}

	for _, account := range accounts {
		position, err := h.store.ServicePrimarySignerPosition(
			r.Context(),
			session.ActiveCompanyID,
			account.ServiceID,
		)
		if err != nil {
			h.offboardingTemplateError(w, err)
			return
		}

		selectedID, _ := strconv.Atoi(
			r.FormValue("service_signer_" + strconv.Itoa(account.ServiceID)),
		)

		var signerEmployee domain.OffboardingSheetEmployee

		if selectedID > 0 {
			signerEmployee, err = h.offboardingSheetEmployee(
				r.Context(),
				session.ActiveCompanyID,
				selectedID,
			)
			if err != nil {
				h.offboardingTemplateError(w, err)
				return
			}
		}

		row, exists := rows[selectedID]

		if !exists {
			row = &domain.OffboardingSheetRow{
				EmployeeID:   selectedID,
				EmployeeName: signerEmployee.FullName,
				PositionName: position.Name,
			}

			rows[selectedID] = row
			orderedRows = append(orderedRows, row)
		}

		row.Services = append(row.Services, account.ServiceName)
	}

	for _, row := range orderedRows {
		sheet.Rows = append(sheet.Rows, *row)
	}

	h.render(w, r, http.StatusOK, "offboardingsheet.html", Page{
		Title:            "Обходной лист",
		ActivePage:       "management",
		OffboardingSheet: sheet,
		CSRFToken:        h.csrfToken(r),
	})
}

func (h *Handler) offboardingSheetDraft(
	ctx context.Context,
	session domain.SessionContext,
	template domain.OffboardingTemplate,
	employee domain.OffboardingSheetEmployee,
) (*domain.OffboardingSheetDraft, error) {
	positionNames, err := h.offboardingPositionNames(
		ctx,
		session.ActiveCompanyID,
	)
	if err != nil {
		return nil, err
	}

	draft := &domain.OffboardingSheetDraft{
		Template: template,
		Employee: employee,
	}

	for _, signer := range template.Signers {
		employees, err := h.store.ActiveEmployeesByPosition(
			ctx,
			session.ActiveCompanyID,
			signer.PositionID,
		)
		if err != nil {
			return nil, err
		}

		draft.PrimarySigners = append(draft.PrimarySigners, domain.OffboardingSheetSignerOption{
			Position: domain.Position{
				ID:   signer.PositionID,
				Name: positionNames[signer.PositionID],
			},
			Employees: employees,
		})
	}

	accounts, err := h.store.ActiveServiceAccountsByEmployee(
		ctx,
		session.ActiveCompanyID,
		employee.ID,
	)
	if err != nil {
		return nil, err
	}

	for _, account := range accounts {
		position, err := h.store.ServicePrimarySignerPosition(
			ctx,
			session.ActiveCompanyID,
			account.ServiceID,
		)
		if err != nil {
			return nil, err
		}

		var employees []domain.OffboardingSheetEmployee
		if position.ID > 0 {
			employees, err = h.store.ActiveEmployeesByPosition(
				ctx,
				session.ActiveCompanyID,
				position.ID,
			)
			if err != nil {
				return nil, err
			}
		}

		account.SignerPosition = position
		account.Employees = employees
		draft.Services = append(draft.Services, account)
	}

	return draft, nil
}

func (h *Handler) offboardingPositionNames(
	ctx context.Context,
	companyID int,
) (map[int]string, error) {
	positions, err := h.store.Positions(ctx, companyID)
	if err != nil {
		return nil, err
	}

	names := make(map[int]string, len(positions))
	for _, position := range positions {
		names[position.ID] = position.Name
	}

	return names, nil
}

func (h *Handler) offboardingSheetEmployee(
	ctx context.Context,
	companyID, employeeID int,
) (domain.OffboardingSheetEmployee, error) {
	return h.store.OffboardingSheetEmployee(ctx, companyID, employeeID)
}
