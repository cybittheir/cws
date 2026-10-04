package http

import (
	"context"
	"corporate-workspace/internal/config"
	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
	sqlstore "corporate-workspace/internal/repository/sqlite"
	"corporate-workspace/internal/service"
	"embed"
	"encoding/json"
	"errors"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"
)

//go:embed web/templates/*.html web/static/*
var assets embed.FS

type Handler struct {
	cfg    config.Config
	logger *log.Logger
	t      *template.Template
	store  repository.Store
	dir    *service.DirectoryService
}

type Page struct {
	Title         string
	User          domain.User
	Employees     []domain.Employee
	Departments   []domain.Department
	Total, Cities int
	Employee      *domain.Employee
	Error         string
	Notice        string
	Query         string
}

type userKey struct{}

func NewHandler(c config.Config, l *log.Logger, s repository.Store, d *service.DirectoryService) (http.Handler, error) {
	t, err := template.ParseFS(assets, "web/templates/*.html")
	if err != nil {
		return nil, err
	}

	h := &Handler{cfg: c, logger: l, t: t, store: s, dir: d}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /", h.home)
	mux.HandleFunc("GET /login", h.loginPage)
	mux.HandleFunc("POST /login", h.login)
	mux.HandleFunc("POST /logout", h.logout)

	mux.HandleFunc("GET /directory", h.auth(h.directory))
	mux.HandleFunc("POST /switch-company", h.auth(h.switchCompany))
	mux.HandleFunc("GET /profile", h.auth(h.profile))
	mux.HandleFunc("GET /profile/edit", h.auth(h.edit))
	mux.HandleFunc("POST /profile/edit", h.auth(h.update))

	mux.HandleFunc("GET /healthz", h.health)

	staticFS, err := fs.Sub(assets, "web/static")
	if err != nil {
		return nil, err
	}
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticFS))))

	return h.log(mux), nil
}

func (h *Handler) home(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/directory", http.StatusFound)
}

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{
		"status":  "ok",
		"version": h.cfg.App.Version,
	})
}

func (h *Handler) loginPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, http.StatusOK, "login.html", Page{Title: "Вход"})
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	email := strings.TrimSpace(r.FormValue("email"))
	password := r.FormValue("password")

	u, err := h.store.Authenticate(r.Context(), email, password)
	if err != nil {
		h.render(w, http.StatusUnauthorized, "login.html", Page{
			Title: "Вход",
			Error: "Неверный email или пароль.",
		})
		return
	}

	if err := h.store.DeleteExpiredSessions(r.Context()); err != nil {
		h.logger.Printf("delete expired sessions: %v", err)
	}

	token, err := sqlstore.NewToken()
	if err != nil {
		http.Error(w, "session error", http.StatusInternalServerError)
		return
	}

	ttl := time.Duration(h.cfg.Security.SessionTTLSeconds) * time.Second
	if err := h.store.CreateSession(r.Context(), u.ID, u.ActiveCompanyID, token, ttl); err != nil {
		http.Error(w, "session error", http.StatusInternalServerError)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "cw_session",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   h.cfg.Security.SessionTTLSeconds,
		Secure:   h.cfg.Security.CookieSecure,
	})

	http.Redirect(w, r, "/directory", http.StatusSeeOther)
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie("cw_session"); err == nil {
		_ = h.store.DeleteSession(r.Context(), c.Value)
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "cw_session",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   h.cfg.Security.CookieSecure,
	})

	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (h *Handler) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("cw_session")
		if err != nil {
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}

		u, err := h.store.Session(r.Context(), c.Value)
		if err != nil {
			http.SetCookie(w, &http.Cookie{
				Name:     "cw_session",
				Value:    "",
				Path:     "/",
				MaxAge:   -1,
				HttpOnly: true,
				SameSite: http.SameSiteLaxMode,
				Secure:   h.cfg.Security.CookieSecure,
			})
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}

		next(w, r.WithContext(context.WithValue(r.Context(), userKey{}, u)))
	}
}

func (h *Handler) directory(w http.ResponseWriter, r *http.Request) {
	u := h.currentUser(r)
	query := strings.TrimSpace(r.URL.Query().Get("q"))

	employees, departments, total, cities, err := h.dir.List(r.Context(), u.ActiveCompanyID, query)
	if err != nil {
		http.Error(w, "directory error", http.StatusInternalServerError)
		return
	}

	h.render(w, http.StatusOK, "directory.html", Page{
		Title:       "Справочник сотрудников",
		User:        u,
		Employees:   employees,
		Departments: departments,
		Total:       total,
		Cities:      cities,
		Query:       query,
	})
}

func (h *Handler) profile(w http.ResponseWriter, r *http.Request) {
	u := h.currentUser(r)

	employee, err := h.dir.Employee(r.Context(), u.ActiveCompanyID, u.ID)
	if err != nil {
		http.Error(w, "profile not found", http.StatusNotFound)
		return
	}

	notice := ""
	if r.URL.Query().Get("saved") == "1" {
		notice = "Контакты сохранены."
	}

	h.render(w, http.StatusOK, "profile.html", Page{
		Title:    "Мой профиль",
		User:     u,
		Employee: &employee,
		Notice:   notice,
	})
}

func (h *Handler) edit(w http.ResponseWriter, r *http.Request) {
	h.profileTemplate(w, r, "profile_edit.html", "Изменить контакты", "")
}

func (h *Handler) profileTemplate(w http.ResponseWriter, r *http.Request, name, title, message string) {
	u := h.currentUser(r)

	employee, err := h.dir.Employee(r.Context(), u.ActiveCompanyID, u.ID)
	if err != nil {
		http.Error(w, "profile not found", http.StatusNotFound)
		return
	}

	h.render(w, http.StatusOK, name, Page{
		Title:    title,
		User:     u,
		Employee: &employee,
		Error:    message,
	})
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	u := h.currentUser(r)

	version, err := strconv.Atoi(r.FormValue("version"))
	if err != nil || version < 1 {
		h.profileTemplate(w, r, "profile_edit.html", "Изменить контакты", "Данные не сохранены: некорректная версия записи.")
		return
	}

	update := repository.ContactUpdate{
		MobilePhone:       strings.TrimSpace(r.FormValue("mobile_phone")),
		PersonalEmail:     strings.TrimSpace(r.FormValue("personal_email")),
		ShowPersonalEmail: r.FormValue("show_personal_email") != "",
		TelegramURL:       strings.TrimSpace(r.FormValue("telegram_url")),
		MattermostURL:     strings.TrimSpace(r.FormValue("mattermost_url")),
	}

	if message := validateContactUpdate(update); message != "" {
		h.profileTemplate(w, r, "profile_edit.html", "Изменить контакты", message)
		return
	}

	_, err = h.dir.Update(r.Context(), u.ID, u.ActiveCompanyID, u.ID, update)
	if err != nil {
		h.profileTemplate(w, r, "profile_edit.html", "Изменить контакты", "Данные не сохранены: запись изменилась в другой вкладке или доступ запрещён.")
		return
	}

	http.Redirect(w, r, "/profile?saved=1", http.StatusSeeOther)
}

func (h *Handler) switchCompany(w http.ResponseWriter, r *http.Request) {
	u := h.currentUser(r)

	id, err := strconv.Atoi(r.FormValue("company_id"))
	if err != nil || id < 1 {
		http.Error(w, "invalid company", http.StatusBadRequest)
		return
	}

	if err := h.store.SetActiveCompany(r.Context(), u.ID, id); err != nil {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	cookie, err := r.Cookie("cw_session")
	if err != nil {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}

	if err := h.store.UpdateSessionCompany(r.Context(), cookie.Value, id); err != nil {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}

	http.Redirect(w, r, "/directory", http.StatusSeeOther)
}

func (h *Handler) currentUser(r *http.Request) domain.User {
	return r.Context().Value(userKey{}).(domain.User)
}

func (h *Handler) render(w http.ResponseWriter, status int, name string, p Page) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)

	if err := h.t.ExecuteTemplate(w, name, p); err != nil {
		h.logger.Printf("template: %v", err)
	}
}

func (h *Handler) log(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		next.ServeHTTP(w, r)
		h.logger.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(started).Round(time.Millisecond))
	})
}

func validateContactUpdate(update repository.ContactUpdate) string {
	if update.PersonalEmail != "" {
		if _, err := mail.ParseAddress(update.PersonalEmail); err != nil {
			return "Данные не сохранены: укажите корректный личный email."
		}
	}

	if err := validateExternalURL(update.TelegramURL, true); err != nil {
		return "Данные не сохранены: Telegram-ссылка должна начинаться с https://t.me/ или tg://."
	}
	if err := validateExternalURL(update.MattermostURL, false); err != nil {
		return "Данные не сохранены: ссылка Mattermost должна начинаться с https://."
	}

	return ""
}

func validateExternalURL(raw string, telegram bool) error {
	if raw == "" {
		return nil
	}

	parsed, err := url.ParseRequestURI(raw)
	if err != nil {
		return err
	}

	if telegram {
		if parsed.Scheme == "tg" {
			return nil
		}
		if parsed.Scheme == "https" && strings.EqualFold(parsed.Host, "t.me") {
			return nil
		}
		return errors.New("unsupported telegram URL")
	}

	if parsed.Scheme != "https" || parsed.Host == "" {
		return errors.New("mattermost URL must be HTTPS")
	}

	return nil
}
