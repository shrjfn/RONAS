/**
 * The free intro session: 15 minutes with the therapist a client chose, at no
 * cost and with no card, offered once between intake and matching. The API
 * decides what is available and which mode a booking starts in; the UI only
 * needs the length and whether the offer step has been answered.
 */

/** Length of the free intro session, minutes. */
export const INTRO_SESSION_DURATION_MIN = 15;

export type IntroState = {
  /** null until the client answers the offer step */
  introOfferAnsweredAt: Date | string | null;
  introSessionOptIn: boolean;
  /** the client already holds (or has taken) their free intro session */
  used: boolean;
};

/** The offer step is shown exactly once — until it has been answered. */
export function needsIntroOffer(state: Pick<IntroState, "introOfferAnsweredAt">): boolean {
  return state.introOfferAnsweredAt === null;
}
