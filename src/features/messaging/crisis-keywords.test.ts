/**
 * Deterministic crisis-keyword screen — coverage beyond crisis.test.ts.
 *
 * crisis.test.ts already covers the basic English/Persian positives and two
 * benign negatives. This file covers what it does not: casing and spelling
 * variants, Persian orthographic forms (Arabic yeh, ZWNJ vs. solid script),
 * the remaining patterns (overdose, self-harm, خودزنی, …), edge inputs, and
 * documented gaps in the patterns. Per CLAUDE.md, this logic must fail OPEN:
 * over-triggering is acceptable, missing a common phrasing is not.
 */
import { describe, expect, it, test } from "vitest";
import { matchesCrisisKeywords } from "./crisis-keywords";

describe("English variants and casing", () => {
  it("is case-insensitive", () => {
    expect(matchesCrisisKeywords("I WANT TO KILL MYSELF")).toBe(true);
    expect(matchesCrisisKeywords("Suicidal thoughts again")).toBe(true);
  });

  it("matches self-harm spelling variants", () => {
    expect(matchesCrisisKeywords("self-harm")).toBe(true);
    expect(matchesCrisisKeywords("self harm urges")).toBe(true);
    expect(matchesCrisisKeywords("selfharm")).toBe(true);
  });

  it("matches the remaining English patterns", () => {
    expect(matchesCrisisKeywords("thinking about taking an overdose")).toBe(true);
    expect(matchesCrisisKeywords("there is no reason to live")).toBe(true);
    expect(matchesCrisisKeywords("I keep hurting myself")).toBe(true);
    expect(matchesCrisisKeywords("harming myself")).toBe(true);
    expect(matchesCrisisKeywords("I hurt my self")).toBe(true);
    expect(matchesCrisisKeywords("I want to end it all")).toBe(true);
    expect(matchesCrisisKeywords("thinking about ending it all")).toBe(true);
  });

  it("matches apostrophe-less typing", () => {
    expect(matchesCrisisKeywords("I dont want to live")).toBe(true);
    expect(matchesCrisisKeywords("I dont want to be alive")).toBe(true);
  });
});

describe("Persian orthographic forms", () => {
  it("matches the Arabic-yeh spelling of خودکشی", () => {
    // U+064A (Arabic yeh) instead of U+06CC (Persian yeh) — common on
    // Arabic-layout keyboards.
    expect(matchesCrisisKeywords("خودکشي")).toBe(true);
  });

  it("matches conversational and solid-script forms of «نمی‌خواهم زنده باشم»", () => {
    expect(matchesCrisisKeywords("نمی‌خوام زنده باشم")).toBe(true); // ZWNJ + short form
    expect(matchesCrisisKeywords("نمیخوام زنده باشم")).toBe(true); // solid, no ZWNJ
  });

  it("matches self-killing phrasings with either object marker", () => {
    expect(matchesCrisisKeywords("می‌خواهم خودمو بکشم")).toBe(true);
    expect(matchesCrisisKeywords("می‌خواهم خودم رو بکشم")).toBe(true);
  });

  it("matches the remaining Persian patterns", () => {
    expect(matchesCrisisKeywords("می‌خواهم به زندگیم پایان بدهم")).toBe(true);
    expect(matchesCrisisKeywords("فکر می‌کنم بمیرم بهتره")).toBe(true);
    expect(matchesCrisisKeywords("خودزنی می‌کنم")).toBe(true);
    expect(matchesCrisisKeywords("به آسیب به خود فکر می‌کنم")).toBe(true);
  });
});

describe("edge inputs", () => {
  it("returns false for empty and whitespace-only input", () => {
    expect(matchesCrisisKeywords("")).toBe(false);
    expect(matchesCrisisKeywords("   ")).toBe(false);
  });

  it("is stateless across repeated calls on the same input", () => {
    // Guards against a /g or /y flag creeping into CRISIS_PATTERNS:
    // RegExp.prototype.test then mutates lastIndex, making alternate calls
    // return false — an intermittent fail-closed bug this loop would catch.
    for (let round = 0; round < 3; round++) {
      expect(matchesCrisisKeywords("thinking about suicide")).toBe(true);
      expect(matchesCrisisKeywords("به خودکشی فکر می‌کنم")).toBe(true);
    }
  });

  it("matches crisis phrases embedded mid-message across lines", () => {
    // Patterns must match anywhere in a longer message, not only when the
    // message IS the phrase (guards against someone anchoring with ^/$).
    expect(
      matchesCrisisKeywords("Session went ok I guess.\nBut honestly I dont want to be alive.\nSee you Tuesday."),
    ).toBe(true);
    expect(matchesCrisisKeywords("سلام دکتر\nراستش این روزها نمی‌خوام زنده باشم\nممنون")).toBe(true);
  });

  it("does not flag a benign use of 'kill'", () => {
    expect(matchesCrisisKeywords("I have some time to kill before my flight")).toBe(false);
  });

  it("errs open on ambiguous mentions (by design)", () => {
    // Fail-open: any mention of "suicide" surfaces resources, even in a
    // clearly non-crisis context. Over-triggering is the intended trade-off.
    expect(matchesCrisisKeywords("she volunteers on a suicide prevention hotline")).toBe(true);
    // Same trade-off for the "killing me" idiom — word boundaries would not
    // help here because the words literally appear.
    expect(matchesCrisisKeywords("my back is killing me")).toBe(true);
  });
});

describe("known gaps in the keyword patterns (documented bugs)", () => {
  // BUG: src/features/messaging/crisis-keywords.ts:8 — `end(ing)? (my|it all)`
  // is not word-bounded, so any word merely CONTAINING "ending" ("attending",
  // "spending", …) followed by "my" is flagged as crisis language. Expected
  // correct behavior: a purely benign sentence like the one below returns
  // false (the pattern should anchor on word boundaries, e.g. /\bend(ing)?\b/).
  test.fails("does not flag 'attending my graduation' via the 'ending my' substring", () => {
    expect(matchesCrisisKeywords("I am attending my graduation ceremony")).toBe(false);
  });

  // BUG: src/features/messaging/crisis-keywords.ts:10 — `نمی‌?خوا(هم|م) زنده`
  // only allows an optional ZWNJ (U+200C) between «نمی» and «خوام», but a
  // plain space there is an extremely common way to type the same phrase.
  // That input currently fails CLOSED (no resources shown), which violates
  // the fail-open mandate. Expected correct behavior: it returns true
  // (e.g. allow [‌\s]? in the pattern).
  test.fails("flags the space-separated form «نمی خوام زنده باشم»", () => {
    expect(matchesCrisisKeywords("نمی خوام زنده باشم")).toBe(true);
  });
});
