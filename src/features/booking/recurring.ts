import "server-only";
import { and, eq } from "drizzle-orm";
import { db } from "@/db";
import { bookings, clientProfiles, therapistProfiles } from "@/db/schema";
import { createSessionRoom } from "@/lib/daily";
import { syncBookingToCalendars } from "@/lib/calendar-sync";
import { computePayoutSplit } from "@/features/payments/fees";
import { payTherapistForCoveredBooking } from "@/features/payments/payouts";
import { applySlidingScale } from "@/features/payments/pricing";
import { RECURRING_WEEKS, SESSION_DURATION_MIN } from "./slots";
import { getRecurringSeries } from "./queries";

type ClientProfile = typeof clientProfiles.$inferSelect;
type TherapistProfile = typeof therapistProfiles.$inferSelect;
export type SessionFormat = (typeof bookings.$inferSelect)["format"];

/**
 * Create a booking that needs no checkout of its own: covered by a prepaid
 * credit (subscription or session package), or simply confirmed when Stripe
 * isn't configured (local dev). Video provisioning and the therapist transfer
 * are best-effort — neither may fail the booking, and nothing about them is
 * logged.
 */
export async function createSettledBooking(opts: {
  client: ClientProfile;
  therapist: TherapistProfile;
  startsAt: Date;
  format: SessionFormat;
  /** set when a plan credit pays for this session; null = unpaid dev booking */
  subscriptionId?: string | null;
  /** set when a prepaid package credit pays for this session */
  packageId?: string | null;
  /** value recorded for this session; defaults to the client's session rate */
  priceCents?: number;
}): Promise<string> {
  const { client, therapist, startsAt, format } = opts;
  const subscriptionId = opts.subscriptionId ?? null;
  const packageId = opts.packageId ?? null;
  // A package credit is worth what the client paid for it, so its bookings
  // are recorded at the package rate rather than the single-session one.
  const priceCents =
    opts.priceCents ?? applySlidingScale(therapist.sessionPriceCents, client.budgetTier);
  const split = computePayoutSplit(priceCents);

  let videoRoomUrl: string | null = null;
  try {
    const room = await createSessionRoom({
      startsAt,
      durationMin: SESSION_DURATION_MIN,
      format,
    });
    videoRoomUrl = room?.url ?? null;
  } catch {
    // The session page retries token minting and shows a localized fallback.
    videoRoomUrl = null;
  }

  const [created] = await db
    .insert(bookings)
    .values({
      clientId: client.id,
      therapistId: therapist.id,
      startsAt,
      durationMin: SESSION_DURATION_MIN,
      format,
      status: "confirmed",
      priceCents,
      currency: therapist.currency,
      ...(subscriptionId || packageId
        ? { paymentStatus: "covered" as const, subscriptionId, packageId }
        : {}),
      platformFeeCents: split.platformFeeCents,
      therapistPayoutCents: split.therapistPayoutCents,
      videoRoomUrl,
    })
    .returning({ id: bookings.id });

  // Prepaid sessions were charged to the platform balance, so the therapist's
  // share moves by an explicit transfer. If Connect onboarding isn't finished
  // the payout stays owed and the account.updated webhook settles it later.
  if (subscriptionId || packageId) await payTherapistForCoveredBooking(created.id);

  await syncBookingToCalendars(created.id);
  return created.id;
}

export type RecurringFulfilment = {
  /** ids of the sessions actually reserved, earliest first */
  bookingIds: string[];
  /** occurrences that were no longer bookable and were skipped */
  skipped: number;
};

/**
 * Reserve the client's chosen weekday and time for `weeks` consecutive weeks
 * (PRD 4.4 monthly plan). Each occurrence is re-checked against the
 * therapist's availability at fulfilment time, so a week that was taken in the
 * meantime is skipped rather than double-booked — which also makes this safe
 * to run again on a Stripe webhook retry.
 */
export async function fulfillRecurringPlan(opts: {
  clientProfileId: string;
  therapistId: string;
  firstStartsAtMs: number;
  format: SessionFormat;
  /** subscription row paying for the series; null = unpaid dev booking */
  subscriptionId: string | null;
  /** never reserve more sessions than the plan includes */
  limit?: number;
  weeks?: number;
  now?: Date;
}): Promise<RecurringFulfilment> {
  const client = await db.query.clientProfiles.findFirst({
    where: eq(clientProfiles.id, opts.clientProfileId),
  });
  const therapist = await db.query.therapistProfiles.findFirst({
    where: and(
      eq(therapistProfiles.id, opts.therapistId),
      eq(therapistProfiles.vettingStatus, "approved")
    ),
  });
  if (!client || !therapist) return { bookingIds: [], skipped: 0 };

  const weeks = opts.weeks ?? RECURRING_WEEKS;
  const limit = Math.max(0, Math.min(opts.limit ?? weeks, weeks));
  const series = await getRecurringSeries(
    therapist.id,
    therapist.timezone,
    new Date(opts.firstStartsAtMs),
    opts.now ?? new Date(),
    weeks
  );

  const bookingIds: string[] = [];
  let skipped = 0;
  for (const occurrence of series) {
    if (!occurrence.available) {
      skipped++;
      continue;
    }
    if (bookingIds.length >= limit) {
      skipped++;
      continue;
    }
    // Sequential on purpose — occurrences are a week apart so they can't
    // collide with each other, and the Daily/Stripe calls stay rate-friendly.
    bookingIds.push(
      await createSettledBooking({
        client,
        therapist,
        startsAt: occurrence.startsAt,
        format: opts.format,
        subscriptionId: opts.subscriptionId,
      })
    );
  }

  return { bookingIds, skipped };
}
