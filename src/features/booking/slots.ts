import { fromZonedTime, formatInTimeZone } from "date-fns-tz";

export type AvailabilityRule = {
  weekday: number; // 0 = Sunday … 6 = Saturday, in the therapist's timezone
  startMinute: number; // minutes from local midnight
  endMinute: number;
};

export type BusyInterval = { startsAt: Date; durationMin: number };

/** Inclusive local-date range ("yyyy-MM-dd") blocked in the therapist's zone. */
export type TimeOffRange = { startDate: string; endDate: string };

/**
 * A single dated block of wall-clock minutes the therapist marked as taken
 * (own client, another clinic). Local to the therapist's zone, like the weekly
 * windows — comparing in local minutes keeps it DST-safe by construction.
 */
export type BusyBlock = { date: string; startMinute: number; endMinute: number };

export const SESSION_DURATION_MIN = 50;
const SLOT_STEP_MIN = 60;
/** Windows a therapist may define on a single weekday (e.g. split by lunch). */
export const MAX_WINDOWS_PER_DAY = 4;
export const BOOKING_HORIZON_DAYS = 14;
export const MIN_LEAD_TIME_MS = 2 * 60 * 60 * 1000; // no booking under 2h notice
/** Consecutive weeks a monthly-plan booking reserves up front (PRD 4.4). */
export const RECURRING_WEEKS = 4;

type LocalDate = { y: number; m: number; d: number };

function localToday(now: Date, timezone: string): LocalDate {
  const [y, m, d] = formatInTimeZone(now, timezone, "yyyy-MM-dd").split("-").map(Number);
  return { y, m, d };
}

// Pure calendar arithmetic — Date.UTC handles month/year rollover for us.
function addCalendarDays(date: LocalDate, days: number): LocalDate {
  const t = new Date(Date.UTC(date.y, date.m - 1, date.d + days));
  return { y: t.getUTCFullYear(), m: t.getUTCMonth() + 1, d: t.getUTCDate() };
}

function weekdayOf(date: LocalDate): number {
  return new Date(Date.UTC(date.y, date.m - 1, date.d)).getUTCDay();
}

function toIsoDate(date: LocalDate): string {
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${date.y}-${pad(date.m)}-${pad(date.d)}`;
}

// "yyyy-MM-dd" strings compare lexicographically in date order, so an
// inclusive range check needs no parsing.
function isTimeOff(iso: string, ranges: TimeOffRange[]): boolean {
  return ranges.some((r) => iso >= r.startDate && iso <= r.endDate);
}

/** Today's local calendar date ("yyyy-MM-dd") in the given zone. */
export function todayInZone(timezone: string, now = new Date()): string {
  return formatInTimeZone(now, timezone, "yyyy-MM-dd");
}

/** Shift a "yyyy-MM-dd" calendar date by whole days — no zones involved. */
export function addDaysToIsoDate(iso: string, days: number): string {
  const [y, m, d] = iso.split("-").map(Number);
  return toIsoDate(addCalendarDays({ y, m, d }, days));
}

// Local wall-clock minutes on a given local date → UTC instant, DST-safe.
// Never raw Date arithmetic here: fromZonedTime resolves the offset per-date.
function localMinuteToUtc(date: LocalDate, minute: number, timezone: string): Date {
  const hh = String(Math.floor(minute / 60)).padStart(2, "0");
  const mm = String(minute % 60).padStart(2, "0");
  const pad = (n: number) => String(n).padStart(2, "0");
  return fromZonedTime(`${date.y}-${pad(date.m)}-${pad(date.d)}T${hh}:${mm}:00`, timezone);
}

/**
 * The UTC instants a hand-entered busy block spans. Only for comparing against
 * already-booked sessions (which are stored as instants) — slot filtering
 * itself stays in local minutes.
 */
export function busyBlockToUtcInterval(
  block: BusyBlock,
  timezone: string
): { start: Date; end: Date } {
  const [y, m, d] = block.date.split("-").map(Number);
  const date: LocalDate = { y, m, d };
  return {
    start: localMinuteToUtc(date, block.startMinute, timezone),
    end: localMinuteToUtc(date, block.endMinute, timezone),
  };
}

function overlaps(aStart: Date, aMin: number, bStart: Date, bMin: number): boolean {
  const aEnd = aStart.getTime() + aMin * 60_000;
  const bEnd = bStart.getTime() + bMin * 60_000;
  return aStart.getTime() < bEnd && bStart.getTime() < aEnd;
}

export type SlotContext = {
  rules: AvailabilityRule[];
  therapistTimezone: string;
  busy: BusyInterval[];
  timeOff?: TimeOffRange[];
  busyBlocks?: BusyBlock[];
  now?: Date;
};

/**
 * Bookable UTC instants on one therapist-local date. Horizon-free, so the
 * recurring series can reach past the browsable window.
 */
function slotsOnLocalDate(date: LocalDate, opts: SlotContext, earliest: number): Date[] {
  const iso = toIsoDate(date);
  if (isTimeOff(iso, opts.timeOff ?? [])) return [];
  // Both sides are wall-clock local on the same date, so the block applies
  // to exactly the hours the therapist typed — no offset arithmetic.
  const blocked = (opts.busyBlocks ?? []).filter((b) => b.date === iso);
  const weekday = weekdayOf(date);
  const slots: Date[] = [];

  for (const rule of opts.rules) {
    if (rule.weekday !== weekday) continue;
    for (
      let minute = rule.startMinute;
      minute + SESSION_DURATION_MIN <= rule.endMinute;
      minute += SLOT_STEP_MIN
    ) {
      const slotEnd = minute + SESSION_DURATION_MIN;
      if (blocked.some((b) => minute < b.endMinute && b.startMinute < slotEnd)) continue;
      const start = localMinuteToUtc(date, minute, opts.therapistTimezone);
      if (start.getTime() < earliest) continue;
      const taken = opts.busy.some((b) =>
        overlaps(start, SESSION_DURATION_MIN, b.startsAt, b.durationMin)
      );
      if (!taken) slots.push(start);
    }
  }
  return slots;
}

/**
 * Expand weekly availability (therapist-local) into concrete bookable UTC
 * instants over the horizon, excluding time-off dates, hand-entered busy
 * blocks, busy intervals and short-notice slots.
 */
export function computeOpenSlots(opts: SlotContext): Date[] {
  const now = opts.now ?? new Date();
  const earliest = now.getTime() + MIN_LEAD_TIME_MS;
  const today = localToday(now, opts.therapistTimezone);
  const slots: Date[] = [];

  for (let offset = 0; offset <= BOOKING_HORIZON_DAYS; offset++) {
    slots.push(...slotsOnLocalDate(addCalendarDays(today, offset), opts, earliest));
  }

  return slots.sort((a, b) => a.getTime() - b.getTime());
}

/** Local calendar date and wall-clock minute of an instant, in `timezone`. */
function localPartsOf(instant: Date, timezone: string): { date: LocalDate; minute: number } {
  const [datePart, timePart] = formatInTimeZone(instant, timezone, "yyyy-MM-dd HH:mm").split(" ");
  const [y, m, d] = datePart.split("-").map(Number);
  const [hh, mm] = timePart.split(":").map(Number);
  return { date: { y, m, d }, minute: hh * 60 + mm };
}

/**
 * The same weekday and wall-clock time as `firstStartsAt`, for `weeks`
 * consecutive weeks in the therapist's zone. Recurrence is calendar
 * arithmetic on local dates, never `+7 * 86400000` on the instant — across a
 * DST transition the offset changes and the session would drift by an hour.
 */
export function weeklyOccurrences(
  firstStartsAt: Date,
  timezone: string,
  weeks: number = RECURRING_WEEKS
): Date[] {
  const { date, minute } = localPartsOf(firstStartsAt, timezone);
  const out: Date[] = [];
  for (let week = 0; week < weeks; week++) {
    out.push(localMinuteToUtc(addCalendarDays(date, week * 7), minute, timezone));
  }
  return out;
}

/** One weekly occurrence and whether it is still bookable. */
export type RecurringOccurrence = { startsAt: Date; available: boolean };

/**
 * The weekly series a monthly plan reserves, each occurrence checked against
 * the therapist's availability, time off, busy blocks and existing bookings.
 * Occurrences that don't hold up are reported, not silently dropped — the
 * client sees which weeks were skipped.
 */
export function computeRecurringSeries(
  opts: SlotContext & { firstStartsAt: Date; weeks?: number }
): RecurringOccurrence[] {
  const now = opts.now ?? new Date();
  const earliest = now.getTime() + MIN_LEAD_TIME_MS;
  const occurrences = weeklyOccurrences(
    opts.firstStartsAt,
    opts.therapistTimezone,
    opts.weeks ?? RECURRING_WEEKS
  );
  return occurrences.map((startsAt) => {
    const { date } = localPartsOf(startsAt, opts.therapistTimezone);
    const open = slotsOnLocalDate(date, opts, earliest);
    return { startsAt, available: open.some((s) => s.getTime() === startsAt.getTime()) };
  });
}
