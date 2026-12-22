package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

type fakeAccountStore struct {
	repository.Store

	target       domain.Account
	createdHash  string
	updatedHash  string
	resetHash    string
	createdInput domain.AccountInput
	linkCalled   bool
	deactivated  bool
	createCalled bool
	updateCalled bool
	resetCalled  bool
}

func (f *fakeAccountStore) Account(
	_ context.Context,
	_,
	userID int,
) (domain.Account, error) {
	if userID != f.target.UserID {
		return domain.Account{}, errors.New("account not found")
	}
	return f.target, nil
}

func (f *fakeAccountStore) CreateAccount(
	_ context.Context,
	_, _ int,
	input domain.AccountInput,
	passwordHash string,
) (domain.Account, error) {
	f.createCalled = true
	f.createdInput = input
	f.createdHash = passwordHash

	return domain.Account{
		UserID:    100,
		CompanyID: 1,
		Email:     input.Email,
		Role:      input.Role,
		Active:    input.Active,
	}, nil
}

func (f *fakeAccountStore) LinkAccount(
	_ context.Context,
	_, _ int,
	_ domain.AccountInput,
) (domain.Account, error) {
	f.linkCalled = true

	return domain.Account{UserID: 100, CompanyID: 1}, nil
}

func (f *fakeAccountStore) UpdateAccount(
	_ context.Context,
	_, _, _ int,
	input domain.AccountInput,
) (domain.Account, error) {
	f.updateCalled = true

	return domain.Account{
		UserID:    f.target.UserID,
		CompanyID: f.target.CompanyID,
		Email:     f.target.Email,
		Role:      input.Role,
		Active:    input.Active,
	}, nil
}

func (s *fakeAccountStore) Positions(
	_ context.Context,
	companyID int,
) ([]domain.Position, error) {
	return []domain.Position{
		{ID: 1, CompanyID: companyID, Name: "Разработчик"},
	}, nil
}

func (f *fakeAccountStore) ResetAccountPassword(
	_ context.Context,
	_, _, _ int,
	passwordHash string,
) error {
	f.resetCalled = true
	f.resetHash = passwordHash
	return nil
}

func (f *fakeAccountStore) DeactivateAccount(
	_ context.Context,
	_, _, _ int,
) error {
	f.deactivated = true
	return nil
}

func sessionWithRole(role domain.Role) domain.SessionContext {
	return domain.SessionContext{
		User: domain.User{
			ID:    1,
			Email: "actor@example.com",
		},
		ActiveCompanyID: 1,
		Membership: &domain.Membership{
			CompanyID: 1,
			Role:      role,
			Active:    true,
		},
	}
}

func employeeTarget() domain.Account {
	return domain.Account{
		UserID:    2,
		CompanyID: 1,
		Email:     "employee@example.com",
		Role:      domain.RoleEmployee,
		Active:    true,
	}
}

func TestCreateAccountPermissions(t *testing.T) {
	tests := []struct {
		name       string
		actorRole  domain.Role
		targetRole domain.Role
		wantErr    error
		wantCalled bool
	}{
		{
			name:       "HR can create employee",
			actorRole:  domain.RoleHR,
			targetRole: domain.RoleEmployee,
			wantCalled: true,
		},
		{
			name:       "HR can create department manager",
			actorRole:  domain.RoleHR,
			targetRole: domain.RoleDepartmentManager,
			wantCalled: true,
		},
		{
			name:       "HR cannot create company admin",
			actorRole:  domain.RoleHR,
			targetRole: domain.RoleCompanyAdmin,
			wantErr:    ErrAccountForbidden,
		},
		{
			name:       "HR cannot create system admin",
			actorRole:  domain.RoleHR,
			targetRole: domain.RoleSystemAdmin,
			wantErr:    ErrAccountForbidden,
		},
		{
			name:       "company admin can create HR",
			actorRole:  domain.RoleCompanyAdmin,
			targetRole: domain.RoleHR,
			wantCalled: true,
		},
		{
			name:       "company admin cannot create system admin",
			actorRole:  domain.RoleCompanyAdmin,
			targetRole: domain.RoleSystemAdmin,
			wantErr:    ErrAccountForbidden,
		},
		{
			name:       "department manager cannot create employee",
			actorRole:  domain.RoleDepartmentManager,
			targetRole: domain.RoleEmployee,
			wantErr:    ErrAccountForbidden,
		},
		{
			name:       "employee cannot create employee",
			actorRole:  domain.RoleEmployee,
			targetRole: domain.RoleEmployee,
			wantErr:    ErrAccountForbidden,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeAccountStore{target: employeeTarget()}
			service := NewAccountService(store)

			input := validAccountInput()
			input.Role = tt.targetRole

			_, temporaryPassword, err := service.Create(
				context.Background(),
				sessionWithRole(tt.actorRole),
				input,
			)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("Create() error = %v, want %v", err, tt.wantErr)
				}
				if store.createCalled {
					t.Error("repository CreateAccount must not be called")
				}
				return
			}

			if err != nil {
				t.Fatalf("Create() = %v, want nil", err)
			}
			if !store.createCalled {
				t.Fatal("repository CreateAccount was not called")
			}
			if temporaryPassword == "" {
				t.Fatal("temporary password is empty")
			}
			if input.Password != "" {
				t.Error("input password must be cleared after validation")
			}
			if store.createdHash == "" {
				t.Fatal("password hash was not provided to repository")
			}
			if strings.Contains(store.createdHash, temporaryPassword) {
				t.Error("plaintext temporary password must not be stored as hash")
			}
		})
	}
}

func TestUpdateAccountSelfDeactivationForbidden(t *testing.T) {
	store := &fakeAccountStore{
		target: domain.Account{
			UserID:    1,
			CompanyID: 1,
			Role:      domain.RoleHR,
			Active:    true,
		},
	}
	service := NewAccountService(store)

	input := validAccountInput()
	input.Role = domain.RoleHR
	input.Active = false

	_, err := service.Update(
		context.Background(),
		sessionWithRole(domain.RoleHR),
		1,
		input,
	)

	if !errors.Is(err, ErrAccountForbidden) {
		t.Fatalf("Update() error = %v, want ErrAccountForbidden", err)
	}
	if store.updateCalled {
		t.Error("repository UpdateAccount must not be called")
	}
}

func TestUpdateAccountAllowsHRToUpdateEmployee(t *testing.T) {
	store := &fakeAccountStore{target: employeeTarget()}
	service := NewAccountService(store)

	input := validAccountInput()
	input.Email = store.target.Email
	input.Role = domain.RoleEmployee
	input.Active = true

	_, err := service.Update(
		context.Background(),
		sessionWithRole(domain.RoleHR),
		2,
		input,
	)

	if err != nil {
		t.Fatalf("Update() = %v, want nil", err)
	}
	if !store.updateCalled {
		t.Fatal("repository UpdateAccount was not called")
	}
}

func TestUpdateAccountEmailChangeRequiresCompanyAdmin(t *testing.T) {
	tests := []struct {
		name       string
		actorRole  domain.Role
		wantErr    error
		wantCalled bool
	}{
		{"company admin can change login email", domain.RoleCompanyAdmin, nil, true},
		{"system admin can change login email", domain.RoleSystemAdmin, nil, true},
		{"HR cannot change login email", domain.RoleHR, ErrAccountForbidden, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeAccountStore{target: employeeTarget()}
			service := NewAccountService(store)

			input := validAccountInput()
			input.Email = "changed@example.com"
			input.Role = domain.RoleEmployee
			input.Active = true

			_, err := service.Update(
				context.Background(),
				sessionWithRole(tt.actorRole),
				2,
				input,
			)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("Update() error = %v, want %v", err, tt.wantErr)
				}
			} else if err != nil {
				t.Fatalf("Update() = %v, want nil", err)
			}
			if store.updateCalled != tt.wantCalled {
				t.Errorf("repository UpdateAccount called = %v, want %v",
					store.updateCalled, tt.wantCalled)
			}
		})
	}
}

func TestUpdateAccountHRCannotChangeLoginEmailCase(t *testing.T) {
	store := &fakeAccountStore{target: employeeTarget()}
	service := NewAccountService(store)

	input := validAccountInput()
	input.Email = strings.ToUpper(store.target.Email)
	input.Role = domain.RoleEmployee
	input.Active = true

	_, err := service.Update(
		context.Background(),
		sessionWithRole(domain.RoleHR),
		2,
		input,
	)
	if !errors.Is(err, ErrAccountForbidden) {
		t.Fatalf("Update() error = %v, want ErrAccountForbidden", err)
	}
	if store.updateCalled {
		t.Error("repository UpdateAccount must not be called")
	}
}

func TestResetPasswordPermissions(t *testing.T) {
	tests := []struct {
		name       string
		actorRole  domain.Role
		targetRole domain.Role
		wantErr    error
		wantCalled bool
	}{
		{
			name:       "HR can reset employee password",
			actorRole:  domain.RoleHR,
			targetRole: domain.RoleEmployee,
			wantCalled: true,
		},
		{
			name:       "HR cannot reset company admin password",
			actorRole:  domain.RoleHR,
			targetRole: domain.RoleCompanyAdmin,
			wantErr:    ErrAccountForbidden,
		},
		{
			name:       "employee cannot reset employee password",
			actorRole:  domain.RoleEmployee,
			targetRole: domain.RoleEmployee,
			wantErr:    ErrAccountForbidden,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			target := employeeTarget()
			target.Role = tt.targetRole

			store := &fakeAccountStore{target: target}
			service := NewAccountService(store)

			password, err := service.ResetPassword(
				context.Background(),
				sessionWithRole(tt.actorRole),
				target.UserID,
			)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("ResetPassword() error = %v, want %v", err, tt.wantErr)
				}
				if store.resetCalled {
					t.Error("repository ResetAccountPassword must not be called")
				}
				return
			}

			if err != nil {
				t.Fatalf("ResetPassword() = %v, want nil", err)
			}
			if password == "" {
				t.Fatal("temporary password is empty")
			}
			if !store.resetCalled {
				t.Fatal("repository ResetAccountPassword was not called")
			}
			if store.resetHash == "" {
				t.Fatal("password hash was not provided to repository")
			}
			if strings.Contains(store.resetHash, password) {
				t.Error("plaintext temporary password must not be stored as hash")
			}
		})
	}
}

func TestDeactivateAccountSelfForbidden(t *testing.T) {
	store := &fakeAccountStore{
		target: domain.Account{
			UserID:    1,
			CompanyID: 1,
			Role:      domain.RoleHR,
			Active:    true,
		},
	}
	service := NewAccountService(store)

	err := service.Deactivate(
		context.Background(),
		sessionWithRole(domain.RoleHR),
		1,
	)

	if !errors.Is(err, ErrAccountForbidden) {
		t.Fatalf("Deactivate() error = %v, want ErrAccountForbidden", err)
	}
	if store.deactivated {
		t.Error("repository DeactivateAccount must not be called")
	}
}

func TestDeactivateAccountAllowsHRToDeactivateEmployee(t *testing.T) {
	store := &fakeAccountStore{target: employeeTarget()}
	service := NewAccountService(store)

	err := service.Deactivate(
		context.Background(),
		sessionWithRole(domain.RoleHR),
		2,
	)

	if err != nil {
		t.Fatalf("Deactivate() = %v, want nil", err)
	}
	if !store.deactivated {
		t.Fatal("repository DeactivateAccount was not called")
	}
}

func TestCreateAccountPassesPositionID(t *testing.T) {
	store := &fakeAccountStore{target: employeeTarget()}
	service := NewAccountService(store)

	input := validAccountInput()
	input.Role = domain.RoleEmployee
	input.PositionID = 7

	_, _, err := service.Create(
		context.Background(),
		sessionWithRole(domain.RoleHR),
		input,
	)
	if err != nil {
		t.Fatalf("Create() = %v, want nil", err)
	}

	if !store.createCalled {
		t.Fatal("repository CreateAccount was not called")
	}
	if store.createdInput.PositionID != 7 {
		t.Errorf("stored PositionID = %d, want 7", store.createdInput.PositionID)
	}
}
