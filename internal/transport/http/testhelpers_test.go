package http

import (
	"context"
	"html/template"
	"io"
	"log"
	"net/http"
	"path/filepath"
	"testing"

	"corporate-workspace/internal/config"
	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
	"corporate-workspace/internal/repository/sqlite"
	"corporate-workspace/internal/service"
)

func testConfig(t *testing.T, mutate func(*config.Config)) config.Config {
	t.Helper()

	cfg := config.Defaults()

	if mutate != nil {
		mutate(&cfg)
	}

	return cfg
}

func newFormTestHandler(t *testing.T, cfg config.Config) *Handler {
	t.Helper()

	logger := log.New(io.Discard, "", 0)

	store, err := sqlite.Open(
		filepath.Join(t.TempDir(), "test.db"),
		true,
	)
	if err != nil {
		t.Fatalf("sqlite.Open() error = %v", err)
	}

	var storeInterface repository.Store = store

	t.Cleanup(func() {
		if closer, ok := storeInterface.(io.Closer); ok {
			_ = closer.Close()
		}
	})

	tmpl, err := template.ParseFS(assets, "web/templates/*.html")
	if err != nil {
		t.Fatalf("template.ParseFS() error = %v", err)
	}

	secret := cfg.Security.SecretKey
	if secret == "" {
		secret = "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"
	}

	box, err := service.NewSecretBox(secret)
	if err != nil {
		t.Fatalf("service.NewSecretBox() error = %v", err)
	}

	return &Handler{
		cfg:           cfg,
		logger:        logger,
		t:             tmpl,
		store:         storeInterface,
		dir:           service.NewDirectory(store),
		accounts:      service.NewAccountService(store),
		organizations: service.NewOrganizationService(store),
		settings:      service.NewSettingsService(store, box),
		hosts:         service.NewHostService(store, cfg.PublicBaseURL, cfg.IsAdminHost),
		vacations:     service.NewVacationService(storeInterface),
	}
}

func addTestUser(
	req *http.Request,
	session domain.SessionContext,
	csrfToken string,
) *http.Request {
	ctx := context.WithValue(req.Context(), userKey{}, session)
	ctx = context.WithValue(ctx, csrfKey{}, csrfToken)

	return req.WithContext(ctx)
}

func sessionForUser(user domain.User) domain.SessionContext {
	var membership *domain.Membership

	for i := range user.Memberships {
		if user.Memberships[i].Active {
			m := user.Memberships[i]
			membership = &m
			break
		}
	}

	activeCompanyID := 0
	if membership != nil {
		activeCompanyID = membership.CompanyID
	}

	return domain.SessionContext{
		User:            user,
		ActiveCompanyID: activeCompanyID,
		Membership:      membership,
	}
}
