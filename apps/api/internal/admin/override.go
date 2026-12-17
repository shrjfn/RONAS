package admin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/ronas/api/internal/audit"
	"github.com/ronas/api/internal/domain/vetting"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/platform/authz"
	"github.com/ronas/api/internal/platform/httpserver"
	"github.com/ronas/api/internal/platform/validate"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// The super admin's override (roles.OverridePermission) skips the workflow
// rules that bind every other staff account: the vetting order, the licence
// document, the second reviewer, and the session transitions of D-02. It never
// skips two-factor or the audit: every override writes one admin.override row,
// in the same transaction as the change, naming what changed and the reason.

// ErrReasonRequired means an override came without a usable reason.
var ErrReasonRequired = errors.New("reason_required")

// ErrNoChange means an override named nothing that differs from what is stored.
var ErrNoChange = errors.New("no_change")

func overrideReason(raw string) (string, error) {
	reason, ok := audit.OverrideReason(raw)
	if !ok {
		return "", ErrReasonRequired
	}
	return reason, nil
}

// VettingOverride sets the three vetting steps directly. The overall status is
// still derived from them, so an override never stores a status the steps do
// not support.
type VettingOverride struct {
	Credentials    string `json:"credentials"`
	CulturalReview string `json:"culturalReview"`
	TrialSessions  string `json:"trialSessions"`
	Reason         string `json:"reason"`
}

// OverrideVetting writes the steps without the step order, the licence
// document, or the second reviewer. It returns the derived status.
func (s *Service) OverrideVetting(ctx context.Context, therapistID uuid.UUID, in VettingOverride, actor uuid.UUID) (string, error) {
	reason, err := overrideReason(in.Reason)
	if err != nil {
		return "", err
	}
	for _, v := range []string{in.Credentials, in.CulturalReview, in.TrialSessions} {
		if !validate.OneOf(v, outcomes) {
			return "", ErrInvalid
		}
	}
	after := vetting.StepStatuses{Credentials: in.Credentials, CulturalReview: in.CulturalReview, TrialSessions: in.TrialSessions}
	status := vetting.DeriveOverallStatus(after)
	now := s.now()
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var profile model.TherapistProfile
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", therapistID).Take(&profile).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return s.store("override_lookup", err)
		}
		if profile.VettingCredentials == after.Credentials && profile.VettingCulturalReview == after.CulturalReview &&
			profile.VettingTrialSessions == after.TrialSessions {
			return ErrNoChange
		}
		updates := map[string]any{
			"vetting_credentials":     after.Credentials,
			"vetting_cultural_review": after.CulturalReview,
			"vetting_trial_sessions":  after.TrialSessions,
			"vetting_status":          status,
			"updated_at":              now,
		}
		switch {
		case after.Credentials != vetting.StepPassed:
			updates["vetting_credentials_by"] = nil
		case profile.VettingCredentials != vetting.StepPassed:
			updates["vetting_credentials_by"] = actor
		}
		if err := tx.Model(&model.TherapistProfile{}).Where("id = ?", profile.ID).Updates(updates).Error; err != nil {
			return s.store("override_update", err)
		}
		note := reason
		if err := tx.Create(&model.TherapistStatusLog{
			ID: uuid.New(), TherapistID: profile.ID, FromStatus: profile.VettingStatus, ToStatus: status,
			Stage: "override", Note: &note, CreatedByUserID: actor, CreatedAt: now,
		}).Error; err != nil {
			return s.store("override_log", err)
		}
		detail := fmt.Sprintf("vetting credentials=%s cultural_review=%s trial_sessions=%s status=%s; reason: %s",
			after.Credentials, after.CulturalReview, after.TrialSessions, status, reason)
		if err := audit.AdminDetail(tx, actor, audit.Override, profile.ID, detail, now); err != nil {
			return s.store("override_audit", err)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return status, nil
}

// SessionOverride sets a session's stored states directly. A nil field is left
// as it is.
type SessionOverride struct {
	Status        *string `json:"status"`
	PaymentStatus *string `json:"paymentStatus"`
	PayoutState   *string `json:"payoutState"`
	Format        *string `json:"format"`
	Reason        string  `json:"reason"`
}

// The values the bookings table accepts (its CHECK constraints).
var (
	bookingStatuses = []string{"pending", "confirmed", "completed", "cancelled_by_client", "cancelled_by_therapist", "cancelled_by_admin"}
	paymentStatuses = []string{"unpaid", "paid", "covered", "refunded", "disputed"}
	payoutStates    = []string{"none", "owed", "paid", "held"}
	sessionFormats  = []string{"video", "audio", "chat"}
)

// OverrideSession writes the named states without the D-02 transition rules.
// It writes only the stored values: it moves no money, releases no gift
// credit, sends nothing, and leaves calendars alone. Cancel and Refund are the
// routes that do those things.
func (s *Service) OverrideSession(ctx context.Context, id uuid.UUID, in SessionOverride, actor uuid.UUID) error {
	reason, err := overrideReason(in.Reason)
	if err != nil {
		return err
	}
	fields := []struct {
		column string
		value  *string
		valid  []string
	}{
		{"status", in.Status, bookingStatuses},
		{"payment_status", in.PaymentStatus, paymentStatuses},
		{"payout_state", in.PayoutState, payoutStates},
		{"format", in.Format, sessionFormats},
	}
	for _, f := range fields {
		if f.value != nil && !validate.OneOf(*f.value, f.valid) {
			return ErrInvalid
		}
	}
	now := s.now()
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var b model.Booking
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).Take(&b).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return s.store("override_session_lookup", err)
		}
		current := map[string]string{
			"status": b.Status, "payment_status": b.PaymentStatus, "payout_state": b.PayoutState, "format": b.Format,
		}
		updates := map[string]any{}
		changes := []string{}
		for _, f := range fields {
			if f.value == nil || *f.value == current[f.column] {
				continue
			}
			updates[f.column] = *f.value
			changes = append(changes, fmt.Sprintf("%s=%s->%s", f.column, current[f.column], *f.value))
		}
		if len(updates) == 0 {
			return ErrNoChange
		}
		updates["updated_at"] = now
		if err := tx.Model(&model.Booking{}).Where("id = ?", b.ID).Updates(updates).Error; err != nil {
			return s.store("override_session_update", err)
		}
		detail := "session " + strings.Join(changes, " ") + "; reason: " + reason
		if err := audit.AdminDetail(tx, actor, audit.Override, b.ID, detail, now); err != nil {
			return s.store("override_audit", err)
		}
		return nil
	})
}

// writeOverrideError answers the errors an override can return.
func writeOverrideError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrReasonRequired):
		httpserver.WriteError(c, http.StatusBadRequest, "reason_required")
	case errors.Is(err, ErrNoChange):
		httpserver.WriteError(c, http.StatusConflict, "no_change")
	case errors.Is(err, ErrInvalid):
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
	case errors.Is(err, ErrNotFound):
		httpserver.WriteError(c, http.StatusNotFound, "not_found")
	default:
		httpserver.Internal(c, "admin_failed")
	}
}

// overrideVetting: POST /api/v1/admin/therapists/:id/override (super admin).
func (h *Handler) overrideVetting(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
		return
	}
	var in VettingOverride
	if !httpserver.BindJSON(c, &in) {
		return
	}
	p, _ := authz.Current(c)
	status, err := h.svc.OverrideVetting(c.Request.Context(), id, in, p.UserID)
	if err != nil {
		writeOverrideError(c, err)
		return
	}
	audit.Recorded(c)
	c.JSON(http.StatusOK, gin.H{"ok": true, "vettingStatus": status})
}

// overrideSession: POST /api/v1/admin/sessions/:id/override (super admin).
func (h *Handler) overrideSession(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
		return
	}
	var in SessionOverride
	if !httpserver.BindJSON(c, &in) {
		return
	}
	p, _ := authz.Current(c)
	if err := h.svc.OverrideSession(c.Request.Context(), id, in, p.UserID); err != nil {
		writeOverrideError(c, err)
		return
	}
	audit.Recorded(c)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
