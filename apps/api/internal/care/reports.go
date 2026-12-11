package care

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/domain/messaging"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/notify"
	"github.com/ronas/api/internal/platform/validate"
	"github.com/ronas/api/internal/safety"
	"gorm.io/gorm"
)

// ReportView is a client's own report, decrypted for its author.
type ReportView struct {
	ID            string `json:"id"`
	Category      string `json:"category"`
	Subject       string `json:"subject"`
	Body          string `json:"body"`
	Status        string `json:"status"`
	CrisisFlagged bool   `json:"crisisFlagged"`
	CreatedAt     string `json:"createdAt"`
}

// ReportInput is POST /reports. BookingID is optional.
type ReportInput struct {
	Category  string
	Subject   string
	Body      string
	BookingID *string
}

// Reports lists the caller's own reports, newest first.
func (s *Service) Reports(ctx context.Context, userID uuid.UUID) ([]ReportView, error) {
	client, err := s.clientByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	var rows []model.ClientReport
	if err := s.db.WithContext(ctx).Where("client_id = ?", client.ID).Order("created_at DESC, id DESC").Find(&rows).Error; err != nil {
		return nil, s.store("reports_list", err)
	}
	out := make([]ReportView, len(rows))
	for i, r := range rows {
		subject, err := s.open(r.SubjectEncrypted)
		if err != nil {
			return nil, err
		}
		body, err := s.open(r.BodyEncrypted)
		if err != nil {
			return nil, err
		}
		out[i] = ReportView{
			ID: r.ID.String(), Category: r.Category, Subject: subject, Body: body, Status: r.Status,
			CrisisFlagged: r.CrisisFlagged, CreatedAt: rfc3339(r.CreatedAt),
		}
	}
	return out, nil
}

// SubmitReport files a report. The text is screened for crisis language, which
// fails open and only sets the flag; it never blocks the insert. Subject and
// body are stored encrypted. A booking id that is not the reporter's is stored
// as null and the report is still filed. Five reports in the trailing 24 hours
// is the cap. The cap is checked again under a per-client lock, so a burst of
// requests cannot slip past it. The care team is told by reference only.
func (s *Service) SubmitReport(ctx context.Context, userID uuid.UUID, in ReportInput) (bool, error) {
	subject, body := validate.Trim(in.Subject), validate.Trim(in.Body)
	if !validate.OneOf(in.Category, ReportCategories) ||
		!inRunes(subject, MinSubjectRunes, MaxSubjectRunes) || !inRunes(body, MinReportRunes, MaxMessageRunes) {
		return false, ErrInvalid
	}
	var bookingID *uuid.UUID
	if in.BookingID != nil {
		id, err := uuid.Parse(*in.BookingID)
		if err != nil {
			return false, ErrInvalid
		}
		bookingID = &id
	}
	client, err := s.clientByUser(ctx, userID)
	if err != nil {
		return false, err
	}
	// An early check spares the classifier a call for a client already at the cap.
	if n, err := s.recentReports(s.db.WithContext(ctx), client.ID); err != nil {
		return false, err
	} else if n >= MaxReportsPerDay {
		return false, ErrTooMany
	}
	if bookingID != nil {
		var owned int64
		if err := s.db.WithContext(ctx).Model(&model.Booking{}).Where("id = ? AND client_id = ?", *bookingID, client.ID).Count(&owned).Error; err != nil {
			return false, s.store("report_booking", err)
		}
		if owned == 0 {
			bookingID = nil
		}
	}
	crisis := messaging.DetectCrisisLanguage(ctx, subject+"\n"+body, s.opts.AnthropicKey, s.opts.ClassifierModel, s.opts.Classifier)
	sealedSubject, err := s.seal(subject)
	if err != nil {
		return false, err
	}
	sealedBody, err := s.seal(body)
	if err != nil {
		return false, err
	}
	now := s.now()
	report := model.ClientReport{
		ID: uuid.New(), ClientID: client.ID, Category: in.Category, BookingID: bookingID,
		SubjectEncrypted: sealedSubject, BodyEncrypted: sealedBody, CrisisFlagged: crisis,
		Status: "open", CreatedAt: now, UpdatedAt: now,
	}
	capped := false
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lock(tx, "reports", client.ID); err != nil {
			return err
		}
		n, err := s.recentReports(tx, client.ID)
		if err != nil {
			return err
		}
		if n >= MaxReportsPerDay {
			capped = true
			return nil
		}
		return tx.Create(&report).Error
	})
	if err != nil {
		return false, s.store("report_insert", err)
	}
	if capped {
		return false, ErrTooMany
	}
	if crisis && s.opts.Safety != nil {
		s.opts.Safety.Raise(ctx, safety.SourceReport, report.ID, client.ID)
	}
	s.send(ctx, func(ctx context.Context) error {
		return s.notifier.NotifyReportFiled(ctx, notify.ReportFiled{
			ReportID: report.ID.String(), Category: report.Category, CrisisFlagged: crisis,
		})
	})
	return crisis, nil
}

// recentReports counts the client's reports in the trailing 24 hours.
func (s *Service) recentReports(tx *gorm.DB, clientID uuid.UUID) (int64, error) {
	var n int64
	err := tx.Model(&model.ClientReport{}).
		Where("client_id = ? AND created_at >= ?", clientID, s.now().Add(-24*time.Hour)).Count(&n).Error
	if err != nil {
		return 0, s.store("report_count", err)
	}
	return n, nil
}
