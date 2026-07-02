import { fromZonedTime, formatInTimeZone } from "date-fns-tz";

export type AvailabilityRule = {
  weekday: number; // 0 = Sunday … 6 = Saturday, in the therapist's timezone
  startMinute: number; // minutes from local midnight
  endMinute: number;
};

export type BusyInterval = { startsAt: Date; durationMin: number };

export const SESSION_DURATION_MIN = 50;
const SLOT_STEP_MIN = 60;
export const BOOKING_HORIZON_DAYS = 14;
export const MIN_LEAD_TIME_MS = 2 * 60 * 60 * 1000; // no booking under 2h notice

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

// Local wall-clock minutes on a given local date → UTC instant, DST-safe.
// Never raw Date arithmetic here: fromZonedTime resolves the offset per-date.
function localMinuteToUtc(date: LocalDate, minute: number, timezone: string): Date {
  const hh = String(Math.floor(minute / 60)).padStart(2, "0");
  const mm = String(minute % 60).padStart(2, "0");
  const pad = (n: number) => String(n).padStart(2, "0");
  return fromZonedTime(`${date.y}-${pad(date.m)}-${pad(date.d)}T${hh}:${mm}:00`, timezone);
}

function overlaps(aStart: Date, aMin: number, bStart: Date, bMin: number): boolean {
  const aEnd = aStart.getTime() + aMin * 60_000;
  const bEnd = bStart.getTime() + bMin * 60_000;
  return aStart.getTime() < bEnd && bStart.getTime() < aEnd;
}

/**
 * Expand weekly availability (therapist-local) into concrete bookable UTC
 * instants over the horizon, excluding busy intervals and short-notice slots.
 */
export function computeOpenSlots(opts: {
  rules: AvailabilityRule[];
  therapistTimezone: string;
  busy: BusyInterval[];
  now?: Date;
}): Date[] {
  const now = opts.now ?? new Date();
  const earliest = now.getTime() + MIN_LEAD_TIME_MS;
  const today = localToday(now, opts.therapistTimezone);
  const slots: Date[] = [];

  for (let offset = 0; offset <= BOOKING_HORIZON_DAYS; offset++) {
    const date = addCalendarDays(today, offset);
    const weekday = weekdayOf(date);
    for (const rule of opts.rules) {
      if (rule.weekday !== weekday) continue;
      for (
        let minute = rule.startMinute;
        minute + SESSION_DURATION_MIN <= rule.endMinute;
        minute += SLOT_STEP_MIN
      ) {
        const start = localMinuteToUtc(date, minute, opts.therapistTimezone);
        if (start.getTime() < earliest) continue;
        const taken = opts.busy.some((b) =>
          overlaps(start, SESSION_DURATION_MIN, b.startsAt, b.durationMin)
        );
        if (!taken) slots.push(start);
      }
    }
  }

  return slots.sort((a, b) => a.getTime() - b.getTime());
}
