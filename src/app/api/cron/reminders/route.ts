import { NextResponse } from "next/server";
import { and, eq, gt, isNull, lte } from "drizzle-orm";
import { db } from "@/db";
import { bookings, clientProfiles, therapistProfiles, user } from "@/db/schema";
import { sendEmail, sendSms } from "@/lib/notifications";

/**
 * Session reminders (PRD 4.2): email to both parties, SMS to anyone with a
 * phone on file, at ~24h and ~1h before the start. Invoked by a scheduler
 * (Vercel cron etc.) every few minutes; the per-booking sent-at columns make
 * retries idempotent. Bodies contain the time and a link only — no names,
 * no health context.
 */

const WINDOWS = [
  { column: "reminder24hSentAt", horizonMs: 24 * 60 * 60 * 1000 },
  { column: "reminder1hSentAt", horizonMs: 60 * 60 * 1000 },
] as const;

// Localized outside next-intl: this route has no locale context and
// catalogs are keyed by request locale, so the two templates live here.
const TEMPLATES = {
  fa: {
    subject: "یادآوری جلسه روشن مایند",
    body: (time: string, url: string) =>
      `جلسه شما در روشن مایند در ${time} برگزار می‌شود.\n${url}`,
  },
  en: {
    subject: "Roshan Mind session reminder",
    body: (time: string, url: string) => `Your Roshan Mind session starts at ${time}.\n${url}`,
  },
} as const;

function formatInZone(date: Date, timezone: string, locale: string) {
  return new Intl.DateTimeFormat(locale === "fa" ? "fa" : "en", {
    timeZone: timezone,
    weekday: "long",
    month: "long",
    day: "numeric",
    hour: "numeric",
    minute: "2-digit",
    timeZoneName: "short",
  }).format(date);
}

export async function GET(req: Request) {
  const secret = process.env.CRON_SECRET;
  if (!secret || req.headers.get("authorization") !== `Bearer ${secret}`) {
    return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  }

  const origin = process.env.BETTER_AUTH_URL ?? "http://localhost:3000";
  const now = new Date();
  let sent = 0;

  for (const window of WINDOWS) {
    const col = window.column === "reminder24hSentAt" ? bookings.reminder24hSentAt : bookings.reminder1hSentAt;
    const due = await db
      .select({
        id: bookings.id,
        startsAt: bookings.startsAt,
        clientId: bookings.clientId,
        therapistId: bookings.therapistId,
      })
      .from(bookings)
      .where(
        and(
          eq(bookings.status, "confirmed"),
          isNull(col),
          gt(bookings.startsAt, now),
          lte(bookings.startsAt, new Date(now.getTime() + window.horizonMs))
        )
      );

    for (const b of due) {
      const [client] = await db
        .select({
          email: user.email,
          phone: user.phone,
          timezone: clientProfiles.timezone,
          locale: clientProfiles.preferredLocale,
        })
        .from(clientProfiles)
        .innerJoin(user, eq(user.id, clientProfiles.userId))
        .where(eq(clientProfiles.id, b.clientId));
      const [therapist] = await db
        .select({ email: user.email, phone: user.phone, timezone: therapistProfiles.timezone })
        .from(therapistProfiles)
        .innerJoin(user, eq(user.id, therapistProfiles.userId))
        .where(eq(therapistProfiles.id, b.therapistId));

      const url = `${origin}/fa/sessions/${b.id}`;
      const jobs: Promise<boolean>[] = [];
      if (client) {
        const tpl = TEMPLATES[client.locale];
        const time = formatInZone(b.startsAt, client.timezone, client.locale);
        jobs.push(sendEmail({ to: client.email, subject: tpl.subject, text: tpl.body(time, url) }));
        if (client.phone) jobs.push(sendSms({ to: client.phone, body: tpl.body(time, url) }));
      }
      if (therapist) {
        const time = formatInZone(b.startsAt, therapist.timezone, "en");
        jobs.push(
          sendEmail({
            to: therapist.email,
            subject: TEMPLATES.en.subject,
            text: TEMPLATES.en.body(time, url),
          })
        );
        if (therapist.phone) {
          jobs.push(sendSms({ to: therapist.phone, body: TEMPLATES.en.body(time, url) }));
        }
      }
      await Promise.allSettled(jobs);

      // Mark the window handled even on partial failure — reminders must
      // never repeat-spam; delivery failures surface via provider dashboards.
      await db
        .update(bookings)
        .set(
          window.column === "reminder24hSentAt"
            ? { reminder24hSentAt: now, updatedAt: now }
            : { reminder1hSentAt: now, updatedAt: now }
        )
        .where(eq(bookings.id, b.id));
      sent += 1;
    }
  }

  return NextResponse.json({ processed: sent });
}
