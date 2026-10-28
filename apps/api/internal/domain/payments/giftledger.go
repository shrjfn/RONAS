package payments

import "time"

// GiftRow is a stored gift code the pure quote reads. The database lookup
// that finds it is phase 7.
type GiftRow struct {
	ID string
	GiftCodeState
}

// QuoteInput is a checkout preview. PriceCents is integer minor units.
type QuoteInput struct {
	Code       string
	PriceCents int64
	Currency   string
	Email      string
	Now        time.Time
}

// GiftQuote is the part of a price a gift would cover.
type GiftQuote struct {
	GiftCodeID  string
	CreditCents int64
	ChargeCents int64
	Currency    string
}

// QuoteResult is the pure decision from gift-ledger.ts quoteGiftCode.
// NeedsLookup is false when the code normalizes to nothing, so the caller
// must not query. Normalized is the canonical code a later lookup would use.
type QuoteResult struct {
	OK          bool
	Reason      string
	Quote       GiftQuote
	NeedsLookup bool
	Normalized  string
}

// QuoteGift prices a code against a session without changing a balance.
// row is nil when the lookup missed. Empty normalized input never needs a lookup.
func QuoteGift(in QuoteInput, row *GiftRow) (QuoteResult, error) {
	normalized := NormalizeGiftCode(in.Code)
	if normalized == "" {
		return QuoteResult{Reason: "not_found"}, nil
	}
	if row == nil {
		return QuoteResult{Reason: "not_found", NeedsLookup: true, Normalized: normalized}, nil
	}
	reason := CheckGiftCode(row.GiftCodeState, GiftCodeContext{
		Currency: in.Currency,
		Email:    in.Email,
		Now:      in.Now,
	})
	if reason != "" {
		return QuoteResult{Reason: reason, NeedsLookup: true, Normalized: normalized}, nil
	}
	settled, err := SettleGiftCredit(in.PriceCents, row.RemainingCents)
	if err != nil {
		return QuoteResult{}, err
	}
	if settled.CreditCents <= 0 {
		return QuoteResult{Reason: "too_small", NeedsLookup: true, Normalized: normalized}, nil
	}
	return QuoteResult{
		OK:          true,
		NeedsLookup: true,
		Normalized:  normalized,
		Quote: GiftQuote{
			GiftCodeID:  row.ID,
			CreditCents: settled.CreditCents,
			ChargeCents: settled.ChargeCents,
			Currency:    row.Currency,
		},
	}, nil
}

// HoldGiftCredit reports whether amountCents is large enough to reserve.
// Zero and negative amounts are refused before any ledger write.
// The conditional debit is phase 7.
func HoldGiftCredit(amountCents int64) bool {
	return amountCents > 0
}
