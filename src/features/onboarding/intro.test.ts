/**
 * Rules for the free 15-minute intro session. The entitlement is spent by
 * booking it, never by declining it — these tests pin that, since getting it
 * wrong either gives a client two free sessions or strands one who skipped.
 */
import { describe, expect, it } from "vitest";
import {
  INTRO_SESSION_DURATION_MIN,
  introAvailable,
  introBookingMode,
  needsIntroOffer,
  type IntroState,
} from "./intro";

const ANSWERED = new Date("2026-07-29T10:00:00Z");

/** A client-profile-shaped state: the offer is answered unless told otherwise. */
const state = (
  introSessionOptIn: boolean,
  used: boolean,
  introOfferAnsweredAt: Date | null = ANSWERED
): IntroState => ({ introOfferAnsweredAt, introSessionOptIn, used });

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
  });
});

describe("introAvailable", () => {
  it("is available until a live intro booking exists", () => {
    expect(introAvailable({ used: false })).toBe(true);
    expect(introAvailable({ used: true })).toBe(false);
  });
});

describe("introBookingMode", () => {
  it("defaults to the intro for a client who claimed it", () => {
    expect(introBookingMode(state(true, false))).toBe("intro");
  });

  it("defaults to a full session for a client who skipped", () => {
    expect(introBookingMode(state(false, false))).toBe("full");
  });

  it("lets a client who skipped still take the intro later", () => {
    expect(introBookingMode(state(false, false), "intro")).toBe("intro");
  });

  it("lets a client who claimed it book a full session instead", () => {
    expect(introBookingMode(state(true, false), "full")).toBe("full");
  });

  it("refuses a second free session, whatever the client or the flag asks for", () => {
    expect(introBookingMode(state(true, true))).toBe("full");
    expect(introBookingMode(state(true, true), "intro")).toBe("full");
  });

  it("offers the intro before the step is answered", () => {
    // Route guards send an unanswered client to the offer step, but a direct
    // hit on the booking page must not silently drop the entitlement.
    expect(introBookingMode(state(false, false, null), "intro")).toBe("intro");
  });
});
