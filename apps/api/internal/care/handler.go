package care

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/ronas/api/internal/platform/authz"
	"github.com/ronas/api/internal/platform/httpserver"
)

// Handler is the care-delivery HTTP API.
type Handler struct {
	svc     *Service
	parse   authz.AccessParser
	perms   authz.PermissionChecker
	consent gin.HandlerFunc
}

// NewHandler binds the service, the access-token parser, the permission
// checker, and the health-data consent gate. A nil checker refuses the
// care-team inbox; a nil gate refuses every health-data write.
func NewHandler(svc *Service, parse authz.AccessParser, perms authz.PermissionChecker, healthConsent gin.HandlerFunc) *Handler {
	return &Handler{svc: svc, parse: parse, perms: perms, consent: authz.OrRefuse(healthConsent)}
}

// Mount registers the care routes. Client routes need role client. The shared
// progress routes need a therapist with the twoFactor claim. The care-team inbox
// needs a two-factor staff token with care:read (and care:reply to answer). A token route takes any signed-in role; the service then
// checks the caller is on the booking or in the group.
func (h *Handler) Mount(r *gin.Engine) {
	v1 := r.Group("/api/v1")
	v1.Use(httpserver.NoStore)
	client := authz.RequireClient(h.parse)
	therapist := authz.RequireTherapist(h.parse)
	careRead := authz.RequirePermission(h.parse, h.perms, "care:read")
	careReply := authz.RequirePermission(h.parse, h.perms, "care:reply")
	participant := authz.RequireParticipant(h.parse)

	v1.POST("/sessions/:bookingId/token", participant, h.sessionToken)
	v1.POST("/group-sessions/:id/token", participant, h.groupSessionToken)

	v1.GET("/messages", client, h.thread)
	v1.POST("/messages", client, h.consent, h.sendMessage)

	v1.GET("/progress", client, h.progress)
	v1.POST("/progress/mood", client, h.consent, h.mood)
	v1.POST("/progress/goals", client, h.consent, h.addGoal)
	v1.POST("/progress/goals/:id/toggle", client, h.consent, h.toggleGoal)
	v1.PUT("/progress/sharing", client, h.sharing)

	v1.GET("/reports", client, h.reports)
	v1.POST("/reports", client, h.consent, h.submitReport)

	v1.GET("/therapist/clients", therapist, h.clients)
	v1.GET("/therapist/clients/:clientId/progress", therapist, h.sharedProgress)

	v1.GET("/admin/threads", careRead, h.threads)
	v1.GET("/admin/threads/:id", careRead, h.readThread)
	v1.POST("/admin/threads/:id/replies", careReply, h.reply)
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
	case errors.Is(err, ErrOutsideWindow):
		httpserver.WriteError(c, http.StatusForbidden, "outside_window")
	case errors.Is(err, ErrPaymentRequired):
		httpserver.WriteError(c, http.StatusForbidden, "payment_required")
	case errors.Is(err, ErrTooMany):
		httpserver.WriteError(c, http.StatusConflict, "too_many")
	default:
		httpserver.Internal(c, "care_failed")
	}
}

func joinBody(res JoinResult) gin.H {
	return gin.H{"ok": true, "token": res.Token, "roomUrl": res.RoomURL, "dev": res.Dev}
}

// therapistNeedsTwoFactor is the therapist rule on a route any role may call.
func therapistNeedsTwoFactor(c *gin.Context, p authz.Principal) bool {
	if p.Role == "therapist" && !p.TwoFactor {
		httpserver.WriteError(c, http.StatusUnauthorized, "unauthorized")
		return true
	}
	return false
}

func (h *Handler) sessionToken(c *gin.Context) {
	p, _ := authz.Current(c)
	if therapistNeedsTwoFactor(c, p) {
		return
	}
	res, err := h.svc.SessionToken(c.Request.Context(), p.UserID, p.Role, c.Param("bookingId"))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, joinBody(res))
}

func (h *Handler) groupSessionToken(c *gin.Context) {
	p, _ := authz.Current(c)
	if therapistNeedsTwoFactor(c, p) {
		return
	}
	res, err := h.svc.GroupSessionToken(c.Request.Context(), p.UserID, p.Role, c.Param("id"))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, joinBody(res))
}

func (h *Handler) thread(c *gin.Context) {
	p, _ := authz.Current(c)
	id, msgs, err := h.svc.Thread(c.Request.Context(), p.UserID)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "threadId": id.String(), "messages": msgs})
}

type bodyOnly struct {
	Body *string `json:"body"`
}

func (b bodyOnly) text() string {
	if b.Body == nil {
		return ""
	}
	return *b.Body
}

func (h *Handler) sendMessage(c *gin.Context) {
	p, _ := authz.Current(c)
	var body bodyOnly
	if !httpserver.BindJSON(c, &body) {
		return
	}
	crisis, err := h.svc.SendClientMessage(c.Request.Context(), p.UserID, body.text())
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "crisisFlagged": crisis})
}

func (h *Handler) progress(c *gin.Context) {
	p, _ := authz.Current(c)
	res, err := h.svc.Progress(c.Request.Context(), p.UserID)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "moods": res.Moods, "goals": res.Goals})
}

func (h *Handler) mood(c *gin.Context) {
	p, _ := authz.Current(c)
	var body struct {
		Score *int    `json:"score"`
		Note  *string `json:"note"`
	}
	if !httpserver.BindJSON(c, &body) {
		return
	}
	if err := h.svc.CheckInMood(c.Request.Context(), p.UserID, body.Score, body.Note); err != nil {
		fail(c, err)
		return
	}
	ok(c)
}

func (h *Handler) addGoal(c *gin.Context) {
	p, _ := authz.Current(c)
	var body struct {
		Title *string `json:"title"`
	}
	if !httpserver.BindJSON(c, &body) {
		return
	}
	title := ""
	if body.Title != nil {
		title = *body.Title
	}
	if err := h.svc.AddGoal(c.Request.Context(), p.UserID, title); err != nil {
		fail(c, err)
		return
	}
	ok(c)
}

func (h *Handler) toggleGoal(c *gin.Context) {
	p, _ := authz.Current(c)
	if err := h.svc.ToggleGoal(c.Request.Context(), p.UserID, c.Param("id")); err != nil {
		fail(c, err)
		return
	}
	ok(c)
}

func (h *Handler) sharing(c *gin.Context) {
	p, _ := authz.Current(c)
	var body struct {
		Share *bool `json:"share"`
	}
	if !httpserver.BindJSON(c, &body) {
		return
	}
	// Turning sharing on discloses health data; turning it off never needs consent.
	if body.Share != nil && *body.Share {
		if h.consent(c); c.IsAborted() {
			return
		}
	}
	if err := h.svc.SetSharing(c.Request.Context(), p.UserID, body.Share); err != nil {
		fail(c, err)
		return
	}
	ok(c)
}

func (h *Handler) reports(c *gin.Context) {
	p, _ := authz.Current(c)
	items, err := h.svc.Reports(c.Request.Context(), p.UserID)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "reports": items})
}

func (h *Handler) submitReport(c *gin.Context) {
	p, _ := authz.Current(c)
	var body struct {
		Category  string  `json:"category"`
		Subject   string  `json:"subject"`
		Body      string  `json:"body"`
		BookingID *string `json:"bookingId"`
	}
	if !httpserver.BindJSON(c, &body) {
		return
	}
	crisis, err := h.svc.SubmitReport(c.Request.Context(), p.UserID, ReportInput{
		Category: body.Category, Subject: body.Subject, Body: body.Body, BookingID: body.BookingID,
	})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "crisisFlagged": crisis})
}

func (h *Handler) clients(c *gin.Context) {
	p, _ := authz.Current(c)
	items, err := h.svc.TherapistClients(c.Request.Context(), p.UserID)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "clients": items})
}

func (h *Handler) sharedProgress(c *gin.Context) {
	p, _ := authz.Current(c)
	res, err := h.svc.ReadSharedProgress(c.Request.Context(), p.UserID, c.Param("clientId"))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "clientName": res.ClientName, "moods": res.Moods, "goals": res.Goals})
}

func (h *Handler) threads(c *gin.Context) {
	items, err := h.svc.Threads(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "threads": items})
}

func (h *Handler) readThread(c *gin.Context) {
	p, _ := authz.Current(c)
	res, err := h.svc.ReadThread(c.Request.Context(), p.UserID, c.Param("id"))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "thread": res.Thread, "clientName": res.ClientName, "messages": res.Messages})
}

func (h *Handler) reply(c *gin.Context) {
	p, _ := authz.Current(c)
	var body bodyOnly
	if !httpserver.BindJSON(c, &body) {
		return
	}
	if err := h.svc.Reply(c.Request.Context(), p.UserID, c.Param("id"), body.text()); err != nil {
		fail(c, err)
		return
	}
	ok(c)
}
