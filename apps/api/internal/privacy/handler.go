package privacy

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ronas/api/internal/platform/authz"
	"github.com/ronas/api/internal/platform/httpserver"
	"github.com/ronas/api/internal/platform/ratelimit"
)

// ExportsPerHour bounds how often one account may build its export.
const ExportsPerHour = 5

// Handler serves GET /api/v1/me/export and POST /api/v1/me/delete.
type Handler struct {
	svc     *Service
	parse   authz.AccessParser
	secure  bool
	exports *ratelimit.Limiter
	deletes *ratelimit.Limiter
}

// NewHandler binds the service. secureCookies matches the auth cookies, so a
// deletion can clear them.
func NewHandler(svc *Service, parse authz.AccessParser, secureCookies bool) *Handler {
	return &Handler{
		svc: svc, parse: parse, secure: secureCookies,
		exports: ratelimit.New(ExportsPerHour, time.Hour, nil),
		deletes: ratelimit.New(10, 15*time.Minute, nil),
	}
}

// Mount registers the routes. Export is open to any signed-in account except
// the protected super admin; deletion is for clients.
func (h *Handler) Mount(r *gin.Engine) {
	me := r.Group("/api/v1/me")
	me.Use(httpserver.NoStore)
	me.GET("/export", authz.RequireAccess(h.parse), authz.RequireUnprotected(h.parse), h.export)
	me.POST("/delete", authz.RequireClient(h.parse), h.erase)
}

func (h *Handler) export(c *gin.Context) {
	p, _ := authz.Current(c)
	if !h.exports.Allow(p.UserID.String()) {
		httpserver.WriteError(c, http.StatusTooManyRequests, "too_many")
		return
	}
	data, err := h.svc.Export(c.Request.Context(), p.UserID)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.Header("Content-Disposition", `attachment; filename="ronas-data-export.json"`)
	c.JSON(http.StatusOK, gin.H{"ok": true, "export": data})
}

func (h *Handler) erase(c *gin.Context) {
	p, _ := authz.Current(c)
	var body struct {
		Password string `json:"password"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<12)
	if err := c.ShouldBindJSON(&body); err != nil || body.Password == "" {
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
		return
	}
	if !h.deletes.Allow(p.UserID.String()) {
		httpserver.WriteError(c, http.StatusTooManyRequests, "too_many")
		return
	}
	if err := h.svc.Erase(c.Request.Context(), p.UserID, body.Password); err != nil {
		h.fail(c, err)
		return
	}
	for _, name := range []string{authz.AccessCookie, authz.RefreshCookie} {
		http.SetCookie(c.Writer, &http.Cookie{
			Name: name, Value: "", Path: "/", MaxAge: -1, Expires: time.Unix(0, 0).UTC(),
			HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: h.secure,
		})
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httpserver.WriteError(c, http.StatusNotFound, "not_found")
	case errors.Is(err, ErrNotSupported):
		httpserver.WriteError(c, http.StatusForbidden, "not_supported")
	case errors.Is(err, ErrUpcoming):
		httpserver.WriteError(c, http.StatusConflict, "has_upcoming_sessions")
	case errors.Is(err, ErrWrongPassword):
		httpserver.WriteError(c, http.StatusBadRequest, "wrong_password")
	default:
		httpserver.Internal(c, "privacy_failed")
	}
}
