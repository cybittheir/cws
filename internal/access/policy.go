package access

import "corporate-workspace/internal/domain"

func CanManageDirectory(role domain.Role) bool {
	return role == domain.RoleSystemAdmin ||
		role == domain.RoleCompanyAdmin ||
		role == domain.RoleHR
}

func CanSeeArchived(role domain.Role) bool {
	return role == domain.RoleSystemAdmin ||
		role == domain.RoleCompanyAdmin ||
		role == domain.RoleHR
}

func CanEditOwnContacts(actorEmployeeID, targetEmployeeID int) bool {
	return actorEmployeeID == targetEmployeeID
}

// CanViewAccounts grants access to the account-management list.
// Employees and department managers can use the directory but cannot see
// administrative account metadata.
func CanViewAccounts(role domain.Role) bool {
	return role == domain.RoleSystemAdmin ||
		role == domain.RoleCompanyAdmin ||
		role == domain.RoleHR
}

// CanCreateAccounts permits company administrators and HR to create users
// inside the currently active company.
func CanCreateAccounts(role domain.Role) bool {
	return role == domain.RoleSystemAdmin ||
		role == domain.RoleCompanyAdmin ||
		role == domain.RoleHR
}

// CanEditAccounts permits editing employee and membership data in the active company.
func CanEditAccounts(role domain.Role) bool {
	return role == domain.RoleSystemAdmin ||
		role == domain.RoleCompanyAdmin ||
		role == domain.RoleHR
}

// CanAssignRole keeps role escalation server-side and explicit.
// HR may create and maintain employee-level accounts, but cannot assign
// administrative roles. A company admin cannot create a system admin.
func CanAssignRole(actorRole, targetRole domain.Role) bool {
	switch actorRole {
	case domain.RoleCompanyAdmin:
		return targetRole == domain.RoleCompanyAdmin ||
			targetRole == domain.RoleHR ||
			targetRole == domain.RoleDepartmentManager ||
			targetRole == domain.RoleEmployee
	case domain.RoleHR:
		return targetRole == domain.RoleHR ||
			targetRole == domain.RoleDepartmentManager ||
			targetRole == domain.RoleEmployee
	default:
		return false
	}
}

// CanDeactivateAccount applies the same privilege boundaries used for role assignment.
// It intentionally does not decide whether the actor can deactivate themselves;
// that protection is checked with account identifiers in the HTTP/service layer.
func CanDeactivateAccount(actorRole, targetRole domain.Role) bool {
	return CanAssignRole(actorRole, targetRole)
}

// CanResetPassword follows the same boundaries as account editing.
// Passwords must never be stored or written to audit logs in plain text.
func CanResetPassword(actorRole, targetRole domain.Role) bool {
	return CanAssignRole(actorRole, targetRole)
}

func isKnownRole(role domain.Role) bool {
	switch role {
	case domain.RoleCompanyAdmin,
		domain.RoleHR,
		domain.RoleDepartmentManager,
		domain.RoleEmployee:
		return true
	default:
		return false
	}
}

// CanManagePositions permits company administrators and HR to maintain
// the company position directory.
func CanManagePositions(role domain.Role) bool {
	return role == domain.RoleCompanyAdmin || role == domain.RoleHR
}

// CanManageServices permits administrators to maintain the service registry.
func CanManageServices(role domain.Role) bool {
	return role == domain.RoleSystemAdmin || role == domain.RoleCompanyAdmin
}

// CanManageDuties permits the company administrator, manager (HR) and
// department manager to maintain the duty schedule. Department managers are
// additionally limited to their supervised employees by the HTTP layer.
func CanManageDuties(role domain.Role) bool {
	return role == domain.RoleCompanyAdmin ||
		role == domain.RoleHR ||
		role == domain.RoleDepartmentManager
}

// CanViewDirectoryTags reports whether a role may see employee tags and the
// tag filter in the directory. Tags are visible only to administrators and
// managers (HR); department managers and regular employees do not see them.
func CanViewDirectoryTags(role domain.Role) bool {
	return role == domain.RoleSystemAdmin ||
		role == domain.RoleCompanyAdmin ||
		role == domain.RoleHR
}
