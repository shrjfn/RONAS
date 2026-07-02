import { describe, expect, it } from "vitest";
import { computePayoutSplit, PLATFORM_FEE_BPS } from "./fees";

describe("computePayoutSplit", () => {
  it("takes 25% platform fee by default", () => {
    expect(PLATFORM_FEE_BPS).toBe(2500);
    expect(computePayoutSplit(5000)).toEqual({
      platformFeeCents: 1250,
      therapistPayoutCents: 3750,
    });
  });

  it("always sums exactly to the price, remainder to the therapist", () => {
    for (const price of [1, 3, 99, 101, 4999, 5001, 123457]) {
      for (const bps of [2500, 2750, 3000, 3333]) {
        const { platformFeeCents, therapistPayoutCents } = computePayoutSplit(price, bps);
        expect(platformFeeCents + therapistPayoutCents).toBe(price);
        expect(Number.isInteger(platformFeeCents)).toBe(true);
        expect(platformFeeCents).toBeLessThanOrEqual((price * bps) / 10_000);
      }
    }
  });

  it("rounds the fee down (never overcharges the therapist's share)", () => {
    // 3999 * 25% = 999.75 → fee 999, payout 3000
    expect(computePayoutSplit(3999)).toEqual({
      platformFeeCents: 999,
      therapistPayoutCents: 3000,
    });
  });

  it("handles edge fees", () => {
    expect(computePayoutSplit(5000, 0)).toEqual({ platformFeeCents: 0, therapistPayoutCents: 5000 });
    expect(computePayoutSplit(5000, 10_000)).toEqual({ platformFeeCents: 5000, therapistPayoutCents: 0 });
    expect(computePayoutSplit(0)).toEqual({ platformFeeCents: 0, therapistPayoutCents: 0 });
  });

  it("rejects invalid input", () => {
    expect(() => computePayoutSplit(12.5)).toThrow();
    expect(() => computePayoutSplit(-1)).toThrow();
    expect(() => computePayoutSplit(5000, 10_001)).toThrow();
  });
});
