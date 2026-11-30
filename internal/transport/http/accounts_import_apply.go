package http

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"corporate-workspace/internal/repository"
	"corporate-workspace/internal/service"
)

func (h *Handler) accountImportApply(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	if !h.canManageAccounts(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	id := r.PathValue("batch")
	confirmed := make(map[int]bool)

	for _, value := range r.Form["confirm"] {
		if line, err := strconv.Atoi(value); err == nil {
			confirmed[line] = true
		}
	}

	report, reportID, err := h.imports.Apply(r.Context(), session, id, confirmed)

	switch {
	case err == nil:
	case errors.Is(err, repository.ErrImportBatchNotFound):
		h.renderImportUpload(w, r, session, http.StatusNotFound, msgImportExpired)
		return
	case errors.Is(err, service.ErrAccountForbidden):
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	case errors.Is(err, service.ErrImportNothingSelected):
		h.renderImportPreview(w, r, session, http.StatusBadRequest, id, msgImportNothingSelected)
		return
	default:
		h.logger.Printf("apply import: %v", err)

		message := msgImportApplyFailed

		var applyErr *repository.ImportApplyError
		if errors.As(err, &applyErr) {
			message = fmt.Sprintf(
				"Строка %d: %s %s",
				applyErr.Line, importApplyMessage(applyErr.Err), msgImportApplyFailed,
			)
		}

		h.renderImportPreview(w, r, session, http.StatusConflict, id, message)

		return
	}

	if reportID != "" {
		http.Redirect(w, r, "/accounts/import/report/"+reportID, http.StatusSeeOther)
		return
	}

	page := h.importPage(r, session, msgImportReportTitle)
	page.ImportReport = &report
	page.Notice = "Отчёт не удалось сохранить для скачивания, сохраните эту страницу."

	h.render(w, r, http.StatusOK, "account_import_report.html", page)
}

func importApplyMessage(err error) string {
	message := err.Error()

	switch {
	case errors.Is(err, repository.ErrLoginEmailTaken):
		return "этот email уже используется как логин другого пользователя."
	case errors.Is(err, repository.ErrAccountAlreadyLinked):
		return "сотрудник уже связан с этой компанией."
	case errors.Is(err, repository.ErrUserNotFound):
		return "пользователь не найден."
	case strings.Contains(message, "UNIQUE constraint failed: employees.company_id, employees.work_email"):
		return msgWorkEmailAlreadyUsed
	case strings.Contains(message, "department does not belong to company"):
		return msgDepartmentForeignCompany
	default:
		return "не удалось сохранить."
	}
}

func (h *Handler) accountImportReport(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	if !h.canManageAccounts(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	id := r.PathValue("id")

	report, err := h.imports.LoadReport(r.Context(), session, id)
	if errors.Is(err, repository.ErrImportBatchNotFound) {
		h.renderImportUpload(w, r, session, http.StatusNotFound, msgImportExpired)
		return
	}
	if errors.Is(err, service.ErrAccountForbidden) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if err != nil {
		h.logger.Printf("load import report: %v", err)
		h.renderImportUpload(w, r, session, http.StatusInternalServerError, msgImportFailed)

		return
	}

	page := h.importPage(r, session, msgImportReportTitle)
	page.ImportReport = &report
	page.ImportReportID = id

	h.render(w, r, http.StatusOK, "account_import_report.html", page)
}

func (h *Handler) accountImportReportCSV(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	if !h.canManageAccounts(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	report, err := h.imports.LoadReport(r.Context(), session, r.PathValue("id"))
	if errors.Is(err, repository.ErrImportBatchNotFound) {
		http.NotFound(w, r)
		return
	}
	if errors.Is(err, service.ErrAccountForbidden) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if err != nil {
		h.logger.Printf("load import report csv: %v", err)
		http.Error(w, "report error", http.StatusInternalServerError)

		return
	}

	var buf bytes.Buffer
	buf.WriteString("\uFEFF")

	writer := csv.NewWriter(&buf)
	writer.Comma = ';'

	_ = writer.Write([]string{"Строка", "Сотрудник", "Рабочий email", "Действие", "Результат", "Комментарий"})

	for _, outcome := range report.Outcomes {
		_ = writer.Write([]string{
			strconv.Itoa(outcome.Line),
			exportCell(outcome.Name),
			exportCell(outcome.Email),
			outcome.Action.Label(),
			outcome.ResultLabel(),
			exportCell(outcome.Message),
		})
	}

	writer.Flush()
	if err := writer.Error(); err != nil {
		h.logger.Printf("import report csv: %v", err)
		http.Error(w, "report error", http.StatusInternalServerError)

		return
	}

	filename := "import-report-" + time.Now().Format("2006-01-02") + ".csv"

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Cache-Control", "no-store")

	_, _ = w.Write(buf.Bytes())
}
