/**
 * Session-model rules: prepaid packages and the automatic step up to a
 * subscription.
 *
 * A client picks how they pay at booking time — a single session, or a
 * package of {@link SESSION_PACKAGE.sessions} sessions bought up front. Once a
 * full package has actually been *delivered*, the monthly plan takes over and
 * renews one package worth of sessions per month.
 *
 * Everything here is pure and deterministic so the rules can be unit-tested
 * without Stripe or the database; the server-side effects live in
 * `auto-subscription.ts` and `queries.ts`.
 */

import { SESSION_PACKAGE } from "./pricing";

/** Delivered sessions required before the subscription can take over. */
export const SESSIONS_FOR_AUTO_SUBSCRIPTION = SESSION_PACKAGE.sessions;

export type DeliverableBooking = {
  startsAt: Date;
  durationMin: number;
  status: string;
};

/**
 * A session counts as delivered once it has actually finished — the whole
 * slot has elapsed and it was never cancelled. `completed` is honoured even
 * for a future instant so a manual completion is never undercounted.
 */
export function isDelivered(booking: DeliverableBooking, now: Date): boolean {
  if (booking.status === "completed") return true;
  if (booking.status !== "confirmed") return false;
  return booking.startsAt.getTime() + booking.durationMin * 60_000 <= now.getTime();
}

export function countDeliveredSessions(bookings: DeliverableBooking[], now: Date): number {
  return bookings.reduce((n, b) => (isDelivered(b, now) ? n + 1 : n), 0);
}

export type PackageCredit = {
  id: string;
  sessionsTotal: number;
  used: number;
  remaining: number;
  sessionPriceCents: number;
  currency: string;
  expiresAt: Date;
};

/** Remaining credits on a package, clamped — a package can never go negative. */
export function remainingCredits(sessionsTotal: number, used: number): number {
  return Math.max(0, sessionsTotal - used);
}

/**
 * Which package a new booking should draw from: the one expiring soonest
 * that still has a credit and hasn't expired. Spending the shortest-lived
 * credit first is what keeps prepaid sessions from being lost.
 */
export function pickPackageForBooking(packages: PackageCredit[], now: Date): PackageCredit | null {
  return (
    packages
      .filter((p) => p.remaining > 0 && p.expiresAt.getTime() > now.getTime())
      .sort((a, b) => a.expiresAt.getTime() - b.expiresAt.getTime())[0] ?? null
  );
}

export type AutoSubscriptionInput = {
  /** sessions actually delivered to this client, all-time */
  deliveredSessions: number;
  /** the client opted in to continuing as a monthly plan */
  optedIn: boolean;
  /** an active or past-due subscription already exists */
  hasSubscription: boolean;
  /** unspent prepaid credits across all live packages */
  prepaidRemaining: number;
  /** automatic activation already ran once for this client */
  alreadyActivated: boolean;
};

/**
 * The deterministic rule behind "after a full package, the plan takes over".
 *
 * Consent is a hard requirement: a recurring charge is never started from a
 * threshold alone, so `optedIn` gates the whole rule (the client sets it when
 * buying a package, or from their dashboard). Clients still holding prepaid
 * credits wait until those are spent — nobody is billed for sessions they
 * have already paid for.
 */
export function isAutoSubscriptionEligible(input: AutoSubscriptionInput): boolean {
  if (!input.optedIn) return false;
  if (input.hasSubscription) return false;
  if (input.alreadyActivated) return false;
  if (input.prepaidRemaining > 0) return false;
  return input.deliveredSessions >= SESSIONS_FOR_AUTO_SUBSCRIPTION;
}

/**
 * Has the client finished a full package worth of sessions? Drives the
 * "your monthly plan is ready" prompt for clients who haven't opted in yet —
 * the same threshold as {@link isAutoSubscriptionEligible}, without consent.
 */
export function hasCompletedFullPackage(deliveredSessions: number): boolean {
  return deliveredSessions >= SESSIONS_FOR_AUTO_SUBSCRIPTION;
}
