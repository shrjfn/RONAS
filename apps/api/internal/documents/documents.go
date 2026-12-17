// Package documents holds the files a therapist gives for vetting (audit G-10):
// a licence, identity, qualifications, insurance. The bytes are encrypted at
// rest; staff with therapists:vet read them, and every read is audited.
package documents

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/audit"
	"github.com/ronas/api/internal/domain/vetting"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/platform/crypto"
	"gorm.io/gorm"
)

const (
	// MaxBytes is the largest file accepted. nginx allows a little more on the
	// upload route for the multipart envelope.
	MaxBytes = 5 << 20
	// MaxPerTherapist bounds how many files one therapist may keep.
	MaxPerTherapist = 20
	// KindLicense is the document credentials cannot pass without.
	KindLicense = "license"
)

// Kinds are the document kinds a therapist may upload.
var Kinds = []string{KindLicense, "identity", "qualification", "insurance", "other"}

var allowedTypes = map[string]bool{"application/pdf": true, "image/jpeg": true, "image/png": true}

var (
	ErrInvalid   = errors.New("invalid")
	ErrNoProfile = errors.New("no_profile")
	ErrNotFound  = errors.New("not_found")
	ErrTooLarge  = errors.New("too_large")
	ErrFileType  = errors.New("unsupported_type")
	ErrTooMany   = errors.New("too_many_documents")
	ErrLocked    = errors.New("locked")
	ErrStore     = errors.New("store")
)

// Document is a file's description, never its bytes.
type Document struct {
	ID          uuid.UUID `json:"id"`
	Kind        string    `json:"kind"`
	FileName    string    `json:"fileName"`
	ContentType string    `json:"contentType"`
	SizeBytes   int32     `json:"sizeBytes"`
	SHA256      string    `json:"sha256"`
	CreatedAt   string    `json:"createdAt"`
}

// File is a document with its decrypted bytes.
type File struct {
	Document
	Data []byte
}

// Service stores and reads therapist documents.
type Service struct {
	db     *gorm.DB
	cipher *crypto.Cipher
	log    *slog.Logger
	now    func() time.Time
}

// New binds the collaborators. now nil means time.Now.
func New(db *gorm.DB, cipher *crypto.Cipher, log *slog.Logger, now func() time.Time) *Service {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	if now == nil {
		now = time.Now
	}
	return &Service{db: db, cipher: cipher, log: log, now: now}
}

func describe(d model.TherapistDocument) Document {
	return Document{
		ID: d.ID, Kind: d.Kind, FileName: d.FileName, ContentType: d.ContentType,
		SizeBytes: d.SizeBytes, SHA256: d.SHA256, CreatedAt: d.CreatedAt.UTC().Format(time.RFC3339),
	}
}

// cleanName keeps the last path element, drops control and quote characters,
// and bounds the length. An empty result becomes "document".
func cleanName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, `\`, "/"))
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '"' || r == '/' {
			return -1
		}
		return r
	}, strings.TrimSpace(name))
	if r := []rune(name); len(r) > 120 {
		name = string(r[:120])
	}
	if name == "" || name == "." {
		return "document"
	}
	return name
}

func (s *Service) profileOf(ctx context.Context, userID uuid.UUID) (model.TherapistProfile, error) {
	var p model.TherapistProfile
	err := s.db.WithContext(ctx).Where("user_id = ?", userID).Take(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return p, ErrNoProfile
	}
	if err != nil {
		return p, s.fail(err)
	}
	return p, nil
}

// Upload stores one file for the therapist behind userID. The type comes from
// the bytes, never from the name or the client's header.
func (s *Service) Upload(ctx context.Context, userID uuid.UUID, kind, fileName string, data []byte) (Document, error) {
	if !oneOf(kind, Kinds) || len(data) == 0 {
		return Document{}, ErrInvalid
	}
	if len(data) > MaxBytes {
		return Document{}, ErrTooLarge
	}
	contentType := http.DetectContentType(data)
	if i := strings.IndexByte(contentType, ';'); i >= 0 {
		contentType = contentType[:i]
	}
	if !allowedTypes[contentType] {
		return Document{}, ErrFileType
	}
	profile, err := s.profileOf(ctx, userID)
	if err != nil {
		return Document{}, err
	}
	return s.store(ctx, profile.ID, userID, kind, fileName, contentType, data, true, nil)
}

// UploadFor stores a file on a therapist's profile for the super admin, who
// is not held to MaxPerTherapist (the file size and type rules still apply).
// The override audit row, with the reason, commits with the file.
func (s *Service) UploadFor(ctx context.Context, actor, therapistID uuid.UUID, kind, fileName string, data []byte,
	record func(tx *gorm.DB, doc model.TherapistDocument) error) (Document, error) {
	if !oneOf(kind, Kinds) || len(data) == 0 {
		return Document{}, ErrInvalid
	}
	if len(data) > MaxBytes {
		return Document{}, ErrTooLarge
	}
	contentType := http.DetectContentType(data)
	if i := strings.IndexByte(contentType, ';'); i >= 0 {
		contentType = contentType[:i]
	}
	if !allowedTypes[contentType] {
		return Document{}, ErrFileType
	}
	var n int64
	if err := s.db.WithContext(ctx).Model(&model.TherapistProfile{}).Where("id = ?", therapistID).Count(&n).Error; err != nil {
		return Document{}, s.fail(err)
	}
	if n == 0 {
		return Document{}, ErrNoProfile
	}
	return s.store(ctx, therapistID, actor, kind, fileName, contentType, data, false, record)
}

// store seals and saves one checked file. With capped, the per-therapist cap
// holds; record, when set, runs in the same transaction.
func (s *Service) store(ctx context.Context, therapistID, uploader uuid.UUID, kind, fileName, contentType string, data []byte,
	capped bool, record func(tx *gorm.DB, doc model.TherapistDocument) error) (Document, error) {
	sealed, err := s.cipher.Encrypt(string(data))
	if err != nil {
		return Document{}, s.fail(err)
	}
	sum := sha256.Sum256(data)
	row := model.TherapistDocument{
		ID: uuid.New(), TherapistID: therapistID, Kind: kind, FileName: cleanName(fileName),
		ContentType: contentType, SizeBytes: int32(len(data)), SHA256: hex.EncodeToString(sum[:]),
		DataEncrypted: sealed, UploadedByUserID: &uploader, CreatedAt: s.now().UTC(),
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Serialize uploads per therapist so the cap holds under concurrency.
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "therapist_documents:"+therapistID.String()).Error; err != nil {
			return err
		}
		if capped {
			var n int64
			if err := tx.Model(&model.TherapistDocument{}).Where("therapist_id = ?", therapistID).Count(&n).Error; err != nil {
				return err
			}
			if n >= MaxPerTherapist {
				return ErrTooMany
			}
		}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		if record != nil {
			return record(tx, row)
		}
		return nil
	})
	if errors.Is(err, ErrTooMany) {
		return Document{}, ErrTooMany
	}
	if err != nil {
		return Document{}, s.fail(err)
	}
	return describe(row), nil
}

// Mine lists the caller's own documents.
func (s *Service) Mine(ctx context.Context, userID uuid.UUID) ([]Document, error) {
	profile, err := s.profileOf(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.List(ctx, profile.ID)
}

// List describes a therapist profile's documents, newest first.
func (s *Service) List(ctx context.Context, therapistID uuid.UUID) ([]Document, error) {
	var rows []model.TherapistDocument
	if err := s.db.WithContext(ctx).Omit("data_encrypted").Where("therapist_id = ?", therapistID).
		Order("created_at DESC, id").Find(&rows).Error; err != nil {
		return nil, s.fail(err)
	}
	out := make([]Document, len(rows))
	for i, r := range rows {
		out[i] = describe(r)
	}
	return out, nil
}

// Delete removes one of the caller's documents. Once credentials have passed,
// the files they passed on stay: the therapist asks staff instead.
func (s *Service) Delete(ctx context.Context, userID, docID uuid.UUID) error {
	profile, err := s.profileOf(ctx, userID)
	if err != nil {
		return err
	}
	if profile.VettingCredentials == vetting.StepPassed {
		return ErrLocked
	}
	res := s.db.WithContext(ctx).Where("id = ? AND therapist_id = ?", docID, profile.ID).Delete(&model.TherapistDocument{})
	if res.Error != nil {
		return s.fail(res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// Open decrypts one document for a reviewer and records the read in the
// same transaction, so there is no read without an audit row.
func (s *Service) Open(ctx context.Context, actor, therapistID, docID uuid.UUID) (File, error) {
	var out File
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row model.TherapistDocument
		if err := tx.Where("id = ? AND therapist_id = ?", docID, therapistID).Take(&row).Error; err != nil {
			return err
		}
		plain, err := s.cipher.Decrypt(row.DataEncrypted)
		if err != nil {
			return err
		}
		if err := audit.Admin(tx, actor, audit.DocumentRead, row.ID, s.now().UTC()); err != nil {
			return err
		}
		out = File{Document: describe(row), Data: []byte(plain)}
		return nil
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return File{}, ErrNotFound
	}
	if err != nil {
		return File{}, s.fail(err)
	}
	return out, nil
}

// HasLicense reports whether a therapist profile has a licence document. The
// vetting step that checks credentials calls it inside its own transaction.
func HasLicense(tx *gorm.DB, therapistID uuid.UUID) (bool, error) {
	var n int64
	err := tx.Model(&model.TherapistDocument{}).Where("therapist_id = ? AND kind = ?", therapistID, KindLicense).Count(&n).Error
	return n > 0, err
}

func oneOf(v string, set []string) bool {
	for _, s := range set {
		if v == s {
			return true
		}
	}
	return false
}

func (s *Service) fail(err error) error {
	_ = err // a cause can echo a file name; only the stable code is logged
	s.log.Error("documents", slog.String("code", "documents_store_failed"))
	return ErrStore
}
