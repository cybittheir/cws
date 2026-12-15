package app

import (
	"context"
	"corporate-workspace/internal/config"
	"corporate-workspace/internal/repository/sqlite"
	"corporate-workspace/internal/service"
	web "corporate-workspace/internal/transport/http"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
)

type App struct {
	server    *http.Server
	store     *sqlite.Store
	scheduler *service.DigestScheduler
}

func New(c config.Config, l *log.Logger) (*App, error) {
	if c.Database.Driver != "sqlite" {
		return nil, fmt.Errorf(
			"stage 2.2.1 supports sqlite only; configured: %s",
			c.Database.Driver,
		)
	}

	// Demo data must never be created automatically during first-run
	// initialization. It can be added later through an explicit development
	// command or configuration option.
	s, err := sqlite.Open(c.Database.SQLite.Path, false)
	if err != nil {
		return nil, err
	}

	initialized, err := s.IsInitialized(context.Background())
	if err != nil {
		_ = s.Close()
		return nil, fmt.Errorf("check database initialization: %w", err)
	}

	if initialized {
		// The database already contains users or companies. Do not run
		// first-run initialization again.
	} else {
		if err := runBootstrap(context.Background(), l, s); err != nil {
			_ = s.Close()
			return nil, err
		}
	}

	if count, err := s.SuperAdminCount(context.Background()); err != nil {
		l.Printf("check super admin: %v", err)
	} else if count == 0 {
		l.Printf("warning: super administrator is not configured; run with -superadmin-create <username>")
	}

	h, err := web.NewHandler(c, l, s, service.NewDirectory(s))
	if err != nil {
		_ = s.Close()
		return nil, err
	}

	// The scheduler has its own settings service: both instances are stateless
	// and share the same store.
	box, _ := service.NewSecretBox(c.Security.SecretKey)
	scheduler := service.NewDigestScheduler(s, service.NewSettingsService(s, box), l)
	scheduler.Start()

	return &App{
		server:    &http.Server{Addr: c.Server.Address, Handler: h},
		store:     s,
		scheduler: scheduler,
	}, nil
}

func (a *App) ListenAndServe() error {
	return a.server.ListenAndServe()
}

func (a *App) Shutdown(c context.Context) error {
	return a.server.Shutdown(c)
}

func (a *App) Close() error {
	if a.scheduler != nil {
		a.scheduler.Stop()
	}

	return a.store.Close()
}

func NewLogger(c config.Config) (*log.Logger, func() error, error) {
	if err := os.MkdirAll(c.Paths.Logs, 0755); err != nil {
		return nil, nil, err
	}

	f, err := os.OpenFile(
		filepath.Join(c.Paths.Logs, "application.log"),
		os.O_CREATE|os.O_APPEND|os.O_WRONLY,
		0644,
	)
	if err != nil {
		return nil, nil, err
	}

	return log.New(
		io.MultiWriter(os.Stdout, f),
		"",
		log.LstdFlags|log.LUTC,
	), f.Close, nil
}
