package billing_test

import (
	"context"
	"testing"

	"github.com/ronas/api/internal/billing"
)

type noSettings struct{}

func (noSettings) Bool(context.Context, string) (bool, bool, error)     { return false, false, nil }
func (noSettings) String(context.Context, string) (string, bool, error) { return "", false, nil }

// A production registry (allowDev false) has no gateway that confirms a booking
// without a charge, even if the process wiring tries to register one.
func TestProductionRegistryDoesNotRegisterDev(t *testing.T) {
	prod := billing.NewRegistry(noSettings{}, false)
	prod.Register(billing.Dev{})
	prod.Register(billing.Manual{})
	if _, ok := prod.Get(billing.GatewayDev); ok {
		t.Fatal("the dev gateway was registered with allowDev=false")
	}
	if _, ok := prod.Get(billing.GatewayManual); !ok {
		t.Fatal("manual must still register in production")
	}
	if _, err := prod.Resolve(context.Background(), billing.GatewayStripe); err == nil {
		t.Fatal("an unconfigured stripe gateway resolved without a dev fallback")
	}

	dev := billing.NewRegistry(noSettings{}, true)
	dev.Register(billing.Dev{})
	if _, ok := dev.Get(billing.GatewayDev); !ok {
		t.Fatal("the dev gateway must register outside production")
	}
}

// A manual gateway that is switched on but has no contact channel or bank
// details is not offered: the client would only see placeholders.
func TestUnconfiguredManualIsNotListed(t *testing.T) {
	ctx := context.Background()
	ready := false
	reg := billing.NewRegistry(noSettings{}, false)
	reg.Register(billing.Manual{Ready: func(context.Context) bool { return ready }})
	if _, err := reg.Resolve(ctx, billing.GatewayManual); err == nil {
		t.Fatal("an unconfigured manual gateway resolved")
	}
	list, err := reg.List(ctx)
	if err != nil || len(list.Enabled) != 0 || list.Default != "" {
		t.Fatalf("listing %+v %v", list, err)
	}
	ready = true
	if _, err := reg.Resolve(ctx, billing.GatewayManual); err != nil {
		t.Fatalf("a configured manual gateway was refused: %v", err)
	}
}
