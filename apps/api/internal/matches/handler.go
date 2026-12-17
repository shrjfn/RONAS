package matches

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/ronas/api/internal/platform/authz"
	"github.com/ronas/api/internal/platform/httpserver"
)

// Handler is the matching HTTP API.
type Handler struct {
	svc   *Service
	parse authz.AccessParser
}

// NewHandler binds the service and the access-token parser.
func NewHandler(svc *Service, parse authz.AccessParser) *Handler {
	return &Handler{svc: svc, parse: parse}
}

// Mount registers the client matching routes.
func (h *Handler) Mount(r *gin.Engine) {
	g := r.Group("/api/v1/matches")
	g.Use(httpserver.NoStore, authz.RequireClient(h.parse))
	g.GET("", h.list)
	g.POST("/selection", h.selectTherapist)
	g.DELETE("/selection", h.clear)
}

func (h *Handler) list(c *gin.Context) {
	p, _ := authz.Current(c)
	res, err := h.svc.Find(c.Request.Context(), p.UserID)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"ok":                  true,
		"matches":             res.Matches,
		"others":              res.Others,
		"selectedTherapistId": res.SelectedTherapistID,
		"introMode":           res.IntroMode,
	})
}

func (h *Handler) selectTherapist(c *gin.Context) {
	p, _ := authz.Current(c)
	var req struct {
		TherapistID string `json:"therapistId"`
	}
	if !httpserver.BindJSON(c, &req) {
		return
	}
	if err := h.svc.Select(c.Request.Context(), p.UserID, req.TherapistID); err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) clear(c *gin.Context) {
	p, _ := authz.Current(c)
	if err := h.svc.Clear(c.Request.Context(), p.UserID); err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrNoProfile):
		httpserver.WriteError(c, http.StatusNotFound, "no_profile")
	case errors.Is(err, ErrInvalid):
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
	default:
		httpserver.Internal(c, "matches_failed")
	}
}
