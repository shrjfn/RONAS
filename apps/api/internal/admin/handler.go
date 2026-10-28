package admin

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/ronas/api/internal/platform/authz"
	"github.com/ronas/api/internal/platform/httpserver"
)

// Handler is the admin vetting HTTP API. Every route needs role admin.
type Handler struct {
	svc   *Service
	parse authz.AccessParser
}

// NewHandler binds the service and the access-token parser.
func NewHandler(svc *Service, parse authz.AccessParser) *Handler {
	return &Handler{svc: svc, parse: parse}
}

// Mount registers the vetting routes. There is no bypass flag or header.
func (h *Handler) Mount(r *gin.Engine) {
	g := r.Group("/api/v1/admin/therapists")
	g.Use(httpserver.NoStore, authz.RequireAdmin(h.parse))
	g.GET("", h.list)
	g.POST("/:id/vetting", h.setStep)

	// The cockpit's opening numbers. Counts only; read-only.
	o := r.Group("/api/v1/admin/overview")
	o.Use(httpserver.NoStore, authz.RequireAdmin(h.parse))
	o.GET("", h.overview)
}

func (h *Handler) overview(c *gin.Context) {
	out, err := h.svc.Overview(c.Request.Context())
	if err != nil {
		httpserver.Internal(c, "admin_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"ok": true, "accounts": out.Accounts, "therapists": out.Therapist,
		"bookings": out.Bookings, "care": out.Care, "billing": out.Billing,
	})
}

func (h *Handler) list(c *gin.Context) {
	items, err := h.svc.Queue(c.Request.Context())
	if err != nil {
		httpserver.Internal(c, "admin_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "therapists": items})
}

func (h *Handler) setStep(c *gin.Context) {
	var req struct {
		Step    string `json:"step"`
		Outcome string `json:"outcome"`
	}
	if !httpserver.BindJSON(c, &req) {
		return
	}
	err := h.svc.SetStep(c.Request.Context(), c.Param("id"), req.Step, req.Outcome)
	switch {
	case err == nil:
		c.JSON(http.StatusOK, gin.H{"ok": true})
	case errors.Is(err, ErrInvalid):
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
	case errors.Is(err, ErrStepLocked):
		httpserver.WriteError(c, http.StatusConflict, "step_locked")
	default:
		httpserver.Internal(c, "admin_failed")
	}
}
