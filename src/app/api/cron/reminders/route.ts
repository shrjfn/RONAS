import { NextResponse } from "next/server";
import { and, eq, gt, isNull, lte } from "drizzle-orm";
import { db } from "@/db";
import { bookings, clientProfiles, therapistProfiles, user } from "@/db/schema";
import { appUrl, formatWhen, renderEmail } from "@/lib/email";
import { sendEmail, sendSms } from "@/lib/notifications";
import { sweepAutoSubscriptions } from "@/features/payments/auto-subscription";

/**
 * Session reminders (PRD 4.2): email to both parties, SMS to anyone with a
 * phone on file, at ~24h and ~1h before the start. Invoked by a scheduler
 * (Vercel cron etc.) every few minutes; the per-booking sent-at columns make
 * retries idempotent. Bodies contain the time and a link only — no names,
 * no health context.
 *
 * Copy lives in the email template registry rather than next-intl: this route
 * has no request locale, and the catalogs are keyed by one.
 */

const WINDOWS = [
  { column: "reminder24hSentAt", horizonMs: 24 * 60 * 60 * 1000, horizon: "24h" },
  { column: "reminder1hSentAt", horizonMs: 60 * 60 * 1000, horizon: "1h" },
] as const;

export async function GET(req: Request) {
  const secret = process.env.CRON_SECRET;
  if (!secret || req.headers.get("authorization") !== `Bearer ${secret}`) {
    return NextResponse.json({ error: "unauthorized" }, { status: 401 });
  }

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

      const jobs: Promise<boolean>[] = [];
      if (client) {
        const sessionUrl = appUrl(client.locale, `/sessions/${b.id}`);
        const email = renderEmail("session-reminder", {
          locale: client.locale,
          whenLabel: formatWhen(b.startsAt, client.timezone, client.locale),
          horizon: window.horizon,
          sessionUrl,
        });
        jobs.push(
          sendEmail({ to: client.email, subject: email.subject, text: email.text, html: email.html })
        );
        // SMS stays a single line — the rendered text part is built for email.
        if (client.phone) jobs.push(sendSms({ to: client.phone, body: `${email.subject}: ${sessionUrl}` }));
      }
      if (therapist) {
        const sessionUrl = appUrl("en", `/sessions/${b.id}`);
        const email = renderEmail("session-reminder", {
          locale: "en",
          whenLabel: formatWhen(b.startsAt, therapist.timezone, "en"),
          horizon: window.horizon,
          sessionUrl,
        });
        jobs.push(
          sendEmail({ to: therapist.email, subject: email.subject, text: email.text, html: email.html })
        );
        if (therapist.phone) {
          jobs.push(sendSms({ to: therapist.phone, body: `${email.subject}: ${sessionUrl}` }));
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

  // Clients who finished a full package and asked to continue on a monthly
  // plan are stepped up here, so the plan starts within minutes of that
  // fourth session ending rather than at their next visit.
  const autoSubscriptions = await sweepAutoSubscriptions(now);

  return NextResponse.json({ processed: sent, autoSubscriptions });
}
