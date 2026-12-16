package payments

import (
	"encoding/json"
	"errors"
	"github.com/ronas/api/internal/bookings"
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/ronas/api/internal/billing"
	"github.com/ronas/api/internal/platform/authz"
	"github.com/ronas/api/internal/platform/httpserver"
	"github.com/ronas/api/internal/platform/ratelimit"
)

const maxWebhookBytes = 1 << 20

// Handler is the payments HTTP API: client billing, gift codes, admin settings,
// and the two provider webhooks. Gift and settings routes log route and status
// only; no body, header, or code is ever written to a log.
type Handler struct {
	svc      *Service
	settings *billing.AdminSettings
	registry *billing.Registry
	parse    authz.AccessParser
	perms    authz.PermissionChecker
	// previews throttles gift-code guesses per client account (audit J-08).
	previews *ratelimit.Limiter
}

// GiftPreviewsPerHour is how many gift codes one client may try in an hour.
const GiftPreviewsPerHour = 20

// NewHandler binds the service, the admin settings, the registry, the parser,
// and the permission checker. A nil checker refuses every admin route.
func NewHandler(svc *Service, settings *billing.AdminSettings, registry *billing.Registry, parse authz.AccessParser, perms authz.PermissionChecker) *Handler {
	return &Handler{
		svc: svc, settings: settings, registry: registry, parse: parse, perms: perms,
		previews: ratelimit.New(GiftPreviewsPerHour, time.Hour, nil),
	}
}

// Mount registers the routes.
func (h *Handler) Mount(r *gin.Engine) {
	v1 := r.Group("/api/v1")
	v1.Use(httpserver.NoStore)
	client := authz.RequireClient(h.parse)
	therapist := authz.RequireTherapist(h.parse)
	// Gateway secrets, pricing, and gift codes move money: reads need
	// billing:read and every change needs billing:manage.
	billingRead := authz.RequirePermission(h.parse, h.perms, "billing:read")
	billingManage := authz.RequirePermission(h.parse, h.perms, "billing:manage")

	v1.GET("/billing", client, h.state)
	v1.GET("/billing/gateways", client, h.gateways)
	v1.GET("/billing/manual-payment", client, h.planQuote)
	v1.POST("/billing/subscription-checkout", client, h.subscriptionCheckout)
	v1.POST("/billing/monthly-plan", client, h.monthlyPlan)
	v1.PUT("/billing/auto-renew", client, h.autoRenew)
	v1.POST("/billing/portal", client, h.portal)
	v1.POST("/billing/payout-onboarding", therapist, h.payoutOnboarding)
	v1.POST("/gift-codes/preview", client, h.giftPreview)
	v1.GET("/bookings/:id/manual-payment", client, h.bookingQuote)

	v1.GET("/pricing", h.getPricing)

	v1.GET("/admin/settings", billingRead, h.getSettings)
	v1.PUT("/admin/settings", billingManage, h.putSettings)
	v1.GET("/admin/gift-codes", billingRead, h.listGifts)
	v1.POST("/admin/gift-codes", billingManage, h.issueGift)
	v1.POST("/admin/gift-codes/:id/void", billingManage, h.voidGift)
	v1.GET("/admin/pricing", billingRead, h.getAdminPricing)
	v1.PUT("/admin/pricing/plans/:id", billingManage, h.updatePricingPlan)
	v1.POST("/admin/pricing/plans/:id/sync", billingManage, h.syncPricingPlan)
	v1.POST("/admin/pricing/sync", billingManage, h.syncAllPricingPlans)
	v1.PUT("/admin/pricing/tiers", billingManage, h.updatePricingTiers)

	r.POST("/api/stripe/webhook", h.stripeWebhook)
	r.POST("/api/paypal/webhook", h.paypalWebhook)
}

func fail(c *gin.Context, err error) {
	var preview *PreviewError
	switch {
	case errors.As(err, &preview):
		status := http.StatusBadRequest
		if preview.Reason == "not_found" {
			status = http.StatusNotFound
		}
		httpserver.WriteError(c, status, preview.Reason)
	case errors.Is(err, ErrUnauthorized):
		httpserver.WriteError(c, http.StatusUnauthorized, "unauthorized")
	case errors.Is(err, ErrInvalid):
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
	case errors.Is(err, ErrNoProfile):
		httpserver.WriteError(c, http.StatusNotFound, "no_profile")
	case errors.Is(err, ErrNoTherapist):
		httpserver.WriteError(c, http.StatusNotFound, "no_therapist")
	case errors.Is(err, ErrNoCustomer):
		httpserver.WriteError(c, http.StatusNotFound, "no_customer")
	case errors.Is(err, ErrNotFound):
		httpserver.WriteError(c, http.StatusNotFound, "not_found")
	case errors.Is(err, ErrSlotTaken):
		httpserver.WriteError(c, http.StatusConflict, "slot_taken")
	case errors.Is(err, ErrNoCredits):
		httpserver.WriteError(c, http.StatusConflict, "no_credits")
	case errors.Is(err, bookings.ErrUnpaidLimit):
		httpserver.WriteError(c, http.StatusConflict, "unpaid_limit")
	case errors.Is(err, bookings.ErrTransferTooSoon):
		httpserver.WriteError(c, http.StatusConflict, "transfer_too_soon")
	case errors.Is(err, ErrAlreadySubscribed):
		httpserver.WriteError(c, http.StatusConflict, "already_subscribed")
	case errors.Is(err, ErrAlreadyCovered):
		httpserver.WriteError(c, http.StatusConflict, "already_covered")
	case errors.Is(err, ErrNotConfigured), errors.Is(err, billing.ErrNotConfigured):
		httpserver.WriteError(c, http.StatusServiceUnavailable, "not_configured")
	case errors.Is(err, billing.ErrGatewayUnavailable):
		httpserver.WriteError(c, http.StatusBadRequest, "gateway_unavailable")
	case errors.Is(err, ErrPaymentFailed):
		httpserver.WriteError(c, http.StatusBadGateway, "payment_failed")
	default:
		httpserver.Internal(c, "payments_failed")
	}
}

func (h *Handler) state(c *gin.Context) {
	p, _ := authz.Current(c)
	st, err := h.svc.State(c.Request.Context(), p.UserID)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"ok": true, "subscription": st.Subscription, "credits": st.Credits, "packages": st.Packages,
		"autoRenew": st.AutoRenew, "model": st.Model, "gateways": st.Gateways,
	})
}

func (h *Handler) gateways(c *gin.Context) {
	l, err := h.svc.Gateways(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	out := gin.H{"ok": true, "enabled": l.Enabled, "default": l.Default}
	if l.Manual != nil {
		out["manual"] = l.Manual
	}
	c.JSON(http.StatusOK, out)
}

func quoteBody(q ManualQuote) gin.H {
	body := gin.H{
		"ok": true, "kind": q.Kind, "reference": q.Reference, "amountCents": q.AmountCents, "currency": q.Currency,
		"itemKey": q.ItemKey, "email": q.Email, "details": q.Details, "mailto": q.Mailto,
	}
	if q.PayBy != nil {
		body["payBy"] = *q.PayBy
	}
	return body
}

func (h *Handler) planQuote(c *gin.Context) {
	p, _ := authz.Current(c)
	q, err := h.svc.PlanManualQuote(c.Request.Context(), p.UserID, c.Query("plan"))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, quoteBody(q))
}

func (h *Handler) bookingQuote(c *gin.Context) {
	p, _ := authz.Current(c)
	q, err := h.svc.BookingManualQuote(c.Request.Context(), p.UserID, c.Param("id"))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, quoteBody(q))
}

type checkoutBody struct {
	Gateway string `json:"gateway"`
	Locale  string `json:"locale"`
}

// bindOptional reads an optional JSON body. An empty body is fine.
func bindOptional(c *gin.Context, dst any) bool {
	if c.Request.ContentLength == 0 {
		return true
	}
	return httpserver.BindJSON(c, dst)
}

func headerLocale(c *gin.Context, field string) string {
	if h := c.GetHeader("X-Locale"); h == "en" || h == "fa" {
		return h
	}
	return locale(field)
}

func (h *Handler) subscriptionCheckout(c *gin.Context) {
	p, _ := authz.Current(c)
	var body checkoutBody
	if !bindOptional(c, &body) {
		return
	}
	res, err := h.svc.StartSubscription(c.Request.Context(), p.UserID, body.Gateway, headerLocale(c, body.Locale))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "checkoutUrl": res.URL, "gateway": res.Gateway})
}

func (h *Handler) monthlyPlan(c *gin.Context) {
	p, _ := authz.Current(c)
	var body struct {
		StartsAtMs int64   `json:"startsAtMs"`
		Format     *string `json:"format"`
		Gateway    string  `json:"gateway"`
		Locale     string  `json:"locale"`
	}
	if !httpserver.BindJSON(c, &body) {
		return
	}
	res, err := h.svc.StartMonthlyPlan(c.Request.Context(), p.UserID, MonthlyPlanRequest{
		StartsAtMs: body.StartsAtMs, Format: body.Format, Gateway: body.Gateway, Locale: headerLocale(c, body.Locale),
	})
	if err != nil {
		fail(c, err)
		return
	}
	if res.Checkout != nil {
		c.JSON(http.StatusOK, gin.H{"ok": true, "checkoutUrl": res.Checkout.URL, "gateway": res.Checkout.Gateway})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "reserved": res.Reserved, "skipped": res.Skipped})
}

func (h *Handler) autoRenew(c *gin.Context) {
	p, _ := authz.Current(c)
	var body struct {
		Enabled *bool `json:"enabled"`
	}
	if !httpserver.BindJSON(c, &body) {
		return
	}
	if body.Enabled == nil {
		fail(c, ErrInvalid)
		return
	}
	activated, err := h.svc.SetAutoRenew(c.Request.Context(), p.UserID, *body.Enabled)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "enabled": *body.Enabled, "activated": activated})
}

func (h *Handler) portal(c *gin.Context) {
	p, _ := authz.Current(c)
	var body struct {
		Locale string `json:"locale"`
	}
	if !bindOptional(c, &body) {
		return
	}
	res, err := h.svc.Portal(c.Request.Context(), p.UserID, headerLocale(c, body.Locale))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "url": res.URL, "gateway": res.Gateway})
}

func (h *Handler) payoutOnboarding(c *gin.Context) {
	p, _ := authz.Current(c)
	var body struct {
		Locale string `json:"locale"`
	}
	if !bindOptional(c, &body) {
		return
	}
	res, err := h.svc.StartPayoutOnboarding(c.Request.Context(), p.UserID, headerLocale(c, body.Locale))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "url": res.URL, "gateway": res.Gateway})
}

func (h *Handler) giftPreview(c *gin.Context) {
	p, _ := authz.Current(c)
	var body struct {
		Code string `json:"code"`
	}
	// previewGiftCode reads a body that fails the schema as not_found.
	if json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 1<<12)).Decode(&body) != nil {
		fail(c, &PreviewError{Reason: "not_found"})
		return
	}
	if !h.previews.Allow(p.UserID.String()) {
		httpserver.WriteError(c, http.StatusTooManyRequests, "too_many")
		return
	}
	pv, err := h.svc.PreviewGift(c.Request.Context(), p.UserID, body.Code)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "preview": pv})
}

func (h *Handler) getSettings(c *gin.Context) {
	view, err := h.settings.Get(c.Request.Context())
	if err != nil {
		httpserver.Internal(c, "settings_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"ok": true, "settings": view.Settings, "secretSet": view.SecretSet,
		"secretSource": view.SecretSource, "owed": view.Owed, "testMode": view.TestMode,
	})
}

func (h *Handler) putSettings(c *gin.Context) {
	p, _ := authz.Current(c)
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<16)
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
		return
	}
	switch err := h.settings.Put(c.Request.Context(), p.UserID, body); {
	case err == nil:
		c.JSON(http.StatusOK, gin.H{"ok": true})
	case errors.Is(err, billing.ErrSettingsInvalid):
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
	default:
		httpserver.Internal(c, "settings_failed")
	}
}

func (h *Handler) listGifts(c *gin.Context) {
	codes, currencies, err := h.svc.ListGifts(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "codes": codes, "currencies": currencies})
}

func (h *Handler) issueGift(c *gin.Context) {
	p, _ := authz.Current(c)
	var body struct {
		AmountCents    int64  `json:"amountCents"`
		Currency       string `json:"currency"`
		RecipientEmail string `json:"recipientEmail"`
		Note           string `json:"note"`
		ExpiresOn      string `json:"expiresOn"`
	}
	if !httpserver.BindJSON(c, &body) {
		return
	}
	code, err := h.svc.IssueGift(c.Request.Context(), p.UserID, IssueGiftInput{
		AmountCents: body.AmountCents, Currency: body.Currency, RecipientEmail: body.RecipientEmail,
		Note: body.Note, ExpiresOn: body.ExpiresOn,
	})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "code": code})
}

func (h *Handler) voidGift(c *gin.Context) {
	if err := h.svc.VoidGift(c.Request.Context(), c.Param("id")); err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) stripeWebhook(c *gin.Context) { h.webhook(c, billing.GatewayStripe) }
func (h *Handler) paypalWebhook(c *gin.Context) { h.webhook(c, billing.GatewayPayPal) }

// webhook verifies the provider signature on the raw body, then applies the
// event. The body is read once, as bytes, and never parsed before verification.
// Nothing about the request is logged but the route and status. Responses are
// not the { ok } envelope.
func (h *Handler) webhook(c *gin.Context, provider string) {
	c.Header("Cache-Control", "no-store")
	gw, ok := h.registry.Get(provider)
	if !ok {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "not configured"})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxWebhookBytes)
	raw, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid"})
		return
	}
	ev, err := gw.ParseWebhook(c.Request.Context(), c.Request.Header, raw)
	switch {
	case err == nil:
	case errors.Is(err, billing.ErrNotConfigured):
		c.Set(httpserver.ErrorCodeKey, "not_configured")
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "not configured"})
		return
	case errors.Is(err, billing.ErrMissingSignature):
		c.Set(httpserver.ErrorCodeKey, "missing_signature")
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing signature"})
		return
	case errors.Is(err, billing.ErrInvalidSignature):
		c.Set(httpserver.ErrorCodeKey, "invalid_signature")
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid signature"})
		return
	case errors.Is(err, billing.ErrBadPayload):
		c.Set(httpserver.ErrorCodeKey, "bad_payload")
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid"})
		return
	default:
		// The provider could not be reached to verify or enrich the event. A 5xx
		// makes it retry.
		c.Set(httpserver.ErrorCodeKey, "webhook_parse")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "webhook failed"})
		return
	}
	if err := h.svc.HandleEvent(c.Request.Context(), ev); err != nil {
		c.Set(httpserver.ErrorCodeKey, "webhook_failed")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "webhook failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"received": true})
}

func (h *Handler) getPricing(c *gin.Context) {
	res, err := h.svc.GetPricing(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"ok":                true,
		"plans":             res.Plans,
		"packages":          res.Packages,
		"sessionPriceCents": res.SessionPriceCents,
		"currency":          res.Currency,
		"tierDiscounts":     res.TierDiscounts,
		"tierMaxPrices":     res.TierMaxPrices,
	})
}

func (h *Handler) getAdminPricing(c *gin.Context) {
	res, err := h.svc.GetAdminPricing(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"ok":                true,
		"plans":             res.Plans,
		"packages":          res.Packages,
		"rates":             res.Rates,
		"sessionPriceCents": res.SessionPriceCents,
		"currency":          res.Currency,
		"platformFeeBps":    res.PlatformFeeBps,
		"tierDiscounts":     res.TierDiscounts,
		"tierMaxPrices":     res.TierMaxPrices,
		"stripeConfigured":  res.StripeConfigured,
	})
}

func (h *Handler) updatePricingPlan(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		fail(c, ErrInvalid)
		return
	}
	var patch UpdatePlanPatch
	if err := c.ShouldBindJSON(&patch); err != nil {
		fail(c, ErrInvalid)
		return
	}
	plan, err := h.svc.UpdatePricingPlan(c.Request.Context(), id, patch)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "plan": plan})
}

func (h *Handler) syncPricingPlan(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		fail(c, ErrInvalid)
		return
	}
	plan, err := h.svc.SyncPricingPlan(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "plan": plan})
}

func (h *Handler) syncAllPricingPlans(c *gin.Context) {
	plans, err := h.svc.SyncAllPricingPlans(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "plans": plans})
}

func (h *Handler) updatePricingTiers(c *gin.Context) {
	var patch TierConfigPatch
	if err := c.ShouldBindJSON(&patch); err != nil {
		fail(c, ErrInvalid)
		return
	}
	if err := h.svc.UpdateTierConfig(c.Request.Context(), patch); err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
