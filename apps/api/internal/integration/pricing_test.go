package integration

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/model"
)

func TestPricingEndpoints(t *testing.T) {
	e := newPayEnv(t)
	e.t = t
	e.fresh7()

	admin := e.admin()
	client := e.client()

	// 1. Public GET /api/v1/pricing requires no auth
	res := e.do(http.MethodGet, "/api/v1/pricing", "", nil)
	e.expectOK(res, "public pricing")
	plans, ok := res.body["plans"].([]any)
	if !ok || len(plans) == 0 {
		t.Fatalf("expected plans in public pricing, got: %s", res.raw)
	}
	pkgs, ok := res.body["packages"].([]any)
	if !ok || len(pkgs) == 0 {
		t.Fatalf("expected packages in public pricing, got: %s", res.raw)
	}
	if res.body["currency"] != "USD" {
		t.Fatalf("expected currency USD, got %v", res.body["currency"])
	}

	// 2. Admin GET /api/v1/admin/pricing requires admin role
	e.expectError(e.do(http.MethodGet, "/api/v1/admin/pricing", "", nil), http.StatusUnauthorized, "unauthorized", "no auth")
	e.expectError(e.do(http.MethodGet, "/api/v1/admin/pricing", client.token, nil), http.StatusUnauthorized, "unauthorized", "client auth")

	admRes := e.do(http.MethodGet, "/api/v1/admin/pricing", admin.token, nil)
	e.expectOK(admRes, "admin pricing")
	if admRes.body["stripeConfigured"] != true {
		t.Fatalf("expected stripeConfigured=true, got %v", admRes.body["stripeConfigured"])
	}
	admPlans, ok := admRes.body["plans"].([]any)
	if !ok || len(admPlans) == 0 {
		t.Fatalf("expected admin plans: %s", admRes.raw)
	}

	// Find the Care Monthly plan ID
	var carePlanID string
	for _, p := range admPlans {
		pm := p.(map[string]any)
		if pm["key"] == "care_monthly" {
			carePlanID = pm["id"].(string)
			break
		}
	}
	if carePlanID == "" {
		t.Fatalf("care_monthly not found in admin plans: %s", admRes.raw)
	}

	// 3. Admin PUT /api/v1/admin/pricing/plans/:id
	updatedName := "RONAS Care Monthly Pro"
	updatedPrice := 13900
	putRes := e.do(http.MethodPut, "/api/v1/admin/pricing/plans/"+carePlanID, admin.token, map[string]any{
		"name":       updatedName,
		"priceCents": updatedPrice,
	})
	e.expectOK(putRes, "update plan")
	planObj, _ := putRes.body["plan"].(map[string]any)
	if planObj["name"] != updatedName || planObj["priceCents"] != float64(updatedPrice) {
		t.Fatalf("unexpected plan after update: %s", putRes.raw)
	}

	// Verify in database
	var dbPlan model.PricingPlan
	if err := e.db.Where("id = ?", uuid.MustParse(carePlanID)).Take(&dbPlan).Error; err != nil {
		t.Fatal(err)
	}
	if dbPlan.Name != updatedName || dbPlan.PriceCents != int32(updatedPrice) {
		t.Fatalf("database plan mismatch: %+v", dbPlan)
	}

	// 4. Admin POST /api/v1/admin/pricing/plans/:id/sync (Sync single plan with Stripe)
	syncRes := e.do(http.MethodPost, "/api/v1/admin/pricing/plans/"+carePlanID+"/sync", admin.token, nil)
	e.expectOK(syncRes, "sync plan with stripe")
	syncedObj, _ := syncRes.body["plan"].(map[string]any)
	if syncedObj["stripeProductId"] == nil || syncedObj["stripePriceId"] == nil {
		t.Fatalf("expected stripe IDs in synced plan: %s", syncRes.raw)
	}

	// 5. Admin POST /api/v1/admin/pricing/sync (Sync all plans with Stripe)
	syncAllRes := e.do(http.MethodPost, "/api/v1/admin/pricing/sync", admin.token, nil)
	e.expectOK(syncAllRes, "sync all with stripe")
	allPlans, ok := syncAllRes.body["plans"].([]any)
	if !ok || len(allPlans) == 0 {
		t.Fatalf("expected plans in sync all response: %s", syncAllRes.raw)
	}

	// 6. Admin PUT /api/v1/admin/pricing/tiers (Update tier discounts & matching caps)
	tierRes := e.do(http.MethodPut, "/api/v1/admin/pricing/tiers", admin.token, map[string]any{
		"sessionPriceCents": 5500,
		"platformFeeBps":    3000,
		"tierDiscounts": map[string]any{
			"standard": 0,
			"reduced":  2500,
			"sliding":  4500,
		},
		"tierMaxPrices": map[string]any{
			"standard": 7000,
			"reduced":  5500,
			"sliding":  4500,
		},
	})
	e.expectOK(tierRes, "update tiers")

	// Verify the updated tiers reflect on the public pricing endpoint
	pubUpdated := e.do(http.MethodGet, "/api/v1/pricing", "", nil)
	e.expectOK(pubUpdated, "get updated public pricing")
	if pubUpdated.body["sessionPriceCents"] != float64(5500) {
		t.Fatalf("expected updated session price 5500, got %v", pubUpdated.body["sessionPriceCents"])
	}
	discounts, _ := pubUpdated.body["tierDiscounts"].(map[string]any)
	if discounts["reduced"] != float64(2500) || discounts["sliding"] != float64(4500) {
		t.Fatalf("unexpected tier discounts: %v", discounts)
	}
}
