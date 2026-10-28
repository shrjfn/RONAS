package roles_test

import (
	"testing"

	"github.com/ronas/api/internal/domain/roles"
)

func TestRoleRules(t *testing.T) {
	cases := []struct {
		role      string
		valid     bool
		staff     bool
		protected bool
	}{
		{roles.Client, true, false, false},
		{roles.Therapist, true, false, false},
		{roles.Admin, true, true, false},
		{roles.SuperAdmin, true, true, true},
		{"owner", false, false, false},
		{"", false, false, false},
		{"Super_Admin", false, false, false},
	}
	for _, c := range cases {
		if got := roles.Valid(c.role); got != c.valid {
			t.Errorf("Valid(%q) = %v", c.role, got)
		}
		if got := roles.IsStaff(c.role); got != c.staff {
			t.Errorf("IsStaff(%q) = %v", c.role, got)
		}
		if got := roles.IsProtected(c.role); got != c.protected {
			t.Errorf("IsProtected(%q) = %v", c.role, got)
		}
	}
}
