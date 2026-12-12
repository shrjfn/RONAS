package calendar

import (
	"crypto/subtle"
	"net/http"
	"net/url"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/ronas/api/internal/domain/roles"
	"github.com/ronas/api/internal/platform/authz"
	"github.com/ronas/api/internal/platform/httpserver"
)

const (
	stateCookiePrefix = "calsync_state_"
	stateMaxAge       = 600
)

// Handler is the calendar HTTP API: the feed token, the connection list and
// disconnect, the public ICS feed, and the OAuth start and callback. It logs
// route and status only; no token, code, state, or feed token is ever written.
type Handler struct {
	svc   *Service
	parse authz.AccessParser
	// secure marks the OAuth state cookie Secure. It follows the public origin.
	secure bool
}

// NewHandler binds the service and the access-token parser. secure is true when
// the public origin is https.
func NewHandler(svc *Service, parse authz.AccessParser, secure bool) *Handler {
	return &Handler{svc: svc, parse: parse, secure: secure}
}

// Mount registers the routes.
func (h *Handler) Mount(r *gin.Engine) {
	v1 := r.Group("/api/v1/calendar")
	v1.Use(httpserver.NoStore)
	// Calendar data is session times: a therapist needs the twoFactor claim
	// here as on every therapist route.
	access := authz.RequireParticipant(h.parse)
	mutable := authz.RequireUnprotected(h.parse)
	v1.GET("/feed-token", access, h.feedStatus)
	v1.POST("/feed-token", access, mutable, h.feedToken)
	v1.DELETE("/feed-token", access, mutable, h.revokeFeed)
	v1.GET("/connections", access, h.connections)
	v1.DELETE("/connections/:provider", access, mutable, h.disconnect)

	r.GET("/api/calendar/:token", h.feed)
	r.GET("/api/calendar-sync/:provider/start", h.start)
	r.GET("/api/calendar-sync/:provider/callback", h.callback)
}

func (h *Handler) feedStatus(c *gin.Context) {
	p, _ := authz.Current(c)
	active, err := h.svc.FeedActive(c.Request.Context(), p.UserID)
	if err != nil {
		httpserver.Internal(c, "calendar_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "active": active})
}

func (h *Handler) revokeFeed(c *gin.Context) {
	p, _ := authz.Current(c)
	if err := h.svc.RevokeFeedToken(c.Request.Context(), p.UserID); err != nil {
		httpserver.Internal(c, "calendar_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// feedToken makes a new feed address and returns its token once.
func (h *Handler) feedToken(c *gin.Context) {
	p, _ := authz.Current(c)
	token, err := h.svc.NewFeedToken(c.Request.Context(), p.UserID)
	switch err {
	case nil:
		c.JSON(http.StatusOK, gin.H{"ok": true, "token": token})
	case ErrUnauthorized:
		httpserver.WriteError(c, http.StatusUnauthorized, "unauthorized")
	default:
		httpserver.Internal(c, "calendar_failed")
	}
}

func (h *Handler) connections(c *gin.Context) {
	p, _ := authz.Current(c)
	connected, err := h.svc.Connected(c.Request.Context(), p.UserID)
	if err != nil {
		httpserver.Internal(c, "calendar_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "available": h.svc.Available(), "connected": connected})
}

func (h *Handler) disconnect(c *gin.Context) {
	p, _ := authz.Current(c)
	switch err := h.svc.Disconnect(c.Request.Context(), p.UserID, c.Param("provider")); err {
	case nil:
		c.JSON(http.StatusOK, gin.H{"ok": true})
	case ErrUnknownProvider:
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
	default:
		httpserver.Internal(c, "calendar_failed")
	}
}

// feed is the capability-URL ICS feed. A missing, short, or unknown token is an
// empty 404, so a probe learns nothing.
func (h *Handler) feed(c *gin.Context) {
	body, ok, err := h.svc.Feed(c.Request.Context(), c.Param("token"))
	if err != nil {
		httpserver.Internal(c, "calendar_failed")
		return
	}
	if !ok {
		c.Status(http.StatusNotFound)
		return
	}
	c.Header("Content-Disposition", `attachment; filename="ronas.ics"`)
	c.Header("Cache-Control", "private, max-age=300")
	c.Data(http.StatusOK, "text/calendar; charset=utf-8", []byte(body))
}

// signedIn reads the access token from the cookie (a browser navigation has no
// Authorization header). A missing or rejected token is not signed in.
func (h *Handler) signedIn(c *gin.Context) (authz.Principal, bool) {
	raw, present := authz.Token(c, authz.AccessCookie)
	if !present || raw == "" || h.parse == nil {
		return authz.Principal{}, false
	}
	p, err := h.parse(raw)
	if err != nil || p.UserID == uuid.Nil {
		return authz.Principal{}, false
	}
	// Like RequireParticipant: a therapist or staff token must have passed
	// two-factor before it links a calendar that receives session times.
	if p.Role != roles.Client && !p.TwoFactor {
		return authz.Principal{}, false
	}
	return p, true
}

func (h *Handler) redirect(c *gin.Context, path string, query url.Values) {
	target := h.svc.BaseURL() + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	c.Redirect(http.StatusFound, target)
}

func unknownProvider(c *gin.Context) {
	c.JSON(http.StatusNotFound, gin.H{"error": "unknown provider"})
}

// start begins the OAuth consent flow. An unconfigured provider is
// 503 not_configured and never redirects to the vendor.
func (h *Handler) start(c *gin.Context) {
	provider := c.Param("provider")
	if !Known(provider) {
		unknownProvider(c)
		return
	}
	state := uuid.NewString()
	target, err := h.svc.AuthURL(provider, state)
	if err == ErrNotConfigured {
		httpserver.WriteError(c, http.StatusServiceUnavailable, "not_configured")
		return
	}
	if err != nil {
		httpserver.Internal(c, "calendar_failed")
		return
	}
	p, ok := h.signedIn(c)
	if !ok {
		h.redirect(c, "/sign-in", nil)
		return
	}
	if roles.IsProtected(p.Role) {
		h.redirect(c, "/dashboard", url.Values{"calendar": {"error"}})
		return
	}
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(stateCookiePrefix+provider, state, stateMaxAge, "/", "", h.secure, true)
	c.Redirect(http.StatusFound, target)
}

// callback checks the state against the cookie, exchanges the code, and sends
// the browser back to the dashboard with ?calendar=connected or ?calendar=error.
func (h *Handler) callback(c *gin.Context) {
	provider := c.Param("provider")
	if !Known(provider) {
		unknownProvider(c)
		return
	}
	principal, ok := h.signedIn(c)
	if !ok {
		h.redirect(c, "/sign-in", nil)
		return
	}
	userID := principal.UserID
	name := stateCookiePrefix + provider
	expected, _ := c.Cookie(name)
	// The state is single use, whatever the outcome.
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(name, "", -1, "/", "", h.secure, true)

	code, state := c.Query("code"), c.Query("state")
	result := "error"
	if code != "" && state != "" && expected != "" && subtle.ConstantTimeCompare([]byte(state), []byte(expected)) == 1 {
		if roles.IsProtected(principal.Role) {
			// The super admin has no calendar connection to change.
		} else if err := h.svc.Connect(c.Request.Context(), userID, provider, code); err == nil {
			result = "connected"
		}
	}
	h.redirect(c, "/dashboard", url.Values{"calendar": {result}})
}
