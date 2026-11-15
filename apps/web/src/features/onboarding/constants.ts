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
