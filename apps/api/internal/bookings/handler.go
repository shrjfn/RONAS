package bookings

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/ronas/api/internal/billing"
	"github.com/ronas/api/internal/platform/authz"
	"github.com/ronas/api/internal/platform/httpserver"
)

// Handler is the scheduling and booking HTTP API.
type Handler struct {
	svc   *Service
	parse authz.AccessParser
}

// NewHandler binds the service and the access-token parser.
func NewHandler(svc *Service, parse authz.AccessParser) *Handler {
	return &Handler{svc: svc, parse: parse}
}

// Mount registers the client booking routes and the therapist scheduling routes.
// Client routes need role client. Therapist routes need role therapist and the
// twoFactor claim. Reading or cancelling one booking needs any signed-in role
// (a therapist with the twoFactor claim); the service then checks the caller is
// a participant.
func (h *Handler) Mount(r *gin.Engine) {
	v1 := r.Group("/api/v1")
	v1.Use(httpserver.NoStore)
	client := authz.RequireClient(h.parse)
	therapist := authz.RequireTherapist(h.parse)
	participant := authz.RequireParticipant(h.parse)

	v1.GET("/therapists/:id/slots", client, h.slots)
	v1.GET("/therapists/:id/recurring", client, h.recurring)

	v1.GET("/bookings", client, h.list)
	v1.POST("/bookings", client, h.book)
	v1.POST("/bookings/intro", client, h.bookIntro)
	v1.GET("/bookings/:id", participant, h.get)
	v1.POST("/bookings/:id/reschedule", client, h.reschedule)
	v1.POST("/bookings/:id/cancel", participant, h.cancel)

	t := v1.Group("/therapist", therapist)
	t.GET("/bookings", h.therapistBookings)
	t.GET("/earnings", h.earnings)
	t.GET("/availability", h.availability)
	t.PUT("/availability", h.saveAvailability)
	t.POST("/time-off", h.addTimeOff)
	t.DELETE("/time-off/:id", h.removeTimeOff)
	t.POST("/busy-blocks", h.addBusyBlock)
	t.DELETE("/busy-blocks/:id", h.removeBusyBlock)
	t.PUT("/timezone", h.saveTimezone)
	t.PUT("/cancellation-policy", h.saveCancellationPolicy)
}

func ok(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) }

func (h *Handler) slots(c *gin.Context) {
	res, err := h.svc.OpenSlots(c.Request.Context(), c.Param("id"))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "startsAtMs": nonNilInts(res.StartsAtMs), "therapist": res.Therapist})
}

func (h *Handler) recurring(c *gin.Context) {
	raw, present := c.GetQuery("startsAtMs")
	if !present {
		series, err := h.svc.RecurringBySlot(c.Request.Context(), c.Param("id"))
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"ok": true, "seriesBySlot": series})
		return
	}
	ms, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || ms <= 0 {
		// The therapist is checked first so an unknown id is not_found either way.
		if _, _, lookup := h.svc.bookable(c.Request.Context(), c.Param("id")); lookup != nil {
			fail(c, lookup)
			return
		}
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
		return
	}
	occ, err := h.svc.RecurringSeries(c.Request.Context(), c.Param("id"), ms)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "occurrences": occ})
}

func (h *Handler) list(c *gin.Context) {
	p, _ := authz.Current(c)
	switch c.Query("scope") {
	case "upcoming":
		items, err := h.svc.UpcomingForClient(c.Request.Context(), p.UserID)
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"ok": true, "bookings": items})
	case "history":
		items, err := h.svc.HistoryForClient(c.Request.Context(), p.UserID)
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"ok": true, "bookings": items})
	default:
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
	}
}

type bookBody struct {
	TherapistID string  `json:"therapistId"`
	StartsAtMs  int64   `json:"startsAtMs"`
	Format      *string `json:"format"`
	PayWith     *string `json:"payWith"`
	AutoRenew   bool    `json:"autoRenew"`
	GiftCode    *string `json:"giftCode"`
	Gateway     *string `json:"gateway"`
	Locale      *string `json:"locale"`
}

func (h *Handler) book(c *gin.Context) {
	p, _ := authz.Current(c)
	var body bookBody
	if !httpserver.BindJSON(c, &body) {
		return
	}
	res, err := h.svc.Book(c.Request.Context(), p.UserID, BookRequest{
		TherapistID: body.TherapistID, StartsAtMs: body.StartsAtMs, Format: body.Format, PayWith: body.PayWith,
		AutoRenew: body.AutoRenew, GiftCode: body.GiftCode, Gateway: body.Gateway, Locale: locale(c, body.Locale),
	})
	if err != nil {
		fail(c, err)
		return
	}
	out := gin.H{"ok": true, "bookingId": res.BookingID.String()}
	switch {
	case res.CheckoutURL != "":
		out["checkoutUrl"] = res.CheckoutURL
		out["gateway"] = res.Gateway
	case res.GiftCreditCents != nil:
		out["giftCreditCents"] = *res.GiftCreditCents
	}
	c.JSON(http.StatusOK, out)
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

func (h *Handler) bookIntro(c *gin.Context) {
	p, _ := authz.Current(c)
	var body struct {
		TherapistID string  `json:"therapistId"`
		StartsAtMs  int64   `json:"startsAtMs"`
		Format      *string `json:"format"`
	}
	if !httpserver.BindJSON(c, &body) {
		return
	}
	id, err := h.svc.BookIntro(c.Request.Context(), p.UserID, IntroRequest{
		TherapistID: body.TherapistID, StartsAtMs: body.StartsAtMs, Format: body.Format,
	})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "bookingId": id.String()})
}

func (h *Handler) get(c *gin.Context) {
	p, _ := authz.Current(c)
	view, err := h.svc.Booking(c.Request.Context(), p.UserID, p.Role, c.Param("id"))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "booking": view})
}

func (h *Handler) reschedule(c *gin.Context) {
	p, _ := authz.Current(c)
	var body struct {
		StartsAtMs int64 `json:"startsAtMs"`
	}
	if !httpserver.BindJSON(c, &body) {
		return
	}
	if err := h.svc.Reschedule(c.Request.Context(), p.UserID, c.Param("id"), body.StartsAtMs); err != nil {
		fail(c, err)
		return
	}
	ok(c)
}

func (h *Handler) cancel(c *gin.Context) {
	p, _ := authz.Current(c)
	if err := h.svc.Cancel(c.Request.Context(), p.UserID, p.Role, c.Param("id")); err != nil {
		fail(c, err)
		return
	}
	ok(c)
}

func (h *Handler) therapistBookings(c *gin.Context) {
	p, _ := authz.Current(c)
	items, err := h.svc.UpcomingForTherapist(c.Request.Context(), p.UserID)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "bookings": items})
}

func (h *Handler) earnings(c *gin.Context) {
	p, _ := authz.Current(c)
	e, err := h.svc.EarningsFor(c.Request.Context(), p.UserID)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"ok": true, "deliveredCents": e.DeliveredCents, "upcomingCents": e.UpcomingCents, "currency": e.Currency,
	})
}

func (h *Handler) availability(c *gin.Context) {
	p, _ := authz.Current(c)
	view, err := h.svc.Availability(c.Request.Context(), p.UserID)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"ok": true, "timezone": view.Timezone, "cancellationWindowHours": view.CancellationWindowHours,
		"windows": view.Windows, "timeOff": view.TimeOff, "busyBlocks": view.BusyBlocks,
	})
}

func (h *Handler) saveAvailability(c *gin.Context) {
	p, _ := authz.Current(c)
	var body struct {
		Windows []Window `json:"windows"`
	}
	if !httpserver.BindJSON(c, &body) {
		return
	}
	if err := h.svc.SaveAvailability(c.Request.Context(), p.UserID, body.Windows); err != nil {
		fail(c, err)
		return
	}
	ok(c)
}

func (h *Handler) addTimeOff(c *gin.Context) {
	p, _ := authz.Current(c)
	var body struct {
		StartDate string  `json:"startDate"`
		EndDate   string  `json:"endDate"`
		Note      *string `json:"note"`
	}
	if !httpserver.BindJSON(c, &body) {
		return
	}
	if err := h.svc.AddTimeOff(c.Request.Context(), p.UserID, body.StartDate, body.EndDate, body.Note); err != nil {
		fail(c, err)
		return
	}
	ok(c)
}

func (h *Handler) removeTimeOff(c *gin.Context) {
	p, _ := authz.Current(c)
	if err := h.svc.RemoveTimeOff(c.Request.Context(), p.UserID, c.Param("id")); err != nil {
		fail(c, err)
		return
	}
	ok(c)
}

func (h *Handler) addBusyBlock(c *gin.Context) {
	p, _ := authz.Current(c)
	var body struct {
		Date        string  `json:"date"`
		StartMinute int     `json:"startMinute"`
		EndMinute   int     `json:"endMinute"`
		Reason      string  `json:"reason"`
		Note        *string `json:"note"`
	}
	if !httpserver.BindJSON(c, &body) {
		return
	}
	inside, err := h.svc.AddBusyBlock(c.Request.Context(), p.UserID, BusyBlockInput{
		Date: body.Date, StartMinute: body.StartMinute, EndMinute: body.EndMinute, Reason: body.Reason, Note: body.Note,
	})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "bookedInside": inside})
}

func (h *Handler) removeBusyBlock(c *gin.Context) {
	p, _ := authz.Current(c)
	if err := h.svc.RemoveBusyBlock(c.Request.Context(), p.UserID, c.Param("id")); err != nil {
		fail(c, err)
		return
	}
	ok(c)
}

func (h *Handler) saveTimezone(c *gin.Context) {
	p, _ := authz.Current(c)
	var body struct {
		Timezone string `json:"timezone"`
	}
	if !httpserver.BindJSON(c, &body) {
		return
	}
	if err := h.svc.SaveTimezone(c.Request.Context(), p.UserID, body.Timezone); err != nil {
		fail(c, err)
		return
	}
	ok(c)
}

func (h *Handler) saveCancellationPolicy(c *gin.Context) {
	p, _ := authz.Current(c)
	var body struct {
		WindowHours *int `json:"windowHours"`
	}
	if !httpserver.BindJSON(c, &body) {
		return
	}
	if body.WindowHours == nil {
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
		return
	}
	if err := h.svc.SaveCancellationPolicy(c.Request.Context(), p.UserID, *body.WindowHours); err != nil {
		fail(c, err)
		return
	}
	ok(c)
}

func nonNilInts(in []int64) []int64 {
	if in == nil {
		return []int64{}
	}
	return in
}

func fail(c *gin.Context, err error) {
	var gift *GiftRejectedError
	switch {
	case errors.As(err, &gift):
		c.Set(httpserver.ErrorCodeKey, "gift_rejected")
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"ok": false, "error": "gift_rejected", "reason": gift.Reason})
	case errors.Is(err, ErrUnauthorized):
		httpserver.WriteError(c, http.StatusUnauthorized, "unauthorized")
	case errors.Is(err, ErrInvalid):
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
	case errors.Is(err, ErrNoProfile):
		httpserver.WriteError(c, http.StatusNotFound, "no_profile")
	case errors.Is(err, ErrNotFound):
		httpserver.WriteError(c, http.StatusNotFound, "not_found")
	case errors.Is(err, ErrSlotTaken):
		httpserver.WriteError(c, http.StatusConflict, "slot_taken")
	case errors.Is(err, ErrIntroUsed):
		httpserver.WriteError(c, http.StatusConflict, "intro_used")
	case errors.Is(err, ErrTooLate):
		httpserver.WriteError(c, http.StatusConflict, "too_late")
	case errors.Is(err, ErrUnpaidLimit):
		httpserver.WriteError(c, http.StatusConflict, "unpaid_limit")
	case errors.Is(err, ErrTransferTooSoon):
		httpserver.WriteError(c, http.StatusConflict, "transfer_too_soon")
	case errors.Is(err, ErrTooMany):
		httpserver.WriteError(c, http.StatusConflict, "too_many")
	case errors.Is(err, ErrOverlap):
		httpserver.WriteError(c, http.StatusConflict, "overlap")
	case errors.Is(err, ErrPast):
		httpserver.WriteError(c, http.StatusBadRequest, "past")
	case errors.Is(err, ErrTooFar):
		httpserver.WriteError(c, http.StatusBadRequest, "too_far")
	case errors.Is(err, billing.ErrGatewayUnavailable):
		httpserver.WriteError(c, http.StatusBadRequest, "gateway_unavailable")
	case errors.Is(err, ErrPaymentFailed):
		httpserver.WriteError(c, http.StatusBadGateway, "payment_failed")
	case errors.Is(err, ErrRefundFailed):
		httpserver.WriteError(c, http.StatusBadGateway, "refund_failed")
	default:
		httpserver.Internal(c, "bookings_failed")
	}
}
