/**
 * Scheduling numbers the UI shows or limits input by. The API owns the rules
 * (slot step, lead time, horizon); these mirror the values it reports.
 */

export const SESSION_DURATION_MIN = 50;
/** Windows a therapist may define on a single weekday (e.g. split by lunch). */
export const MAX_WINDOWS_PER_DAY = 4;
/** Consecutive weeks a monthly-plan booking reserves up front (PRD 4.4). */
export const RECURRING_WEEKS = 4;
