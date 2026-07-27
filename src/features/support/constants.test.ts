/**
 * Sanity/shape tests for the support-report vocabularies.
 *
 * Category and status keys are stable identifiers stored in the DB; display
 * strings live in the next-intl catalogs under `Support.categories.*` and
 * `Support.statuses.*`, so every key needs a label in BOTH locales and the
 * catalogs must not carry orphan labels.
 */
import { describe, expect, it } from "vitest";
import en from "../../../messages/en.json";
import fa from "../../../messages/fa.json";
import { MAX_REPORTS_PER_DAY, REPORT_CATEGORIES, REPORT_STATUSES } from "./constants";

const STABLE_ID = /^[a-z][a-z0-9_]*$/;

describe("REPORT_CATEGORIES", () => {
  it("is non-empty with unique, stable DB-safe keys", () => {
    expect(REPORT_CATEGORIES.length).toBeGreaterThan(0);
    expect(new Set(REPORT_CATEGORIES).size).toBe(REPORT_CATEGORIES.length);
    for (const category of REPORT_CATEGORIES) expect(category).toMatch(STABLE_ID);
  });

  it('keeps an "other" catch-all so no report is impossible to file', () => {
    expect(REPORT_CATEGORIES).toContain("other");
  });

  it("matches the Support.categories catalog keys exactly, in both locales", () => {
    const expected = [...REPORT_CATEGORIES].sort();
    expect(Object.keys(en.Support.categories).sort()).toEqual(expected);
    expect(Object.keys(fa.Support.categories).sort()).toEqual(expected);
  });

  it("has a non-empty label for every category in both locales", () => {
    const enCategories: Record<string, string> = en.Support.categories;
    const faCategories: Record<string, string> = fa.Support.categories;
    for (const category of REPORT_CATEGORIES) {
      expect(enCategories[category]?.trim()).toBeTruthy();
      expect(faCategories[category]?.trim()).toBeTruthy();
    }
  });
});

describe("REPORT_STATUSES", () => {
  it("pins the lifecycle order open → in_review → resolved", () => {
    expect([...REPORT_STATUSES]).toEqual(["open", "in_review", "resolved"]);
    expect(new Set(REPORT_STATUSES).size).toBe(REPORT_STATUSES.length);
  });

  it("matches the Support.statuses catalog keys exactly, in both locales", () => {
    const expected = [...REPORT_STATUSES].sort();
    expect(Object.keys(en.Support.statuses).sort()).toEqual(expected);
    expect(Object.keys(fa.Support.statuses).sort()).toEqual(expected);
  });

  it("has a non-empty label for every status in both locales", () => {
    const enStatuses: Record<string, string> = en.Support.statuses;
    const faStatuses: Record<string, string> = fa.Support.statuses;
    for (const status of REPORT_STATUSES) {
      expect(enStatuses[status]?.trim()).toBeTruthy();
      expect(faStatuses[status]?.trim()).toBeTruthy();
    }
  });
});

describe("MAX_REPORTS_PER_DAY", () => {
  it("is a small positive integer cap", () => {
    expect(Number.isInteger(MAX_REPORTS_PER_DAY)).toBe(true);
    expect(MAX_REPORTS_PER_DAY).toBeGreaterThanOrEqual(1);
    // The Support.errorTooMany copy tells users to come back "tomorrow", so
    // the cap must stay a per-day throttle, not effectively unlimited.
    expect(MAX_REPORTS_PER_DAY).toBeLessThanOrEqual(50);
  });

  it("pins the current cap", () => {
    expect(MAX_REPORTS_PER_DAY).toBe(5);
  });

  it("has the daily-throttle error copy the cap depends on, in both locales", () => {
    // When the cap is hit the UI shows Support.errorTooMany; if that key
    // vanished the throttle would surface as an unexplained failure.
    expect(en.Support.errorTooMany.trim()).toBeTruthy();
    expect(fa.Support.errorTooMany.trim()).toBeTruthy();
  });
});
