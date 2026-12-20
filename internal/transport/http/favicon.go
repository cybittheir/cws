package http

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

const maxFaviconBytes = 1 << 20

var icoSignature = []byte{0x00, 0x00, 0x01, 0x00}

func (h *Handler) faviconPath() string {
	return filepath.Join(h.cfg.Paths.Uploads, "favicon.ico")
}

func (h *Handler) hasCustomFavicon() bool {
	info, err := os.Stat(h.faviconPath())

	return err == nil && info.Mode().IsRegular()
}

// favicon serves the custom site icon when one was uploaded, otherwise the
// built-in red CW/CWs icon embedded in the application.
func (h *Handler) favicon(w http.ResponseWriter, r *http.Request) {
	data, err := os.ReadFile(h.faviconPath())
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			h.logger.Printf("read custom favicon: %v", err)
		}

		data, err = assets.ReadFile("web/static/favicon.ico")
		if err != nil {
			http.NotFound(w, r)
			return
		}
	}
	if len(data) == 0 {
		data, _ = assets.ReadFile("web/static/favicon.ico")
	}

	contentType := "image/x-icon"
	if bytes.HasPrefix(data, pngSignature) {
		contentType = "image/png"
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Expires", "0")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func validFaviconData(data []byte) bool {
	if bytes.HasPrefix(data, pngSignature) {
		return len(data) > len(pngSignature)
	}
	if len(data) >= 6 && bytes.HasPrefix(data, icoSignature) {
		count := int(data[4]) | int(data[5])<<8
		return count > 0
	}

	return false
}

func (h *Handler) faviconUpload(w http.ResponseWriter, r *http.Request) {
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

	file, _, err := r.FormFile("favicon")
	if err != nil {
		h.renderOrganizationSettings(
			w, r, session, http.StatusBadRequest, view,
			"Выберите файл favicon.", "",
		)
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxFaviconBytes+1))
	if err != nil {
		h.renderOrganizationSettings(
			w, r, session, http.StatusBadRequest, view,
			"Не удалось прочитать файл favicon.", "",
		)
		return
	}
	if len(data) == 0 || len(data) > maxFaviconBytes {
		h.renderOrganizationSettings(
			w, r, session, http.StatusBadRequest, view,
			"Файл favicon должен быть не пустым и не больше 1 МБ.", "",
		)
		return
	}
	if !validFaviconData(data) {
		h.renderOrganizationSettings(
			w, r, session, http.StatusBadRequest, view,
			"Файл favicon должен быть в формате ICO или PNG.", "",
		)
		return
	}

	target := h.faviconPath()
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		h.logger.Printf("create favicon directory: %v", err)
		h.renderOrganizationSettings(
			w, r, session, http.StatusInternalServerError, view,
			"Не удалось сохранить favicon.", "",
		)
		return
	}
	if err := os.WriteFile(target, data, 0o644); err != nil {
		h.logger.Printf("write favicon: %v", err)
		h.renderOrganizationSettings(
			w, r, session, http.StatusInternalServerError, view,
			"Не удалось сохранить favicon.", "",
		)
		return
	}

	settingsRedirect(w, r, id, "favicon-saved")
}

func (h *Handler) faviconDelete(w http.ResponseWriter, r *http.Request) {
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

	if err := os.Remove(h.faviconPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		h.logger.Printf("remove favicon: %v", err)
		h.renderOrganizationSettings(
			w, r, session, http.StatusInternalServerError, view,
			"Не удалось вернуть стандартный favicon.", "",
		)
		return
	}

	settingsRedirect(w, r, id, "favicon-deleted")
}
