import "server-only";
import { randomBytes } from "node:crypto";
import { and, eq, gte, inArray } from "drizzle-orm";
import { db } from "@/db";
import { bookings, clientProfiles, therapistProfiles, user } from "@/db/schema";

/**
 * Personal ICS feed (PRD 4.2 calendar sync). The event summary is a neutral
 * "Roshan Mind session" — never the counterpart's name or any health
 * context, since calendar backends (Google/Outlook) are third parties.
 */

function icsDate(d: Date): string {
  return d.toISOString().replace(/[-:]/g, "").replace(/\.\d{3}Z$/, "Z");
}

export function buildIcsFeed(items: { id: string; startsAt: Date; durationMin: number }[]): string {
  const now = icsDate(new Date());
  const events = items.map((b) => {
    const end = new Date(b.startsAt.getTime() + b.durationMin * 60_000);
    return [
      "BEGIN:VEVENT",
      `UID:${b.id}@roshanmind`,
      `DTSTAMP:${now}`,
      `DTSTART:${icsDate(b.startsAt)}`,
      `DTEND:${icsDate(end)}`,
      "SUMMARY:Roshan Mind session",
      "END:VEVENT",
    ].join("\r\n");
  });
  return [
    "BEGIN:VCALENDAR",
    "VERSION:2.0",
    "PRODID:-//Roshan Mind//Sessions//EN",
    "CALSCALE:GREGORIAN",
    "X-WR-CALNAME:Roshan Mind",
    ...events,
    "END:VCALENDAR",
    "",
  ].join("\r\n");
}

/** Confirmed sessions for the feed owner — client or therapist. */
export async function getFeedBookings(userId: string, role: string, now = new Date()) {
  const since = new Date(now.getTime() - 7 * 24 * 60 * 60 * 1000);
  const base = [inArray(bookings.status, ["confirmed", "completed"]), gte(bookings.startsAt, since)];
  if (role === "therapist") {
    const profile = await db.query.therapistProfiles.findFirst({
      where: eq(therapistProfiles.userId, userId),
    });
    if (!profile) return [];
    return db.query.bookings.findMany({
      where: and(eq(bookings.therapistId, profile.id), ...base),
    });
  }
  const profile = await db.query.clientProfiles.findFirst({
    where: eq(clientProfiles.userId, userId),
  });
  if (!profile) return [];
  return db.query.bookings.findMany({
    where: and(eq(bookings.clientId, profile.id), ...base),
  });
}

/** Return the user's calendar token, minting one on first use. */
export async function ensureCalendarToken(userId: string): Promise<string> {
  const row = await db.query.user.findFirst({ where: eq(user.id, userId) });
  if (row?.calendarToken) return row.calendarToken;
  const token = randomBytes(24).toString("hex");
  await db.update(user).set({ calendarToken: token }).where(eq(user.id, userId));
  return token;
}
