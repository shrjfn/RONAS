import { describe, expect, it } from "vitest";
import {
  applySlidingScale,
  subscriptionPriceForTier,
  CARE_PLAN,
  LIST_SESSION_PRICE_CENTS,
  TIER_DISCOUNT_BPS,
} from "./pricing";

describe("applySlidingScale", () => {
  it("leaves standard-tier prices untouched", () => {
    expect(applySlidingScale(5000, "standard")).toBe(5000);
  });

  it("applies the tier discounts", () => {
    expect(applySlidingScale(5000, "reduced")).toBe(4000); // 20% off
    expect(applySlidingScale(5000, "sliding")).toBe(3000); // 40% off
  });

  it("rounds the discount up (price rounded in the client's favor)", () => {
    // 3999 * 20% = 799.8 → discount 800 → price 3199
    expect(applySlidingScale(3999, "reduced")).toBe(3199);
    // 101 * 40% = 40.4 → discount 41 → price 60
    expect(applySlidingScale(101, "sliding")).toBe(60);
  });

  it("returns integer, non-negative prices for all tiers", () => {
    for (const price of [0, 1, 99, 4001, 6500, 12_900]) {
      for (const tier of Object.keys(TIER_DISCOUNT_BPS) as (keyof typeof TIER_DISCOUNT_BPS)[]) {
        const p = applySlidingScale(price, tier);
        expect(Number.isInteger(p)).toBe(true);
        expect(p).toBeGreaterThanOrEqual(0);
        expect(p).toBeLessThanOrEqual(price);
      }
    }
  });

  it("rejects invalid input", () => {
    expect(() => applySlidingScale(12.5, "standard")).toThrow();
    expect(() => applySlidingScale(-1, "reduced")).toThrow();
  });
});

describe("subscriptionPriceForTier", () => {
  it("matches the PRD launch price at standard tier", () => {
    expect(subscriptionPriceForTier("standard")).toBe(CARE_PLAN.priceCents);
    expect(CARE_PLAN.priceCents).toBe(12_900);
  });

  it("discounts the plan for reduced and sliding tiers", () => {
    expect(subscriptionPriceForTier("reduced")).toBe(10_320);
    expect(subscriptionPriceForTier("sliding")).toBe(7_740);
  });
});

describe("LIST_SESSION_PRICE_CENTS", () => {
  // The landing page quotes this constant as the standard rate. The API's
  // schema default for a new therapist profile is the same 5000 cents.
  it("is a whole number of minor units", () => {
    expect(Number.isInteger(LIST_SESSION_PRICE_CENTS)).toBe(true);
    expect(LIST_SESSION_PRICE_CENTS).toBe(5000);
  });
});
