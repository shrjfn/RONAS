package documents

import (
	"errors"
	"io"
	"mime"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/ronas/api/internal/platform/authz"
	"github.com/ronas/api/internal/platform/httpserver"
)

// PermVet is the permission that reads vetting documents.
const PermVet = "therapists:vet"

// Handler serves the therapist's own document routes and the reviewer's.
type Handler struct {
	svc   *Service
	parse authz.AccessParser
	perms authz.PermissionChecker
}

// NewHandler binds the service, the token parser, and the permission checker.
func NewHandler(svc *Service, parse authz.AccessParser, perms authz.PermissionChecker) *Handler {
	return &Handler{svc: svc, parse: parse, perms: perms}
}

// Mount registers:
//
//	GET    /api/v1/therapist/documents                       the caller's files
//	POST   /api/v1/therapist/documents                       multipart: kind, file
//	DELETE /api/v1/therapist/documents/:docId                before credentials pass
//	GET    /api/v1/admin/therapists/:id/documents            therapists:vet
//	GET    /api/v1/admin/therapists/:id/documents/:docId     therapists:vet, audited
func (h *Handler) Mount(r *gin.Engine) {
	th := r.Group("/api/v1/therapist/documents", httpserver.NoStore, authz.RequireTherapist(h.parse))
	th.GET("", h.mine)
	th.POST("", h.upload)
	th.DELETE("/:docId", h.remove)

	vet := authz.RequirePermission(h.parse, h.perms, PermVet)
	adm := r.Group("/api/v1/admin/therapists/:id/documents", httpserver.NoStore, vet)
	adm.GET("", h.list)
	adm.GET("/:docId", h.download)
}

func (h *Handler) mine(c *gin.Context) {
	p, _ := authz.Current(c)
	docs, err := h.svc.Mine(c.Request.Context(), p.UserID)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "documents": docs, "kinds": Kinds, "maxBytes": MaxBytes})
}

func (h *Handler) upload(c *gin.Context) {
	p, _ := authz.Current(c)
	// The envelope may be a little larger than the file itself.
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, MaxBytes+64<<10)
	fh, err := c.FormFile("file")
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			httpserver.WriteError(c, http.StatusRequestEntityTooLarge, "too_large")
			return
		}
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
		return
	}
	if fh.Size > MaxBytes {
		httpserver.WriteError(c, http.StatusRequestEntityTooLarge, "too_large")
		return
	}
	f, err := fh.Open()
	if err != nil {
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxBytes+1))
	if err != nil {
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
		return
	}
	doc, err := h.svc.Upload(c.Request.Context(), p.UserID, c.PostForm("kind"), fh.Filename, data)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"ok": true, "document": doc})
}

func (h *Handler) remove(c *gin.Context) {
	p, _ := authz.Current(c)
	id, err := uuid.Parse(c.Param("docId"))
	if err != nil {
		httpserver.WriteError(c, http.StatusNotFound, "not_found")
		return
	}
	if err := h.svc.Delete(c.Request.Context(), p.UserID, id); err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *Handler) list(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpserver.WriteError(c, http.StatusNotFound, "not_found")
		return
	}
	docs, err := h.svc.List(c.Request.Context(), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "documents": docs})
}

func (h *Handler) download(c *gin.Context) {
	p, _ := authz.Current(c)
	therapistID, err1 := uuid.Parse(c.Param("id"))
	docID, err2 := uuid.Parse(c.Param("docId"))
	if err1 != nil || err2 != nil {
		httpserver.WriteError(c, http.StatusNotFound, "not_found")
		return
	}
	file, err := h.svc.Open(c.Request.Context(), p.UserID, therapistID, docID)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": file.FileName}))
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Security-Policy", "default-src 'none'; sandbox")
	c.Data(http.StatusOK, file.ContentType, file.Data)
}

func (h *Handler) fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrInvalid):
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
	case errors.Is(err, ErrNoProfile):
		httpserver.WriteError(c, http.StatusNotFound, "no_profile")
	case errors.Is(err, ErrNotFound):
		httpserver.WriteError(c, http.StatusNotFound, "not_found")
	case errors.Is(err, ErrTooLarge):
		httpserver.WriteError(c, http.StatusRequestEntityTooLarge, "too_large")
	case errors.Is(err, ErrFileType):
		httpserver.WriteError(c, http.StatusUnsupportedMediaType, "unsupported_type")
	case errors.Is(err, ErrTooMany):
		httpserver.WriteError(c, http.StatusConflict, "too_many_documents")
	case errors.Is(err, ErrLocked):
		httpserver.WriteError(c, http.StatusConflict, "locked")
	default:
		httpserver.Internal(c, "documents_failed")
	}
}
