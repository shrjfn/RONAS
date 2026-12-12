// Package onboarding holds intake vocabularies and the intro-session offer.
package onboarding

// Concerns are the stable concern ids stored on a client profile.
// Specialties is the same slice, so therapist specialties cannot drift from it.
var Concerns = []string{
	"anxiety",
	"depression",
	"relationships",
	"family",
	"migration",
	"identity",
	"grief",
	"stress",
}

// Specialties aliases Concerns.
var Specialties = Concerns

// Dialects are the session languages a client can prefer.
var Dialects = []string{"farsi", "dari", "english"}

// Approaches are the therapy approaches a therapist may list (audit F-44).
// Clients see each with a plain-language explanation from the web catalogs
// (Onboarding.approaches), which need clinical sign-off like the crisis lines.
var Approaches = []string{
	"cbt", "act", "psychodynamic", "person_centred", "emdr", "schema",
	"dbt", "mindfulness", "family_systems", "solution_focused", "integrative",
}

// MaxApproaches caps how many approaches one profile lists.
const MaxApproaches = 6

// BudgetTiers are the three price tiers, most room to least.
var BudgetTiers = []string{"standard", "reduced", "sliding"}

// TierMaxPriceCents is the match cap for each budget tier, in minor units.
// This is not the sliding-scale discount.
var TierMaxPriceCents = map[string]int64{
	"standard": 5000,
	"reduced":  4000,
	"sliding":  3000,
}
