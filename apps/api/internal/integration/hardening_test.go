package integration

import (
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/payments"
)

// A therapist token without the twoFactor claim reaches no client record, also
// through the routes every participant shares (audit J-07).
func TestTherapistWithoutTwoFactorIsRefusedOnSharedRoutes(t *testing.T) {
	e := newEnv(t)
	w := e.newWorld()
	slots := e.slots(w.client, w.profile.ID)
	res := e.book(w.client, w, e.slotAfter(slots, 72*time.Hour), map[string]any{"gateway": "manual"})
	e.expectOK(res, "book")
	id := e.bookingID(res)

	// The same therapist, signed without the claim.
	no2FA, err := e.issuer.SignAccess(w.th.id, "therapist", false, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	e.track(no2FA)
	for path, method := range map[string]string{
		"/api/v1/bookings/" + id:                                http.MethodGet,
		"/api/v1/bookings/" + id + "/cancel":                    http.MethodPost,
		"/api/v1/sessions/" + id + "/token":                     http.MethodPost,
		"/api/v1/groups":                                        http.MethodGet,
		"/api/v1/groups/" + uuid.NewString():                    http.MethodGet,
		"/api/v1/group-sessions/" + uuid.NewString() + "/token": http.MethodPost,
		"/api/v1/calendar/connections":                          http.MethodGet,
		"/api/v1/calendar/feed-token":                           http.MethodPost,
	} {
		e.expectError(e.do(method, path, no2FA, map[string]any{}), http.StatusUnauthorized, "unauthorized", method+" "+path)
	}
	if b := e.bookingRow(id); b.Status != "confirmed" {
		t.Fatalf("a refused cancel changed the booking: %s", b.Status)
	}

	// With the claim, the therapist reads their own booking.
	e.expectOK(e.do(http.MethodGet, "/api/v1/bookings/"+id, w.th.token, nil), "therapist with 2FA")
}

// A booking moves only while its therapist is approved (audit J-06).
func TestRescheduleNeedsAnApprovedTherapist(t *testing.T) {
	e := newEnv(t)
	w := e.newWorld()
	slots := e.slots(w.client, w.profile.ID)
	ms1, ms2 := e.slotAfter(slots, 72*time.Hour), e.slotAfter(slots, 96*time.Hour)
	res := e.book(w.client, w, ms1, map[string]any{"gateway": "manual"})
	e.expectOK(res, "book")
	id := e.bookingID(res)
	before := e.bookingRow(id)

	if err := e.db.Model(&model.TherapistProfile{}).Where("id = ?", w.profile.ID).
		Update("vetting_status", "rejected").Error; err != nil {
		t.Fatal(err)
	}
	e.expectError(e.do(http.MethodPost, "/api/v1/bookings/"+id+"/reschedule", w.client.token, map[string]any{"startsAtMs": ms2}),
		http.StatusNotFound, "not_found", "reschedule onto a rejected therapist")
	if after := e.bookingRow(id); !after.StartsAt.Equal(before.StartsAt) {
		t.Fatal("the booking moved")
	}
}

// Gift-code guesses are throttled per client account (audit J-08).
func TestGiftPreviewIsThrottled(t *testing.T) {
	e := newPayEnv(t)
	c := e.intakeClient(nil)
	for i := 0; i < payments.GiftPreviewsPerHour; i++ {
		res := e.do(http.MethodPost, "/api/v1/gift-codes/preview", c.token, map[string]any{"code": "NOPE-NOPE"})
		if res.code == http.StatusTooManyRequests {
			t.Fatalf("throttled after %d previews", i)
		}
	}
	e.expectError(e.do(http.MethodPost, "/api/v1/gift-codes/preview", c.token, map[string]any{"code": "NOPE-NOPE"}),
		http.StatusTooManyRequests, "too_many", "preview past the limit")
	other := e.intakeClient(nil)
	if res := e.do(http.MethodPost, "/api/v1/gift-codes/preview", other.token, map[string]any{"code": "NOPE-NOPE"}); res.code == http.StatusTooManyRequests {
		t.Fatal("another client was throttled")
	}
}
