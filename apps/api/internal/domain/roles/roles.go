// Package roles names the account roles and the rules that follow from them.
// It is pure: no Gin, no GORM.
package roles

const (
	Client     = "client"
	Therapist  = "therapist"
	Admin      = "admin"
	SuperAdmin = "super_admin"
)

// Valid reports whether role is one of the four stored roles.
func Valid(role string) bool {
	switch role {
	case Client, Therapist, Admin, SuperAdmin:
		return true
	default:
		return false
	}
}

// IsStaff reports whether the role may use the admin routes.
// A super admin is an admin that no UI action can change.
func IsStaff(role string) bool {
	return role == Admin || role == SuperAdmin
}

// IsProtected reports whether the account behind this role is managed only
// through the API environment. No route may change, disable, delete, or demote
// it: not profile, password, email, two-factor, calendar, or role.
func IsProtected(role string) bool {
	return role == SuperAdmin
}
