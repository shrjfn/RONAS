package reminders

import (
	"crypto/subtle"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/ronas/api/internal/platform/httpserver"
)

// Handler is GET /api/cron/reminders. It is gated by the cron secret, which is
// not a user token: it is not accepted on /api/v1 and a user token is not
// accepted here.
type Handler struct {
	svc    *Service
	secret string
}

// NewHandler binds the service and CRON_SECRET. An empty secret refuses every call.
func NewHandler(svc *Service, secret string) *Handler { return &Handler{svc: svc, secret: secret} }

// Mount registers the route.
func (h *Handler) Mount(r *gin.Engine) {
	r.GET("/api/cron/reminders", httpserver.NoStore, h.run)
}

func (h *Handler) authorized(c *gin.Context) bool {
	if h.secret == "" {
		return false
	}
	want := "Bearer " + h.secret
	return subtle.ConstantTimeCompare([]byte(c.GetHeader("Authorization")), []byte(want)) == 1
}

func (h *Handler) run(c *gin.Context) {
	if !h.authorized(c) {
		c.Set(httpserver.ErrorCodeKey, "unauthorized")
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	res, err := h.svc.Run(c.Request.Context())
	if err != nil {
		httpserver.Internal(c, "cron_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"processed": res.Processed, "autoSubscriptions": res.AutoSubscriptions, "completed": res.Completed})
}
