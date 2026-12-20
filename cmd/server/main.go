package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata"

	"corporate-workspace/internal/app"
	"corporate-workspace/internal/config"
	"corporate-workspace/internal/version"
)

const programCopyright = "Copyright c 2026"

func main() {
	p := flag.String("config", "config/config.json", "path to JSON configuration")
	initOnly := flag.Bool("init", false, "create runtime directories and config, then exit")
	superCreate := flag.String("superadmin-create", "", "create super administrator with the given username, then exit")
	superSetPassword := flag.String("superadmin-set-password", "", "change super administrator password, then exit")
	passwordStdin := flag.Bool("password-stdin", false, "read super administrator password from stdin")
	showVersion := flag.Bool("version", false, "show version information and exit")
	flag.Parse()
	if *showVersion {
		fmt.Printf("%s\n%s\n", version.String(), programCopyright)
		return
	}
	cfg, created, err := config.LoadOrCreate(*p)
	if err != nil {
		log.Fatal(err)
	}
	if created {
		log.Printf("created configuration: %s", *p)
	}
	if err = config.EnsureRuntimeDirectories(cfg); err != nil {
		log.Fatal(err)
	}
	if *initOnly {
		return
	}
	if *superCreate != "" || *superSetPassword != "" {
		if *superCreate != "" && *superSetPassword != "" {
			log.Fatal("use only one of -superadmin-create or -superadmin-set-password")
		}

		action := app.SuperAdminCreate
		username := *superCreate
		if *superSetPassword != "" {
			action = app.SuperAdminSetPassword
			username = *superSetPassword
		}

		if err := app.RunSuperAdminCommand(
			context.Background(), cfg, action, username, *passwordStdin,
		); err != nil {
			log.Fatal(err)
		}
		return
	}
	logger, closeLog, err := app.NewLogger(cfg)
	if err != nil {
		log.Fatal(err)
	}
	defer closeLog()
	a, err := app.New(cfg, logger)
	if err != nil {
		logger.Fatal(err)
	}
	defer a.Close()
	go func() {
		logger.Printf("starting %s %s", cfg.App.Name, version.Short())
		if err := a.ListenAndServe(); err != nil && err.Error() != "http: Server closed" {
			logger.Fatal(err)
		}
	}()
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	<-ch
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = a.Shutdown(ctx)
}
