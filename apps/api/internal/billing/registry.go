package billing

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"

	"github.com/ronas/api/internal/model"
	"gorm.io/gorm"
)

// Settings reads the non-secret gateway flags. A missing key is reported as
// not found so the registry can apply the fresh-database defaults.
type Settings interface {
	Bool(ctx context.Context, key string) (value, found bool, err error)
	String(ctx context.Context, key string) (value string, found bool, err error)
}

// DBSettings reads system_settings.value_json. It never reads value_encrypted.
type DBSettings struct{ DB *gorm.DB }

func (s DBSettings) raw(ctx context.Context, key string) ([]byte, bool, error) {
	var row model.SystemSetting
	err := s.DB.WithContext(ctx).Select("key", "value_json").Where("key = ?", key).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if len(row.ValueJSON) == 0 {
		return nil, false, nil
	}
	return row.ValueJSON, true, nil
}

// Bool reads a JSON boolean.
func (s DBSettings) Bool(ctx context.Context, key string) (bool, bool, error) {
	raw, found, err := s.raw(ctx, key)
	if err != nil || !found {
		return false, false, err
	}
	var v bool
	if json.Unmarshal(raw, &v) != nil {
		return false, false, nil
	}
	return v, true, nil
}

// String reads a JSON string.
func (s DBSettings) String(ctx context.Context, key string) (string, bool, error) {
	raw, found, err := s.raw(ctx, key)
	if err != nil || !found {
		return "", false, err
	}
	var v string
	if json.Unmarshal(raw, &v) != nil {
		return "", false, nil
	}
	return v, true, nil
}

// Defaults for a database that has no settings rows yet. They match the seed:
// Stripe and manual on, PayPal off, default stripe.
var enabledDefaults = map[string]bool{
	GatewayStripe: true,
	GatewayPayPal: false,
	GatewayManual: true,
}

const defaultGatewayKey = "gateways.default"

// Registry holds the registered gateways and resolves a request to one.
type Registry struct {
	mu       sync.RWMutex
	gateways map[string]Gateway
	settings Settings
	allowDev bool
}

// NewRegistry builds an empty registry. allowDev lets a gateway that is
// switched on but not configured fall back to the dev gateway, which confirms
// a booking without a charge. That is today's missing-key behavior. Production
// passes false, so a missing provider is gateway_unavailable and never a free session.
func NewRegistry(settings Settings, allowDev bool) *Registry {
	return &Registry{gateways: map[string]Gateway{}, settings: settings, allowDev: allowDev}
}

// Register adds or replaces the gateway under its own id. The dev gateway is
// ignored unless the registry was built with allowDev, so a production process
// has no gateway that confirms a booking without a charge.
func (r *Registry) Register(g Gateway) {
	if g.ID() == GatewayDev && !r.allowDev {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.gateways[g.ID()] = g
}

// Get returns a registered gateway without checking flags. Refunds use it: a
// charge must be returnable even after its gateway was switched off.
func (r *Registry) Get(id string) (Gateway, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	g, ok := r.gateways[id]
	return g, ok
}

func (r *Registry) enabledFlag(ctx context.Context, id string) (bool, error) {
	v, found, err := r.settings.Bool(ctx, "gateways."+id+".enabled")
	if err != nil {
		return false, err
	}
	if !found {
		return enabledDefaults[id], nil
	}
	return v, nil
}

// DefaultID is the admin's default gateway, stripe when unset.
func (r *Registry) DefaultID(ctx context.Context) (string, error) {
	v, found, err := r.settings.String(ctx, defaultGatewayKey)
	if err != nil {
		return "", err
	}
	if !found || v == "" {
		return GatewayStripe, nil
	}
	return v, nil
}

// Resolve picks the gateway for a checkout. requested is "" when the client
// sent none, which means the settings default. A disabled gateway, or a
// disabled default, is ErrGatewayUnavailable. A switched-on gateway that is
// not registered or not configured falls back to dev when allowDev is set.
// Only a settings read failure returns another error.
func (r *Registry) Resolve(ctx context.Context, requested string) (Gateway, error) {
	id := requested
	if id == "" {
		def, err := r.DefaultID(ctx)
		if err != nil {
			return nil, err
		}
		id = def
	}
	switch id {
	case GatewayStripe, GatewayPayPal, GatewayManual:
	default:
		return nil, ErrGatewayUnavailable
	}
	on, err := r.enabledFlag(ctx, id)
	if err != nil {
		return nil, err
	}
	if !on {
		return nil, ErrGatewayUnavailable
	}
	if g, ok := r.Get(id); ok && g.Enabled(ctx) {
		return g, nil
	}
	if r.allowDev {
		if dev, ok := r.Get(GatewayDev); ok && dev.Enabled(ctx) {
			return dev, nil
		}
	}
	return nil, ErrGatewayUnavailable
}

// Listing is the gateways a client may pick and the one used when none is named.
type Listing struct {
	Enabled []string
	Default string
}

// List reports the ids Resolve would accept, in a fixed order, and the default.
// A gateway that is switched on but cannot act, and has no dev fallback, is not
// listed. Default is the admin's choice when it is listed, else the first listed
// id, else empty. No secret is read into the result.
func (r *Registry) List(ctx context.Context) (Listing, error) {
	var out Listing
	for _, id := range []string{GatewayStripe, GatewayPayPal, GatewayManual} {
		_, err := r.Resolve(ctx, id)
		switch {
		case err == nil:
			out.Enabled = append(out.Enabled, id)
		case errors.Is(err, ErrGatewayUnavailable):
		default:
			return Listing{}, err
		}
	}
	if out.Enabled == nil {
		out.Enabled = []string{}
	}
	def, err := r.DefaultID(ctx)
	if err != nil {
		return Listing{}, err
	}
	for _, id := range out.Enabled {
		if id == def {
			out.Default = def
			return out, nil
		}
	}
	if len(out.Enabled) > 0 {
		out.Default = out.Enabled[0]
	}
	return out, nil
}

// Dev is the gateway for a machine with no payment provider. A checkout
// confirms at once with no charge, and a refund has nothing to return.
type Dev struct{}

// ID is dev.
func (Dev) ID() string { return GatewayDev }

// Enabled is always true.
func (Dev) Enabled(context.Context) bool { return true }

// CreateCheckout confirms without payment.
func (Dev) CreateCheckout(context.Context, Checkout) (CheckoutResult, error) {
	return CheckoutResult{Confirmed: true}, nil
}

// Refund does nothing.
func (Dev) Refund(context.Context, RefundRequest) error { return nil }

// ParseWebhook has no webhook.
func (Dev) ParseWebhook(context.Context, http.Header, []byte) (Event, error) {
	return Event{}, ErrNoWebhook
}

// Manual is the bank-transfer path. The booking is confirmed and left unpaid;
// the client pays by the instructions the payment page quotes, and an admin
// settles the transfer outside the app. A refund therefore has no provider call.
type Manual struct {
	// Ready reports whether manual payment is configured. main wires
	// Store.ManualConfigured.
	Ready func(context.Context) bool
}

// ID is manual.
func (Manual) ID() string { return GatewayManual }

// Enabled reports whether the team can actually be paid by transfer: Ready
// says so when it is set. Without a real contact channel or bank details the
// client would be sent to a placeholder address, so the gateway is unlisted
// even when the admin switched it on. A nil Ready (tests) means ready.
func (m Manual) Enabled(ctx context.Context) bool {
	if m.Ready == nil {
		return true
	}
	return m.Ready(ctx)
}

// CreateCheckout confirms the booking and leaves it unpaid.
func (Manual) CreateCheckout(context.Context, Checkout) (CheckoutResult, error) {
	return CheckoutResult{Confirmed: true}, nil
}

// Refund has no provider to call; an admin returns the transfer by hand.
func (Manual) Refund(context.Context, RefundRequest) error { return nil }

// ParseWebhook has no webhook.
func (Manual) ParseWebhook(context.Context, http.Header, []byte) (Event, error) {
	return Event{}, ErrNoWebhook
}
