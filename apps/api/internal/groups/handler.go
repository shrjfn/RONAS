package groups

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/ronas/api/internal/billing"
	"github.com/ronas/api/internal/platform/authz"
	"github.com/ronas/api/internal/platform/httpserver"
)

// Handler is the groups HTTP API.
type Handler struct {
	svc   *Service
	parse authz.AccessParser
}

// NewHandler binds the service and the access-token parser.
func NewHandler(svc *Service, parse authz.AccessParser) *Handler {
	return &Handler{svc: svc, parse: parse}
}

// Mount registers the group routes. Creating and scheduling need a therapist
// with the twoFactor claim; joining and leaving need role client. The list and
// the detail take any signed-in role and the service decides what each sees.
func (h *Handler) Mount(r *gin.Engine) {
	v1 := r.Group("/api/v1")
	v1.Use(httpserver.NoStore)
	client := authz.RequireClient(h.parse)
	therapist := authz.RequireTherapist(h.parse)
	signedIn := authz.RequireParticipant(h.parse)

	v1.GET("/groups", signedIn, h.list)
	v1.GET("/groups/:id", signedIn, h.detail)
	v1.POST("/groups", therapist, h.create)
	v1.POST("/groups/:id/sessions", therapist, h.schedule)
	v1.POST("/groups/:id/join", client, h.join)
	v1.POST("/groups/:id/leave", client, h.leave)
}

func ok(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) }

func fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrUnauthorized):
		httpserver.WriteError(c, http.StatusUnauthorized, "unauthorized")
	case errors.Is(err, ErrInvalid):
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
	case errors.Is(err, ErrNoProfile):
		httpserver.WriteError(c, http.StatusNotFound, "no_profile")
	case errors.Is(err, ErrNotFound):
		httpserver.WriteError(c, http.StatusNotFound, "not_found")
	case errors.Is(err, ErrFull):
		httpserver.WriteError(c, http.StatusConflict, "full")
	case errors.Is(err, billing.ErrGatewayUnavailable):
		httpserver.WriteError(c, http.StatusBadRequest, "gateway_unavailable")
	case errors.Is(err, ErrPaymentFailed):
		httpserver.WriteError(c, http.StatusBadGateway, "payment_failed")
	default:
		httpserver.Internal(c, "groups_failed")
	}
}

func (h *Handler) list(c *gin.Context) {
	p, _ := authz.Current(c)
	res, err := h.svc.List(c.Request.Context(), p.UserID, p.Role)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "open": res.Open, "facilitated": res.Facilitated})
}

func (h *Handler) detail(c *gin.Context) {
	p, _ := authz.Current(c)
	res, err := h.svc.Group(c.Request.Context(), p.UserID, p.Role, c.Param("id"))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"ok": true, "group": res.Group, "sessions": res.Sessions, "isMember": res.IsMember, "isFacilitator": res.IsFacilitator,
	})
}

func (h *Handler) create(c *gin.Context) {
	p, _ := authz.Current(c)
	var body struct {
		Track         string           `json:"track"`
		Title         string           `json:"title"`
		TitleFa       *string          `json:"titleFa"`
		Description   *string          `json:"description"`
		DescriptionFa *string          `json:"descriptionFa"`
		Capacity      *int             `json:"capacity"`
		PriceCents    *int             `json:"priceCents"`
		Curriculum    []CurriculumItem `json:"curriculum"`
	}
	if !httpserver.BindJSON(c, &body) {
		return
	}
	id, err := h.svc.Create(c.Request.Context(), p.UserID, CreateInput{
		Track: body.Track, Title: body.Title, TitleFa: body.TitleFa, Description: body.Description,
		DescriptionFa: body.DescriptionFa, Capacity: body.Capacity, PriceCents: body.PriceCents, Curriculum: body.Curriculum,
	})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "groupId": id.String()})
}

func (h *Handler) schedule(c *gin.Context) {
	p, _ := authz.Current(c)
	var body struct {
		StartsAtMs  *int64 `json:"startsAtMs"`
		DurationMin *int   `json:"durationMin"`
	}
	if !httpserver.BindJSON(c, &body) {
		return
	}
	if err := h.svc.Schedule(c.Request.Context(), p.UserID, c.Param("id"), ScheduleInput{StartsAtMs: body.StartsAtMs, DurationMin: body.DurationMin}); err != nil {
		fail(c, err)
		return
	}
	ok(c)
}

// join takes an optional body. An empty body is a join with the default gateway.
func (h *Handler) join(c *gin.Context) {
	p, _ := authz.Current(c)
	var body struct {
		Gateway *string `json:"gateway"`
		Locale  *string `json:"locale"`
	}
	if c.Request.ContentLength != 0 && !httpserver.BindJSON(c, &body) {
		return
	}
	res, err := h.svc.Join(c.Request.Context(), p.UserID, c.Param("id"), JoinRequest{Gateway: body.Gateway, Locale: locale(c, body.Locale)})
	if err != nil {
		fail(c, err)
		return
	}
	if res.CheckoutURL != "" {
		c.JSON(http.StatusOK, gin.H{"ok": true, "checkoutUrl": res.CheckoutURL, "gateway": res.Gateway})
		return
	}
	ok(c)
}

// locale is fa or en. The X-Locale header wins, then the JSON field; anything else is fa.
func locale(c *gin.Context, field *string) string {
	if h := c.GetHeader("X-Locale"); h == "en" || h == "fa" {
		return h
	}
	if field != nil && *field == "en" {
		return "en"
	}
	return "fa"
}

func (h *Handler) leave(c *gin.Context) {
	p, _ := authz.Current(c)
	if err := h.svc.Leave(c.Request.Context(), p.UserID, c.Param("id")); err != nil {
		fail(c, err)
		return
	}
	ok(c)
}
