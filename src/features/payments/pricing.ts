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
