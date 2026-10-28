/**
 * The free 15-minute intro session offer. The API owns the booking rules; the
 * UI only asks whether the offer step still has to be shown.
 */
import { describe, expect, it } from "vitest";
import { INTRO_SESSION_DURATION_MIN, needsIntroOffer } from "./intro";

const ANSWERED = "2026-07-29T10:00:00Z";

describe("INTRO_SESSION_DURATION_MIN", () => {
  it("is 15 minutes, shorter than a full session", () => {
    expect(INTRO_SESSION_DURATION_MIN).toBe(15);
  });
});

describe("needsIntroOffer", () => {
  it("shows the step until it has been answered", () => {
    expect(needsIntroOffer({ introOfferAnsweredAt: null })).toBe(true);
  });

  it("never asks twice — skipping counts as an answer", () => {
    expect(needsIntroOffer({ introOfferAnsweredAt: ANSWERED })).toBe(false);
    expect(needsIntroOffer({ introOfferAnsweredAt: new Date(ANSWERED) })).toBe(false);
  });
});
