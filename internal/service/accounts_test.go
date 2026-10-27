package service

import (
	"errors"
	"strings"
	"testing"

	"corporate-workspace/internal/domain"
)

func validAccountInput() domain.AccountInput {
	return domain.AccountInput{
		Email:        "new.user@example.com",
		FirstName:    "Иван",
		LastName:     "Петров",
		MiddleName:   "Алексеевич",
		Position:     "Разработчик",
		City:         "Владивосток",
		WorkEmail:    "i.petrov@example.com",
		DepartmentID: 1,
		Role:         domain.RoleEmployee,
		Active:       true,
	}
}

func TestValidateAccountInput(t *testing.T) {
	tests := []struct {
		name      string
		mutate    func(input *domain.AccountInput)
		creating  bool
		wantError bool
	}{
		{
			name:      "valid input for creation",
			mutate:    func(input *domain.AccountInput) {},
			creating:  true,
			wantError: false,
		},
		{
			name:      "valid input for update",
			mutate:    func(input *domain.AccountInput) {},
			creating:  false,
			wantError: false,
		},
		{
			name: "missing email",
			mutate: func(input *domain.AccountInput) {
				input.Email = ""
			},
			creating:  true,
			wantError: true,
		},
		{
			name: "invalid email",
			mutate: func(input *domain.AccountInput) {
				input.Email = "not-an-email"
			},
			creating:  true,
			wantError: true,
		},
		{
			name: "missing first name",
			mutate: func(input *domain.AccountInput) {
				input.FirstName = ""
			},
			creating:  true,
			wantError: true,
		},
		{
			name: "missing last name",
			mutate: func(input *domain.AccountInput) {
				input.LastName = ""
			},
			creating:  true,
			wantError: true,
		},
		{
			name: "missing position",
			mutate: func(input *domain.AccountInput) {
				input.Position = ""
			},
			creating:  true,
			wantError: true,
		},
		{
			name: "invalid work email",
			mutate: func(input *domain.AccountInput) {
				input.WorkEmail = "not-an-email"
			},
			creating:  true,
			wantError: true,
		},
		{
			name: "negative department id",
			mutate: func(input *domain.AccountInput) {
				input.DepartmentID = -1
			},
			creating:  true,
			wantError: true,
		},
		{
			name: "unknown role",
			mutate: func(input *domain.AccountInput) {
				input.Role = domain.Role("unknown")
			},
			creating:  true,
			wantError: true,
		},
		{
			name: "password supplied during creation",
			mutate: func(input *domain.AccountInput) {
				input.Password = "manual-password"
			},
			creating:  true,
			wantError: true,
		},
		{
			name: "password ignored during update",
			mutate: func(input *domain.AccountInput) {
				input.Password = "manual-password"
			},
			creating:  false,
			wantError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := validAccountInput()
			tt.mutate(&input)

			err := validateAccountInput(&input, tt.creating)

			if tt.wantError && err == nil {
				t.Fatal("validateAccountInput() = nil, want error")
			}
			if !tt.wantError && err != nil {
				t.Fatalf("validateAccountInput() = %v, want nil", err)
			}
			if tt.wantError && !errors.Is(err, ErrAccountInvalid) {
				t.Fatalf("validateAccountInput() error = %v, want ErrAccountInvalid", err)
			}
		})
	}
}

func TestValidateAccountInputTrimsValues(t *testing.T) {
	input := validAccountInput()
	input.Email = "  new.user@example.com  "
	input.FirstName = "  Иван  "
	input.LastName = "  Петров  "
	input.Position = "  Разработчик  "
	input.WorkEmail = "  i.petrov@example.com  "

	if err := validateAccountInput(&input, true); err != nil {
		t.Fatalf("validateAccountInput() = %v, want nil", err)
	}

	if input.Email != "new.user@example.com" {
		t.Errorf("Email = %q, want %q", input.Email, "new.user@example.com")
	}
	if input.FirstName != "Иван" {
		t.Errorf("FirstName = %q, want %q", input.FirstName, "Иван")
	}
	if input.LastName != "Петров" {
		t.Errorf("LastName = %q, want %q", input.LastName, "Петров")
	}
	if input.Position != "Разработчик" {
		t.Errorf("Position = %q, want %q", input.Position, "Разработчик")
	}
	if input.WorkEmail != "i.petrov@example.com" {
		t.Errorf("WorkEmail = %q, want %q", input.WorkEmail, "i.petrov@example.com")
	}
}

func TestActiveRole(t *testing.T) {
	tests := []struct {
		name string
		user domain.User
		want domain.Role
		ok   bool
	}{
		{
			name: "active membership in active company",
			user: domain.User{
				ActiveCompanyID: 1,
				Memberships: []domain.Membership{
					{CompanyID: 1, Role: domain.RoleHR, Active: true},
				},
			},
			want: domain.RoleHR,
			ok:   true,
		},
		{
			name: "inactive membership is ignored",
			user: domain.User{
				ActiveCompanyID: 1,
				Memberships: []domain.Membership{
					{CompanyID: 1, Role: domain.RoleHR, Active: false},
				},
			},
			want: "",
			ok:   false,
		},
		{
			name: "membership in another company is ignored",
			user: domain.User{
				ActiveCompanyID: 1,
				Memberships: []domain.Membership{
					{CompanyID: 2, Role: domain.RoleCompanyAdmin, Active: true},
				},
			},
			want: "",
			ok:   false,
		},
		{
			name: "no memberships",
			user: domain.User{
				ActiveCompanyID: 1,
			},
			want: "",
			ok:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			role, ok := activeRole(tt.user)
			if role != tt.want || ok != tt.ok {
				t.Errorf("activeRole() = (%q, %v), want (%q, %v)", role, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestNewTemporaryPassword(t *testing.T) {
	first, err := newTemporaryPassword()
	if err != nil {
		t.Fatalf("newTemporaryPassword() = %v, want nil", err)
	}

	if first == "" {
		t.Fatal("newTemporaryPassword() is empty")
	}
	if strings.ContainsAny(first, " \t\r\n") {
		t.Errorf("newTemporaryPassword() = %q, want no whitespace", first)
	}

	second, err := newTemporaryPassword()
	if err != nil {
		t.Fatalf("newTemporaryPassword() = %v, want nil", err)
	}

	if first == second {
		t.Error("two generated temporary passwords are equal")
	}
}
