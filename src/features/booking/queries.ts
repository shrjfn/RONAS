import "server-only";
import { and, asc, desc, eq, gte, inArray, lt } from "drizzle-orm";
import { db } from "@/db";
import { availability, bookings, clientProfiles, therapistProfiles, user } from "@/db/schema";
import { computeOpenSlots } from "./slots";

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

/** Open UTC slots for a therapist over the booking horizon. */
export async function getOpenSlots(therapistId: string, therapistTimezone: string, now = new Date()) {
  const [rules, busy] = await Promise.all([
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
  ]);
  return computeOpenSlots({ rules, therapistTimezone, busy, now });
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
