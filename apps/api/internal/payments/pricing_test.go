package payments_test

import (
	"testing"

	domain "github.com/ronas/api/internal/domain/payments"
)

func TestPricingDefaults(t *testing.T) {
	if domain.CarePlan.PriceCents != 12900 {
		t.Fatalf("expected care plan price 12900, got %d", domain.CarePlan.PriceCents)
	}
	if domain.PackageSessions != 4 {
		t.Fatalf("expected package sessions 4, got %d", domain.PackageSessions)
	}
}
