import "server-only";
import { eq } from "drizzle-orm";
import { db } from "@/db";
import { bookings, therapistProfiles } from "@/db/schema";
import { getStripe } from "@/lib/stripe";

/**
 * Pay the therapist for a session covered by a prepaid credit (subscription
 * or package). Those charges land on the platform balance up front, so the
 * therapist's share is moved per delivered booking by an explicit transfer —
 * pay-per-session bookings instead ride on the destination charge.
 *
 * Idempotent: a booking that already carries a transfer id is skipped. If
 * Connect onboarding isn't finished the payout stays owed (transfer id null)
 * and `settleOwedPayouts` in the Stripe webhook settles it later.
 */
export async function payTherapistForCoveredBooking(bookingId: string): Promise<void> {
  const stripe = getStripe();
  if (!stripe) return;

  const booking = await db.query.bookings.findFirst({ where: eq(bookings.id, bookingId) });
  if (!booking || booking.stripeTransferId || booking.therapistPayoutCents <= 0) return;

  const therapist = await db.query.therapistProfiles.findFirst({
    where: eq(therapistProfiles.id, booking.therapistId),
  });
  if (!therapist?.payoutsEnabled || !therapist.stripeAccountId) return;

  try {
    const transfer = await stripe.transfers.create({
      amount: booking.therapistPayoutCents,
      currency: booking.currency.toLowerCase(),
      destination: therapist.stripeAccountId,
      metadata: { bookingId },
    });
    await db
      .update(bookings)
      .set({ stripeTransferId: transfer.id, updatedAt: new Date() })
      .where(eq(bookings.id, bookingId));
  } catch {
    // Payout retried out-of-band; the session itself must not fail. No details
    // logged — this path is tied to an identified booking.
  }
}
