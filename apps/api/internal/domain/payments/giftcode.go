package payments

import (
	"crypto/rand"
	"errors"
	"strings"
	"time"
	"unicode"
)

const (
	GiftCodeGroupSize = 4
	GiftCodeGroups    = 3
	GiftCodeLength    = GiftCodeGroupSize * GiftCodeGroups
)

// GiftAlphabet omits I, L, O, U, 0, and 1.
const GiftAlphabet = "ABCDEFGHJKMNPQRSTVWXYZ23456789"

// MinChargeCents is the smallest card remainder a gift may leave.
const MinChargeCents int64 = 50

// ErrRemainingCents means remainingCents was not a non-negative integer.
var ErrRemainingCents = errors.New("remainingCents must be a non-negative integer")

// NormalizeGiftCode folds Persian and Arabic-Indic digits, uppercases letters,
// and drops separators. The result is the stored form.
func NormalizeGiftCode(raw string) string {
	var b strings.Builder
	for _, char := range raw {
		var ascii rune
		switch {
		case char >= 0x06F0 && char <= 0x06F9: // Persian digits
			ascii = '0' + (char - 0x06F0)
		case char >= 0x0660 && char <= 0x0669: // Arabic-Indic digits
			ascii = '0' + (char - 0x0660)
		default:
			ascii = unicode.ToUpper(char)
		}
		if ascii >= 'A' && ascii <= 'Z' || ascii >= '0' && ascii <= '9' {
			b.WriteRune(ascii)
		}
	}
	return b.String()
}

// FormatGiftCode renders the canonical code in groups of four.
func FormatGiftCode(code string) string {
	normalized := NormalizeGiftCode(code)
	if normalized == "" {
		return ""
	}
	var groups []string
	for i := 0; i < len(normalized); i += GiftCodeGroupSize {
		end := i + GiftCodeGroupSize
		if end > len(normalized) {
			end = len(normalized)
		}
		groups = append(groups, normalized[i:end])
	}
	return strings.Join(groups, "-")
}

// GenerateGiftCode draws a code with rejection sampling so the alphabet stays uniform.
func GenerateGiftCode(length int) (string, error) {
	if length <= 0 {
		length = GiftCodeLength
	}
	limit := (256 / len(GiftAlphabet)) * len(GiftAlphabet)
	buf := make([]byte, length)
	out := make([]byte, 0, length)
	for len(out) < length {
		if _, err := rand.Read(buf); err != nil {
			return "", err
		}
		for _, b := range buf {
			if int(b) >= limit {
				continue
			}
			out = append(out, GiftAlphabet[int(b)%len(GiftAlphabet)])
			if len(out) == length {
				break
			}
		}
	}
	return string(out), nil
}

// GiftCodeState is the stored fields the acceptance checks read.
type GiftCodeState struct {
	Status         string
	RemainingCents int64
	Currency       string
	ExpiresAt      *time.Time
	RecipientEmail *string
}

// GiftCodeContext is who is paying, and for which currency.
type GiftCodeContext struct {
	Currency string
	Email    string
	Now      time.Time
}

// CheckGiftCode returns a rejection reason, or "" when the code can be used.
// Order is status, expiry, balance, currency, then recipient.
func CheckGiftCode(code GiftCodeState, ctx GiftCodeContext) string {
	now := ctx.Now
	if now.IsZero() {
		now = time.Now()
	}
	if code.Status != "active" {
		return "void"
	}
	if code.ExpiresAt != nil && !code.ExpiresAt.After(now) {
		return "expired"
	}
	if code.RemainingCents <= 0 {
		return "spent"
	}
	if !strings.EqualFold(code.Currency, ctx.Currency) {
		return "currency"
	}
	if code.RecipientEmail != nil && *code.RecipientEmail != "" {
		if normalizeEmail(*code.RecipientEmail) != normalizeEmail(ctx.Email) {
			return "recipient"
		}
	}
	return ""
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// GiftSettlement splits a price between gift credit and the client's card.
type GiftSettlement struct {
	CreditCents int64
	ChargeCents int64
}

// SettleGiftCredit covers as much as the balance allows. A remainder below
// MinChargeCents is shaved back so the client is charged exactly the minimum,
// unless that would overdraw the balance, in which case no credit is applied.
func SettleGiftCredit(priceCents, remainingCents int64) (GiftSettlement, error) {
	if priceCents < 0 {
		return GiftSettlement{}, ErrPriceCents
	}
	if remainingCents < 0 {
		return GiftSettlement{}, ErrRemainingCents
	}
	minChargeCents := MinChargeCents
	credit := priceCents
	if remainingCents < credit {
		credit = remainingCents
	}
	charge := priceCents - credit
	if charge > 0 && charge < minChargeCents {
		credit = priceCents - minChargeCents
		if credit < 0 {
			credit = 0
		}
	}
	return GiftSettlement{CreditCents: credit, ChargeCents: priceCents - credit}, nil
}
