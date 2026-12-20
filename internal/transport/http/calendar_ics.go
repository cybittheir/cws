package http

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/service"
)

var (
	errICSImportNoFile   = errors.New("no ics content")
	errICSImportTooLarge = errors.New("ics content too large")
	errICSImportRead     = errors.New("cannot read ics content")
)

func (h *Handler) calendarExportICS(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	settings, err := h.calendarSettings(r, session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load calendar settings for export: %v", err)
		http.Error(w, "calendar error", http.StatusInternalServerError)
		return
	}

	events, err := h.store.CalendarEvents(
		r.Context(), session.ActiveCompanyID, session.User.ID,
		"2000-01-01", "2100-12-31",
	)
	if err != nil {
		h.logger.Printf("load calendar events for export: %v", err)
		http.Error(w, "calendar error", http.StatusInternalServerError)
		return
	}

	hiddenLayers := domain.ParseHiddenCalendarLayers(session.User.CalendarHiddenLayers)
	if !settings.ShowEvents {
		events = nil
	} else {
		visible := make([]domain.CalendarEvent, 0, len(events))
		for _, event := range events {
			layer := event.Kind
			if event.Kind == domain.CalendarEventPersonal {
				layer = domain.CalendarLayerPersonal
			}
			if hiddenLayers[layer] {
				continue
			}
			visible = append(visible, event)
		}
		events = visible
	}

	location := h.calendarLocation(session)
	data := service.BuildCalendarICS(
		events, session.User.ID, "Корпоративный календарь", time.Now().In(location),
	)

	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="calendar.ics"`)
	w.Header().Set("Cache-Control", "no-store")
	if _, err = io.WriteString(w, data); err != nil {
		h.logger.Printf("write calendar export: %v", err)
	}
}

func (h *Handler) calendarImport(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)
	location := h.calendarLocation(session)
	today := domain.CalendarDateKey(time.Now().In(location))

	redirectError := func(code string) {
		http.Redirect(
			w, r,
			"/calendar?view=month&date="+today+"&import_error="+code,
			http.StatusSeeOther,
		)
	}

	data, err := readICSImport(r)
	if err != nil {
		switch {
		case errors.Is(err, errICSImportNoFile):
			redirectError("no_file")
		case errors.Is(err, errICSImportTooLarge):
			redirectError("too_large")
		default:
			h.logger.Printf("read calendar import: %v", err)
			redirectError("failed")
		}
		return
	}

	result, ok := service.ParseCalendarICS(data, location)
	if !ok {
		redirectError("bad_file")
		return
	}

	scope := strings.TrimSpace(r.FormValue("scope"))
	companyScope := scope == "company" && h.canManageCalendar(session)

	imported := 0
	skipped := result.Skipped
	firstDate := today

	for _, input := range result.Events {
		if companyScope {
			input.Kind = domain.CalendarEventCompany
			input.HideDetails = false
		} else {
			input.Kind = domain.CalendarEventPersonal
		}

		if _, err = h.store.CreateCalendarEvent(
			r.Context(), session.User.ID, session.ActiveCompanyID, input,
		); err != nil {
			h.logger.Printf("import calendar event: %v", err)
			skipped++
			continue
		}

		if imported == 0 {
			firstDate = input.DateStart
		}
		imported++
	}

	http.Redirect(
		w, r,
		"/calendar?view=month&date="+firstDate+
			"&imported="+strconv.Itoa(imported)+"&skipped="+strconv.Itoa(skipped),
		http.StatusSeeOther,
	)
}

func readICSImport(r *http.Request) ([]byte, error) {
	contentType := strings.ToLower(r.Header.Get("Content-Type"))

	if strings.HasPrefix(contentType, "multipart/form-data") {
		if err := r.ParseMultipartForm(importUploadLimit); err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				return nil, errICSImportTooLarge
			}
		}

		if r.MultipartForm != nil {
			file, _, err := r.FormFile("file")
			if err == nil {
				defer file.Close()

				data, readErr := io.ReadAll(io.LimitReader(file, importUploadLimit+1))
				if readErr != nil {
					return nil, errICSImportRead
				}
				if len(data) > importUploadLimit {
					return nil, errICSImportTooLarge
				}
				if len(bytes.TrimSpace(data)) > 0 {
					return data, nil
				}
			}
		}

		content := r.FormValue("content")
		if strings.TrimSpace(content) == "" {
			return nil, errICSImportNoFile
		}
		if len(content) > importUploadLimit {
			return nil, errICSImportTooLarge
		}

		return []byte(content), nil
	}

	if err := r.ParseForm(); err != nil {
		return nil, errICSImportRead
	}

	content := r.FormValue("content")
	if strings.TrimSpace(content) == "" {
		return nil, errICSImportNoFile
	}
	if len(content) > importUploadLimit {
		return nil, errICSImportTooLarge
	}

	return []byte(content), nil
}
