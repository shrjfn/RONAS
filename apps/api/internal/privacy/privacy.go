// Package privacy is the data-subject self-service (audit F-08, G-15): a full
// export of the caller's own data, and deletion of a client account.
//
// Deletion erases health content, profile detail, sign-in data, and calendar
// links at once, and pseudonymizes the account row. Booking, payment, gift, and
// voucher rows stay, without a name or contact, because tax and accounting law
// keeps them; the consent history and any safety follow-up stay as the record of
// what was agreed and what staff did. Retention periods are a counsel decision
// documented in the privacy notice.
package privacy

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/consent"
	"github.com/ronas/api/internal/domain/roles"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/platform/crypto"
	"gorm.io/gorm"
)

var (
	ErrNotFound       = errors.New("not_found")
	ErrNotSupported   = errors.New("not_supported")
	ErrUpcoming       = errors.New("has_upcoming_sessions")
	ErrWrongPassword  = errors.New("wrong_password")
	ErrStore          = errors.New("store")
	errDecryptSkipped = "[could not be decrypted]"
)

// PasswordChecker verifies the caller's current password. auth.Service
// implements it.
type PasswordChecker interface {
	VerifyPassword(ctx context.Context, userID uuid.UUID, pw string) bool
}

// Service builds exports and erases accounts.
type Service struct {
	db       *gorm.DB
	cipher   *crypto.Cipher
	consents *consent.Store
	pw       PasswordChecker
	log      *slog.Logger
	now      func() time.Time
}

// New binds the collaborators. now nil means time.Now.
func New(db *gorm.DB, cipher *crypto.Cipher, consents *consent.Store, pw PasswordChecker, log *slog.Logger, now func() time.Time) *Service {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	if now == nil {
		now = time.Now
	}
	return &Service{db: db, cipher: cipher, consents: consents, pw: pw, log: log, now: now}
}

func (s *Service) open(v *string) *string {
	if v == nil {
		return nil
	}
	out, err := s.cipher.Decrypt(*v)
	if err != nil {
		s.log.Warn("privacy", slog.String("code", "export_decrypt_failed"))
		return &errDecryptSkipped
	}
	return &out
}

func (s *Service) openText(v string) string {
	return *s.open(&v)
}

func rfc(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// Export is everything RONAS holds about the caller, decrypted, as one JSON
// document. Fields that belong to someone else (a therapist's notes, a care
// worker's identity) are not included; replies from the care team are.
func (s *Service) Export(ctx context.Context, userID uuid.UUID) (map[string]any, error) {
	db := s.db.WithContext(ctx)
	var user model.User
	if err := db.Where("id = ?", userID).Take(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, s.fail(err)
	}
	out := map[string]any{
		"exportedAt": rfc(s.now()),
		"account": map[string]any{
			"id": user.ID, "name": user.Name, "email": user.Email, "emailVerified": user.EmailVerified,
			"phone": user.Phone, "role": user.Role, "twoFactorEnabled": user.TwoFactorEnabled,
			"createdAt": rfc(user.CreatedAt),
		},
	}
	history, err := s.consents.History(ctx, userID)
	if err != nil {
		return nil, err
	}
	consents := make([]map[string]any, len(history))
	for i, c := range history {
		consents[i] = map[string]any{"kind": c.Kind, "action": c.Action, "version": c.Version, "at": rfc(c.CreatedAt)}
	}
	out["consents"] = consents

	// Which calendars are linked, never the tokens.
	var links []model.CalendarConnection
	if err := db.Where("user_id = ?", userID).Order("created_at").Find(&links).Error; err != nil {
		return nil, s.fail(err)
	}
	calendars := make([]map[string]any, len(links))
	for i, l := range links {
		calendars[i] = map[string]any{"provider": l.Provider, "connectedAt": rfc(l.CreatedAt)}
	}
	out["calendarConnections"] = calendars

	var client model.ClientProfile
	err = db.Where("user_id = ?", userID).Take(&client).Error
	switch {
	case err == nil:
		section, err := s.clientExport(db, client)
		if err != nil {
			return nil, err
		}
		out["client"] = section
	case !errors.Is(err, gorm.ErrRecordNotFound):
		return nil, s.fail(err)
	}

	var therapist model.TherapistProfile
	err = db.Where("user_id = ?", userID).Take(&therapist).Error
	switch {
	case err == nil:
		var bookings []model.Booking
		if err := db.Where("therapist_id = ?", therapist.ID).Order("starts_at").Find(&bookings).Error; err != nil {
			return nil, s.fail(err)
		}
		section, err := s.therapistExport(db, therapist)
		if err != nil {
			return nil, err
		}
		section["sessions"] = bookingRows(bookings)
		out["therapist"] = section
	case !errors.Is(err, gorm.ErrRecordNotFound):
		return nil, s.fail(err)
	}
	return out, nil
}

func bookingRows(bookings []model.Booking) []map[string]any {
	rows := make([]map[string]any, len(bookings))
	for i, b := range bookings {
		rows[i] = map[string]any{
			"id": b.ID, "startsAt": rfc(b.StartsAt), "durationMin": b.DurationMin, "status": b.Status,
			"priceCents": b.PriceCents, "currency": b.Currency, "paymentStatus": b.PaymentStatus,
		}
	}
	return rows
}

func (s *Service) clientExport(db *gorm.DB, p model.ClientProfile) (map[string]any, error) {
	var concerns []string
	_ = json.Unmarshal(p.Concerns, &concerns)
	section := map[string]any{
		"profile": map[string]any{
			"timezone": p.Timezone, "preferredLocale": p.PreferredLocale, "concerns": concerns,
			"budgetTier": p.BudgetTier, "preferredDialect": p.PreferredDialect,
			"intakeNote": s.open(p.IntakeNoteEncrypted), "intakeCrisisFlagged": p.IntakeCrisisFlagged,
			"shareProgressWithTherapist": p.ShareProgressWithTherapist, "autoRenewOptIn": p.AutoRenewOptIn,
			"createdAt": rfc(p.CreatedAt),
		},
	}

	var msgs []model.Message
	if err := db.Joins("JOIN message_threads t ON t.id = messages.thread_id").
		Where("t.client_id = ?", p.ID).Order("messages.created_at").Find(&msgs).Error; err != nil {
		return nil, s.fail(err)
	}
	messages := make([]map[string]any, len(msgs))
	for i, m := range msgs {
		messages[i] = map[string]any{"from": m.SenderRole, "body": s.openText(m.BodyEncrypted), "crisisFlagged": m.CrisisFlagged, "at": rfc(m.CreatedAt)}
	}
	section["messages"] = messages

	var moods []model.MoodEntry
	if err := db.Where("client_id = ?", p.ID).Order("created_at").Find(&moods).Error; err != nil {
		return nil, s.fail(err)
	}
	mood := make([]map[string]any, len(moods))
	for i, m := range moods {
		mood[i] = map[string]any{"score": m.Score, "note": s.open(m.NoteEncrypted), "at": rfc(m.CreatedAt)}
	}
	section["mood"] = mood

	var goalRows []model.Goal
	if err := db.Where("client_id = ?", p.ID).Order("created_at").Find(&goalRows).Error; err != nil {
		return nil, s.fail(err)
	}
	goals := make([]map[string]any, len(goalRows))
	for i, g := range goalRows {
		goals[i] = map[string]any{"title": s.openText(g.TitleEncrypted), "status": g.Status, "at": rfc(g.CreatedAt)}
	}
	section["goals"] = goals

	var reportRows []model.ClientReport
	if err := db.Where("client_id = ?", p.ID).Order("created_at").Find(&reportRows).Error; err != nil {
		return nil, s.fail(err)
	}
	reports := make([]map[string]any, len(reportRows))
	for i, r := range reportRows {
		reports[i] = map[string]any{
			"category": r.Category, "subject": s.openText(r.SubjectEncrypted), "body": s.openText(r.BodyEncrypted),
			"status": r.Status, "crisisFlagged": r.CrisisFlagged, "at": rfc(r.CreatedAt),
		}
	}
	section["reports"] = reports

	var bookings []model.Booking
	if err := db.Where("client_id = ?", p.ID).Order("starts_at").Find(&bookings).Error; err != nil {
		return nil, s.fail(err)
	}
	section["sessions"] = bookingRows(bookings)

	var followUps []model.SafetyFollowUp
	if err := db.Where("client_id = ?", p.ID).Order("created_at").Find(&followUps).Error; err != nil {
		return nil, s.fail(err)
	}
	safety := make([]map[string]any, len(followUps))
	for i, f := range followUps {
		safety[i] = map[string]any{"source": f.Source, "status": f.Status, "outcome": f.Outcome, "openedAt": rfc(f.CreatedAt)}
	}
	section["safetyFollowUps"] = safety

	var memberships []struct {
		model.GroupMembership
		Title string
	}
	if err := db.Table("group_memberships m").Select("m.*, g.title").
		Joins("JOIN therapy_groups g ON g.id = m.group_id").
		Where("m.client_id = ?", p.ID).Order("m.joined_at").Scan(&memberships).Error; err != nil {
		return nil, s.fail(err)
	}
	groups := make([]map[string]any, len(memberships))
	for i, m := range memberships {
		groups[i] = map[string]any{"group": m.Title, "status": m.Status, "paymentProvider": m.PaymentProvider, "joinedAt": rfc(m.JoinedAt)}
	}
	section["groups"] = groups

	var packageRows []model.SessionPackage
	if err := db.Where("client_id = ?", p.ID).Order("created_at").Find(&packageRows).Error; err != nil {
		return nil, s.fail(err)
	}
	packages := make([]map[string]any, len(packageRows))
	for i, k := range packageRows {
		packages[i] = map[string]any{
			"sessionsTotal": k.SessionsTotal, "priceCents": k.PriceCents, "currency": k.Currency, "status": k.Status,
			"autoRenew": k.AutoRenew, "expiresAt": rfc(k.ExpiresAt), "createdAt": rfc(k.CreatedAt),
		}
	}
	section["packages"] = packages

	var subRows []model.Subscription
	if err := db.Where("client_id = ?", p.ID).Order("created_at").Find(&subRows).Error; err != nil {
		return nil, s.fail(err)
	}
	subs := make([]map[string]any, len(subRows))
	for i, sub := range subRows {
		subs[i] = map[string]any{
			"plan": sub.Plan, "provider": sub.Provider, "status": sub.Status, "sessionsPerPeriod": sub.SessionsPerPeriod,
			"priceCents": sub.PriceCents, "currency": sub.Currency,
			"currentPeriodStart": rfc(sub.CurrentPeriodStart), "currentPeriodEnd": rfc(sub.CurrentPeriodEnd), "createdAt": rfc(sub.CreatedAt),
		}
	}
	section["subscriptions"] = subs

	// Gift credit used, without the code itself.
	var giftRows []model.GiftRedemption
	if err := db.Where("client_id = ?", p.ID).Order("created_at").Find(&giftRows).Error; err != nil {
		return nil, s.fail(err)
	}
	gifts := make([]map[string]any, len(giftRows))
	for i, g := range giftRows {
		gifts[i] = map[string]any{"bookingId": g.BookingID, "amountCents": g.AmountCents, "status": g.Status, "at": rfc(g.CreatedAt)}
	}
	section["giftCredit"] = gifts

	var voucherRows []model.VoucherRedemption
	if err := db.Where("client_id = ?", p.ID).Order("redeemed_at").Find(&voucherRows).Error; err != nil {
		return nil, s.fail(err)
	}
	vouchers := make([]map[string]any, len(voucherRows))
	for i, v := range voucherRows {
		vouchers[i] = map[string]any{
			"bookingId": v.BookingID, "subscriptionId": v.SubscriptionID, "packageId": v.PackageID,
			"discountCents": v.DiscountAppliedCents, "at": rfc(v.RedeemedAt),
		}
	}
	section["vouchers"] = vouchers
	return section, nil
}

// therapistExport is the therapist's own profile, schedule, and the list of
// documents on file (names and dates; the files come from the admin on request).
func (s *Service) therapistExport(db *gorm.DB, t model.TherapistProfile) (map[string]any, error) {
	var hours []model.Availability
	if err := db.Where("therapist_id = ?", t.ID).Order("weekday, start_minute").Find(&hours).Error; err != nil {
		return nil, s.fail(err)
	}
	availability := make([]map[string]any, len(hours))
	for i, h := range hours {
		availability[i] = map[string]any{"weekday": h.Weekday, "startMinute": h.StartMinute, "endMinute": h.EndMinute}
	}

	var offRows []model.TimeOff
	if err := db.Where("therapist_id = ?", t.ID).Order("start_date").Find(&offRows).Error; err != nil {
		return nil, s.fail(err)
	}
	timeOff := make([]map[string]any, len(offRows))
	for i, o := range offRows {
		timeOff[i] = map[string]any{"startDate": o.StartDate.Format(time.DateOnly), "endDate": o.EndDate.Format(time.DateOnly), "note": o.Note}
	}

	var docRows []model.TherapistDocument
	if err := db.Select("kind", "file_name", "content_type", "size_bytes", "created_at").
		Where("therapist_id = ?", t.ID).Order("created_at").Find(&docRows).Error; err != nil {
		return nil, s.fail(err)
	}
	documents := make([]map[string]any, len(docRows))
	for i, d := range docRows {
		documents[i] = map[string]any{"kind": d.Kind, "fileName": d.FileName, "contentType": d.ContentType, "sizeBytes": d.SizeBytes, "uploadedAt": rfc(d.CreatedAt)}
	}
	return map[string]any{"profile": t, "availability": availability, "timeOff": timeOff, "documents": documents}, nil
}

// Erase deletes the caller's own client account after checking the current
// password. A therapist or staff account is refused (not_supported): staff
// erase those through the admin route. A client with an upcoming session must
// cancel it first, so no payment is left hanging.
func (s *Service) Erase(ctx context.Context, userID uuid.UUID, password string) error {
	var user model.User
	if err := s.db.WithContext(ctx).Where("id = ?", userID).Take(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}
		return s.fail(err)
	}
	if user.Role != "client" {
		return ErrNotSupported
	}
	if !s.pw.VerifyPassword(ctx, userID, password) {
		return ErrWrongPassword
	}
	return s.EraseAccount(ctx, userID)
}

// EraseAccount erases any account but the protected one (audit F-08, J-14).
// Personal data goes at once; records that law or other people rely on stay,
// without a name or contact:
//
//   - every account: the name and email become a placeholder; phone, image,
//     sign-in credentials, two-factor, refresh tokens, calendar links,
//     verification rows, and staff roles are removed.
//   - a client: health content (care thread, mood, goals, reports, group
//     places), the intake note, and preferences are removed; health-data
//     consent is recorded as withdrawn.
//   - a therapist: the public profile text, schedule, payout link, and vetting
//     documents are removed, and the profile is marked rejected so it is never
//     matched again; the vetting history stays.
//
// Bookings, payments, gifts, consent history, audit rows, and safety
// follow-ups stay. A client or therapist with an upcoming session is refused
// (has_upcoming_sessions) until it is cancelled.
func (s *Service) EraseAccount(ctx context.Context, userID uuid.UUID) error {
	now := s.now().UTC()
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var user model.User
		if err := tx.Where("id = ?", userID).Take(&user).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		if roles.IsProtected(user.Role) {
			return ErrNotSupported
		}
		if err := s.eraseClient(tx, userID, now); err != nil {
			return err
		}
		if err := s.eraseTherapist(tx, userID, now); err != nil {
			return err
		}
		for _, m := range []any{&model.Account{}, &model.TwoFactor{}, &model.RefreshToken{}, &model.CalendarConnection{}, &model.AdminUserRole{}} {
			if err := tx.Where("user_id = ?", userID).Delete(m).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("identifier LIKE ?", "%"+userID.String()).Delete(&model.Verification{}).Error; err != nil {
			return err
		}
		updates := map[string]any{
			"name": "Deleted account", "email": "deleted-" + userID.String() + "@deleted.invalid",
			"email_verified": false, "image": nil, "phone": nil, "calendar_token": nil, "calendar_token_hash": nil,
			"two_factor_enabled": false, "updated_at": now,
		}
		// An erased staff account keeps no staff role: with its role
		// assignment gone it would otherwise hold the default admin set.
		if roles.IsStaff(user.Role) {
			updates["role"] = roles.Client
		}
		return tx.Model(&model.User{}).Where("id = ?", userID).Updates(updates).Error
	})
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrUpcoming), errors.Is(err, ErrNotFound), errors.Is(err, ErrNotSupported):
		return err
	default:
		return s.fail(err)
	}
}

func upcoming(tx *gorm.DB, column string, profileID uuid.UUID, now time.Time) error {
	var n int64
	if err := tx.Model(&model.Booking{}).
		Where(column+" = ? AND status IN ('pending', 'confirmed') AND starts_at > ?", profileID, now).
		Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return ErrUpcoming
	}
	return nil
}

func (s *Service) eraseClient(tx *gorm.DB, userID uuid.UUID, now time.Time) error {
	var profile model.ClientProfile
	err := tx.Where("user_id = ?", userID).Take(&profile).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := upcoming(tx, "client_id", profile.ID, now); err != nil {
		return err
	}
	for _, m := range []any{&model.MessageThread{}, &model.MoodEntry{}, &model.Goal{}, &model.ClientReport{}, &model.GroupMembership{}} {
		if err := tx.Where("client_id = ?", profile.ID).Delete(m).Error; err != nil {
			return err
		}
	}
	if err := tx.Model(&model.ClientProfile{}).Where("id = ?", profile.ID).Updates(map[string]any{
		"intake_note_encrypted": nil, "intake_crisis_flagged": false, "concerns": gorm.Expr("'[]'::jsonb"),
		"share_progress_with_therapist": false, "auto_renew_opt_in": false, "updated_at": now,
	}).Error; err != nil {
		return err
	}
	return s.consents.Record(tx, userID, []string{consent.HealthData}, "withdrawn")
}

func (s *Service) eraseTherapist(tx *gorm.DB, userID uuid.UUID, now time.Time) error {
	var profile model.TherapistProfile
	err := tx.Where("user_id = ?", userID).Take(&profile).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := upcoming(tx, "therapist_id", profile.ID, now); err != nil {
		return err
	}
	for _, m := range []any{&model.Availability{}, &model.TimeOff{}, &model.BusyBlock{}, &model.TherapistDocument{}} {
		if err := tx.Where("therapist_id = ?", profile.ID).Delete(m).Error; err != nil {
			return err
		}
	}
	return tx.Model(&model.TherapistProfile{}).Where("id = ?", profile.ID).Updates(map[string]any{
		"headline": nil, "bio": nil, "name_fa": nil, "headline_fa": nil, "bio_fa": nil,
		"stripe_account_id": nil, "payouts_enabled": false,
		"vetting_status": "rejected", "vetting_credentials": "failed", "vetting_cultural_review": "pending",
		"vetting_trial_sessions": "pending", "vetting_credentials_by": nil, "updated_at": now,
	}).Error
}

func (s *Service) fail(err error) error {
	if errors.Is(err, ErrStore) {
		return err
	}
	s.log.Error("privacy", slog.String("code", "privacy_store_failed"))
	return ErrStore
}
