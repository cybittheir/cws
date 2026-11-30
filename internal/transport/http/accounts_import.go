package http

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"path"
	"strings"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
	"corporate-workspace/internal/service"
)

const (
	maxImportFileSize = 2 << 20
	importUploadLimit = 3 << 20
)

func limitBody(limit int64, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		next(w, r)
	}
}

func (h *Handler) importPage(
	r *http.Request,
	session domain.SessionContext,
	title string,
) Page {
	return Page{
		Title:             title,
		ActivePage:        "accounts",
		User:              session.User,
		ActiveCompanyID:   session.ActiveCompanyID,
		CSRFToken:         h.csrfToken(r),
		CanManage:         h.canManage(session),
		CanManageAccounts: h.canManageAccounts(session),
		MattermostEnabled: h.cfg.MattermostEnabled(),
	}
}

func (h *Handler) renderImportUpload(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	status int,
	message string,
) {
	page := h.importPage(r, session, msgImportTitle)
	page.Error = message

	h.render(w, r, status, "account_import.html", page)
}

func (h *Handler) accountImportPage(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	if !h.canManageAccounts(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	h.renderImportUpload(w, r, session, http.StatusOK, "")
}

func (h *Handler) accountImportUpload(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	if !h.canManageAccounts(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		var tooLarge *http.MaxBytesError

		if errors.As(err, &tooLarge) {
			h.renderImportUpload(w, r, session, http.StatusRequestEntityTooLarge, msgImportTooLarge)
			return
		}

		h.renderImportUpload(w, r, session, http.StatusBadRequest, msgImportNoFile)

		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxImportFileSize+1))
	if err != nil {
		h.logger.Printf("read import file: %v", err)
		h.renderImportUpload(w, r, session, http.StatusInternalServerError, msgImportFailed)

		return
	}

	if len(data) > maxImportFileSize {
		h.renderImportUpload(w, r, session, http.StatusRequestEntityTooLarge, msgImportTooLarge)
		return
	}

	parsed, err := service.ParseImportCSV(bytes.NewReader(data))
	if err != nil {
		var fileErr *service.ImportFileError

		if errors.As(err, &fileErr) {
			h.renderImportUpload(w, r, session, http.StatusBadRequest, fileErr.Message)
			return
		}

		h.logger.Printf("parse import file: %v", err)
		h.renderImportUpload(w, r, session, http.StatusInternalServerError, msgImportFailed)

		return
	}

	plan, err := h.imports.BuildPlan(r.Context(), session, parsed.Records)
	if errors.Is(err, service.ErrAccountForbidden) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if err != nil {
		h.logger.Printf("build import plan: %v", err)
		h.renderImportUpload(w, r, session, http.StatusInternalServerError, msgImportFailed)

		return
	}

	id, err := h.imports.SaveBatch(r.Context(), session, service.ImportBatch{
		FileName: importFileName(header.Filename),
		Ignored:  parsed.Ignored,
		Plan:     plan,
	})
	if err != nil {
		h.logger.Printf("save import batch: %v", err)
		h.renderImportUpload(w, r, session, http.StatusInternalServerError, msgImportFailed)

		return
	}

	http.Redirect(w, r, "/accounts/import/preview/"+id, http.StatusSeeOther)
}

func (h *Handler) renderImportPreview(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	status int,
	id, message string,
) {
	batch, err := h.imports.LoadBatch(r.Context(), session, id)
	if errors.Is(err, repository.ErrImportBatchNotFound) {
		h.renderImportUpload(w, r, session, http.StatusNotFound, msgImportExpired)
		return
	}
	if errors.Is(err, service.ErrAccountForbidden) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if err != nil {
		h.logger.Printf("load import batch: %v", err)
		h.renderImportUpload(w, r, session, http.StatusInternalServerError, msgImportFailed)

		return
	}

	page := h.importPage(r, session, msgImportPreviewTitle)
	page.ImportBatch = &batch
	page.ImportBatchID = id
	page.Error = message

	h.render(w, r, status, "account_import_preview.html", page)
}

func (h *Handler) accountImportPreview(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	if !h.canManageAccounts(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	h.renderImportPreview(w, r, session, http.StatusOK, r.PathValue("batch"), "")
}

func importFileName(name string) string {
	name = path.Base(strings.ReplaceAll(name, "\\", "/"))

	runes := []rune(name)
	if len(runes) > 120 {
		name = string(runes[:120])
	}

	return name
}
