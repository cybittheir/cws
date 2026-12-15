package http

import (
	"net/http"

	"corporate-workspace/internal/service"
)

// phonebookFile serves a remote phone book for IP phones. Phones cannot sign
// in, so access is guarded by a secret token in the URL.
func (h *Handler) phonebookFile(vendor string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		companyID, ok := companyHostID(r)
		if !ok {
			http.NotFound(w, r)
			return
		}

		stored, err := h.store.PhonebookToken(r.Context(), companyID)
		if err != nil {
			h.logger.Printf("phonebook token: company=%d: %v", companyID, err)
			http.Error(w, "server error", http.StatusInternalServerError)

			return
		}

		if !service.PhonebookTokenMatches(stored, r.URL.Query().Get("token")) {
			http.NotFound(w, r)
			return
		}

		entries, _, _, _, err := h.store.Directory(r.Context(), companyID, "")
		if err != nil {
			h.logger.Printf("phonebook directory: company=%d: %v", companyID, err)
			http.Error(w, "server error", http.StatusInternalServerError)

			return
		}

		contacts := service.PhonebookContacts(entries)

		var data []byte

		switch vendor {
		case "fanvil":
			title := ""
			if company, err := h.store.GetCompany(r.Context(), companyID); err == nil {
				title = company.Name
			}

			data, err = service.BuildFanvilPhonebook(title, contacts)
		default:
			data, err = service.BuildYealinkPhonebook(contacts)
		}

		if err != nil {
			h.logger.Printf("phonebook build: company=%d vendor=%s: %v", companyID, vendor, err)
			http.Error(w, "server error", http.StatusInternalServerError)

			return
		}

		w.Header().Set("Content-Type", "text/xml; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")

		if _, err := w.Write(data); err != nil {
			h.logger.Printf("phonebook write: company=%d: %v", companyID, err)
		}
	}
}

// organizationPhonebook creates, replaces or removes the phonebook token.
func (h *Handler) organizationPhonebook(w http.ResponseWriter, r *http.Request) {
	id, err := organizationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	if _, ok := h.requireOrganizationAccess(w, r, id); !ok {
		return
	}

	if _, err := h.organizations.Get(r.Context(), id); err != nil {
		h.organizationError(w, err)
		return
	}

	token, status := "", "phonebook-disabled"

	switch r.FormValue("action") {
	case "generate":
		token, err = service.NewPhonebookToken()
		if err != nil {
			h.logger.Printf("phonebook token generate: %v", err)
			http.Error(w, "server error", http.StatusInternalServerError)

			return
		}

		status = "phonebook-saved"
	case "disable":
	default:
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	if err := h.store.SetPhonebookToken(r.Context(), id, token); err != nil {
		h.logger.Printf("phonebook token save: company=%d: %v", id, err)
		http.Error(w, "server error", http.StatusInternalServerError)

		return
	}

	settingsRedirect(w, r, id, status)
}
