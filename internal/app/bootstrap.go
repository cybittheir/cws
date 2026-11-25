package app

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"syscall"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"

	"golang.org/x/crypto/bcrypt"
	"golang.org/x/term"
)

func runBootstrap(
	ctx context.Context,
	logger *log.Logger,
	//	store bootstrapStore,
	store repository.Store,
) error {
	fmt.Println("Первичный запуск Corporate Workspace.")
	fmt.Println("Создайте первую организацию и администратора.")

	reader := bufio.NewReader(os.Stdin)

	companyName, err := promptRequired(reader, "Название организации: ")
	if err != nil {
		return err
	}

	companyLogo, err := prompt(reader, "Логотип организации (1–2 символа, можно оставить пустым): ")
	if err != nil {
		return err
	}

	timeZone, err := prompt(reader, "Часовой пояс (например, Asia/Vladivostok, Enter — UTC): ")
	if err != nil {
		return err
	}

	departmentName, err := prompt(
		reader,
		"Название первого подразделения (Enter — не создавать): ",
	)
	if err != nil {
		return err
	}

	adminEmail, err := promptRequired(reader, "Email администратора: ")
	if err != nil {
		return err
	}

	adminFirstName, err := promptRequired(reader, "Имя администратора: ")
	if err != nil {
		return err
	}

	adminLastName, err := promptRequired(reader, "Фамилия администратора: ")
	if err != nil {
		return err
	}

	password, err := promptPassword("Пароль администратора: ")
	if err != nil {
		return err
	}

	passwordConfirmation, err := promptPassword("Повторите пароль: ")
	if err != nil {
		return err
	}

	if password != passwordConfirmation {
		return fmt.Errorf("пароли не совпадают")
	}

	if len(password) < 8 {
		return fmt.Errorf("пароль должен содержать не менее 8 символов")
	}

	passwordHash, err := bcrypt.GenerateFromPassword(
		[]byte(password),
		bcrypt.DefaultCost,
	)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}

	companyID, err := store.InitializeWorkspace(ctx, domain.WorkspaceInitInput{
		CompanyName:    companyName,
		CompanyLogo:    companyLogo,
		TimeZone:       timeZone,
		DepartmentName: departmentName,
		AdminEmail:     adminEmail,
		AdminFirstName: adminFirstName,
		AdminLastName:  adminLastName,
		AdminPassword:  password,
	}, string(passwordHash))
	if err != nil {
		return fmt.Errorf("initialize workspace: %w", err)
	}

	logger.Printf("workspace initialized: company_id=%d", companyID)
	fmt.Println("Первичная инициализация завершена.")

	return nil
}

func prompt(reader *bufio.Reader, label string) (string, error) {
	fmt.Print(label)

	value, err := reader.ReadString('\n')
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(value), nil
}

func promptRequired(reader *bufio.Reader, label string) (string, error) {
	value, err := prompt(reader, label)
	if err != nil {
		return "", err
	}

	if value == "" {
		return "", fmt.Errorf("%s не может быть пустым", strings.TrimSuffix(label, ": "))
	}

	return value, nil
}

func promptPassword(label string) (string, error) {
	fmt.Print(label)

	password, err := term.ReadPassword(int(syscall.Stdin))
	fmt.Println()
	if err != nil {
		return "", err
	}

	return string(password), nil
}
