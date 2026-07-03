import "server-only";
import { and, eq, inArray } from "drizzle-orm";
import { db } from "@/db";
import { bookings, calendarConnections, syncedCalendarEvents, clientProfiles, therapistProfiles } from "@/db/schema";
import { decrypt, encrypt } from "@/lib/crypto";

/**
 * Google / Outlook OAuth calendar sync (PRD 4.2). Tokens are stored
 * encrypted; pushed events carry NO health context — a generic summary and
 * the time only (CLAUDE.md privacy rules). All sync is best-effort: a
 * calendar failure must never fail a booking.
 */

export type CalendarProvider = "google" | "outlook";

type ProviderConfig = {
  clientId: string | undefined;
  clientSecret: string | undefined;
  authUrl: string;
  tokenUrl: string;
  scope: string;
};

const EVENT_SUMMARY = "Roshan Mind session";

function config(provider: CalendarProvider): ProviderConfig {
  if (provider === "google") {
    return {
      clientId: process.env.GOOGLE_CLIENT_ID,
      clientSecret: process.env.GOOGLE_CLIENT_SECRET,
      authUrl: "https://accounts.google.com/o/oauth2/v2/auth",
      tokenUrl: "https://oauth2.googleapis.com/token",
      scope: "https://www.googleapis.com/auth/calendar.events",
    };
  }
  return {
    clientId: process.env.MICROSOFT_CLIENT_ID,
    clientSecret: process.env.MICROSOFT_CLIENT_SECRET,
    authUrl: "https://login.microsoftonline.com/common/oauth2/v2.0/authorize",
    tokenUrl: "https://login.microsoftonline.com/common/oauth2/v2.0/token",
    scope: "offline_access Calendars.ReadWrite",
  };
}

export function isProviderConfigured(provider: CalendarProvider): boolean {
  const c = config(provider);
  return Boolean(c.clientId && c.clientSecret);
}

function redirectUri(provider: CalendarProvider): string {
  const origin = process.env.BETTER_AUTH_URL ?? "http://localhost:3000";
  return `${origin}/api/calendar-sync/${provider}/callback`;
}

/** OAuth consent URL; `state` must be validated in the callback. */
export function buildAuthUrl(provider: CalendarProvider, state: string): string {
  const c = config(provider);
  const params = new URLSearchParams({
    client_id: c.clientId ?? "",
    redirect_uri: redirectUri(provider),
    response_type: "code",
    scope: c.scope,
    state,
    ...(provider === "google" ? { access_type: "offline", prompt: "consent" } : {}),
  });
  return `${c.authUrl}?${params}`;
}

type TokenResponse = {
  access_token: string;
  refresh_token?: string;
  expires_in: number;
};

async function tokenRequest(
  provider: CalendarProvider,
  grant: Record<string, string>
): Promise<TokenResponse | null> {
  const c = config(provider);
  if (!c.clientId || !c.clientSecret) return null;
  const res = await fetch(c.tokenUrl, {
    method: "POST",
    headers: { "Content-Type": "application/x-www-form-urlencoded" },
    body: new URLSearchParams({
      client_id: c.clientId,
      client_secret: c.clientSecret,
      ...grant,
    }),
  });
  if (!res.ok) return null;
  return res.json();
}

/** Exchange the OAuth code and store the (encrypted) connection. */
export async function connectCalendar(opts: {
  userId: string;
  provider: CalendarProvider;
  code: string;
}): Promise<boolean> {
  const token = await tokenRequest(opts.provider, {
    grant_type: "authorization_code",
    code: opts.code,
    redirect_uri: redirectUri(opts.provider),
  });
  if (!token) return false;

  const values = {
    userId: opts.userId,
    provider: opts.provider,
    accessTokenEncrypted: encrypt(token.access_token),
    refreshTokenEncrypted: token.refresh_token ? encrypt(token.refresh_token) : null,
    expiresAt: new Date(Date.now() + token.expires_in * 1000),
  };
  const existing = await db.query.calendarConnections.findFirst({
    where: and(
      eq(calendarConnections.userId, opts.userId),
      eq(calendarConnections.provider, opts.provider)
    ),
  });
  if (existing) {
    await db
      .update(calendarConnections)
      .set({
        ...values,
        // keep the old refresh token if the provider didn't reissue one
        refreshTokenEncrypted: values.refreshTokenEncrypted ?? existing.refreshTokenEncrypted,
      })
      .where(eq(calendarConnections.id, existing.id));
  } else {
    await db.insert(calendarConnections).values(values);
  }
  return true;
}

type Connection = typeof calendarConnections.$inferSelect;

/** Valid access token for a connection, refreshing (and persisting) if expired. */
async function accessToken(conn: Connection): Promise<string | null> {
  if (conn.expiresAt.getTime() > Date.now() + 60_000) {
    return decrypt(conn.accessTokenEncrypted);
  }
  if (!conn.refreshTokenEncrypted) return null;
  const token = await tokenRequest(conn.provider, {
    grant_type: "refresh_token",
    refresh_token: decrypt(conn.refreshTokenEncrypted),
  });
  if (!token) return null;
  await db
    .update(calendarConnections)
    .set({
      accessTokenEncrypted: encrypt(token.access_token),
      refreshTokenEncrypted: token.refresh_token
        ? encrypt(token.refresh_token)
        : conn.refreshTokenEncrypted,
      expiresAt: new Date(Date.now() + token.expires_in * 1000),
    })
    .where(eq(calendarConnections.id, conn.id));
  return token.access_token;
}

async function createExternalEvent(
  conn: Connection,
  start: Date,
  end: Date
): Promise<string | null> {
  const token = await accessToken(conn);
  if (!token) return null;

  const url =
    conn.provider === "google"
      ? "https://www.googleapis.com/calendar/v3/calendars/primary/events"
      : "https://graph.microsoft.com/v1.0/me/events";
  const body =
    conn.provider === "google"
      ? {
          summary: EVENT_SUMMARY,
          start: { dateTime: start.toISOString() },
          end: { dateTime: end.toISOString() },
        }
      : {
          subject: EVENT_SUMMARY,
          start: { dateTime: start.toISOString(), timeZone: "UTC" },
          end: { dateTime: end.toISOString(), timeZone: "UTC" },
        };
  const res = await fetch(url, {
    method: "POST",
    headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (!res.ok) return null;
  const event = await res.json();
  return (event.id as string) ?? null;
}

async function deleteExternalEvent(conn: Connection, externalEventId: string): Promise<void> {
  const token = await accessToken(conn);
  if (!token) return;
  const url =
    conn.provider === "google"
      ? `https://www.googleapis.com/calendar/v3/calendars/primary/events/${encodeURIComponent(externalEventId)}`
      : `https://graph.microsoft.com/v1.0/me/events/${encodeURIComponent(externalEventId)}`;
  await fetch(url, { method: "DELETE", headers: { Authorization: `Bearer ${token}` } });
}

/** Both participants' user ids for a booking. */
async function participantUserIds(booking: typeof bookings.$inferSelect): Promise<string[]> {
  const [client, therapist] = await Promise.all([
    db.query.clientProfiles.findFirst({ where: eq(clientProfiles.id, booking.clientId) }),
    db.query.therapistProfiles.findFirst({ where: eq(therapistProfiles.id, booking.therapistId) }),
  ]);
  return [client?.userId, therapist?.userId].filter((id): id is string => Boolean(id));
}

/**
 * Push a confirmed booking into every connected calendar of both
 * participants. Idempotent: skips connections that already have an event.
 */
export async function syncBookingToCalendars(bookingId: string): Promise<void> {
  try {
    const booking = await db.query.bookings.findFirst({ where: eq(bookings.id, bookingId) });
    if (!booking || booking.status !== "confirmed") return;

    const userIds = await participantUserIds(booking);
    if (userIds.length === 0) return;
    const connections = await db.query.calendarConnections.findMany({
      where: inArray(calendarConnections.userId, userIds),
    });
    if (connections.length === 0) return;

    const existing = await db.query.syncedCalendarEvents.findMany({
      where: eq(syncedCalendarEvents.bookingId, booking.id),
    });
    const synced = new Set(existing.map((e) => e.connectionId));
    const end = new Date(booking.startsAt.getTime() + booking.durationMin * 60_000);

    for (const conn of connections) {
      if (synced.has(conn.id)) continue;
      try {
        const externalEventId = await createExternalEvent(conn, booking.startsAt, end);
        if (externalEventId) {
          await db
            .insert(syncedCalendarEvents)
            .values({ bookingId: booking.id, connectionId: conn.id, externalEventId });
        }
      } catch {
        // best-effort per connection; never log token or event details
      }
    }
  } catch {
    // calendar sync must never break the booking flow
  }
}

/** Remove a booking's events from all synced calendars (cancel/reschedule). */
export async function removeBookingFromCalendars(bookingId: string): Promise<void> {
  try {
    const events = await db.query.syncedCalendarEvents.findMany({
      where: eq(syncedCalendarEvents.bookingId, bookingId),
    });
    for (const event of events) {
      const conn = await db.query.calendarConnections.findFirst({
        where: eq(calendarConnections.id, event.connectionId),
      });
      try {
        if (conn) await deleteExternalEvent(conn, event.externalEventId);
      } catch {
        // orphaned external events are acceptable; the row is still removed
      }
      await db.delete(syncedCalendarEvents).where(eq(syncedCalendarEvents.id, event.id));
    }
  } catch {
    // best-effort
  }
}

/** Reschedule = remove the old events and push the new time. */
export async function resyncBookingCalendars(bookingId: string): Promise<void> {
  await removeBookingFromCalendars(bookingId);
  await syncBookingToCalendars(bookingId);
}
