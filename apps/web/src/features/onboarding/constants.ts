// Shared onboarding vocabularies. Keys are stable identifiers stored in the DB;
// display strings live in the next-intl catalogs under Onboarding.*.

export const CONCERNS = [
  "anxiety",
  "depression",
  "relationships",
  "family",
  "migration",
  "identity",
  "grief",
  "stress",
] as const;
export type Concern = (typeof CONCERNS)[number];

export const DIALECTS = ["farsi", "dari", "english"] as const;
export type Dialect = (typeof DIALECTS)[number];

/**
 * Therapy approaches a therapist may list (audit F-44). Mirrors
 * `onboarding.Approaches` and `MaxApproaches` in the API, which refuses any
 * other key. Labels and plain-language explanations live in
 * `Onboarding.approaches`; they need clinical sign-off before launch.
 */
export const APPROACHES = [
  "cbt",
  "act",
  "psychodynamic",
  "person_centred",
  "emdr",
  "schema",
  "dbt",
  "mindfulness",
  "family_systems",
  "solution_focused",
  "integrative",
] as const;
export type Approach = (typeof APPROACHES)[number];
export const MAX_APPROACHES = 6;

export const BUDGET_TIERS = ["standard", "reduced", "sliding"] as const;
export type BudgetTier = (typeof BUDGET_TIERS)[number];

// Max per-session price (minor units, USD) a client in each tier can be matched to.
// Licensing/jurisdiction filtering happens at booking time and is deterministic code.
export const TIER_MAX_PRICE_CENTS: Record<BudgetTier, number> = {
  standard: 5000,
  reduced: 4000,
  sliding: 3000,
};

export const SPECIALTIES = CONCERNS;
