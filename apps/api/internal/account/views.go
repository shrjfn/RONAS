package account

import (
	"encoding/json"
	"time"

	"github.com/ronas/api/internal/model"
)

// UserView is the session-shaped user.
type UserView struct {
	ID               string  `json:"id"`
	Name             string  `json:"name"`
	Email            string  `json:"email"`
	Role             string  `json:"role"`
	Image            *string `json:"image"`
	TwoFactorEnabled bool    `json:"twoFactorEnabled"`
}

// AccountView is the account row the session does not carry.
type AccountView struct {
	Name             string  `json:"name"`
	Email            string  `json:"email"`
	EmailVerified    bool    `json:"emailVerified"`
	Phone            *string `json:"phone"`
	Image            *string `json:"image"`
	TwoFactorEnabled bool    `json:"twoFactorEnabled"`
	CreatedAt        string  `json:"createdAt"`
}

// MeView is GET /me. Profile is a ClientView, a TherapistView, or null.
// ContextRole is client, therapist, onboarding (the profile row is missing), or
// admin (staff, which has no profile and never onboards).
type MeView struct {
	OK          bool        `json:"ok"`
	User        UserView    `json:"user"`
	Account     AccountView `json:"account"`
	ContextRole string      `json:"contextRole"`
	Profile     any         `json:"profile"`
}

// ClientView is the client profile without the note and without ciphertext.
type ClientView struct {
	ID                          string          `json:"id"`
	Concerns                    json.RawMessage `json:"concerns"`
	PreferredDialect            string          `json:"preferredDialect"`
	BudgetTier                  string          `json:"budgetTier"`
	Timezone                    string          `json:"timezone"`
	PreferredLocale             string          `json:"preferredLocale"`
	IntakeCrisisFlagged         bool            `json:"intakeCrisisFlagged"`
	IntroOfferAnsweredAt        *string         `json:"introOfferAnsweredAt"`
	IntroSessionOptIn           bool            `json:"introSessionOptIn"`
	ShareProgressWithTherapist  bool            `json:"shareProgressWithTherapist"`
	AutoRenewOptIn              bool            `json:"autoRenewOptIn"`
	AutoSubscriptionActivatedAt *string         `json:"autoSubscriptionActivatedAt"`
	SelectedTherapistID         *string         `json:"selectedTherapistId"`
}

// IntakeView is GET /me/intake: the client profile plus the decrypted note.
// The note is null when none was saved.
type IntakeView struct {
	ClientView
	Note *string `json:"note"`
}

// TherapistView is the owner's therapist profile. No stripeAccountId.
type TherapistView struct {
	ID                      string          `json:"id"`
	Headline                *string         `json:"headline"`
	Bio                     *string         `json:"bio"`
	NameFa                  *string         `json:"nameFa"`
	HeadlineFa              *string         `json:"headlineFa"`
	BioFa                   *string         `json:"bioFa"`
	Specialties             json.RawMessage `json:"specialties"`
	Dialects                json.RawMessage `json:"dialects"`
	Approaches              json.RawMessage `json:"approaches"`
	LicenseCountry          *string         `json:"licenseCountry"`
	LicenseRegion           *string         `json:"licenseRegion"`
	LicenseNumber           *string         `json:"licenseNumber"`
	SessionPriceCents       int32           `json:"sessionPriceCents"`
	Currency                string          `json:"currency"`
	Timezone                string          `json:"timezone"`
	PayoutsEnabled          bool            `json:"payoutsEnabled"`
	VettingStatus           string          `json:"vettingStatus"`
	VettingCredentials      string          `json:"vettingCredentials"`
	VettingCulturalReview   string          `json:"vettingCulturalReview"`
	VettingTrialSessions    string          `json:"vettingTrialSessions"`
	CancellationWindowHours int32           `json:"cancellationWindowHours"`
}

func clientView(p model.ClientProfile) ClientView {
	v := ClientView{
		ID:                          p.ID.String(),
		Concerns:                    jsonArray(p.Concerns),
		PreferredDialect:            p.PreferredDialect,
		BudgetTier:                  p.BudgetTier,
		Timezone:                    p.Timezone,
		PreferredLocale:             p.PreferredLocale,
		IntakeCrisisFlagged:         p.IntakeCrisisFlagged,
		IntroOfferAnsweredAt:        rfc3339(p.IntroOfferAnsweredAt),
		IntroSessionOptIn:           p.IntroSessionOptIn,
		ShareProgressWithTherapist:  p.ShareProgressWithTherapist,
		AutoRenewOptIn:              p.AutoRenewOptIn,
		AutoSubscriptionActivatedAt: rfc3339(p.AutoSubscriptionActivatedAt),
	}
	if p.SelectedTherapistID != nil {
		id := p.SelectedTherapistID.String()
		v.SelectedTherapistID = &id
	}
	return v
}

func therapistView(p model.TherapistProfile) TherapistView {
	return TherapistView{
		ID:                      p.ID.String(),
		Headline:                p.Headline,
		Bio:                     p.Bio,
		NameFa:                  p.NameFa,
		HeadlineFa:              p.HeadlineFa,
		BioFa:                   p.BioFa,
		Specialties:             jsonArray(p.Specialties),
		Dialects:                jsonArray(p.Dialects),
		Approaches:              jsonArray(p.Approaches),
		LicenseCountry:          p.LicenseCountry,
		LicenseRegion:           p.LicenseRegion,
		LicenseNumber:           p.LicenseNumber,
		SessionPriceCents:       p.SessionPriceCents,
		Currency:                p.Currency,
		Timezone:                p.Timezone,
		PayoutsEnabled:          p.PayoutsEnabled,
		VettingStatus:           p.VettingStatus,
		VettingCredentials:      p.VettingCredentials,
		VettingCulturalReview:   p.VettingCulturalReview,
		VettingTrialSessions:    p.VettingTrialSessions,
		CancellationWindowHours: p.CancellationWindowHours,
	}
}

// jsonArray returns the stored array, or [] when it is empty or not valid JSON.
func jsonArray(raw []byte) json.RawMessage {
	if len(raw) == 0 || !json.Valid(raw) {
		return json.RawMessage("[]")
	}
	return json.RawMessage(raw)
}

func rfc3339(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}
