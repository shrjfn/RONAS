// Cancellation policy (PRD 4.2): a client cancelling inside the therapist's
// cancellation window forfeits the payment / subscription credit. Therapist
// cancellations always refund in full. Pure logic, unit-tested.

export const MAX_CANCELLATION_WINDOW_HOURS = 168; // one week

/** True when `now` is within `windowHours` of the session start. */
export function isLateCancellation(startsAt: Date, windowHours: number, now = new Date()): boolean {
  return now.getTime() > startsAt.getTime() - windowHours * 60 * 60 * 1000;
}
