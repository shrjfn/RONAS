/**
 * Sanity/shape tests for the shared onboarding vocabularies.
 *
 * These keys are stable identifiers stored in the DB, and their display
 * strings live in the next-intl catalogs under `Onboarding.*` — so every key
 * must have a label in BOTH locales, and the catalogs must not carry orphan
 * labels for keys that no longer exist.
 */
import { describe, expect, it } from "vitest";
import en from "../../../messages/en.json";
import fa from "../../../messages/fa.json";
import {
  BUDGET_TIERS,
  CONCERNS,
  DIALECTS,
  SPECIALTIES,
  TIER_MAX_PRICE_CENTS,
} from "./constants";

const STABLE_ID = /^[a-z][a-z0-9_]*$/;

const PERSIAN_DIGITS = "۰۱۲۳۴۵۶۷۸۹";
const toPersianDigits = (n: number): string =>
  String(n).replace(/[0-9]/g, (d) => PERSIAN_DIGITS[Number(d)]);

describe("CONCERNS", () => {
  it("is non-empty with unique, stable DB-safe keys", () => {
    expect(CONCERNS.length).toBeGreaterThan(0);
    expect(new Set(CONCERNS).size).toBe(CONCERNS.length);
    for (const concern of CONCERNS) expect(concern).toMatch(STABLE_ID);
  });

  it("matches the Onboarding.concerns catalog keys exactly, in both locales", () => {
    const expected = [...CONCERNS].sort();
    expect(Object.keys(en.Onboarding.concerns).sort()).toEqual(expected);
    expect(Object.keys(fa.Onboarding.concerns).sort()).toEqual(expected);
  });

  it("has a non-empty label for every concern in both locales", () => {
    const enConcerns: Record<string, string> = en.Onboarding.concerns;
    const faConcerns: Record<string, string> = fa.Onboarding.concerns;
    for (const concern of CONCERNS) {
      expect(enConcerns[concern]?.trim()).toBeTruthy();
      expect(faConcerns[concern]?.trim()).toBeTruthy();
    }
  });
});

describe("DIALECTS", () => {
  it("offers exactly the supported session languages", () => {
    // Persian and Dari are first-class (PRD); English rounds out the set.
    expect([...DIALECTS].sort()).toEqual(["dari", "english", "farsi"]);
    expect(new Set(DIALECTS).size).toBe(DIALECTS.length);
  });

  it("matches the Onboarding.dialects catalog keys exactly, in both locales", () => {
    const expected = [...DIALECTS].sort();
    expect(Object.keys(en.Onboarding.dialects).sort()).toEqual(expected);
    expect(Object.keys(fa.Onboarding.dialects).sort()).toEqual(expected);
  });

  it("has a non-empty label for every dialect in both locales", () => {
    const enDialects: Record<string, string> = en.Onboarding.dialects;
    const faDialects: Record<string, string> = fa.Onboarding.dialects;
    for (const dialect of DIALECTS) {
      expect(enDialects[dialect]?.trim()).toBeTruthy();
      expect(faDialects[dialect]?.trim()).toBeTruthy();
    }
  });
});

describe("BUDGET_TIERS and TIER_MAX_PRICE_CENTS", () => {
  it("defines exactly the three price tiers", () => {
    expect([...BUDGET_TIERS]).toEqual(["standard", "reduced", "sliding"]);
    expect(new Set(BUDGET_TIERS).size).toBe(BUDGET_TIERS.length);
  });

  it("covers every tier with an integer minor-unit cap and nothing else", () => {
    expect(Object.keys(TIER_MAX_PRICE_CENTS).sort()).toEqual([...BUDGET_TIERS].sort());
    for (const tier of BUDGET_TIERS) {
      const cents = TIER_MAX_PRICE_CENTS[tier];
      // Money is integer minor units — never floats (CLAUDE.md).
      expect(Number.isInteger(cents)).toBe(true);
      expect(cents).toBeGreaterThan(0);
    }
  });

  it("pins the published caps (keep catalog copy in sync when changing)", () => {
    expect(TIER_MAX_PRICE_CENTS).toEqual({
      standard: 6500,
      reduced: 5000,
      sliding: 4000,
    });
  });

  it("orders caps standard > reduced > sliding (sliding is the most affordable)", () => {
    expect(TIER_MAX_PRICE_CENTS.standard).toBeGreaterThan(TIER_MAX_PRICE_CENTS.reduced);
    expect(TIER_MAX_PRICE_CENTS.reduced).toBeGreaterThan(TIER_MAX_PRICE_CENTS.sliding);
  });

  it("matches the Onboarding.budget catalog keys exactly, in both locales", () => {
    const expected = [...BUDGET_TIERS].sort();
    expect(Object.keys(en.Onboarding.budget).sort()).toEqual(expected);
    expect(Object.keys(fa.Onboarding.budget).sort()).toEqual(expected);
  });

  it("quotes the same dollar cap in the localized tier copy", () => {
    const enBudget: Record<string, { label: string; detail: string }> = en.Onboarding.budget;
    const faBudget: Record<string, { label: string; detail: string }> = fa.Onboarding.budget;
    for (const tier of BUDGET_TIERS) {
      const cents = TIER_MAX_PRICE_CENTS[tier];
      expect(cents % 100).toBe(0); // published caps are whole dollars
      const dollars = cents / 100;
      expect(enBudget[tier].label.trim()).toBeTruthy();
      expect(faBudget[tier].label.trim()).toBeTruthy();
      // en copy quotes "$65" etc.; fa copy quotes the same amount in
      // Persian digits ("۶۵") — first-class locale, native numerals.
      expect(enBudget[tier].detail).toContain(`$${dollars}`);
      expect(faBudget[tier].detail).toContain(toPersianDigits(dollars));
    }
  });
});

describe("SPECIALTIES", () => {
  it("is the same vocabulary as CONCERNS", () => {
    // The source aliases SPECIALTIES to CONCERNS so client concerns and
    // therapist specialties can never drift apart.
    expect(SPECIALTIES).toBe(CONCERNS);
    expect([...SPECIALTIES]).toEqual([...CONCERNS]);
  });
});
