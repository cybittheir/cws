package app

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"

	"corporate-workspace/internal/config"
	"corporate-workspace/internal/repository/sqlite"

	"golang.org/x/term"
)

type SuperAdminAction string

const (
	SuperAdminCreate      SuperAdminAction = "create"
	SuperAdminSetPassword SuperAdminAction = "set-password"
)

const superAdminPasswordEnv = "CW_SUPERADMIN_PASSWORD"

func RunSuperAdminCommand(
	ctx context.Context,
	c config.Config,
	action SuperAdminAction,
	username string,
	passwordFromStdin bool,
) error {
	if c.Database.Driver != "sqlite" {
		return fmt.Errorf("supported database driver is sqlite; configured: %s", c.Database.Driver)
	}

	password, err := readSuperAdminPassword(action, passwordFromStdin)
	if err != nil {
		return err
	}

	s, err := sqlite.Open(c.Database.SQLite.Path, false)
	if err != nil {
		return err
	}
	defer s.Close()

	switch action {
	case SuperAdminCreate:
		err = s.CreateSuperAdmin(ctx, username, password)
	case SuperAdminSetPassword:
		err = s.SetSuperAdminPassword(ctx, username, password)
	default:
		return fmt.Errorf("unknown super admin action: %s", action)
	}

	switch {
	case err == nil:
		if action == SuperAdminCreate {
			fmt.Println("Суперадминистратор создан.")
		} else {
			fmt.Println("Пароль изменён, активные сессии завершены.")
		}
		return nil
	case errors.Is(err, sqlite.ErrSuperAdminInvalid):
		return errors.New("имя: 3–64 символа (a-z, 0-9, . _ -), пароль: не менее 12 символов")
	case errors.Is(err, sql.ErrNoRows):
		return errors.New("суперадминистратор с таким именем не найден")
	case strings.Contains(err.Error(), "UNIQUE constraint failed"):
		return errors.New("суперадминистратор с таким именем уже существует")
	default:
		return err
	}
}

func readSuperAdminPassword(action SuperAdminAction, fromStdin bool) (string, error) {
	if value := os.Getenv(superAdminPasswordEnv); value != "" {
		return value, nil
	}

	if fromStdin {
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && !(errors.Is(err, io.EOF) && line != "") {
			return "", fmt.Errorf("read password from stdin: %w", err)
		}
		return strings.TrimRight(line, "\r\n"), nil
	}

	if !term.IsTerminal(int(syscall.Stdin)) {
		return "", fmt.Errorf(
			"нет терминала: задайте %s или используйте -password-stdin",
			superAdminPasswordEnv,
		)
	}

	password, err := promptPassword("Пароль суперадминистратора: ")
	if err != nil {
		return "", err
	}

	if action == SuperAdminCreate || action == SuperAdminSetPassword {
		confirmation, err := promptPassword("Повторите пароль: ")
		if err != nil {
			return "", err
		}
		if password != confirmation {
			return "", errors.New("пароли не совпадают")
		}
	}

	return password, nil
}
