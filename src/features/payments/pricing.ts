/**
 * Sliding-scale pricing and subscription plan definitions.
 *
 * Sliding scale is deterministic code (PRD 4.4): the client's self-attested
 * budget tier maps to a fixed percentage discount applied to whatever is
 * being charged — a session at the therapist's rate or the subscription
 * price. All amounts are integer minor units; discounts round in the
 * client's favor (discount rounded up ⇒ price rounded down).
 */

import type { clientProfiles } from "@/db/schema";

export type BudgetTier = (typeof clientProfiles.$inferSelect)["budgetTier"];

// Discount in basis points per tier. Both parties share the discount:
// the payout split is computed on the discounted price.
export const TIER_DISCOUNT_BPS: Record<BudgetTier, number> = {
  standard: 0,
  reduced: 2000, // 20% off
  sliding: 4000, // 40% off
};

export function applySlidingScale(priceCents: number, tier: BudgetTier): number {
  if (!Number.isInteger(priceCents) || priceCents < 0) {
    throw new Error("priceCents must be a non-negative integer");
  }
  const bps = TIER_DISCOUNT_BPS[tier];
  const discount = Math.ceil((priceCents * bps) / 10_000);
  return priceCents - discount;
}

/**
 * The standard per-session rate, in minor units.
 *
 * Therapists may set their own rate, so this is not what every session costs —
 * it is the figure a new therapist profile is created with (the `default(5000)`
 * on `therapistProfiles.sessionPriceCents` in `src/db/schema.ts`) and therefore
 * the rate the marketing site is entitled to quote. The landing page derives
 * every price it prints from this constant via the functions in this module,
 * so the advertised numbers cannot drift from what the billing engine charges.
 *
 * Changing it means changing what the site advertises: keep the schema default
 * in step (`pricing.test.ts` asserts the two match).
 */
export const LIST_SESSION_PRICE_CENTS = 5_000;

/**
 * The launch subscription plan (PRD: "from $129/month"). Sessions are
 * consumed as credits within the current billing period; unused credits
 * do not roll over.
 */
export const CARE_PLAN = {
  id: "care_monthly" as const,
  priceCents: 12_900,
  currency: "USD",
  sessionsPerPeriod: 4,
};

export function subscriptionPriceForTier(tier: BudgetTier): number {
  return applySlidingScale(CARE_PLAN.priceCents, tier);
}

/**
 * Prepaid session package: the second of the two purchase models a client
 * chooses between at booking time (the first being a single session). It
 * holds exactly one month's worth of Care-plan sessions, which is what makes
 * it the on-ramp to the subscription — once a full package has been
 * delivered, the monthly plan can take over (auto-subscription.ts).
 */
export const SESSION_PACKAGE = {
  sessions: 4,
  // discount on each session for paying four up front
  discountBps: 1000, // 10% off
  // prepaid credits expire so balances don't sit on the books indefinitely
  validityDays: 120,
} as const;

/**
 * Per-credit price inside a package: the sliding scale applies first (it is
 * the client's standing rate), then the package discount on top. Both round
 * in the client's favor.
 */
export function packageSessionPriceCents(sessionPriceCents: number, tier: BudgetTier): number {
  const discounted = applySlidingScale(sessionPriceCents, tier);
  const discount = Math.ceil((discounted * SESSION_PACKAGE.discountBps) / 10_000);
  return discounted - discount;
}

/** Total charged for a package — an exact multiple of the credit price, so no remainder. */
export function packagePriceCents(sessionPriceCents: number, tier: BudgetTier): number {
  return packageSessionPriceCents(sessionPriceCents, tier) * SESSION_PACKAGE.sessions;
}

/**
 * Expiry of a freshly purchased package. A fixed elapsed duration, not a
 * calendar offset — no wall-clock or zone is involved, so DST can't move it.
 */
export function packageExpiresAt(purchasedAt: Date): Date {
  return new Date(purchasedAt.getTime() + SESSION_PACKAGE.validityDays * 24 * 60 * 60 * 1000);
}
