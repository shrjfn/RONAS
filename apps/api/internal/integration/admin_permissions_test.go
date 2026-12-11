package integration

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/model"
)

// narrowAdmin is an admin whose assigned custom role grants only perms. It must
// get exactly those, never the default admin role's full set.
func (e *env) narrowAdmin(perms ...string) person {
	e.t.Helper()
	p := e.admin()
	now := time.Now().UTC()
	role := model.AdminRole{ID: uuid.New(), Name: "narrow-" + uuid.NewString()[:8], CreatedAt: now, UpdatedAt: now}
	if err := e.db.Create(&role).Error; err != nil {
		e.t.Fatal(err)
	}
	for _, key := range perms {
		if err := e.db.Create(&model.AdminRolePermission{RoleID: role.ID, PermissionKey: key}).Error; err != nil {
			e.t.Fatal(err)
		}
	}
	if err := e.db.Create(&model.AdminUserRole{UserID: p.id, RoleID: role.ID, AssignedAt: now}).Error; err != nil {
		e.t.Fatal(err)
	}
	return p
}

// Every admin route needs a two-factor staff token; without the claim the
// answer is two_factor_required, so the web app can send the caller to enrol.
func TestAdminRoutesRequireTwoFactor(t *testing.T) {
	e := newPayEnv(t)
	no2FA := e.adminNo2FA()
	adminRoutes := 0
	for _, route := range e.routers[routerNoKey].Routes() {
		if !strings.HasPrefix(route.Path, "/api/v1/admin/") {
			continue
		}
		path := routeParam.ReplaceAllStringFunc(route.Path, func(string) string { return uuid.NewString() })
		e.expectError(e.do(route.Method, path, no2FA.token, map[string]any{}),
			http.StatusForbidden, "two_factor_required", route.Method+" "+route.Path)
		adminRoutes++
	}
	if adminRoutes < 40 {
		t.Fatalf("the sweep lost admin routes: %d", adminRoutes)
	}
}

func TestAdminPermissionMatrix(t *testing.T) {
	e := newPayEnv(t)

	t.Run("the default admin role holds every permission", func(t *testing.T) {
		admin := e.admin()
		for _, path := range []string{
			"/api/v1/admin/users", "/api/v1/admin/settings", "/api/v1/admin/gift-codes",
			"/api/v1/admin/threads", "/api/v1/admin/roles", "/api/v1/admin/pricing",
		} {
			e.expectOK(e.do(http.MethodGet, path, admin.token, nil), path)
		}
	})

	t.Run("a narrow role gets only what it was granted", func(t *testing.T) {
		support := e.narrowAdmin("users:read")
		e.expectOK(e.do(http.MethodGet, "/api/v1/admin/users", support.token, nil), "users list")
		e.expectOK(e.do(http.MethodGet, "/api/v1/admin/overview", support.token, nil), "overview")
		res := e.do(http.MethodGet, "/api/v1/admin/me/permissions", support.token, nil)
		e.expectOK(res, "own permissions")
		if got := strList(t, res.body["permissions"]); len(got) != 1 || got[0] != "users:read" {
			t.Fatalf("permissions %v", got)
		}
		for path, method := range map[string]string{
			"/api/v1/admin/settings":          http.MethodGet,
			"/api/v1/admin/gift-codes":        http.MethodPost,
			"/api/v1/admin/threads":           http.MethodGet,
			"/api/v1/admin/roles":             http.MethodPost,
			"/api/v1/admin/sessions":          http.MethodGet,
			"/api/v1/admin/therapists":        http.MethodGet,
			"/api/v1/admin/pricing/tiers":     http.MethodPut,
			"/api/v1/admin/users":             http.MethodPost,
			"/api/v1/admin/vouchers":          http.MethodPost,
			"/api/v1/admin/permissions":       http.MethodGet,
			"/api/v1/admin/calendar/events":   http.MethodGet,
			"/api/v1/admin/voucher-contracts": http.MethodGet,
			"/api/v1/admin/pricing/sync":      http.MethodPost,
			"/api/v1/admin/sessions/x/refund": http.MethodPost,
			"/api/v1/admin/threads/x/replies": http.MethodPost,
		} {
			path = strings.ReplaceAll(path, "/x", "/"+uuid.NewString())
			res := e.do(method, path, support.token, map[string]any{})
			e.expectError(res, http.StatusForbidden, "forbidden", method+" "+path)
		}
	})

	t.Run("users:* without roles:manage cannot touch staff accounts", func(t *testing.T) {
		manager := e.narrowAdmin("users:read", "users:create", "users:update", "users:delete")
		colleague := e.admin()

		res := e.do(http.MethodPost, "/api/v1/admin/users", manager.token, map[string]any{
			"name": "New Admin", "email": uuid.NewString()[:8] + "@example.test", "password": "a-long-password-1", "role": "admin",
		})
		e.expectError(res, http.StatusForbidden, "forbidden", "create an admin")

		email := uuid.NewString()[:8] + "@example.test"
		e.track(email)
		res = e.do(http.MethodPost, "/api/v1/admin/users", manager.token, map[string]any{
			"name": "New Client", "email": email, "password": "a-long-password-1", "role": "client",
		})
		if res.code != http.StatusCreated {
			t.Fatalf("create a client: %d %s", res.code, res.raw)
		}
		var created model.User
		if err := e.db.Where("email = ?", email).Take(&created).Error; err != nil {
			t.Fatal(err)
		}
		clientID := created.ID.String()

		e.expectError(e.do(http.MethodPatch, "/api/v1/admin/users/"+clientID, manager.token, map[string]any{"role": "admin"}),
			http.StatusForbidden, "forbidden", "promote a client")
		e.expectOK(e.do(http.MethodPatch, "/api/v1/admin/users/"+clientID, manager.token, map[string]any{"name": "Renamed"}),
			"rename a client")
		e.expectError(e.do(http.MethodPatch, "/api/v1/admin/users/"+colleague.id.String(), manager.token, map[string]any{"name": "x"}),
			http.StatusForbidden, "forbidden", "edit a colleague")
		e.expectError(e.do(http.MethodDelete, "/api/v1/admin/users/"+colleague.id.String(), manager.token, nil),
			http.StatusForbidden, "forbidden", "delete a colleague")

		var role string
		if err := e.db.Model(&model.User{}).Where("id = ?", clientID).Select("role").Scan(&role).Error; err != nil || role != "client" {
			t.Fatalf("role %q %v", role, err)
		}
		var colleagues int64
		if err := e.db.Model(&model.User{}).Where("id = ?", colleague.id).Count(&colleagues).Error; err != nil || colleagues != 1 {
			t.Fatalf("colleague rows %d %v", colleagues, err)
		}
	})
}
