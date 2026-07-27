import { describe, expect, it } from "vitest";
import { anchorOf, DAY_MS, isoDateIn, weekStartDay } from "./date-format";

describe("isoDateIn", () => {
  it("keys an instant by its calendar date in UTC", () => {
    expect(isoDateIn(Date.UTC(2026, 2, 3, 12, 0), "UTC")).toBe("2026-03-03");
    // Midnight belongs to the new day; one minute earlier to the old one.
    expect(isoDateIn(Date.UTC(2026, 2, 3, 0, 0), "UTC")).toBe("2026-03-03");
    expect(isoDateIn(Date.UTC(2026, 2, 2, 23, 59), "UTC")).toBe("2026-03-02");
  });

  it("always emits a Gregorian ISO key with Latin digits, regardless of zone", () => {
    // The key is an internal identifier — it must stay ASCII/Gregorian even
    // when the UI later renders it as a Persian-calendar date.
    for (const tz of ["UTC", "Asia/Tehran", "America/Los_Angeles", "Asia/Dubai", "Europe/London"]) {
      expect(isoDateIn(Date.UTC(2026, 2, 3, 12, 0), tz)).toMatch(/^\d{4}-\d{2}-\d{2}$/);
    }
  });

  it("rolls back to the previous day in negative-offset zones (Los Angeles)", () => {
    // 01:00Z on Mar 3 is still 17:00 on Mar 2 in LA (PST, UTC-8).
    expect(isoDateIn(Date.UTC(2026, 2, 3, 1, 0), "America/Los_Angeles")).toBe("2026-03-02");
  });

  it("moves the LA day boundary when DST starts (Sun 2026-03-08)", () => {
    // Before the switch (PST, UTC-8) local midnight is 08:00Z…
    expect(isoDateIn(Date.UTC(2026, 2, 3, 8, 0), "America/Los_Angeles")).toBe("2026-03-03");
    expect(isoDateIn(Date.UTC(2026, 2, 3, 7, 59), "America/Los_Angeles")).toBe("2026-03-02");
    // …after it (PDT, UTC-7) local midnight is 07:00Z.
    expect(isoDateIn(Date.UTC(2026, 2, 10, 7, 0), "America/Los_Angeles")).toBe("2026-03-10");
    expect(isoDateIn(Date.UTC(2026, 2, 10, 6, 59), "America/Los_Angeles")).toBe("2026-03-09");
  });

  it("handles both London transition mornings", () => {
    // Spring forward Sun 2026-03-29: 00:30Z is 00:30 GMT, still Mar 29.
    expect(isoDateIn(Date.UTC(2026, 2, 29, 0, 30), "Europe/London")).toBe("2026-03-29");
    // That evening London is BST (UTC+1): 23:30Z is already Mar 30 locally.
    expect(isoDateIn(Date.UTC(2026, 2, 29, 23, 30), "Europe/London")).toBe("2026-03-30");
    // Fall back Sun 2026-10-25: 00:30Z during the last BST night is Oct 25.
    expect(isoDateIn(Date.UTC(2026, 9, 25, 0, 30), "Europe/London")).toBe("2026-10-25");
    // After the 01:00Z fall-back London is GMT again: local midnight == 00:00Z.
    expect(isoDateIn(Date.UTC(2026, 9, 25, 23, 59), "Europe/London")).toBe("2026-10-25");
    expect(isoDateIn(Date.UTC(2026, 9, 26, 0, 0), "Europe/London")).toBe("2026-10-26");
  });

  it("rolls forward to the next day in positive-offset zones (Dubai, UTC+4)", () => {
    expect(isoDateIn(Date.UTC(2026, 2, 3, 20, 0), "Asia/Dubai")).toBe("2026-03-04");
    expect(isoDateIn(Date.UTC(2026, 2, 3, 19, 59), "Asia/Dubai")).toBe("2026-03-03");
  });

  it("keeps Tehran at UTC+3:30 year-round — Iran abolished DST in 2022", () => {
    // Winter: local midnight is 20:30Z of the previous day.
    expect(isoDateIn(Date.UTC(2026, 2, 2, 20, 30), "Asia/Tehran")).toBe("2026-03-03");
    expect(isoDateIn(Date.UTC(2026, 2, 2, 20, 29), "Asia/Tehran")).toBe("2026-03-02");
    // Summer: the boundary must NOT shift to +4:30 (the pre-2022 DST offset).
    expect(isoDateIn(Date.UTC(2026, 6, 15, 20, 30), "Asia/Tehran")).toBe("2026-07-16");
    expect(isoDateIn(Date.UTC(2026, 6, 15, 20, 29), "Asia/Tehran")).toBe("2026-07-15");
  });
});

describe("anchorOf", () => {
  it("returns the UTC-midnight instant for a key", () => {
    expect(anchorOf("2026-03-03")).toBe(Date.UTC(2026, 2, 3));
    expect(new Date(anchorOf("2026-03-03")).toISOString()).toBe("2026-03-03T00:00:00.000Z");
  });

  it("handles leap days", () => {
    expect(new Date(anchorOf("2028-02-29")).toISOString()).toBe("2028-02-29T00:00:00.000Z");
  });

  it("roundtrips with isoDateIn under UTC", () => {
    for (const key of ["2026-01-01", "2026-03-08", "2026-12-31", "2028-02-29"]) {
      expect(isoDateIn(anchorOf(key), "UTC")).toBe(key);
    }
  });

  it("steps whole days with DAY_MS across month and year boundaries", () => {
    // Anchors are UTC instants, so DAY_MS arithmetic on them is DST-free.
    expect(DAY_MS).toBe(24 * 60 * 60 * 1000);
    expect(anchorOf("2026-03-31") + DAY_MS).toBe(anchorOf("2026-04-01"));
    expect(anchorOf("2026-12-31") + DAY_MS).toBe(anchorOf("2027-01-01"));
    expect(anchorOf("2028-02-28") + DAY_MS).toBe(anchorOf("2028-02-29"));
  });
});

describe("weekStartDay", () => {
  it("starts the Persian week on Saturday", () => {
    expect(weekStartDay("fa")).toBe(6);
    expect(weekStartDay("fa-IR")).toBe(6);
  });

  it("starts the English (US) week on Sunday", () => {
    expect(weekStartDay("en")).toBe(0);
    expect(weekStartDay("en-US")).toBe(0);
  });

  it("uses real locale week data beyond the fa/en fallbacks (en-GB → Monday)", () => {
    // The hardcoded fallback would say Sunday; weekInfo must win.
    expect(weekStartDay("en-GB")).toBe(1);
  });

  it("falls back by locale prefix when the tag cannot be parsed", () => {
    expect(weekStartDay("fa!!")).toBe(6); // RangeError path, fa prefix
    expect(weekStartDay("not a locale")).toBe(0); // RangeError path, non-fa
  });

  it("always returns a getUTCDay() index (0–6)", () => {
    for (const locale of ["fa", "fa-IR", "en", "en-US", "en-GB", "de-DE", "ar-EG"]) {
      const day = weekStartDay(locale);
      expect(Number.isInteger(day)).toBe(true);
      expect(day).toBeGreaterThanOrEqual(0);
      expect(day).toBeLessThanOrEqual(6);
    }
  });
});
