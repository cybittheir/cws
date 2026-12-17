package http

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

func tagNameFromForm(r *http.Request) string {
	return strings.Join(strings.Fields(r.FormValue("name")), " ")
}

func tagIDsFromForm(r *http.Request) []int {
	if err := r.ParseForm(); err != nil {
		return nil
	}

	raw := r.Form["tag_ids"]
	ids := make([]int, 0, len(raw))

	for _, value := range raw {
		id, err := strconv.Atoi(strings.TrimSpace(value))
		if err == nil && id > 0 {
			ids = append(ids, id)
		}
	}

	return ids
}

func tagIDFromPath(r *http.Request) (int, error) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		return 0, errors.New("invalid tag id")
	}

	return id, nil
}

func tagUserMessage(err error) (string, bool) {
	switch {
	case errors.Is(err, repository.ErrTagNameInvalid):
		return msgTagNameInvalid, true
	case errors.Is(err, repository.ErrTagNameTaken):
		return msgTagNameTaken, true
	case errors.Is(err, repository.ErrTagNotFound):
		return msgTagNotFound, true
	default:
		return msgTagSaveFailed, false
	}
}

func (h *Handler) tagCreate(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requirePositionManager(w, r)
	if !ok {
		return
	}

	name := tagNameFromForm(r)
	if _, err := h.store.CreateTag(
		r.Context(), session.User.ID, session.ActiveCompanyID, name,
	); err != nil {
		message, known := tagUserMessage(err)
		status := http.StatusBadRequest

		if !known {
			h.logger.Printf("create tag: %v", err)
			status = http.StatusInternalServerError
		}

		h.renderPositionList(w, r, session, status, "", message)
		return
	}

	http.Redirect(w, r, "/management/positions?status=tag_created", http.StatusSeeOther)
}

func (h *Handler) tagRename(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requirePositionManager(w, r)
	if !ok {
		return
	}

	tagID, err := tagIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	name := tagNameFromForm(r)
	if err = h.store.RenameTag(
		r.Context(), session.User.ID, session.ActiveCompanyID, tagID, name,
	); err != nil {
		message, known := tagUserMessage(err)
		status := http.StatusBadRequest

		if errors.Is(err, repository.ErrTagNotFound) {
			status = http.StatusNotFound
		} else if !known {
			h.logger.Printf("rename tag: %v", err)
			status = http.StatusInternalServerError
		}

		h.renderPositionList(w, r, session, status, "", message)
		return
	}

	http.Redirect(w, r, "/management/positions?status=tag_renamed", http.StatusSeeOther)
}

func (h *Handler) tagDelete(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requirePositionManager(w, r)
	if !ok {
		return
	}

	tagID, err := tagIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	if err = h.store.DeleteTag(
		r.Context(), session.User.ID, session.ActiveCompanyID, tagID,
	); err != nil {
		message, known := tagUserMessage(err)
		status := http.StatusBadRequest

		if errors.Is(err, repository.ErrTagNotFound) {
			status = http.StatusNotFound
		} else if !known {
			h.logger.Printf("delete tag: %v", err)
			status = http.StatusInternalServerError
		}

		h.renderPositionList(w, r, session, status, "", message)
		return
	}

	http.Redirect(w, r, "/management/positions?status=tag_deleted", http.StatusSeeOther)
}

func findTag(tags []domain.Tag, tagID int) (domain.Tag, bool) {
	if tagID <= 0 {
		return domain.Tag{}, false
	}

	for _, tag := range tags {
		if tag.ID == tagID {
			return tag, true
		}
	}

	return domain.Tag{}, false
}

func employeeHasTag(employeeTags map[int][]domain.Tag, employeeID, tagID int) bool {
	if tagID <= 0 {
		return true
	}

	for _, tag := range employeeTags[employeeID] {
		if tag.ID == tagID {
			return true
		}
	}

	return false
}

func filterEntriesByTag(
	entries []domain.DirectoryEntry,
	employeeTags map[int][]domain.Tag,
	tagID int,
) []domain.DirectoryEntry {
	if tagID <= 0 {
		return entries
	}

	filtered := make([]domain.DirectoryEntry, 0, len(entries))

	for _, entry := range entries {
		if employeeHasTag(employeeTags, entry.Employee.ID, tagID) {
			filtered = append(filtered, entry)
		}
	}

	return filtered
}
