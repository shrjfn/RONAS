package paypalgw

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/ronas/api/internal/billing"
)

// Errors a caller can branch on. None carries provider text.
var (
	// ErrRequest is a failed PayPal call.
	ErrRequest = errors.New("paypal request failed")
	// ErrUnconfigured means no client id and secret are set.
	ErrUnconfigured = errors.New("paypal not configured")
	// ErrBadAmount is a PayPal amount that is not a whole number of cents.
	ErrBadAmount = fmt.Errorf("paypal amount is not whole cents: %w", billing.ErrBadPayload)
)

const (
	sandboxBase = "https://api-m.sandbox.paypal.com"
	liveBase    = "https://api-m.paypal.com"
)

// PlanStore remembers the PayPal product and plan ids made for each price, so a
// restart does not create them again.
type PlanStore interface {
	// Get returns "" when the key is unknown.
	Get(ctx context.Context, key string) (string, error)
	// Put stores a value unless the key already has one, and returns the winner.
	Put(ctx context.Context, key, value string) (string, error)
}

// MemoryPlanStore is a PlanStore for tests and single-process use.
type MemoryPlanStore struct {
	mu sync.Mutex
	m  map[string]string
}

// Get returns the stored value.
func (s *MemoryPlanStore) Get(_ context.Context, key string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.m[key], nil
}

// Put stores the value unless one exists.
func (s *MemoryPlanStore) Put(_ context.Context, key, value string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.m == nil {
		s.m = map[string]string{}
	}
	if v, ok := s.m[key]; ok {
		return v, nil
	}
	s.m[key] = value
	return value, nil
}

// Gateway talks to PayPal with credentials resolved at call time.
type Gateway struct {
	creds   billing.CredentialSource
	baseURL string
	httpc   *http.Client
	plans   PlanStore
	now     func() time.Time

	mu     sync.Mutex
	tokens map[string]token
	prices sync.Map // plan id -> priceInfo
}

type token struct {
	value   string
	expires time.Time
}

// Option configures a Gateway.
type Option func(*Gateway)

// WithBaseURL points the gateway at another API host. Tests use it.
func WithBaseURL(u string) Option { return func(g *Gateway) { g.baseURL = strings.TrimRight(u, "/") } }

// WithHTTPClient replaces the HTTP client.
func WithHTTPClient(c *http.Client) Option { return func(g *Gateway) { g.httpc = c } }

// WithPlanStore sets where plan and product ids are remembered.
func WithPlanStore(p PlanStore) Option { return func(g *Gateway) { g.plans = p } }

// WithClock replaces the clock.
func WithClock(now func() time.Time) Option { return func(g *Gateway) { g.now = now } }

// New builds a PayPal gateway.
func New(creds billing.CredentialSource, opts ...Option) *Gateway {
	g := &Gateway{
		creds: creds, httpc: &http.Client{Timeout: 30 * time.Second}, plans: &MemoryPlanStore{},
		now: func() time.Time { return time.Now().UTC() }, tokens: map[string]token{},
	}
	for _, o := range opts {
		o(g)
	}
	return g
}

var (
	_ billing.Gateway             = (*Gateway)(nil)
	_ billing.SubscriptionGateway = (*Gateway)(nil)
	_ billing.PortalGateway       = (*Gateway)(nil)
	_ billing.Capturer            = (*Gateway)(nil)
)

// ID is paypal.
func (g *Gateway) ID() string { return billing.GatewayPayPal }

// Enabled is true when a client id and secret resolve.
func (g *Gateway) Enabled(ctx context.Context) bool {
	c, err := g.creds.PayPal(ctx)
	return err == nil && c.ClientID != "" && c.ClientSecret != ""
}

func (g *Gateway) base(c billing.PayPalCredentials) string {
	switch {
	case g.baseURL != "":
		return g.baseURL
	case c.Live:
		return liveBase
	}
	return sandboxBase
}

func envName(c billing.PayPalCredentials) string {
	if c.Live {
		return "live"
	}
	return "sandbox"
}

// accessToken returns a cached OAuth token for the current credentials.
func (g *Gateway) accessToken(ctx context.Context, c billing.PayPalCredentials) (string, error) {
	cacheKey := base64.StdEncoding.EncodeToString([]byte(c.ClientID + ":" + c.ClientSecret + "@" + g.base(c)))
	g.mu.Lock()
	t, ok := g.tokens[cacheKey]
	g.mu.Unlock()
	if ok && g.now().Before(t.expires) {
		return t.value, nil
	}
	form := url.Values{"grant_type": {"client_credentials"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.base(c)+"/v1/oauth2/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", ErrRequest
	}
	req.SetBasicAuth(c.ClientID, c.ClientSecret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := g.httpc.Do(req)
	if err != nil {
		return "", ErrRequest
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if resp.StatusCode != http.StatusOK || json.Unmarshal(body, &out) != nil || out.AccessToken == "" {
		return "", ErrRequest
	}
	ttl := time.Duration(out.ExpiresIn)*time.Second - time.Minute
	if ttl < 0 {
		ttl = 0
	}
	g.mu.Lock()
	g.tokens[cacheKey] = token{value: out.AccessToken, expires: g.now().Add(ttl)}
	g.mu.Unlock()
	return out.AccessToken, nil
}

// call sends a JSON request. out may be nil. The status is returned so a caller
// can treat a known 422 as success. requestID makes a retry idempotent at PayPal.
func (g *Gateway) call(ctx context.Context, method, path string, body any, requestID string, out any) (int, error) {
	c, err := g.creds.PayPal(ctx)
	if err != nil {
		return 0, ErrRequest
	}
	if c.ClientID == "" || c.ClientSecret == "" {
		return 0, ErrUnconfigured
	}
	return g.callRaw(ctx, c, method, path, body, requestID, out)
}

func (g *Gateway) callRaw(ctx context.Context, c billing.PayPalCredentials, method, path string, body any, requestID string, out any) (int, error) {
	tok, err := g.accessToken(ctx, c)
	if err != nil {
		return 0, err
	}
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case []byte:
		rd = bytes.NewReader(b)
	default:
		enc, err := json.Marshal(b)
		if err != nil {
			return 0, ErrRequest
		}
		rd = bytes.NewReader(enc)
	}
	req, err := http.NewRequestWithContext(ctx, method, g.base(c)+path, rd)
	if err != nil {
		return 0, ErrRequest
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Accept", "application/json")
	if rd != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if requestID != "" {
		req.Header.Set("PayPal-Request-Id", requestID)
	}
	resp, err := g.httpc.Do(req)
	if err != nil {
		return 0, ErrRequest
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		if out != nil && len(raw) > 0 && json.Unmarshal(raw, out) != nil {
			return resp.StatusCode, ErrRequest
		}
		return resp.StatusCode, nil
	}
	if out != nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, out) // lets a caller read a known error name
	}
	return resp.StatusCode, ErrRequest
}

type link struct {
	Rel  string `json:"rel"`
	Href string `json:"href"`
}

func findLink(links []link, rels ...string) string {
	for _, rel := range rels {
		for _, l := range links {
			if l.Rel == rel {
				return l.Href
			}
		}
	}
	return ""
}
