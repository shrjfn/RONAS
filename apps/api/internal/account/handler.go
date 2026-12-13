package account

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/ronas/api/internal/platform/authz"
	"github.com/ronas/api/internal/platform/httpserver"
)

// Handler is the profile, intake, and therapist-profile HTTP API.
type Handler struct {
	svc     *Service
	parse   authz.AccessParser
	consent gin.HandlerFunc
}

// NewHandler binds the service, the access-token parser, and the health-data
// consent gate that runs before the intake is stored (nil refuses it).
func NewHandler(svc *Service, parse authz.AccessParser, healthConsent gin.HandlerFunc) *Handler {
	return &Handler{svc: svc, parse: parse, consent: authz.OrRefuse(healthConsent)}
}

// Mount registers the /api/v1/me routes. Client routes need role client.
// Therapist routes need role therapist and the twoFactor claim.
func (h *Handler) Mount(r *gin.Engine) {
	me := r.Group("/api/v1/me")
	me.Use(httpserver.NoStore)

	me.GET("", authz.RequireAccess(h.parse), h.me)
	me.PATCH("/profile", authz.RequireClient(h.parse), h.updateProfile)
	me.PATCH("/preferences", authz.RequireClient(h.parse), h.updatePreferences)
	me.PUT("/intake", authz.RequireClient(h.parse), h.consent, h.saveIntake)
	me.GET("/intake", authz.RequireClient(h.parse), h.intake)
	me.POST("/intro-offer", authz.RequireClient(h.parse), h.introOffer)
	me.PUT("/therapist-profile", authz.RequireTherapist(h.parse), h.saveTherapistProfile)
	me.GET("/therapist-profile", authz.RequireTherapist(h.parse), h.therapistProfile)
}

func (h *Handler) me(c *gin.Context) {
	p, _ := authz.Current(c)
	view, err := h.svc.Me(c.Request.Context(), p.UserID)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

func (h *Handler) updateProfile(c *gin.Context) {
	p, _ := authz.Current(c)
	var req ProfileRequest
	if !httpserver.BindJSON(c, &req) {
		return
	}
	// Concerns are health data: changing them needs current consent, while a
	// name or phone edit does not (the form always resends the concerns).
	changed, err := h.svc.ConcernsChanged(c.Request.Context(), p.UserID, req.Concerns)
	if err != nil {
		fail(c, err)
		return
	}
	if changed {
		if h.consent(c); c.IsAborted() {
			return
		}
	}
	if err := h.svc.UpdateProfile(c.Request.Context(), p.UserID, req); err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) updatePreferences(c *gin.Context) {
	p, _ := authz.Current(c)
	var req PreferencesRequest
	if !httpserver.BindJSON(c, &req) {
		return
	}
	// Turning progress sharing on discloses health data, so it needs consent.
	if req.ShareProgressWithTherapist != nil && *req.ShareProgressWithTherapist {
		if h.consent(c); c.IsAborted() {
			return
		}
	}
	if err := h.svc.UpdatePreferences(c.Request.Context(), p.UserID, req); err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) saveIntake(c *gin.Context) {
	p, _ := authz.Current(c)
	var req IntakeRequest
	if !httpserver.BindJSON(c, &req) {
		return
	}
	crisis, err := h.svc.SaveIntake(c.Request.Context(), p.UserID, req)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "crisisFlagged": crisis})
}

func (h *Handler) intake(c *gin.Context) {
	p, _ := authz.Current(c)
	view, err := h.svc.Intake(c.Request.Context(), p.UserID)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "profile": view})
}

func (h *Handler) introOffer(c *gin.Context) {
	p, _ := authz.Current(c)
	var req IntroRequest
	if !httpserver.BindJSON(c, &req) {
		return
	}
	if err := h.svc.ChooseIntro(c.Request.Context(), p.UserID, req); err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) saveTherapistProfile(c *gin.Context) {
	p, _ := authz.Current(c)
	var req TherapistProfileRequest
	if !httpserver.BindJSON(c, &req) {
		return
	}
	if err := h.svc.SaveTherapistProfile(c.Request.Context(), p.UserID, req); err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) therapistProfile(c *gin.Context) {
	p, _ := authz.Current(c)
	view, err := h.svc.TherapistProfile(c.Request.Context(), p.UserID)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "profile": view})
}

func fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrInvalid):
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
	case errors.Is(err, ErrNoProfile):
		httpserver.WriteError(c, http.StatusNotFound, "no_profile")
	case errors.Is(err, ErrUnauthorized):
		httpserver.WriteError(c, http.StatusUnauthorized, "unauthorized")
	default:
		httpserver.Internal(c, "account_failed")
	}
}
