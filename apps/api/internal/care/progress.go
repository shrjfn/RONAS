package care

import (
	"context"
	"errors"
	"github.com/ronas/api/internal/domain/vetting"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/audit"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/platform/validate"
	"gorm.io/gorm"
)

// MoodView is one check-in. Note is decrypted, or nil when none was written.
type MoodView struct {
	ID        string  `json:"id"`
	Score     int32   `json:"score"`
	Note      *string `json:"note"`
	CreatedAt string  `json:"createdAt"`
}

// GoalView is one goal with its decrypted title.
type GoalView struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Status    string `json:"status"`
	CreatedAt string `json:"createdAt"`
}

// Progress is a client's moods and goals.
type Progress struct {
	Moods []MoodView
	Goals []GoalView
}

// SharedProgress is the therapist's view of a client who opted in.
type SharedProgress struct {
	ClientName string
	Progress
}

// ClientListing is one client who selected a therapist.
type ClientListing struct {
	ClientID string `json:"clientId"`
	Name     string `json:"name"`
	Sharing  bool   `json:"sharing"`
}

// progressClient finds the caller's profile. A missing profile is unauthorized,
// not no_profile, because the source's requireClient answers both the same.
func (s *Service) progressClient(ctx context.Context, userID uuid.UUID) (model.ClientProfile, error) {
	p, err := s.clientByUser(ctx, userID)
	if errors.Is(err, ErrNoProfile) {
		return p, ErrUnauthorized
	}
	return p, err
}

func (s *Service) moods(tx *gorm.DB, clientID uuid.UUID) ([]MoodView, error) {
	since := s.now().Add(-moodDays * 24 * time.Hour)
	var rows []model.MoodEntry
	if err := tx.Where("client_id = ? AND created_at >= ?", clientID, since).
		Order("created_at DESC, id DESC").Limit(moodLimit).Find(&rows).Error; err != nil {
		return nil, s.store("moods_list", err)
	}
	out := make([]MoodView, len(rows))
	for i, r := range rows {
		v := MoodView{ID: r.ID.String(), Score: r.Score, CreatedAt: rfc3339(r.CreatedAt)}
		if r.NoteEncrypted != nil {
			note, err := s.open(*r.NoteEncrypted)
			if err != nil {
				return nil, err
			}
			v.Note = &note
		}
		out[i] = v
	}
	return out, nil
}

func (s *Service) goals(tx *gorm.DB, clientID uuid.UUID) ([]GoalView, error) {
	var rows []model.Goal
	if err := tx.Where("client_id = ?", clientID).Order("created_at DESC, id DESC").Find(&rows).Error; err != nil {
		return nil, s.store("goals_list", err)
	}
	out := make([]GoalView, len(rows))
	for i, r := range rows {
		title, err := s.open(r.TitleEncrypted)
		if err != nil {
			return nil, err
		}
		out[i] = GoalView{ID: r.ID.String(), Title: title, Status: r.Status, CreatedAt: rfc3339(r.CreatedAt)}
	}
	return out, nil
}

func (s *Service) progressOf(tx *gorm.DB, clientID uuid.UUID) (Progress, error) {
	moods, err := s.moods(tx, clientID)
	if err != nil {
		return Progress{}, err
	}
	goals, err := s.goals(tx, clientID)
	if err != nil {
		return Progress{}, err
	}
	return Progress{Moods: moods, Goals: goals}, nil
}

// Progress is the client's own moods and goals. It writes no audit row: the
// owner reading their own record is not an access by someone else.
func (s *Service) Progress(ctx context.Context, userID uuid.UUID) (Progress, error) {
	client, err := s.progressClient(ctx, userID)
	if err != nil {
		return Progress{}, err
	}
	return s.progressOf(s.db.WithContext(ctx), client.ID)
}

// CheckInMood records a score of 1 to 5 and an optional note, encrypted.
func (s *Service) CheckInMood(ctx context.Context, userID uuid.UUID, score *int, note *string) error {
	client, err := s.progressClient(ctx, userID)
	if err != nil {
		return err
	}
	if score == nil || *score < 1 || *score > 5 {
		return ErrInvalid
	}
	var sealed *string
	if note != nil {
		n := validate.Trim(*note)
		if !inRunes(n, 0, MaxNoteRunes) {
			return ErrInvalid
		}
		if n != "" {
			c, err := s.seal(n)
			if err != nil {
				return err
			}
			sealed = &c
		}
	}
	entry := model.MoodEntry{ID: uuid.New(), ClientID: client.ID, Score: int32(*score), NoteEncrypted: sealed, CreatedAt: s.now()}
	if err := s.db.WithContext(ctx).Create(&entry).Error; err != nil {
		return s.store("mood_insert", err)
	}
	return nil
}

// AddGoal stores a goal with an encrypted title.
func (s *Service) AddGoal(ctx context.Context, userID uuid.UUID, title string) error {
	client, err := s.progressClient(ctx, userID)
	if err != nil {
		return err
	}
	title = validate.Trim(title)
	if !inRunes(title, 1, MaxGoalRunes) {
		return ErrInvalid
	}
	sealed, err := s.seal(title)
	if err != nil {
		return err
	}
	goal := model.Goal{ID: uuid.New(), ClientID: client.ID, TitleEncrypted: sealed, Status: "active", CreatedAt: s.now()}
	if err := s.db.WithContext(ctx).Create(&goal).Error; err != nil {
		return s.store("goal_insert", err)
	}
	return nil
}

// ToggleGoal flips a goal between active and done. A goal that is not the
// caller's, or does not exist, is invalid.
func (s *Service) ToggleGoal(ctx context.Context, userID uuid.UUID, goalID string) error {
	client, err := s.progressClient(ctx, userID)
	if err != nil {
		return err
	}
	id, parseErr := uuid.Parse(goalID)
	if parseErr != nil {
		return ErrInvalid
	}
	res := s.db.WithContext(ctx).Exec(`UPDATE goals SET
			status = CASE WHEN status = 'active' THEN 'done' ELSE 'active' END,
			completed_at = CASE WHEN status = 'active' THEN ?::timestamptz ELSE NULL END
		WHERE id = ? AND client_id = ?`, s.now(), id, client.ID)
	if res.Error != nil {
		return s.store("goal_toggle", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrInvalid
	}
	return nil
}

// SetSharing turns progress sharing with the selected therapist on or off.
func (s *Service) SetSharing(ctx context.Context, userID uuid.UUID, share *bool) error {
	client, err := s.progressClient(ctx, userID)
	if err != nil {
		return err
	}
	if share == nil {
		return ErrInvalid
	}
	if err := s.db.WithContext(ctx).Model(&model.ClientProfile{}).Where("id = ?", client.ID).
		Updates(map[string]any{"share_progress_with_therapist": *share, "updated_at": s.now()}).Error; err != nil {
		return s.store("sharing_update", err)
	}
	return nil
}

// TherapistClients lists the clients who selected this therapist.
func (s *Service) TherapistClients(ctx context.Context, userID uuid.UUID) ([]ClientListing, error) {
	th, err := s.therapistByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		ClientID uuid.UUID
		Name     string
		Sharing  bool
	}
	err = s.db.WithContext(ctx).Table("client_profiles AS c").
		Select("c.id AS client_id, u.name AS name, c.share_progress_with_therapist AS sharing").
		Joins(`JOIN "user" u ON u.id = c.user_id`).
		Where("c.selected_therapist_id = ?", th.ID).
		Order("u.name ASC, c.id ASC").Scan(&rows).Error
	if err != nil {
		return nil, s.store("clients_list", err)
	}
	out := make([]ClientListing, len(rows))
	for i, r := range rows {
		out[i] = ClientListing{ClientID: r.ClientID.String(), Name: r.Name, Sharing: r.Sharing}
	}
	return out, nil
}

// ReadSharedProgress is a therapist's read of a client's progress. It needs the
// client to have chosen this therapist and to have turned sharing on; any other
// case is the same not_found. One progress.view row is written in the same
// transaction as the read, after the data is gathered, so nothing is returned
// that was not audited.
func (s *Service) ReadSharedProgress(ctx context.Context, therapistUserID uuid.UUID, clientID string) (SharedProgress, error) {
	th, err := s.therapistByUser(ctx, therapistUserID)
	if errors.Is(err, ErrNoProfile) {
		return SharedProgress{}, ErrUnauthorized
	}
	if err != nil {
		return SharedProgress{}, err
	}
	id, parseErr := uuid.Parse(clientID)
	if parseErr != nil {
		return SharedProgress{}, ErrNotFound
	}
	var out SharedProgress
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row struct {
			Name      string
			Selected  *uuid.UUID
			Sharing   bool
			Consented bool
		}
		// Shared only while the client still consents to health-data
		// processing, and only with an approved therapist.
		res := tx.Raw(`SELECT u.name AS name, c.selected_therapist_id AS selected, c.share_progress_with_therapist AS sharing,
			COALESCE((SELECT ce.action = 'granted' FROM consent_events ce
				WHERE ce.user_id = c.user_id AND ce.kind = 'health_data'
				ORDER BY ce.created_at DESC, ce.id DESC LIMIT 1), false) AS consented
			FROM client_profiles c JOIN "user" u ON u.id = c.user_id WHERE c.id = ?`, id).Scan(&row)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 || row.Selected == nil || *row.Selected != th.ID || !row.Sharing || !row.Consented ||
			th.VettingStatus != vetting.StatusApproved {
			return ErrNotFound
		}
		p, err := s.progressOf(tx, id)
		if err != nil {
			return err
		}
		if err := audit.Record(tx, therapistUserID, audit.ProgressView, id, s.now()); err != nil {
			return err
		}
		out = SharedProgress{ClientName: row.Name, Progress: p}
		return nil
	})
	switch {
	case errors.Is(err, ErrNotFound):
		return SharedProgress{}, ErrNotFound
	case errors.Is(err, ErrStore):
		return SharedProgress{}, ErrStore
	case err != nil:
		return SharedProgress{}, s.store("shared_progress", err)
	}
	return out, nil
}
