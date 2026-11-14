package integration

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

// call is one request a fake provider received.
type call struct {
	method string
	path   string
	form   url.Values
	body   string
	header http.Header
}

// recorder keeps every request in order.
type recorder struct {
	mu    sync.Mutex
	calls []call
}

func (r *recorder) add(c call) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, c)
}

// count is how many requests matched the method and path prefix.
func (r *recorder) count(method, pathPrefix string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, c := range r.calls {
		if (method == "" || c.method == method) && strings.HasPrefix(c.path, pathPrefix) {
			n++
		}
	}
	return n
}

func (r *recorder) last(method, pathPrefix string) (call, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := len(r.calls) - 1; i >= 0; i-- {
		c := r.calls[i]
		if (method == "" || c.method == method) && strings.HasPrefix(c.path, pathPrefix) {
			return c, true
		}
	}
	return call{}, false
}

func (r *recorder) reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = nil
}

func capture(r *http.Request) call {
	raw, _ := io.ReadAll(r.Body)
	c := call{method: r.Method, path: r.URL.Path, body: string(raw), header: r.Header.Clone()}
	if strings.Contains(r.Header.Get("Content-Type"), "x-www-form-urlencoded") {
		c.form, _ = url.ParseQuery(string(raw))
	}
	return c
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// fakeStripe answers the few Stripe endpoints the gateway uses. It never
// leaves the machine.
type fakeStripe struct {
	*recorder
	srv *httptest.Server

	mu          sync.Mutex
	destination bool // payment intents report a destination charge
	failRefunds bool // refunds are refused
	subMeta     map[string]string
	subPrice    int64
	seq         int
}

func newFakeStripe(t *testing.T) *fakeStripe {
	f := &fakeStripe{recorder: &recorder{}, subMeta: map[string]string{}, subPrice: 12900}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeStripe) next(prefix string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seq++
	return fmt.Sprintf("%s_%d", prefix, f.seq)
}

func (f *fakeStripe) serve(w http.ResponseWriter, r *http.Request) {
	f.add(capture(r))
	p := r.URL.Path
	switch {
	case r.Method == http.MethodPost && p == "/v1/checkout/sessions":
		id := f.next("cs_test")
		writeJSON(w, 200, map[string]any{"id": id, "object": "checkout.session", "url": "https://checkout.stripe.test/c/" + id})
	case r.Method == http.MethodPost && p == "/v1/customers":
		writeJSON(w, 200, map[string]any{"id": f.next("cus_test"), "object": "customer"})
	case r.Method == http.MethodPost && p == "/v1/products":
		id := f.next("prod_test")
		writeJSON(w, 200, map[string]any{"id": id, "object": "product", "active": true})
	case (r.Method == http.MethodGet || r.Method == http.MethodPost) && strings.HasPrefix(p, "/v1/products/"):
		id := strings.TrimPrefix(p, "/v1/products/")
		writeJSON(w, 200, map[string]any{"id": id, "object": "product", "active": true})
	case r.Method == http.MethodPost && p == "/v1/prices":
		id := f.next("price_test")
		writeJSON(w, 200, map[string]any{"id": id, "object": "price", "active": true, "unit_amount": 12900, "currency": "usd"})
	case (r.Method == http.MethodGet || r.Method == http.MethodPost) && strings.HasPrefix(p, "/v1/prices/"):
		id := strings.TrimPrefix(p, "/v1/prices/")
		writeJSON(w, 200, map[string]any{"id": id, "object": "price", "active": true, "unit_amount": 12900, "currency": "usd"})
	case r.Method == http.MethodPost && p == "/v1/billing_portal/sessions":
		writeJSON(w, 200, map[string]any{"id": "bps_1", "object": "billing_portal.session", "url": "https://billing.stripe.test/p/1"})
	case r.Method == http.MethodPost && p == "/v1/accounts":
		writeJSON(w, 200, map[string]any{"id": f.next("acct_test"), "object": "account"})
	case r.Method == http.MethodPost && p == "/v1/account_links":
		writeJSON(w, 200, map[string]any{"object": "account_link", "url": "https://connect.stripe.test/setup"})
	case r.Method == http.MethodPost && p == "/v1/transfers":
		writeJSON(w, 200, map[string]any{"id": f.next("tr_test"), "object": "transfer"})
	case r.Method == http.MethodPost && strings.HasSuffix(p, "/reversals"):
		writeJSON(w, 200, map[string]any{"id": f.next("trr_test"), "object": "transfer_reversal"})
	case r.Method == http.MethodPost && p == "/v1/refunds":
		f.mu.Lock()
		fail := f.failRefunds
		f.mu.Unlock()
		if fail {
			writeJSON(w, 402, map[string]any{"error": map[string]any{"type": "invalid_request_error", "message": "no"}})
			return
		}
		writeJSON(w, 200, map[string]any{"id": f.next("re_test"), "object": "refund"})
	case r.Method == http.MethodGet && strings.HasPrefix(p, "/v1/payment_intents/"):
		f.mu.Lock()
		dest := f.destination
		f.mu.Unlock()
		pi := map[string]any{"id": strings.TrimPrefix(p, "/v1/payment_intents/"), "object": "payment_intent"}
		if dest {
			pi["transfer_data"] = map[string]any{"destination": "acct_test_dest"}
		}
		writeJSON(w, 200, pi)
	case r.Method == http.MethodGet && strings.HasPrefix(p, "/v1/subscriptions/"):
		f.mu.Lock()
		meta, price := f.subMeta, f.subPrice
		f.mu.Unlock()
		writeJSON(w, 200, map[string]any{
			"id": strings.TrimPrefix(p, "/v1/subscriptions/"), "object": "subscription", "status": "active",
			"customer": "cus_test_1", "metadata": meta,
			"items": map[string]any{"object": "list", "data": []any{map[string]any{
				"id": "si_1", "object": "subscription_item", "current_period_start": 1_700_000_000, "current_period_end": 1_702_592_000,
				"price": map[string]any{"id": "price_1", "object": "price", "unit_amount": price, "currency": "usd"},
			}}},
		})
	default:
		writeJSON(w, 404, map[string]any{"error": map[string]any{"type": "invalid_request_error", "message": "unknown " + p}})
	}
}

// fakePayPal answers the PayPal endpoints the gateway uses.
type fakePayPal struct {
	*recorder
	srv *httptest.Server

	mu        sync.Mutex
	verifyOK  bool
	seq       int
	planCents map[string]int64 // plan id -> price
	failOrder bool
}

func newFakePayPal(t *testing.T) *fakePayPal {
	f := &fakePayPal{recorder: &recorder{}, verifyOK: true, planCents: map[string]int64{}}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakePayPal) next(prefix string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seq++
	return fmt.Sprintf("%s-%d", prefix, f.seq)
}

func (f *fakePayPal) setVerify(ok bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.verifyOK = ok
}

func (f *fakePayPal) serve(w http.ResponseWriter, r *http.Request) {
	f.add(capture(r))
	p := r.URL.Path
	switch {
	case p == "/v1/oauth2/token":
		writeJSON(w, 200, map[string]any{"access_token": "pp_access_token_value", "expires_in": 32400, "token_type": "Bearer"})
	case r.Method == http.MethodPost && p == "/v2/checkout/orders":
		f.mu.Lock()
		fail := f.failOrder
		f.mu.Unlock()
		if fail {
			writeJSON(w, 400, map[string]any{"name": "INVALID_REQUEST"})
			return
		}
		id := f.next("ORDER")
		writeJSON(w, 201, map[string]any{"id": id, "status": "PAYER_ACTION_REQUIRED", "links": []any{
			map[string]any{"rel": "self", "href": "https://api.paypal.test/v2/checkout/orders/" + id},
			map[string]any{"rel": "payer-action", "href": "https://www.paypal.test/checkoutnow?token=" + id},
		}})
	case r.Method == http.MethodPost && strings.HasSuffix(p, "/capture"):
		writeJSON(w, 201, map[string]any{"status": "COMPLETED"})
	case r.Method == http.MethodPost && p == "/v1/notifications/verify-webhook-signature":
		f.mu.Lock()
		ok := f.verifyOK
		f.mu.Unlock()
		status := "FAILURE"
		if ok {
			status = "SUCCESS"
		}
		writeJSON(w, 200, map[string]any{"verification_status": status})
	case r.Method == http.MethodPost && p == "/v1/catalogs/products":
		writeJSON(w, 201, map[string]any{"id": f.next("PROD")})
	case r.Method == http.MethodPost && p == "/v1/billing/plans":
		var in struct {
			Cycles []struct {
				Scheme struct {
					Fixed struct {
						Value string `json:"value"`
					} `json:"fixed_price"`
				} `json:"pricing_scheme"`
			} `json:"billing_cycles"`
		}
		raw := f.lastBody(p)
		_ = json.Unmarshal([]byte(raw), &in)
		id := f.next("P")
		cents := int64(0)
		if len(in.Cycles) > 0 {
			var whole, frac int64
			_, _ = fmt.Sscanf(in.Cycles[0].Scheme.Fixed.Value, "%d.%d", &whole, &frac)
			cents = whole*100 + frac
		}
		f.mu.Lock()
		f.planCents[id] = cents
		f.mu.Unlock()
		writeJSON(w, 201, map[string]any{"id": id, "status": "ACTIVE"})
	case r.Method == http.MethodGet && strings.HasPrefix(p, "/v1/billing/plans/"):
		id := strings.TrimPrefix(p, "/v1/billing/plans/")
		f.mu.Lock()
		cents, ok := f.planCents[id]
		f.mu.Unlock()
		if !ok {
			writeJSON(w, 404, map[string]any{"name": "RESOURCE_NOT_FOUND"})
			return
		}
		writeJSON(w, 200, map[string]any{"id": id, "billing_cycles": []any{map[string]any{
			"tenure_type": "REGULAR",
			"pricing_scheme": map[string]any{"fixed_price": map[string]any{
				"currency_code": "USD", "value": fmt.Sprintf("%d.%02d", cents/100, cents%100),
			}},
		}}})
	case r.Method == http.MethodPost && p == "/v1/billing/subscriptions":
		id := f.next("I-SUB")
		writeJSON(w, 201, map[string]any{"id": id, "status": "APPROVAL_PENDING", "links": []any{
			map[string]any{"rel": "approve", "href": "https://www.paypal.test/webapps/billing/subscriptions?ba_token=" + id},
		}})
	case r.Method == http.MethodPost && strings.HasSuffix(p, "/refund"):
		writeJSON(w, 201, map[string]any{"id": f.next("REFUND"), "status": "COMPLETED"})
	default:
		writeJSON(w, 404, map[string]any{"name": "RESOURCE_NOT_FOUND", "path": p})
	}
}

// lastBody is the body of the newest request to a path. serve has already recorded it.
func (f *fakePayPal) lastBody(path string) string {
	c, _ := f.last(http.MethodPost, path)
	return c.body
}
