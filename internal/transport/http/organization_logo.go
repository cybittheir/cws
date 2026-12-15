package http

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const maxCompanyLogoBytes = 2 << 20

var pngSignature = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

// organizationLogoUpload stores one PNG logo for an organization. The previous
// file is removed after the database points to the new one.
func (h *Handler) organizationLogoUpload(w http.ResponseWriter, r *http.Request) {
	id, err := organizationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	session, ok := h.requireOrganizationAccess(w, r, id)
	if !ok {
		return
	}

	view, err := h.loadOrganizationSettings(r.Context(), id)
	if err != nil {
		h.organizationError(w, err)
		return
	}

	file, _, err := r.FormFile("logo")
	if err != nil {
		h.renderOrganizationSettings(
			w, r, session, http.StatusBadRequest, view,
			"Выберите PNG-файл с логотипом.", "",
		)
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxCompanyLogoBytes+1))
	if err != nil {
		h.renderOrganizationSettings(
			w, r, session, http.StatusBadRequest, view,
			"Не удалось прочитать файл.", "",
		)
		return
	}

	if len(data) == 0 || len(data) > maxCompanyLogoBytes {
		h.renderOrganizationSettings(
			w, r, session, http.StatusBadRequest, view,
			"Логотип должен быть PNG-файлом размером не более 2 МБ.", "",
		)
		return
	}

	if !bytes.HasPrefix(data, pngSignature) {
		h.renderOrganizationSettings(
			w, r, session, http.StatusBadRequest, view,
			"Логотип должен быть изображением PNG.", "",
		)
		return
	}

	name := fmt.Sprintf("company-%d-%d.png", id, time.Now().UTC().UnixNano())
	relative := filepath.ToSlash(filepath.Join("logos", name))
	target, ok := h.companyLogoPath(relative)
	if !ok {
		h.renderOrganizationSettings(
			w, r, session, http.StatusInternalServerError, view,
			"Не удалось сохранить логотип.", "",
		)
		return
	}

	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		h.logger.Printf("create logo directory: %v", err)
		h.renderOrganizationSettings(
			w, r, session, http.StatusInternalServerError, view,
			"Не удалось сохранить логотип.", "",
		)
		return
	}

	if err := os.WriteFile(target, data, 0o644); err != nil {
		h.logger.Printf("write company logo: %v", err)
		h.renderOrganizationSettings(
			w, r, session, http.StatusInternalServerError, view,
			"Не удалось сохранить логотип.", "",
		)
		return
	}

	if err := h.store.UpdateCompanyLogo(r.Context(), id, relative); err != nil {
		_ = os.Remove(target)
		h.logger.Printf("save company logo path: %v", err)
		h.renderOrganizationSettings(
			w, r, session, http.StatusInternalServerError, view,
			"Не удалось сохранить логотип.", "",
		)
		return
	}

	h.removeCompanyLogo(view.Company.LogoImage)
	settingsRedirect(w, r, id, "logo-saved")
}

func (h *Handler) organizationLogoDelete(w http.ResponseWriter, r *http.Request) {
	id, err := organizationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	session, ok := h.requireOrganizationAccess(w, r, id)
	if !ok {
		return
	}

	view, err := h.loadOrganizationSettings(r.Context(), id)
	if err != nil {
		h.organizationError(w, err)
		return
	}

	if err := h.store.UpdateCompanyLogo(r.Context(), id, ""); err != nil {
		h.logger.Printf("clear company logo path: %v", err)
		h.renderOrganizationSettings(
			w, r, session, http.StatusInternalServerError, view,
			"Не удалось удалить логотип.", "",
		)
		return
	}

	h.removeCompanyLogo(view.Company.LogoImage)
	settingsRedirect(w, r, id, "logo-deleted")
}

// organizationLogo serves a logo preview in the super admin panel.
func (h *Handler) organizationLogo(w http.ResponseWriter, r *http.Request) {
	id, err := organizationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	if _, ok := h.requireOrganizationAccess(w, r, id); !ok {
		return
	}

	company, err := h.organizations.Get(r.Context(), id)
	if err != nil {
		h.organizationError(w, err)
		return
	}

	h.serveCompanyLogo(w, r, company.LogoImage)
}

// companyLogo serves the logo of the active company to the signed-in sidebar.
func (h *Handler) companyLogo(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)
	if session.Company == nil {
		http.NotFound(w, r)
		return
	}

	h.serveCompanyLogo(w, r, session.Company.LogoImage)
}

func (h *Handler) serveCompanyLogo(w http.ResponseWriter, r *http.Request, relative string) {
	if relative == "" {
		http.NotFound(w, r)
		return
	}

	path, ok := h.companyLogoPath(relative)
	if !ok {
		http.NotFound(w, r)
		return
	}

	file, err := os.Open(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			h.logger.Printf("open company logo: %v", err)
		}
		http.NotFound(w, r)
		return
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeContent(w, r, "logo.png", info.ModTime(), file)
}

func (h *Handler) companyLogoPath(relative string) (string, bool) {
	clean := filepath.Clean(filepath.FromSlash(strings.TrimSpace(relative)))
	if clean == "" || clean == "." || filepath.IsAbs(clean) ||
		filepath.VolumeName(clean) != "" ||
		strings.HasPrefix(clean, string(os.PathSeparator)) {
		return "", false
	}
	if clean == ".." || strings.HasPrefix(clean, ".."+string(os.PathSeparator)) {
		return "", false
	}

	return filepath.Join(h.cfg.Paths.Uploads, clean), true
}

func (h *Handler) removeCompanyLogo(relative string) {
	if relative == "" {
		return
	}

	path, ok := h.companyLogoPath(relative)
	if !ok {
		return
	}

	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		h.logger.Printf("remove company logo: %v", err)
	}
}
