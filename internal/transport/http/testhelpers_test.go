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

// testConfig создаёт изолированную конфигурацию для одного теста.
func testConfig(t *testing.T, mutate func(*config.Config)) config.Config {
	t.Helper()

	cfg := config.Defaults()

	if mutate != nil {
		mutate(&cfg)
	}

	return cfg
}

// newFormTestHandler создаёт Handler с реальным временным SQLite-store,
// шаблонами и DirectoryService.
//
// Имя специально отличается от существующего newTestHandler(store),
// который используется для тестов auth middleware.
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

	return &Handler{
		cfg:           cfg,
		logger:        logger,
		t:             tmpl,
		store:         storeInterface,
		dir:           service.NewDirectory(store),
		accounts:      service.NewAccountService(store),
		organizations: service.NewOrganizationService(store),
	}
}

// addTestUser добавляет пользователя и CSRF-токен в контекст запроса.
func addTestUser(req *http.Request, u domain.User, csrfToken string) *http.Request {
	ctx := context.WithValue(req.Context(), userKey{}, u)
	ctx = context.WithValue(ctx, csrfKey{}, csrfToken)

	return req.WithContext(ctx)
}
