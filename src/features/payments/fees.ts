/**
 * Payout-split math for pay-per-session bookings.
 * All amounts are integer minor units (cents); the split must always sum
 * exactly to the price — rounding remainders go to the therapist.
 */

// Platform fee in basis points (25% — PRD allows 25–30%).
export const PLATFORM_FEE_BPS = 2500;

export type PayoutSplit = {
  platformFeeCents: number;
  therapistPayoutCents: number;
};

export function computePayoutSplit(priceCents: number, feeBps: number = PLATFORM_FEE_BPS): PayoutSplit {
  if (!Number.isInteger(priceCents) || priceCents < 0) {
    throw new Error("priceCents must be a non-negative integer");
  }
  if (!Number.isInteger(feeBps) || feeBps < 0 || feeBps > 10_000) {
    throw new Error("feeBps must be an integer between 0 and 10000");
  }
  const platformFeeCents = Math.floor((priceCents * feeBps) / 10_000);
  return { platformFeeCents, therapistPayoutCents: priceCents - platformFeeCents };
}
