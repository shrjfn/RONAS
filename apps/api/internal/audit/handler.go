package audit

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/ronas/api/internal/platform/authz"
	"github.com/ronas/api/internal/platform/httpserver"
	"gorm.io/gorm"
)

// PermRead is the permission that reads the audit log.
const PermRead = "audit:read"

// PageSize is how many rows one page of the log returns.
const PageSize = 100

// Handler serves GET /api/v1/admin/audit.
type Handler struct {
	db    *gorm.DB
	parse authz.AccessParser
	perms authz.PermissionChecker
}

// NewHandler binds the database, the token parser, and the permission checker.
func NewHandler(db *gorm.DB, parse authz.AccessParser, perms authz.PermissionChecker) *Handler {
	return &Handler{db: db, parse: parse, perms: perms}
}

// Mount registers the route.
func (h *Handler) Mount(r *gin.Engine) {
	r.GET("/api/v1/admin/audit", httpserver.NoStore, authz.RequirePermission(h.parse, h.perms, PermRead), h.list)
}

// Entry is one audit row as staff see it.
type Entry struct {
	ID              uuid.UUID  `json:"id"`
	ActorName       string     `json:"actorName"`
	ActorEmail      string     `json:"actorEmail"`
	Action          string     `json:"action"`
	Detail          *string    `json:"detail"`
	SubjectID       *uuid.UUID `json:"subjectId"`
	SubjectClientID *uuid.UUID `json:"subjectClientId"`
	CreatedAt       time.Time  `json:"createdAt"`
}

// list returns the newest rows of both logs first: reads of client records
// (audit_logs) and staff actions (admin_actions). ?before=<RFC3339> pages
// back, ?actor=<id>, ?subject=<id> and ?action=<one of the actions> narrow
// the list.
func (h *Handler) list(c *gin.Context) {
	where := []string{"TRUE"}
	args := []any{}
	if v := c.Query("before"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			httpserver.WriteError(c, http.StatusBadRequest, "invalid")
			return
		}
		where = append(where, "a.created_at < ?")
		args = append(args, t)
	}
	if v := c.Query("actor"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			httpserver.WriteError(c, http.StatusBadRequest, "invalid")
			return
		}
		where = append(where, "a.actor_user_id = ?")
		args = append(args, id)
	}
	if v := c.Query("subject"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			httpserver.WriteError(c, http.StatusBadRequest, "invalid")
			return
		}
		where = append(where, "(a.subject_id = ? OR a.subject_client_id = ?)")
		args = append(args, id, id)
	}
	if v := c.Query("action"); v != "" {
		switch v {
		case Override, Mutation, DocumentRead, MessagesRead, ProgressView:
		default:
			httpserver.WriteError(c, http.StatusBadRequest, "invalid")
			return
		}
		where = append(where, "a.action = ?")
		args = append(args, v)
	}
	args = append(args, PageSize)
	entries := []Entry{}
	err := h.db.WithContext(c.Request.Context()).Raw(`
SELECT a.id, u.name AS actor_name, u.email AS actor_email, a.action, a.detail, a.subject_id,
       a.subject_client_id, a.created_at
FROM (
    SELECT id, actor_user_id, action, detail, NULL::uuid AS subject_id, subject_client_id, created_at FROM audit_logs
    UNION ALL
    SELECT id, actor_user_id, action, detail, subject_id, NULL::uuid AS subject_client_id, created_at FROM admin_actions
) AS a
JOIN "user" AS u ON u.id = a.actor_user_id
WHERE `+strings.Join(where, " AND ")+`
ORDER BY a.created_at DESC, a.id
LIMIT ?`, args...).Scan(&entries).Error
	if err != nil {
		httpserver.Internal(c, "audit_failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "entries": entries, "pageSize": PageSize})
}
