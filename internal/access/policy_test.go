package access

import (
	"testing"

	"corporate-workspace/internal/domain"
)

func TestCanManageDirectory(t *testing.T) {
	tests := []struct {
		name string
		role domain.Role
		want bool
	}{
		{"system admin can manage", domain.RoleSystemAdmin, true},
		{"company admin can manage", domain.RoleCompanyAdmin, true},
		{"HR can manage", domain.RoleHR, true},
		{"department manager cannot manage", domain.RoleDepartmentManager, false},
		{"employee cannot manage", domain.RoleEmployee, false},
		{"unknown role cannot manage", domain.Role("unknown"), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CanManageDirectory(tt.role); got != tt.want {
				t.Errorf("CanManageDirectory(%q) = %v, want %v", tt.role, got, tt.want)
			}
		})
	}
}

func TestCanSeeArchived(t *testing.T) {
	tests := []struct {
		name string
		role domain.Role
		want bool
	}{
		{"system admin can see archived", domain.RoleSystemAdmin, true},
		{"company admin can see archived", domain.RoleCompanyAdmin, true},
		{"HR can see archived", domain.RoleHR, true},
		{"department manager cannot see archived", domain.RoleDepartmentManager, false},
		{"employee cannot see archived", domain.RoleEmployee, false},
		{"unknown role cannot see archived", domain.Role("unknown"), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CanSeeArchived(tt.role); got != tt.want {
				t.Errorf("CanSeeArchived(%q) = %v, want %v", tt.role, got, tt.want)
			}
		})
	}
}

func TestCanEditOwnContacts(t *testing.T) {
	tests := []struct {
		name             string
		actorEmployeeID  int
		targetEmployeeID int
		want             bool
	}{
		{"same employee can edit own contacts", 7, 7, true},
		{"different employee cannot edit", 7, 8, false},
		{"zero IDs are different", 0, 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CanEditOwnContacts(tt.actorEmployeeID, tt.targetEmployeeID)
			if got != tt.want {
				t.Errorf(
					"CanEditOwnContacts(%d, %d) = %v, want %v",
					tt.actorEmployeeID, tt.targetEmployeeID, got, tt.want,
				)
			}
		})
	}
}

func TestAccountViewCreateEdit(t *testing.T) {
	tests := []struct {
		name string
		role domain.Role
		want bool
	}{
		{"system admin", domain.RoleSystemAdmin, true},
		{"company admin", domain.RoleCompanyAdmin, true},
		{"HR", domain.RoleHR, true},
		{"department manager", domain.RoleDepartmentManager, false},
		{"employee", domain.RoleEmployee, false},
		{"unknown role", domain.Role("unknown"), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CanViewAccounts(tt.role); got != tt.want {
				t.Errorf("CanViewAccounts(%q) = %v, want %v", tt.role, got, tt.want)
			}
			if got := CanCreateAccounts(tt.role); got != tt.want {
				t.Errorf("CanCreateAccounts(%q) = %v, want %v", tt.role, got, tt.want)
			}
			if got := CanEditAccounts(tt.role); got != tt.want {
				t.Errorf("CanEditAccounts(%q) = %v, want %v", tt.role, got, tt.want)
			}
		})
	}
}

func TestCanAssignRole(t *testing.T) {
	tests := []struct {
		name       string
		actorRole  domain.Role
		targetRole domain.Role
		want       bool
	}{
		{"system admin can assign system admin", domain.RoleSystemAdmin, domain.RoleSystemAdmin, true},
		{"system admin can assign company admin", domain.RoleSystemAdmin, domain.RoleCompanyAdmin, true},
		{"system admin can assign HR", domain.RoleSystemAdmin, domain.RoleHR, true},
		{"system admin can assign manager", domain.RoleSystemAdmin, domain.RoleDepartmentManager, true},
		{"system admin can assign employee", domain.RoleSystemAdmin, domain.RoleEmployee, true},
		{"system admin cannot assign unknown role", domain.RoleSystemAdmin, domain.Role("unknown"), false},

		{"company admin can assign company admin", domain.RoleCompanyAdmin, domain.RoleCompanyAdmin, true},
		{"company admin can assign HR", domain.RoleCompanyAdmin, domain.RoleHR, true},
		{"company admin can assign manager", domain.RoleCompanyAdmin, domain.RoleDepartmentManager, true},
		{"company admin can assign employee", domain.RoleCompanyAdmin, domain.RoleEmployee, true},
		{"company admin cannot assign system admin", domain.RoleCompanyAdmin, domain.RoleSystemAdmin, false},
		{"company admin cannot assign unknown role", domain.RoleCompanyAdmin, domain.Role("unknown"), false},

		{"HR can assign manager", domain.RoleHR, domain.RoleDepartmentManager, true},
		{"HR can assign employee", domain.RoleHR, domain.RoleEmployee, true},
		{"HR cannot assign company admin", domain.RoleHR, domain.RoleCompanyAdmin, false},
		{"HR cannot assign system admin", domain.RoleHR, domain.RoleSystemAdmin, false},
		{"HR cannot assign unknown role", domain.RoleHR, domain.Role("unknown"), false},

		{"manager cannot assign any role", domain.RoleDepartmentManager, domain.RoleEmployee, false},
		{"employee cannot assign any role", domain.RoleEmployee, domain.RoleEmployee, false},
		{"unknown role cannot assign any role", domain.Role("unknown"), domain.RoleEmployee, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CanAssignRole(tt.actorRole, tt.targetRole)
			if got != tt.want {
				t.Errorf(
					"CanAssignRole(%q, %q) = %v, want %v",
					tt.actorRole, tt.targetRole, got, tt.want,
				)
			}
		})
	}
}

func TestCanDeactivateAccount(t *testing.T) {
	tests := []struct {
		name       string
		actorRole  domain.Role
		targetRole domain.Role
		want       bool
	}{
		{"system admin can deactivate system admin", domain.RoleSystemAdmin, domain.RoleSystemAdmin, true},
		{"system admin can deactivate employee", domain.RoleSystemAdmin, domain.RoleEmployee, true},
		{"company admin can deactivate HR", domain.RoleCompanyAdmin, domain.RoleHR, true},
		{"company admin cannot deactivate system admin", domain.RoleCompanyAdmin, domain.RoleSystemAdmin, false},
		{"HR can deactivate manager", domain.RoleHR, domain.RoleDepartmentManager, true},
		{"HR cannot deactivate company admin", domain.RoleHR, domain.RoleCompanyAdmin, false},
		{"manager cannot deactivate employee", domain.RoleDepartmentManager, domain.RoleEmployee, false},
		{"employee cannot deactivate employee", domain.RoleEmployee, domain.RoleEmployee, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CanDeactivateAccount(tt.actorRole, tt.targetRole)
			if got != tt.want {
				t.Errorf(
					"CanDeactivateAccount(%q, %q) = %v, want %v",
					tt.actorRole, tt.targetRole, got, tt.want,
				)
			}
		})
	}
}

func TestCanResetPassword(t *testing.T) {
	tests := []struct {
		name       string
		actorRole  domain.Role
		targetRole domain.Role
		want       bool
	}{
		{"system admin can reset employee password", domain.RoleSystemAdmin, domain.RoleEmployee, true},
		{"company admin can reset HR password", domain.RoleCompanyAdmin, domain.RoleHR, true},
		{"company admin cannot reset system admin password", domain.RoleCompanyAdmin, domain.RoleSystemAdmin, false},
		{"HR can reset manager password", domain.RoleHR, domain.RoleDepartmentManager, true},
		{"HR cannot reset company admin password", domain.RoleHR, domain.RoleCompanyAdmin, false},
		{"manager cannot reset employee password", domain.RoleDepartmentManager, domain.RoleEmployee, false},
		{"employee cannot reset employee password", domain.RoleEmployee, domain.RoleEmployee, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CanResetPassword(tt.actorRole, tt.targetRole)
			if got != tt.want {
				t.Errorf(
					"CanResetPassword(%q, %q) = %v, want %v",
					tt.actorRole, tt.targetRole, got, tt.want,
				)
			}
		})
	}
}
