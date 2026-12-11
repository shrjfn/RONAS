package consent

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/ronas/api/internal/platform/authz"
	"github.com/ronas/api/internal/platform/httpserver"
)

// Handler serves the caller's own consents.
type Handler struct {
	store *Store
	parse authz.AccessParser
}

// NewHandler binds the store and the token parser.
func NewHandler(store *Store, parse authz.AccessParser) *Handler {
	return &Handler{store: store, parse: parse}
}

// Mount registers GET /api/v1/me/consents (any signed-in account) and
// POST /api/v1/me/consents (a client giving or withdrawing health-data
// consent). Terms and age are given at sign-up and end with the account.
func (h *Handler) Mount(r *gin.Engine) {
	me := r.Group("/api/v1/me/consents")
	me.Use(httpserver.NoStore)
	me.GET("", authz.RequireAccess(h.parse), h.list)
	me.POST("", authz.RequireClient(h.parse), h.set)
}

func (h *Handler) list(c *gin.Context) {
	p, _ := authz.Current(c)
	states, err := h.store.Current(c.Request.Context(), p.UserID)
	if err != nil {
		httpserver.Internal(c, "consent_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "version": Version, "consents": states})
}

func (h *Handler) set(c *gin.Context) {
	p, _ := authz.Current(c)
	var body struct {
		Kind    string `json:"kind"`
		Granted *bool  `json:"granted"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<12)
	if err := c.ShouldBindJSON(&body); err != nil || body.Kind != HealthData || body.Granted == nil {
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
		return
	}
	action := "withdrawn"
	if *body.Granted {
		action = "granted"
	}
	if err := h.store.Record(h.store.db.WithContext(c.Request.Context()), p.UserID, []string{HealthData}, action); err != nil {
		httpserver.Internal(c, "consent_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
