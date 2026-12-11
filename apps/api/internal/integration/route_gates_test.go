package integration

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// therapistOnly lists the therapist routes whose path does not start with
// /api/v1/therapist/. Everything under that prefix is a therapist route too.
var therapistOnly = map[string]bool{
	"GET /api/v1/me/therapist-profile":                 true,
	"PUT /api/v1/me/therapist-profile":                 true,
	"POST /api/v1/groups":                              true,
	"POST /api/v1/groups/:id/sessions":                 true,
	"POST /api/v1/billing/payout-onboarding":           true,
	"GET /api/v1/therapist/clients/:clientId/progress": true,
}

// publicRoutes are open to anonymous callers by design. Each one returns only
// what the marketing pages show, never a row tied to a person.
var publicRoutes = map[string]bool{
	"GET /api/v1/pricing": true, // plan prices for the home, plans, and onboarding pages
}

// TestEveryRouteEnforcesItsGate walks every /api/v1 route the API mounts (with
// the payments handler on) and proves the gate before any handler runs:
// a caller with no token or a junk token is `unauthorized`; an admin route
// refuses a client and a therapist; a therapist route refuses a client, an
// admin, and a therapist whose token has no twoFactor claim. A new route that
// ships without a gate fails here.
func TestEveryRouteEnforcesItsGate(t *testing.T) {
	e := newPayEnv(t)
	client, admin, super := e.client(), e.admin(), e.newUser("super_admin", false)
	therapist, therapistNo2FA := e.therapist(), e.therapistNo2FA()

	type probe struct{ who, token string }
	anon := []probe{{"anonymous", ""}, {"junk token", "not-a-jwt"}}
	notStaff := []probe{{"client", client.token}, {"therapist", therapist.token}}
	notTherapist := []probe{{"client", client.token}, {"admin", admin.token}, {"super admin", super.token}, {"therapist without 2FA", therapistNo2FA.token}}

	checked, adminRoutes, therapistRoutes := 0, 0, 0
	for _, route := range e.routers[routerNoKey].Routes() {
		if !strings.HasPrefix(route.Path, "/api/v1/") {
			continue
		}
		if publicRoutes[route.Method+" "+route.Path] {
			continue
		}
		path := routeParam.ReplaceAllStringFunc(route.Path, func(string) string { return uuid.NewString() })
		probes := append([]probe{}, anon...)
		switch {
		case strings.HasPrefix(route.Path, "/api/v1/admin/"):
			probes = append(probes, notStaff...)
			adminRoutes++
		case strings.HasPrefix(route.Path, "/api/v1/therapist/") || therapistOnly[route.Method+" "+route.Path]:
			probes = append(probes, notTherapist...)
			therapistRoutes++
		}
		for _, p := range probes {
			res := e.do(route.Method, path, p.token, map[string]any{})
			e.expectError(res, http.StatusUnauthorized, "unauthorized", p.who+" "+route.Method+" "+route.Path)
			checked++
		}
	}
	if adminRoutes < 8 || therapistRoutes < 8 || checked < 150 {
		t.Fatalf("the sweep lost routes: %d admin, %d therapist, %d probes", adminRoutes, therapistRoutes, checked)
	}
}
