package safety

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/ronas/api/internal/platform/authz"
	"github.com/ronas/api/internal/platform/httpserver"
)

// Handler is the admin safety queue.
type Handler struct {
	svc   *Service
	parse authz.AccessParser
	perms authz.PermissionChecker
}

// NewHandler binds the service, the token parser, and the permission checker.
func NewHandler(svc *Service, parse authz.AccessParser, perms authz.PermissionChecker) *Handler {
	return &Handler{svc: svc, parse: parse, perms: perms}
}

// Mount registers the queue. Reading needs safety:read; claiming and closing
// need safety:manage. Both need a two-factor staff token.
func (h *Handler) Mount(r *gin.Engine) {
	v1 := r.Group("/api/v1/admin/safety")
	v1.Use(httpserver.NoStore)
	read := authz.RequirePermission(h.parse, h.perms, "safety:read")
	manage := authz.RequirePermission(h.parse, h.perms, "safety:manage")
	v1.GET("", read, h.list)
	v1.POST("/:id/claim", manage, h.claim)
	v1.POST("/:id/close", manage, h.close)
}

func (h *Handler) list(c *gin.Context) {
	status := c.DefaultQuery("status", "open")
	items, err := h.svc.List(c.Request.Context(), status)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "followUps": items, "outcomes": Outcomes})
}

func (h *Handler) claim(c *gin.Context) {
	id, ok := h.id(c)
	if !ok {
		return
	}
	p, _ := authz.Current(c)
	if err := h.svc.Claim(c.Request.Context(), id, p.UserID); err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) close(c *gin.Context) {
	id, ok := h.id(c)
	if !ok {
		return
	}
	var body struct {
		Outcome string `json:"outcome"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<12)
	if err := c.ShouldBindJSON(&body); err != nil {
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
		return
	}
	p, _ := authz.Current(c)
	if err := h.svc.Close(c.Request.Context(), id, p.UserID, body.Outcome); err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) id(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpserver.WriteError(c, http.StatusNotFound, "not_found")
		return uuid.Nil, false
	}
	return id, true
}

func (h *Handler) fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrInvalid):
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
	case errors.Is(err, ErrNotFound):
		httpserver.WriteError(c, http.StatusNotFound, "not_found")
	case errors.Is(err, ErrClosed):
		httpserver.WriteError(c, http.StatusConflict, "closed")
	default:
		httpserver.Internal(c, "safety_failed")
	}
}
