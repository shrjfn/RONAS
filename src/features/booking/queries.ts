import "server-only";
import { and, asc, desc, eq, gte, inArray, lt } from "drizzle-orm";
import { db } from "@/db";
import {
  availability,
  bookings,
  busyBlocks,
  clientProfiles,
  therapistProfiles,
  timeOff,
  user,
} from "@/db/schema";
import {
  computeOpenSlots,
  computeRecurringSeries,
  RECURRING_WEEKS,
  todayInZone,
} from "./slots";

const ACTIVE_STATUSES = ["pending", "confirmed"] as const;

export async function getBookableTherapist(therapistId: string) {
  const rows = await db
    .select({
      id: therapistProfiles.id,
      name: user.name,
      nameFa: therapistProfiles.nameFa,
      headline: therapistProfiles.headline,
      timezone: therapistProfiles.timezone,
      sessionPriceCents: therapistProfiles.sessionPriceCents,
      currency: therapistProfiles.currency,
      cancellationWindowHours: therapistProfiles.cancellationWindowHours,
    })
    .from(therapistProfiles)
    .innerJoin(user, eq(user.id, therapistProfiles.userId))
    .where(
      and(eq(therapistProfiles.id, therapistId), eq(therapistProfiles.vettingStatus, "approved"))
    )
    .limit(1);
  return rows[0] ?? null;
}

/**
 * Everything that shapes a therapist's open time: weekly windows, existing
 * bookings, time off and hand-entered busy blocks. Shared by the horizon view
 * and the recurring series, so both judge availability by the same facts.
 */
async function loadScheduling(therapistId: string, therapistTimezone: string, now: Date) {
  const today = todayInZone(therapistTimezone, now);
  const [rules, busy, off, blocks] = await Promise.all([
    db.query.availability.findMany({ where: eq(availability.therapistId, therapistId) }),
    db
      .select({ startsAt: bookings.startsAt, durationMin: bookings.durationMin })
      .from(bookings)
      .where(
        and(
          eq(bookings.therapistId, therapistId),
          inArray(bookings.status, [...ACTIVE_STATUSES]),
          gte(bookings.startsAt, new Date(now.getTime() - 24 * 60 * 60 * 1000))
        )
      ),
    db
      .select({ startDate: timeOff.startDate, endDate: timeOff.endDate })
      .from(timeOff)
      .where(eq(timeOff.therapistId, therapistId)),
    // Past blocks can't shadow a bookable slot, so only load from today on.
    db
      .select({
        date: busyBlocks.date,
        startMinute: busyBlocks.startMinute,
        endMinute: busyBlocks.endMinute,
      })
      .from(busyBlocks)
      .where(and(eq(busyBlocks.therapistId, therapistId), gte(busyBlocks.date, today))),
  ]);
  return { rules, therapistTimezone, busy, timeOff: off, busyBlocks: blocks, now };
}

/** Open UTC slots for a therapist over the booking horizon. */
export async function getOpenSlots(
  therapistId: string,
  therapistTimezone: string,
  now = new Date()
) {
  return computeOpenSlots(await loadScheduling(therapistId, therapistTimezone, now));
}

/**
 * The weekly series a monthly plan would reserve from `firstStartsAt`, each
 * occurrence flagged with whether it is still bookable. Reaches past the
 * 14-day browsing horizon — week 3 and 4 are three weeks out by definition.
 */
export async function getRecurringSeries(
  therapistId: string,
  therapistTimezone: string,
  firstStartsAt: Date,
  now = new Date(),
  weeks = RECURRING_WEEKS
) {
  const context = await loadScheduling(therapistId, therapistTimezone, now);
  return computeRecurringSeries({ ...context, firstStartsAt, weeks });
}

/**
 * Whether the client already holds — or has taken — their one free intro
 * session. A cancelled intro doesn't count, so calling it off hands the offer
 * back rather than burning it.
 */
export async function hasIntroSessionBooking(clientProfileId: string): Promise<boolean> {
  const existing = await db.query.bookings.findFirst({
    columns: { id: true },
    where: and(
      eq(bookings.clientId, clientProfileId),
      eq(bookings.isIntroSession, true),
      inArray(bookings.status, ["pending", "confirmed", "completed"])
    ),
  });
  return Boolean(existing);
}

/**
 * The weekly series every open slot would reserve, keyed by the slot's epoch
 * ms. The booking page picks the plan before the time, so it needs each
 * candidate up front to preview the four weeks without another round trip.
 * Scheduling facts are loaded once and every series is pure computation over
 * them, so this costs the same queries as a single lookup.
 */
export async function getRecurringSeriesBySlot(
  therapistId: string,
  therapistTimezone: string,
  slots: Date[],
  now = new Date(),
  weeks = RECURRING_WEEKS
) {
  const context = await loadScheduling(therapistId, therapistTimezone, now);
  const out: Record<string, { startsAtMs: number; available: boolean }[]> = {};
  for (const firstStartsAt of slots) {
    out[String(firstStartsAt.getTime())] = computeRecurringSeries({
      ...context,
      firstStartsAt,
      weeks,
    }).map((o) => ({ startsAtMs: o.startsAt.getTime(), available: o.available }));
  }
  return out;
}

/**
 * A therapist's own availability windows, time off and hand-entered busy
 * blocks, for the editor. Blocks are listed from today on — past ones are
 * history the therapist can't act on.
 */
export async function getTherapistAvailability(
  therapistProfileId: string,
  timezone: string,
  now = new Date()
) {
  const today = todayInZone(timezone, now);
  const [windows, off, blocks] = await Promise.all([
    db
      .select({
        weekday: availability.weekday,
        startMinute: availability.startMinute,
        endMinute: availability.endMinute,
      })
      .from(availability)
      .where(eq(availability.therapistId, therapistProfileId)),
    db
      .select({
        id: timeOff.id,
        startDate: timeOff.startDate,
        endDate: timeOff.endDate,
        note: timeOff.note,
      })
      .from(timeOff)
      .where(eq(timeOff.therapistId, therapistProfileId))
      .orderBy(asc(timeOff.startDate)),
    db
      .select({
        id: busyBlocks.id,
        date: busyBlocks.date,
        startMinute: busyBlocks.startMinute,
        endMinute: busyBlocks.endMinute,
        reason: busyBlocks.reason,
        note: busyBlocks.note,
      })
      .from(busyBlocks)
      .where(and(eq(busyBlocks.therapistId, therapistProfileId), gte(busyBlocks.date, today)))
      .orderBy(asc(busyBlocks.date), asc(busyBlocks.startMinute)),
  ]);
  return { windows, timeOff: off, busyBlocks: blocks };
}

/** Upcoming active sessions for a client, with therapist display name. */
export async function getUpcomingClientBookings(clientProfileId: string, now = new Date()) {
  return db
    .select({
      id: bookings.id,
      startsAt: bookings.startsAt,
      durationMin: bookings.durationMin,
      status: bookings.status,
      priceCents: bookings.priceCents,
      currency: bookings.currency,
      // drives the "pay by transfer" affordance on a still-unpaid booking
      paymentStatus: bookings.paymentStatus,
      isIntroSession: bookings.isIntroSession,
      counterpartName: user.name,
      counterpartNameFa: therapistProfiles.nameFa,
    })
    .from(bookings)
    .innerJoin(therapistProfiles, eq(therapistProfiles.id, bookings.therapistId))
    .innerJoin(user, eq(user.id, therapistProfiles.userId))
    .where(
      and(
        eq(bookings.clientId, clientProfileId),
        inArray(bookings.status, [...ACTIVE_STATUSES]),
        gte(bookings.startsAt, new Date(now.getTime() - 60 * 60 * 1000))
      )
    )
    .orderBy(asc(bookings.startsAt));
}

/** Upcoming active sessions for a therapist, with client display name. */
export async function getUpcomingTherapistBookings(therapistProfileId: string, now = new Date()) {
  return db
    .select({
      id: bookings.id,
      startsAt: bookings.startsAt,
      durationMin: bookings.durationMin,
      status: bookings.status,
      priceCents: bookings.priceCents,
      currency: bookings.currency,
      // a 15-minute free intro reads differently to a therapist than a full
      // session — they plan the hour around it
      isIntroSession: bookings.isIntroSession,
      counterpartName: user.name,
    })
    .from(bookings)
    .innerJoin(clientProfiles, eq(clientProfiles.id, bookings.clientId))
    .innerJoin(user, eq(user.id, clientProfiles.userId))
    .where(
      and(
        eq(bookings.therapistId, therapistProfileId),
        inArray(bookings.status, [...ACTIVE_STATUSES]),
        gte(bookings.startsAt, new Date(now.getTime() - 60 * 60 * 1000))
      )
    )
    .orderBy(asc(bookings.startsAt));
}

/**
 * Earnings summary for the therapist dashboard: delivered = past sessions
 * that were paid or subscription-covered; upcoming = booked future revenue.
 * Amounts are the therapist's share (after platform fee), minor units.
 */
export async function getTherapistEarnings(therapistProfileId: string, now = new Date()) {
  const rows = await db
    .select({
      startsAt: bookings.startsAt,
      status: bookings.status,
      therapistPayoutCents: bookings.therapistPayoutCents,
      currency: bookings.currency,
    })
    .from(bookings)
    .where(
      and(
        eq(bookings.therapistId, therapistProfileId),
        inArray(bookings.status, ["confirmed", "completed"]),
        inArray(bookings.paymentStatus, ["paid", "covered"])
      )
    );
  let deliveredCents = 0;
  let upcomingCents = 0;
  for (const r of rows) {
    if (r.status === "completed" || r.startsAt.getTime() <= now.getTime()) {
      deliveredCents += r.therapistPayoutCents;
    } else {
      upcomingCents += r.therapistPayoutCents;
    }
  }
  return { deliveredCents, upcomingCents, currency: rows[0]?.currency ?? "USD" };
}

/** Past sessions for the client's progress page (PRD 4.6 session history). */
export async function getBookingHistory(clientProfileId: string, now = new Date()) {
  return db
    .select({
      id: bookings.id,
      startsAt: bookings.startsAt,
      therapistName: user.name,
    })
    .from(bookings)
    .innerJoin(therapistProfiles, eq(therapistProfiles.id, bookings.therapistId))
    .innerJoin(user, eq(user.id, therapistProfiles.userId))
    .where(
      and(
        eq(bookings.clientId, clientProfileId),
        inArray(bookings.status, ["confirmed", "completed"]),
        lt(bookings.startsAt, now)
      )
    )
    .orderBy(desc(bookings.startsAt))
    .limit(20);
}

export async function getBookingById(bookingId: string) {
  return db.query.bookings.findFirst({ where: eq(bookings.id, bookingId) });
}
