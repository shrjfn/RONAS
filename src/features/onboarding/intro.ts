/**
 * The free intro session: 15 minutes with the therapist a client chose, at no
 * cost and with no card, offered once between intake and matching.
 *
 * The rules live here as pure functions so both the onboarding step and the
 * booking page decide from the same facts, and so they can be unit-tested
 * without a database. They take the client-profile field names as they are
 * stored, so a profile row can be handed straight in. Three inputs decide
 * everything:
 *
 *  - `introOfferAnsweredAt` — was the offer step decided (either way)?
 *  - `introSessionOptIn`    — what they picked; it sets the default path only
 *  - `used`                 — a live (non-cancelled) intro booking exists
 *
 * Skipping the offer is never a dead end: the entitlement is spent by booking
 * it, not by declining it, so a client who skipped can still start with the
 * intro from the booking page — and a client who claimed it can still book a
 * full session instead.
 */

/** Length of the free intro session, minutes. */
export const INTRO_SESSION_DURATION_MIN = 15;

/** Explicit choice made on the booking page, overriding the intake answer. */
export type IntroOverride = "intro" | "full";

export type IntroState = {
  /** null until the client answers the offer step */
  introOfferAnsweredAt: Date | null;
  introSessionOptIn: boolean;
  /** the client already holds (or has taken) their free intro session */
  used: boolean;
};

/** The offer step is shown exactly once — until it has been answered. */
export function needsIntroOffer(state: Pick<IntroState, "introOfferAnsweredAt">): boolean {
  return state.introOfferAnsweredAt === null;
}

/** Whether the free intro is still available to this client. */
export function introAvailable(state: Pick<IntroState, "used">): boolean {
  return !state.used;
}

/**
 * Which kind of session the booking page should offer: the free 15-minute
 * intro, or a full paid session. An unavailable intro can never be chosen,
 * whatever the client asked for.
 */
export function introBookingMode(
  state: IntroState,
  override?: IntroOverride
): "intro" | "full" {
  if (!introAvailable(state)) return "full";
  if (override) return override;
  return state.introSessionOptIn ? "intro" : "full";
}
