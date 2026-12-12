package payments

import (
	"context"
	"errors"
	"github.com/ronas/api/internal/pricing"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/billing"
	"github.com/ronas/api/internal/domain/payments"
	"github.com/ronas/api/internal/model"
	"gorm.io/gorm"
)

// GiftPreview is what a code would cover. Code is the normalized form.
type GiftPreview struct {
	Code        string `json:"code"`
	CreditCents int64  `json:"creditCents"`
	ChargeCents int64  `json:"chargeCents"`
	Currency    string `json:"currency"`
}

// PreviewGift prices a code against the selected therapist's sliding-scale
// session price. It accepts no amount from the browser: the price is derived
// here, as it is when the booking is made. A malformed code reads as not_found.
// The code is never logged.
func (s *Service) PreviewGift(ctx context.Context, userID uuid.UUID, rawCode string) (GiftPreview, error) {
	code := strings.TrimSpace(rawCode)
	if code == "" || utf8.RuneCountInString(code) > 32 {
		return GiftPreview{}, &PreviewError{Reason: "not_found"}
	}
	client, err := s.clientByUser(ctx, userID)
	if err != nil && !errors.Is(err, ErrNoProfile) {
		return GiftPreview{}, err
	}
	if err != nil || client.SelectedTherapistID == nil {
		return GiftPreview{}, ErrNoProfile
	}
	var t model.TherapistProfile
	err = s.db.WithContext(ctx).Where("id = ? AND vetting_status = ?", *client.SelectedTherapistID, "approved").Take(&t).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return GiftPreview{}, ErrNoProfile
	}
	if err != nil {
		return GiftPreview{}, s.store("preview_therapist", err)
	}
	now := s.now()
	// A prepaid credit already covers the session. Booking spends those before
	// it looks at a gift code, so spending gift credit on top would burn it for
	// nothing.
	credits, err := s.subscriptionCredits(ctx, client.ID)
	if err != nil {
		return GiftPreview{}, err
	}
	pkgs, err := s.packageCredits(ctx, client.ID, now)
	if err != nil {
		return GiftPreview{}, err
	}
	if (credits != nil && credits.Remaining > 0) || pkgs.Next != nil {
		return GiftPreview{}, ErrAlreadyCovered
	}
	singlePlan := s.ActiveSingleSession(ctx)
	rate := int64(singlePlan.PriceCents)
	if rate <= 0 {
		rate = int64(t.SessionPriceCents)
	}
	if rate <= 0 {
		rate = payments.ListSessionPriceCents
	}
	price, err := pricing.Tiers(ctx, s.db).Apply(rate, client.BudgetTier)
	if err != nil {
		return GiftPreview{}, s.store("preview_price", err)
	}
	email, err := s.emailOf(ctx, userID)
	if err != nil {
		return GiftPreview{}, err
	}
	quoted, err := s.ledger.Quote(ctx, billing.GiftQuoteRequest{Code: code, PriceCents: price, Currency: t.Currency, Email: email})
	if err != nil {
		return GiftPreview{}, s.store("preview_quote", err)
	}
	if !quoted.OK {
		return GiftPreview{}, &PreviewError{Reason: quoted.Reason}
	}
	return GiftPreview{
		Code: payments.NormalizeGiftCode(code), CreditCents: quoted.Quote.CreditCents,
		ChargeCents: quoted.Quote.ChargeCents, Currency: quoted.Quote.Currency,
	}, nil
}

// IssueGiftInput is POST /admin/gift-codes.
type IssueGiftInput struct {
	AmountCents    int64
	Currency       string
	RecipientEmail string
	Note           string
	// ExpiresOn is yyyy-MM-dd or empty.
	ExpiresOn string
}

var (
	currencyRe = regexp.MustCompile(`^[A-Za-z]{3}$`)
	isoDateRe  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	emailRe    = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
)

// IssueGift mints a gift code. Admin only: issuing credit spends platform
// money, so it is never automated or exposed to clients. The plaintext code is
// returned once, here, in display groups. It is a bearer credential and is not logged.
func (s *Service) IssueGift(ctx context.Context, admin uuid.UUID, in IssueGiftInput) (string, error) {
	currency := strings.TrimSpace(in.Currency)
	email := strings.TrimSpace(in.RecipientEmail)
	note := strings.TrimSpace(in.Note)
	if in.AmountCents < 100 || in.AmountCents > 500_000 || !currencyRe.MatchString(currency) ||
		utf8.RuneCountInString(email) > 160 || (email != "" && !emailRe.MatchString(email)) ||
		utf8.RuneCountInString(note) > 120 || (in.ExpiresOn != "" && !isoDateRe.MatchString(in.ExpiresOn)) {
		return "", ErrInvalid
	}
	var expires *time.Time
	if in.ExpiresOn != "" {
		day, err := time.Parse("2006-01-02", in.ExpiresOn)
		if err != nil {
			return "", ErrInvalid
		}
		// Valid through the whole named day: expiry is the following UTC midnight.
		at := day.UTC().AddDate(0, 0, 1)
		expires = &at
	}
	code, err := s.ledger.Issue(ctx, billing.IssueRequest{
		AmountCents: in.AmountCents, Currency: strings.ToUpper(currency), RecipientEmail: email, Note: note,
		ExpiresAt: expires, IssuedBy: admin,
	})
	if err != nil {
		if errors.Is(err, billing.ErrIssueFailed) {
			return "", ErrInvalid
		}
		return "", s.store("gift_issue", err)
	}
	return code, nil
}

// VoidGift stops a code from being redeemed. Credit already held stays held. An
// id that matches nothing succeeds.
func (s *Service) VoidGift(ctx context.Context, rawID string) error {
	id, err := uuid.Parse(rawID)
	if err != nil {
		return ErrInvalid
	}
	if err := s.ledger.Void(ctx, id); err != nil {
		return s.store("gift_void", err)
	}
	return nil
}

// ListGifts returns the newest 50 codes and the therapist currencies.
func (s *Service) ListGifts(ctx context.Context) ([]billing.ListedCode, []string, error) {
	codes, currencies, err := s.ledger.Recent(ctx, 50)
	if err != nil {
		return nil, nil, s.store("gift_list", err)
	}
	return codes, currencies, nil
}
