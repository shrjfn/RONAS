import "server-only";
import { and, asc, eq, gte, inArray } from "drizzle-orm";
import { db } from "@/db";
import { availability, bookings, clientProfiles, therapistProfiles, user } from "@/db/schema";
import { computeOpenSlots } from "./slots";

const ACTIVE_STATUSES = ["pending", "confirmed"] as const;

export async function getBookableTherapist(therapistId: string) {
  const rows = await db
    .select({
      id: therapistProfiles.id,
      name: user.name,
      headline: therapistProfiles.headline,
      timezone: therapistProfiles.timezone,
      sessionPriceCents: therapistProfiles.sessionPriceCents,
      currency: therapistProfiles.currency,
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

export async function getBookingById(bookingId: string) {
  return db.query.bookings.findFirst({ where: eq(bookings.id, bookingId) });
}
