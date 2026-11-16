package admin

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/ronas/api/internal/billing"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/platform/authz"
	"github.com/ronas/api/internal/platform/httpserver"
)

// Handler is the comprehensive admin management HTTP API.
type Handler struct {
	svc   *Service
	parse authz.AccessParser
}

// NewHandler binds the service and the access-token parser.
func NewHandler(svc *Service, parse authz.AccessParser) *Handler {
	return &Handler{svc: svc, parse: parse}
}

// Mount registers all admin management routes.
func (h *Handler) Mount(r *gin.Engine) {
	adm := r.Group("/api/v1/admin")
	adm.Use(httpserver.NoStore, authz.RequireAdmin(h.parse))

	// Overview
	adm.GET("/overview", h.overview)

	// Users CRUD
	adm.GET("/users", h.listUsers)
	adm.POST("/users", h.createUser)
	adm.GET("/users/:id", h.getUser)
	adm.PATCH("/users/:id", h.updateUser)
	adm.DELETE("/users/:id", h.deleteUser)

	// Therapists CRUD & Vetting
	adm.GET("/therapists", h.listTherapists)
	adm.GET("/therapists/queue", h.listQueue)
	adm.POST("/therapists", h.createTherapist)
	adm.GET("/therapists/:id", h.getTherapist)
	adm.PATCH("/therapists/:id", h.updateTherapist)
	adm.POST("/therapists/:id/vetting", h.setStep)
	adm.GET("/therapists/:id/status-history", h.getStatusHistory)
	adm.POST("/therapists/:id/status", h.updateStatus)

	// Sessions & Orders CRUD with Stripe Refund
	adm.GET("/sessions", h.listSessions)
	adm.GET("/sessions/:id", h.getSession)
	adm.PATCH("/sessions/:id", h.updateSession)
	adm.POST("/sessions/:id/cancel", h.cancelSession)
	adm.POST("/sessions/:id/refund", h.refundSession)

	// Calendar & Assignments
	adm.GET("/calendar/events", h.calendarEvents)
	adm.PUT("/calendar/therapists/:id/availability", h.setAvailability)
	adm.GET("/assignments", h.listAssignments)
	adm.POST("/assignments", h.assignClient)

	// Voucher & Contract Ecosystem
	adm.GET("/voucher-contracts", h.listContracts)
	adm.POST("/voucher-contracts", h.createContract)
	adm.GET("/voucher-contracts/:id", h.getContract)
	adm.GET("/vouchers", h.listVouchers)
	adm.POST("/vouchers", h.mintVoucher)
	adm.POST("/vouchers/:id/void", h.voidVoucher)

	// ACL & Permissions
	adm.GET("/permissions", h.listPermissions)
	adm.GET("/roles", h.listRoles)
	adm.POST("/roles", h.createRole)
	adm.PUT("/roles/:id", h.updateRole)
	adm.POST("/users/:id/role", h.assignUserRole)
	adm.GET("/me/permissions", h.myPermissions)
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
	err = h.svc.DeleteUser(c.Request.Context(), id)
	switch {
	case err == nil:
		c.JSON(http.StatusOK, gin.H{"ok": true})
	case errors.Is(err, ErrSuperAdminLocked):
		httpserver.WriteError(c, http.StatusForbidden, "protected_account")
	case errors.Is(err, ErrNotFound):
		httpserver.WriteError(c, http.StatusNotFound, "not_found")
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
	if err := h.svc.UpdateTherapist(c.Request.Context(), id, in); err != nil {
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
	err := h.svc.SetStep(c.Request.Context(), c.Param("id"), req.Step, req.Outcome)
	switch {
	case err == nil:
		c.JSON(http.StatusOK, gin.H{"ok": true})
	case errors.Is(err, ErrInvalid):
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
	case errors.Is(err, ErrStepLocked):
		httpserver.WriteError(c, http.StatusConflict, "step_locked")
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
		Stage    string  `json:"stage"`
		ToStatus string  `json:"toStatus"`
		Note     *string `json:"note"`
	}
	if !httpserver.BindJSON(c, &in) {
		return
	}
	p, _ := authz.Current(c)
	if err := h.svc.UpdateTherapistStatus(c.Request.Context(), id, in.Stage, in.ToStatus, in.Note, p.UserID); err != nil {
		if errors.Is(err, ErrNotFound) {
			httpserver.WriteError(c, http.StatusNotFound, "not_found")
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
		httpserver.WriteError(c, http.StatusBadRequest, "refund_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// Calendar & Assignments
func (h *Handler) calendarEvents(c *gin.Context) {
	startStr := c.DefaultQuery("start", time.Now().UTC().AddDate(0, 0, -7).Format(time.RFC3339))
	endStr := c.DefaultQuery("end", time.Now().UTC().AddDate(0, 1, 0).Format(time.RFC3339))
	start, _ := time.Parse(time.RFC3339, startStr)
	end, _ := time.Parse(time.RFC3339, endStr)

	var therapistID *uuid.UUID
	if tid, err := uuid.Parse(c.Query("therapistId")); err == nil {
		therapistID = &tid
	}

	events, err := h.svc.CalendarEvents(c.Request.Context(), start, end, therapistID)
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
	if err := h.svc.acl.UpdateRole(c.Request.Context(), id, in.Description, in.Permissions); err != nil {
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
	if err := h.svc.acl.AssignUserRole(c.Request.Context(), uid, in.RoleID); err != nil {
		httpserver.Internal(c, "admin_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) myPermissions(c *gin.Context) {
	p, _ := authz.Current(c)
	if h.svc.acl == nil {
		c.JSON(http.StatusOK, gin.H{"ok": true, "permissions": []any{}})
		return
	}
	perms, err := h.svc.acl.UserPermissions(c.Request.Context(), p.UserID, p.Role)
	if err != nil {
		httpserver.Internal(c, "admin_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "permissions": perms, "role": p.Role})
}
