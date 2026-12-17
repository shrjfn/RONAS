package admin

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/ronas/api/internal/acl"
	"github.com/ronas/api/internal/audit"
	"github.com/ronas/api/internal/billing"
	"github.com/ronas/api/internal/domain/roles"
	"github.com/ronas/api/internal/domain/vetting"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/platform/authz"
	"github.com/ronas/api/internal/platform/httpserver"
)

// Handler is the comprehensive admin management HTTP API.
type Handler struct {
	svc   *Service
	parse authz.AccessParser
	perms authz.PermissionChecker
}

// NewHandler binds the service, the access-token parser, and the permission
// checker. A nil checker refuses every permission-gated route.
func NewHandler(svc *Service, parse authz.AccessParser, perms authz.PermissionChecker) *Handler {
	return &Handler{svc: svc, parse: parse, perms: perms}
}

// Permission keys the admin routes require. They are seeded by migrations
// 00004 and 00008; the default "admin" role holds all of them.
const (
	permUsersRead        = "users:read"
	permUsersCreate      = "users:create"
	permUsersUpdate      = "users:update"
	permUsersDelete      = "users:delete"
	permTherapistsRead   = "therapists:read"
	permTherapistsCreate = "therapists:create"
	permTherapistsUpdate = "therapists:update"
	permTherapistsVet    = "therapists:vet"
	permSessionsRead     = "sessions:read"
	permSessionsUpdate   = "sessions:update"
	permSessionsCancel   = "sessions:cancel"
	permSessionsRefund   = "sessions:refund"
	permCalendarRead     = "calendar:read"
	permCalendarWrite    = "calendar:write"
	permCalendarAssign   = "calendar:assign"
	permVouchersRead     = "vouchers:read"
	permVouchersManage   = "vouchers:manage"
	permRolesManage      = "roles:manage"
)

// Mount registers all admin management routes. Every route needs a two-factor
// staff token; all but the overview counts and the caller's own permission
// list also need a named permission.
func (h *Handler) Mount(r *gin.Engine) {
	adm := r.Group("/api/v1/admin")
	adm.Use(httpserver.NoStore)
	staff := authz.RequireAdmin(h.parse)
	need := func(perm string) gin.HandlerFunc { return authz.RequirePermission(h.parse, h.perms, perm) }

	// Overview
	adm.GET("/overview", staff, h.overview)

	// Users CRUD
	adm.GET("/users", need(permUsersRead), h.listUsers)
	adm.POST("/users", need(permUsersCreate), h.createUser)
	adm.GET("/users/:id", need(permUsersRead), h.getUser)
	adm.PATCH("/users/:id", need(permUsersUpdate), h.updateUser)
	adm.DELETE("/users/:id", need(permUsersDelete), h.deleteUser)

	// Therapists CRUD & Vetting
	adm.GET("/therapists", need(permTherapistsRead), h.listTherapists)
	adm.GET("/therapists/queue", need(permTherapistsRead), h.listQueue)
	adm.POST("/therapists", need(permTherapistsCreate), h.createTherapist)
	adm.GET("/therapists/:id", need(permTherapistsRead), h.getTherapist)
	adm.PATCH("/therapists/:id", need(permTherapistsUpdate), h.updateTherapist)
	adm.POST("/therapists/:id/vetting", need(permTherapistsVet), h.setStep)
	adm.GET("/therapists/:id/status-history", need(permTherapistsRead), h.getStatusHistory)
	adm.POST("/therapists/:id/status", need(permTherapistsVet), h.updateStatus)

	// Sessions & Orders CRUD with Stripe Refund
	adm.GET("/sessions", need(permSessionsRead), h.listSessions)
	adm.GET("/sessions/:id", need(permSessionsRead), h.getSession)
	adm.PATCH("/sessions/:id", need(permSessionsUpdate), h.updateSession)
	adm.POST("/sessions/:id/cancel", need(permSessionsCancel), h.cancelSession)
	adm.POST("/sessions/:id/refund", need(permSessionsRefund), h.refundSession)

	// Calendar & Assignments
	adm.GET("/calendar/events", need(permCalendarRead), h.calendarEvents)
	adm.PUT("/calendar/therapists/:id/availability", need(permCalendarWrite), h.setAvailability)
	adm.GET("/assignments", need(permCalendarRead), h.listAssignments)
	adm.POST("/assignments", need(permCalendarAssign), h.assignClient)

	// Voucher & Contract Ecosystem
	adm.GET("/voucher-contracts", need(permVouchersRead), h.listContracts)
	adm.POST("/voucher-contracts", need(permVouchersManage), h.createContract)
	adm.GET("/voucher-contracts/:id", need(permVouchersRead), h.getContract)
	adm.GET("/vouchers", need(permVouchersRead), h.listVouchers)
	adm.POST("/vouchers", need(permVouchersManage), h.mintVoucher)
	adm.POST("/vouchers/:id/void", need(permVouchersManage), h.voidVoucher)

	// ACL & Permissions
	adm.GET("/permissions", need(permRolesManage), h.listPermissions)
	adm.GET("/roles", need(permRolesManage), h.listRoles)
	adm.POST("/roles", need(permRolesManage), h.createRole)
	adm.PUT("/roles/:id", need(permRolesManage), h.updateRole)
	adm.DELETE("/roles/:id", need(permRolesManage), h.deleteRole)
	adm.POST("/users/:id/role", need(permRolesManage), h.assignUserRole)
	adm.GET("/me/permissions", staff, h.myPermissions)

	// Super admin override: skips the workflow rules, never the audit row.
	override := need(roles.OverridePermission)
	adm.POST("/therapists/:id/override", override, h.overrideVetting)
	adm.POST("/sessions/:id/override", override, h.overrideSession)
}

// canOverride reports whether the caller is the super admin, read from the
// database through the same checker the gates use.
func (h *Handler) canOverride(c *gin.Context) bool {
	return authz.Permitted(c, h.perms, roles.OverridePermission)
}

// canManageStaff reports whether the caller may create, change, or delete a
// staff account. Without roles:manage, users:* only reaches clients and
// therapists, so a narrow role cannot grant itself or a colleague more power
// or take over another staff account through its email.
func (h *Handler) canManageStaff(c *gin.Context) bool {
	return authz.Permitted(c, h.perms, permRolesManage)
}

// staffTarget reports whether the user id names a staff account. An unknown
// id is not staff; the service answers not_found for it.
func (h *Handler) staffTarget(c *gin.Context, id uuid.UUID) (bool, error) {
	role, err := h.svc.RoleOf(c.Request.Context(), id)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return roles.IsStaff(role), nil
}

func (h *Handler) overview(c *gin.Context) {
	out, err := h.svc.Overview(c.Request.Context())
	if err != nil {
		httpserver.Internal(c, "admin_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"ok": true, "accounts": out.Accounts, "therapists": out.Therapist,
		"bookings": out.Bookings, "care": out.Care, "billing": out.Billing,
	})
}

// Users handlers
func (h *Handler) listUsers(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "25"))
	role := c.Query("role")
	q := c.Query("query")

	var verified *bool
	if v := c.Query("verified"); v != "" {
		b := v == "true" || v == "1"
		verified = &b
	}

	items, total, err := h.svc.ListUsers(c.Request.Context(), UserListFilter{
		Query:    q,
		Role:     role,
		Verified: verified,
		Page:     page,
		Limit:    limit,
	})
	if err != nil {
		httpserver.Internal(c, "admin_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "users": items, "total": total, "page": page, "limit": limit})
}

func (h *Handler) createUser(c *gin.Context) {
	var in CreateUserInput
	if !httpserver.BindJSON(c, &in) {
		return
	}
	if roles.IsStaff(strings.ToLower(strings.TrimSpace(in.Role))) {
		if !h.canManageStaff(c) {
			httpserver.WriteError(c, http.StatusForbidden, authz.ErrForbidden)
			return
		}
		// A staff account with no assigned role holds the default admin set.
		if !h.withinDefaultAdmin(c) {
			return
		}
	}
	user, err := h.svc.CreateUser(c.Request.Context(), in)
	switch {
	case err == nil:
		c.JSON(http.StatusCreated, gin.H{"ok": true, "user": user})
	case errors.Is(err, ErrEmailTaken):
		httpserver.WriteError(c, http.StatusConflict, "email_taken")
	case errors.Is(err, ErrInvalid):
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
	default:
		httpserver.Internal(c, "admin_failed")
	}
}

func (h *Handler) getUser(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
		return
	}
	detail, err := h.svc.GetUserDetail(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			httpserver.WriteError(c, http.StatusNotFound, "not_found")
			return
		}
		httpserver.Internal(c, "admin_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "detail": detail})
}

func (h *Handler) updateUser(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
		return
	}
	var in UpdateUserInput
	if !httpserver.BindJSON(c, &in) {
		return
	}
	// The sign-in address and its verified flag control who can reset the
	// password, so changing them is taking over the account: it needs
	// roles:manage like a staff change, and the service ends its sessions.
	accountControl := in.Email != nil || in.EmailVerified != nil
	if !h.canManageStaff(c) {
		staffAccount, err := h.staffTarget(c, id)
		if err != nil {
			httpserver.Internal(c, "admin_failed")
			return
		}
		if in.Role != nil || staffAccount || accountControl {
			httpserver.WriteError(c, http.StatusForbidden, authz.ErrForbidden)
			return
		}
	}
	if in.Role != nil {
		if p, _ := authz.Current(c); p.UserID == id {
			httpserver.WriteError(c, http.StatusForbidden, authz.ErrForbidden)
			return
		}
		// A role change may not reach above the caller: neither the account's
		// current grant nor the one a staff role would give.
		if !h.withinTarget(c, id) {
			return
		}
		if roles.IsStaff(strings.ToLower(strings.TrimSpace(*in.Role))) && !h.withinDefaultAdmin(c) {
			return
		}
	}
	err = h.svc.UpdateUser(c.Request.Context(), id, in)
	switch {
	case err == nil:
		c.JSON(http.StatusOK, gin.H{"ok": true})
	case errors.Is(err, ErrSuperAdminLocked):
		httpserver.WriteError(c, http.StatusForbidden, "protected_account")
	case errors.Is(err, ErrEmailTaken):
		httpserver.WriteError(c, http.StatusConflict, "email_taken")
	case errors.Is(err, ErrNotFound):
		httpserver.WriteError(c, http.StatusNotFound, "not_found")
	default:
		httpserver.Internal(c, "admin_failed")
	}
}

func (h *Handler) deleteUser(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
		return
	}
	if !h.canManageStaff(c) {
		staffAccount, err := h.staffTarget(c, id)
		if err != nil {
			httpserver.Internal(c, "admin_failed")
			return
		}
		if staffAccount {
			httpserver.WriteError(c, http.StatusForbidden, authz.ErrForbidden)
			return
		}
	}
	err = h.svc.DeleteUser(c.Request.Context(), id)
	switch {
	case err == nil:
		c.JSON(http.StatusOK, gin.H{"ok": true})
	case errors.Is(err, ErrSuperAdminLocked):
		httpserver.WriteError(c, http.StatusForbidden, "protected_account")
	case errors.Is(err, ErrNotFound):
		httpserver.WriteError(c, http.StatusNotFound, "not_found")
	case errors.Is(err, ErrUpcoming):
		httpserver.WriteError(c, http.StatusConflict, "has_upcoming_sessions")
	default:
		httpserver.Internal(c, "admin_failed")
	}
}

// Therapists handlers
func (h *Handler) listTherapists(c *gin.Context) {
	if c.Query("queue") == "true" {
		h.listQueue(c)
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "25"))
	status := c.Query("status")
	q := c.Query("query")

	items, total, err := h.svc.ListTherapists(c.Request.Context(), TherapistFilter{
		Query:         q,
		VettingStatus: status,
		Page:          page,
		Limit:         limit,
	})
	if err != nil {
		httpserver.Internal(c, "admin_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "therapists": items, "total": total, "page": page, "limit": limit})
}

func (h *Handler) listQueue(c *gin.Context) {
	items, err := h.svc.Queue(c.Request.Context())
	if err != nil {
		httpserver.Internal(c, "admin_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "therapists": items})
}

func (h *Handler) createTherapist(c *gin.Context) {
	var in CreateTherapistInput
	if !httpserver.BindJSON(c, &in) {
		return
	}
	tp, err := h.svc.CreateTherapist(c.Request.Context(), in)
	switch {
	case err == nil:
		c.JSON(http.StatusCreated, gin.H{"ok": true, "therapist": tp})
	case errors.Is(err, ErrEmailTaken):
		httpserver.WriteError(c, http.StatusConflict, "email_taken")
	case errors.Is(err, ErrInvalid):
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
	default:
		httpserver.Internal(c, "admin_failed")
	}
}

func (h *Handler) getTherapist(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
		return
	}
	tp, err := h.svc.GetTherapistDetail(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			httpserver.WriteError(c, http.StatusNotFound, "not_found")
			return
		}
		httpserver.Internal(c, "admin_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "therapist": tp})
}

func (h *Handler) updateTherapist(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
		return
	}
	var in UpdateTherapistInput
	if !httpserver.BindJSON(c, &in) {
		return
	}
	p, _ := authz.Current(c)
	if err := h.svc.UpdateTherapist(c.Request.Context(), id, in, p.UserID); err != nil {
		if errors.Is(err, ErrNotFound) {
			httpserver.WriteError(c, http.StatusNotFound, "not_found")
			return
		}
		httpserver.Internal(c, "admin_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) setStep(c *gin.Context) {
	var req struct {
		Step    string `json:"step"`
		Outcome string `json:"outcome"`
	}
	if !httpserver.BindJSON(c, &req) {
		return
	}
	p, _ := authz.Current(c)
	err := h.svc.SetStep(c.Request.Context(), c.Param("id"), req.Step, req.Outcome, p.UserID)
	switch {
	case err == nil:
		c.JSON(http.StatusOK, gin.H{"ok": true})
	case errors.Is(err, ErrInvalid):
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
	case errors.Is(err, ErrStepLocked):
		httpserver.WriteError(c, http.StatusConflict, "step_locked")
	case errors.Is(err, ErrSelfReview):
		httpserver.WriteError(c, http.StatusForbidden, "self_review")
	case errors.Is(err, vetting.ErrDocumentsRequired):
		httpserver.WriteError(c, http.StatusConflict, "documents_required")
	case errors.Is(err, vetting.ErrSecondReviewer):
		httpserver.WriteError(c, http.StatusConflict, "second_reviewer_required")
	default:
		httpserver.Internal(c, "admin_failed")
	}
}

func (h *Handler) getStatusHistory(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
		return
	}
	logs, err := h.svc.GetStatusHistory(c.Request.Context(), id)
	if err != nil {
		httpserver.Internal(c, "admin_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "history": logs})
}

func (h *Handler) updateStatus(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
		return
	}
	var in struct {
		ToStatus string `json:"toStatus"`
		Note     string `json:"note"`
	}
	if !httpserver.BindJSON(c, &in) {
		return
	}
	// Status is derived from the vetting steps; this route only adds a note.
	if in.ToStatus != "" {
		httpserver.WriteError(c, http.StatusBadRequest, "status_derived")
		return
	}
	p, _ := authz.Current(c)
	if err := h.svc.AddNote(c.Request.Context(), id, in.Note, p.UserID); err != nil {
		if errors.Is(err, ErrNotFound) {
			httpserver.WriteError(c, http.StatusNotFound, "not_found")
			return
		}
		if errors.Is(err, ErrInvalid) {
			httpserver.WriteError(c, http.StatusBadRequest, "invalid")
			return
		}
		httpserver.Internal(c, "admin_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// Sessions handlers
func (h *Handler) listSessions(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "25"))
	status := c.Query("status")
	pStatus := c.Query("paymentStatus")
	prov := c.Query("paymentProvider")
	q := c.Query("query")

	var clientID, therapistID *uuid.UUID
	if cid, err := uuid.Parse(c.Query("clientId")); err == nil {
		clientID = &cid
	}
	if tid, err := uuid.Parse(c.Query("therapistId")); err == nil {
		therapistID = &tid
	}

	items, total, err := h.svc.ListSessions(c.Request.Context(), SessionFilter{
		ClientID:        clientID,
		TherapistID:     therapistID,
		Status:          status,
		PaymentStatus:   pStatus,
		PaymentProvider: prov,
		Query:           q,
		Page:            page,
		Limit:           limit,
	})
	if err != nil {
		httpserver.Internal(c, "admin_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "sessions": items, "total": total, "page": page, "limit": limit})
}

func (h *Handler) getSession(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
		return
	}
	sess, err := h.svc.GetSessionDetail(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			httpserver.WriteError(c, http.StatusNotFound, "not_found")
			return
		}
		httpserver.Internal(c, "admin_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "session": sess})
}

func (h *Handler) updateSession(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
		return
	}
	var in UpdateSessionInput
	if !httpserver.BindJSON(c, &in) {
		return
	}
	if err := h.svc.UpdateSession(c.Request.Context(), id, in); err != nil {
		if errors.Is(err, ErrNotFound) {
			httpserver.WriteError(c, http.StatusNotFound, "not_found")
			return
		}
		if errors.Is(err, ErrInvalid) {
			httpserver.WriteError(c, http.StatusBadRequest, "invalid")
			return
		}
		if errors.Is(err, ErrInvalidTransition) {
			httpserver.WriteError(c, http.StatusConflict, "invalid_transition")
			return
		}
		httpserver.Internal(c, "admin_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) cancelSession(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	_ = c.ShouldBindJSON(&in)
	if err := h.svc.CancelSession(c.Request.Context(), id, in.Reason); err != nil {
		if errors.Is(err, ErrNotFound) {
			httpserver.WriteError(c, http.StatusNotFound, "not_found")
			return
		}
		httpserver.WriteError(c, http.StatusBadRequest, "cancel_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) refundSession(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	_ = c.ShouldBindJSON(&in)
	if err := h.svc.RefundSession(c.Request.Context(), id, in.Reason); err != nil {
		if errors.Is(err, ErrNotFound) {
			httpserver.WriteError(c, http.StatusNotFound, "not_found")
			return
		}
		if errors.Is(err, billing.ErrGatewayUnavailable) {
			httpserver.WriteError(c, http.StatusBadGateway, "gateway_unavailable")
			return
		}
		if errors.Is(err, ErrRefundUnrecorded) {
			// Money moved: the audit log must still name who did it.
			audit.Always(c)
			httpserver.WriteError(c, http.StatusInternalServerError, "refund_unrecorded")
			return
		}
		httpserver.WriteError(c, http.StatusBadRequest, "refund_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// Calendar & Assignments
func (h *Handler) calendarEvents(c *gin.Context) {
	now := time.Now().UTC()
	start, end := now.AddDate(0, 0, -7), now.AddDate(0, 1, 0)
	if v := c.Query("start"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			httpserver.WriteError(c, http.StatusBadRequest, "invalid")
			return
		}
		start = t
	}
	if v := c.Query("end"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			httpserver.WriteError(c, http.StatusBadRequest, "invalid")
			return
		}
		end = t
	}

	var therapistID *uuid.UUID
	if tid, err := uuid.Parse(c.Query("therapistId")); err == nil {
		therapistID = &tid
	}

	events, err := h.svc.CalendarEvents(c.Request.Context(), start, end, therapistID, c.Query("status"))
	if errors.Is(err, ErrInvalid) {
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
		return
	}
	if err != nil {
		httpserver.Internal(c, "admin_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "events": events})
}

func (h *Handler) setAvailability(c *gin.Context) {
	tid, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
		return
	}
	var in struct {
		Windows []model.Availability `json:"windows"`
	}
	if !httpserver.BindJSON(c, &in) {
		return
	}
	if err := h.svc.SetTherapistAvailability(c.Request.Context(), tid, in.Windows); err != nil {
		httpserver.Internal(c, "admin_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) listAssignments(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "25"))
	q := c.Query("query")
	unassigned := c.Query("unassigned") == "true"

	var tid *uuid.UUID
	if t, err := uuid.Parse(c.Query("therapistId")); err == nil {
		tid = &t
	}

	items, total, err := h.svc.ListAssignments(c.Request.Context(), AssignmentFilter{
		Query:       q,
		TherapistID: tid,
		Unassigned:  unassigned,
		Page:        page,
		Limit:       limit,
	})
	if err != nil {
		httpserver.Internal(c, "admin_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "assignments": items, "total": total, "page": page, "limit": limit})
}

func (h *Handler) assignClient(c *gin.Context) {
	var in struct {
		ClientID    uuid.UUID `json:"clientId"`
		TherapistID uuid.UUID `json:"therapistId"`
	}
	if !httpserver.BindJSON(c, &in) {
		return
	}
	if err := h.svc.AssignClient(c.Request.Context(), in.ClientID, in.TherapistID); err != nil {
		if errors.Is(err, ErrNotFound) {
			httpserver.WriteError(c, http.StatusNotFound, "not_found")
			return
		}
		httpserver.Internal(c, "admin_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// Vouchers & Contracts handlers
func (h *Handler) listContracts(c *gin.Context) {
	list, err := h.svc.ListContracts(c.Request.Context())
	if err != nil {
		httpserver.Internal(c, "admin_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "contracts": list})
}

func (h *Handler) createContract(c *gin.Context) {
	var in CreateContractInput
	if !httpserver.BindJSON(c, &in) {
		return
	}
	contract, err := h.svc.CreateContract(c.Request.Context(), in)
	if err != nil {
		if errors.Is(err, ErrInvalid) {
			httpserver.WriteError(c, http.StatusBadRequest, "invalid")
			return
		}
		httpserver.Internal(c, "admin_failed")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"ok": true, "contract": contract})
}

func (h *Handler) getContract(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
		return
	}
	contract, err := h.svc.GetContract(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			httpserver.WriteError(c, http.StatusNotFound, "not_found")
			return
		}
		httpserver.Internal(c, "admin_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "contract": contract})
}

func (h *Handler) listVouchers(c *gin.Context) {
	var cid *uuid.UUID
	if cId, err := uuid.Parse(c.Query("contractId")); err == nil {
		cid = &cId
	}
	vouchers, err := h.svc.ListVouchers(c.Request.Context(), cid, c.Query("query"))
	if err != nil {
		httpserver.Internal(c, "admin_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "vouchers": vouchers})
}

func (h *Handler) mintVoucher(c *gin.Context) {
	var in MintVoucherInput
	if !httpserver.BindJSON(c, &in) {
		return
	}
	v, err := h.svc.MintVoucher(c.Request.Context(), in)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			httpserver.WriteError(c, http.StatusNotFound, "not_found")
			return
		}
		if errors.Is(err, ErrInvalid) {
			httpserver.WriteError(c, http.StatusBadRequest, "invalid")
			return
		}
		httpserver.Internal(c, "admin_failed")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"ok": true, "voucher": v})
}

func (h *Handler) voidVoucher(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
		return
	}
	if err := h.svc.VoidVoucher(c.Request.Context(), id); err != nil {
		httpserver.Internal(c, "admin_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// ACL & Permissions handlers
func (h *Handler) listPermissions(c *gin.Context) {
	if h.svc.acl == nil {
		c.JSON(http.StatusOK, gin.H{"ok": true, "permissions": []any{}})
		return
	}
	perms, err := h.svc.acl.ListPermissions(c.Request.Context())
	if err != nil {
		httpserver.Internal(c, "admin_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "permissions": perms})
}

func (h *Handler) listRoles(c *gin.Context) {
	if h.svc.acl == nil {
		c.JSON(http.StatusOK, gin.H{"ok": true, "roles": []any{}})
		return
	}
	roles, err := h.svc.acl.ListRoles(c.Request.Context())
	if err != nil {
		httpserver.Internal(c, "admin_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "roles": roles})
}

func (h *Handler) createRole(c *gin.Context) {
	var in struct {
		Name        string   `json:"name"`
		Description *string  `json:"description"`
		Permissions []string `json:"permissions"`
	}
	if !httpserver.BindJSON(c, &in) {
		return
	}
	if h.svc.acl == nil {
		httpserver.WriteError(c, http.StatusBadRequest, "acl_not_configured")
		return
	}
	if !h.withinGrant(c, in.Permissions) {
		return
	}
	role, err := h.svc.acl.CreateRole(c.Request.Context(), in.Name, in.Description, in.Permissions)
	if err != nil {
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"ok": true, "role": role})
}

func (h *Handler) updateRole(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
		return
	}
	var in struct {
		Description *string  `json:"description"`
		Permissions []string `json:"permissions"`
	}
	if !httpserver.BindJSON(c, &in) {
		return
	}
	if h.svc.acl == nil {
		httpserver.WriteError(c, http.StatusBadRequest, "acl_not_configured")
		return
	}
	// The caller may edit only a role they could have made: its current keys
	// and the new ones must all be in their own grant.
	system, current, err := h.svc.acl.RoleGrant(c.Request.Context(), id)
	switch {
	case errors.Is(err, acl.ErrNotFound):
		httpserver.WriteError(c, http.StatusNotFound, "not_found")
		return
	case err != nil:
		httpserver.Internal(c, "admin_failed")
		return
	case system && !h.canOverride(c):
		httpserver.WriteError(c, http.StatusForbidden, "system_role")
		return
	}
	if !h.withinGrant(c, current) || !h.withinGrant(c, in.Permissions) {
		return
	}
	if err := h.svc.acl.UpdateRole(c.Request.Context(), id, in.Description, in.Permissions, system); err != nil {
		if errors.Is(err, acl.ErrSystemRole) {
			httpserver.WriteError(c, http.StatusForbidden, "system_role")
			return
		}
		httpserver.Internal(c, "admin_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// deleteRole removes a custom role nobody holds. As with an edit, the caller
// may remove only a role within their own grant.
func (h *Handler) deleteRole(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
		return
	}
	if h.svc.acl == nil {
		httpserver.WriteError(c, http.StatusBadRequest, "acl_not_configured")
		return
	}
	system, current, err := h.svc.acl.RoleGrant(c.Request.Context(), id)
	switch {
	case errors.Is(err, acl.ErrNotFound):
		httpserver.WriteError(c, http.StatusNotFound, "not_found")
		return
	case err != nil:
		httpserver.Internal(c, "admin_failed")
		return
	case system:
		httpserver.WriteError(c, http.StatusForbidden, "system_role")
		return
	}
	if !h.withinGrant(c, current) {
		return
	}
	switch err := h.svc.acl.DeleteRole(c.Request.Context(), id); {
	case errors.Is(err, acl.ErrRoleInUse):
		httpserver.WriteError(c, http.StatusConflict, "role_in_use")
		return
	case errors.Is(err, acl.ErrSystemRole):
		httpserver.WriteError(c, http.StatusForbidden, "system_role")
		return
	case errors.Is(err, acl.ErrNotFound):
		httpserver.WriteError(c, http.StatusNotFound, "not_found")
		return
	case err != nil:
		httpserver.Internal(c, "admin_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) assignUserRole(c *gin.Context) {
	uid, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
		return
	}
	var in struct {
		RoleID uuid.UUID `json:"roleId"`
	}
	if !httpserver.BindJSON(c, &in) {
		return
	}
	if h.svc.acl == nil {
		httpserver.WriteError(c, http.StatusBadRequest, "acl_not_configured")
		return
	}
	// Only another staff account, never the caller or the protected one, and
	// only a role (and a current grant) within the caller's own.
	if p, _ := authz.Current(c); p.UserID == uid {
		httpserver.WriteError(c, http.StatusForbidden, authz.ErrForbidden)
		return
	}
	role, err := h.svc.RoleOf(c.Request.Context(), uid)
	switch {
	case errors.Is(err, ErrNotFound):
		httpserver.WriteError(c, http.StatusNotFound, "not_found")
		return
	case err != nil:
		httpserver.Internal(c, "admin_failed")
		return
	case roles.IsProtected(role):
		httpserver.WriteError(c, http.StatusForbidden, "protected_account")
		return
	case !roles.IsStaff(role):
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
		return
	}
	_, granted, err := h.svc.acl.RoleGrant(c.Request.Context(), in.RoleID)
	if errors.Is(err, acl.ErrNotFound) {
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
		return
	}
	if err != nil {
		httpserver.Internal(c, "admin_failed")
		return
	}
	if !h.withinGrant(c, granted) || !h.withinTarget(c, uid) {
		return
	}
	if err := h.svc.acl.AssignUserRole(c.Request.Context(), uid, in.RoleID); err != nil {
		httpserver.Internal(c, "admin_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// grantOf is the set of keys a user holds, from the same checker the gates use.
func (h *Handler) grantOf(c *gin.Context, userID uuid.UUID) (map[string]bool, bool) {
	lister, ok := h.perms.(permissionLister)
	if !ok {
		return nil, false
	}
	perms, err := lister.UserPermissions(c.Request.Context(), userID, "")
	if err != nil {
		return nil, false
	}
	held := make(map[string]bool, len(perms))
	for _, k := range perms {
		held[k] = true
	}
	return held, true
}

// withinGrant answers 403 beyond_grant unless the caller holds every key.
// roles:manage hands out only what its holder already has (audit, phase 10).
func (h *Handler) withinGrant(c *gin.Context, keys []string) bool {
	p, _ := authz.Current(c)
	held, ok := h.grantOf(c, p.UserID)
	if !ok {
		httpserver.Internal(c, "admin_failed")
		return false
	}
	for _, k := range keys {
		if !held[k] {
			httpserver.WriteError(c, http.StatusForbidden, "beyond_grant")
			return false
		}
	}
	return true
}

// withinTarget refuses a change to an account that holds more than the caller.
func (h *Handler) withinTarget(c *gin.Context, target uuid.UUID) bool {
	theirs, ok := h.grantOf(c, target)
	if !ok {
		httpserver.Internal(c, "admin_failed")
		return false
	}
	keys := make([]string, 0, len(theirs))
	for k := range theirs {
		keys = append(keys, k)
	}
	return h.withinGrant(c, keys)
}

// withinDefaultAdmin refuses making a staff account (which holds the default
// admin set until a role is assigned) unless the caller holds that whole set.
func (h *Handler) withinDefaultAdmin(c *gin.Context) bool {
	if h.svc.acl == nil {
		httpserver.Internal(c, "admin_failed")
		return false
	}
	keys, err := h.svc.acl.DefaultAdminPermissions(c.Request.Context())
	if err != nil {
		httpserver.Internal(c, "admin_failed")
		return false
	}
	return h.withinGrant(c, keys)
}

// permissionLister is the part of the ACL service that lists a caller's grant.
type permissionLister interface {
	UserPermissions(ctx context.Context, userID uuid.UUID, role string) ([]string, error)
}

// myPermissions lists the caller's grant from the same checker the route
// gates use, so the web app never shows a page the API would refuse.
func (h *Handler) myPermissions(c *gin.Context) {
	p, _ := authz.Current(c)
	lister, ok := h.perms.(permissionLister)
	if !ok {
		c.JSON(http.StatusOK, gin.H{"ok": true, "permissions": []any{}, "role": p.Role})
		return
	}
	perms, err := lister.UserPermissions(c.Request.Context(), p.UserID, p.Role)
	if err != nil {
		httpserver.Internal(c, "admin_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "permissions": perms, "role": p.Role})
}
