package billing

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/ronas/api/internal/domain/payments"
	"github.com/ronas/api/internal/model"
	"gorm.io/gorm"
)

// DBLedger is the gift-code balance on PostgreSQL.
//
// gift_codes.remaining_cents is the live balance and gift_redemptions records
// what moved it. Every balance change is a conditional single-statement update
// inside a transaction, never a read followed by a write, so two checkouts
// racing for the last of a balance cannot both win.
//
// A code is a bearer credential. Nothing here logs one, and no error carries one.
type DBLedger struct {
	db  *gorm.DB
	now func() time.Time
}

// NewDBLedger binds the database. now is the clock; nil means the wall clock.
func NewDBLedger(db *gorm.DB, now func() time.Time) *DBLedger {
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	return &DBLedger{db: db, now: now}
}

var _ GiftLedger = (*DBLedger)(nil)

// Quote prices a code against a session without touching the balance. The
// caller supplies the price; the browser never does.
func (l *DBLedger) Quote(ctx context.Context, in GiftQuoteRequest) (GiftQuoteResult, error) {
	normalized := payments.NormalizeGiftCode(in.Code)
	if normalized == "" {
		return GiftQuoteResult{Reason: "not_found"}, nil
	}
	var row model.GiftCode
	err := l.db.WithContext(ctx).Where("code = ?", normalized).Take(&row).Error
	var found *payments.GiftRow
	switch {
	case err == nil:
		found = &payments.GiftRow{ID: row.ID.String(), GiftCodeState: payments.GiftCodeState{
			Status: row.Status, RemainingCents: int64(row.RemainingCents), Currency: row.Currency,
			ExpiresAt: row.ExpiresAt, RecipientEmail: row.RecipientEmail,
		}}
	case errors.Is(err, gorm.ErrRecordNotFound):
	default:
		return GiftQuoteResult{}, errors.New("gift lookup failed")
	}
	res, err := payments.QuoteGift(payments.QuoteInput{
		Code: in.Code, PriceCents: in.PriceCents, Currency: in.Currency, Email: in.Email, Now: l.now(),
	}, found)
	if err != nil {
		return GiftQuoteResult{}, err
	}
	if !res.OK {
		return GiftQuoteResult{Reason: res.Reason}, nil
	}
	return GiftQuoteResult{OK: true, Quote: GiftQuote{
		GiftCodeID: res.Quote.GiftCodeID, CreditCents: res.Quote.CreditCents,
		ChargeCents: res.Quote.ChargeCents, Currency: res.Quote.Currency,
	}}, nil
}

// errHoldLost rolls the debit back when the redemption row cannot be recorded.
var errHoldLost = errors.New("hold lost")

// Hold reserves amountCents of a code for one booking. The debit succeeds only
// while the code is active and its balance still covers the amount; the unique
// booking id then caps a session at one gift, and a second hold for the same
// booking rolls the debit back. false means the credit went elsewhere, and the
// caller charges the full price.
func (l *DBLedger) Hold(ctx context.Context, in GiftHold) (bool, error) {
	if !payments.HoldGiftCredit(in.AmountCents) {
		return false, nil
	}
	codeID, err := uuid.Parse(in.GiftCodeID)
	if err != nil {
		return false, nil
	}
	now := l.now()
	err = l.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		debit := tx.Exec(
			`UPDATE gift_codes SET remaining_cents = remaining_cents - ?, updated_at = ?
			 WHERE id = ? AND status = 'active' AND remaining_cents >= ?`,
			in.AmountCents, now, codeID, in.AmountCents)
		if debit.Error != nil {
			return debit.Error
		}
		if debit.RowsAffected == 0 {
			return errHoldLost
		}
		ledger := tx.Exec(
			`INSERT INTO gift_redemptions (id, gift_code_id, client_id, booking_id, amount_cents, status, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, 'held', ?, ?) ON CONFLICT (booking_id) DO NOTHING`,
			uuid.New(), codeID, in.ClientID, in.BookingID, in.AmountCents, now, now)
		if ledger.Error != nil {
			return ledger.Error
		}
		if ledger.RowsAffected == 0 {
			return errHoldLost
		}
		return nil
	})
	if errors.Is(err, errHoldLost) {
		return false, nil
	}
	if err != nil {
		return false, errors.New("gift hold failed")
	}
	return true, nil
}

// Settle turns a hold into spent credit.
func (l *DBLedger) Settle(ctx context.Context, bookingID uuid.UUID) error {
	return l.SettleIn(l.db.WithContext(ctx), bookingID)
}

// SettleIn is Settle inside a caller's transaction. The held to consumed
// transition is the idempotency guard.
func (l *DBLedger) SettleIn(tx *gorm.DB, bookingID uuid.UUID) error {
	return tx.Exec(
		`UPDATE gift_redemptions SET status = 'consumed', updated_at = ? WHERE booking_id = ? AND status = 'held'`,
		l.now(), bookingID).Error
}

// Release gives held or spent credit back to its code, once. A second call, or
// a booking with no hold, changes nothing. A late cancellation must not call it:
// like a forfeited payment, the credit stays spent.
func (l *DBLedger) Release(ctx context.Context, bookingID uuid.UUID) error {
	return l.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return l.ReleaseIn(tx, bookingID)
	})
}

// ReleaseIn is Release inside a caller's transaction. The status change is the
// guard, so replaying a webhook or cancelling twice returns the amount once.
func (l *DBLedger) ReleaseIn(tx *gorm.DB, bookingID uuid.UUID) error {
	var released []struct {
		GiftCodeID  uuid.UUID
		AmountCents int64
	}
	now := l.now()
	if err := tx.Raw(
		`UPDATE gift_redemptions SET status = 'released', updated_at = ?
		 WHERE booking_id = ? AND status IN ('held', 'consumed')
		 RETURNING gift_code_id, amount_cents`, now, bookingID).Scan(&released).Error; err != nil {
		return err
	}
	for _, row := range released {
		if err := tx.Exec(
			`UPDATE gift_codes SET remaining_cents = remaining_cents + ?, updated_at = ? WHERE id = ?`,
			row.AmountCents, now, row.GiftCodeID).Error; err != nil {
			return err
		}
	}
	return nil
}

// IssueRequest mints one code. Only an admin route builds it.
type IssueRequest struct {
	AmountCents    int64
	Currency       string
	RecipientEmail string
	Note           string
	ExpiresAt      *time.Time
	IssuedBy       uuid.UUID
}

// maxIssueAttempts is how often a code is redrawn on a unique-index collision.
const maxIssueAttempts = 5

// ErrIssueFailed means every drawn code collided or the insert failed.
var ErrIssueFailed = errors.New("gift issue failed")

// Issue mints a code and returns it in display groups. The plaintext is
// returned once, here; it is not logged. Callers are admin-only.
func (l *DBLedger) Issue(ctx context.Context, in IssueRequest) (string, error) {
	now := l.now()
	for attempt := 0; attempt < maxIssueAttempts; attempt++ {
		code, err := payments.GenerateGiftCode(payments.GiftCodeLength)
		if err != nil {
			return "", ErrIssueFailed
		}
		row := model.GiftCode{
			ID: uuid.New(), Code: code, AmountCents: int32(in.AmountCents), RemainingCents: int32(in.AmountCents),
			Currency: in.Currency, Status: "active", ExpiresAt: in.ExpiresAt, IssuedByUserID: &in.IssuedBy,
			CreatedAt: now, UpdatedAt: now,
		}
		if in.RecipientEmail != "" {
			email := in.RecipientEmail
			row.RecipientEmail = &email
		}
		if in.Note != "" {
			note := in.Note
			row.Note = &note
		}
		err = l.db.WithContext(ctx).Create(&row).Error
		if err == nil {
			return payments.FormatGiftCode(code), nil
		}
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != "23505" {
			return "", ErrIssueFailed
		}
	}
	return "", ErrIssueFailed
}

// Void stops a code from being redeemed. Credit already held stays held. An
// unknown id matches nothing and is not an error.
func (l *DBLedger) Void(ctx context.Context, id uuid.UUID) error {
	return l.db.WithContext(ctx).Exec(
		`UPDATE gift_codes SET status = 'void', updated_at = ? WHERE id = ?`, l.now(), id).Error
}

// ListedCode is one row of the admin list. Code is the stored credential and
// is shown to admins only.
type ListedCode struct {
	ID             string     `json:"id"`
	Code           string     `json:"code"`
	AmountCents    int32      `json:"amountCents"`
	RemainingCents int32      `json:"remainingCents"`
	Currency       string     `json:"currency"`
	RecipientEmail *string    `json:"recipientEmail"`
	Note           *string    `json:"note"`
	Status         string     `json:"status"`
	ExpiresAt      *time.Time `json:"expiresAt"`
	CreatedAt      time.Time  `json:"createdAt"`
}

// Recent lists the newest codes and the sorted set of therapist currencies.
func (l *DBLedger) Recent(ctx context.Context, limit int) ([]ListedCode, []string, error) {
	var rows []model.GiftCode
	if err := l.db.WithContext(ctx).Order("created_at DESC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, nil, errors.New("gift list failed")
	}
	out := make([]ListedCode, len(rows))
	for i, r := range rows {
		out[i] = ListedCode{
			ID: r.ID.String(), Code: payments.FormatGiftCode(r.Code), AmountCents: r.AmountCents,
			RemainingCents: r.RemainingCents, Currency: r.Currency, RecipientEmail: r.RecipientEmail,
			Note: r.Note, Status: r.Status, ExpiresAt: r.ExpiresAt, CreatedAt: r.CreatedAt,
		}
	}
	var currencies []string
	if err := l.db.WithContext(ctx).Raw(`SELECT DISTINCT currency FROM therapist_profiles ORDER BY currency`).Scan(&currencies).Error; err != nil {
		return nil, nil, errors.New("gift list failed")
	}
	if len(currencies) == 0 {
		currencies = []string{"USD"}
	}
	return out, currencies, nil
}
