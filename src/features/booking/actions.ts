"use server";

import { z } from "zod";
import { and, eq, inArray } from "drizzle-orm";
import { headers } from "next/headers";
import { revalidatePath } from "next/cache";
import { getLocale } from "next-intl/server";
import { auth } from "@/lib/auth";
import { db } from "@/db";
import { bookings, clientProfiles, therapistProfiles } from "@/db/schema";
import { createSessionRoom } from "@/lib/daily";
import { getStripe } from "@/lib/stripe";
import { computePayoutSplit } from "@/features/payments/fees";
import { SESSION_DURATION_MIN } from "./slots";
import { getOpenSlots } from "./queries";

const CHECKOUT_TTL_MIN = 30; // unpaid holds expire and free the slot

const bookSchema = z.object({
  therapistId: z.string().uuid(),
  // UTC instant chosen from the offered slots, echoed back as epoch ms
  startsAtMs: z.number().int().positive(),
});

export async function bookSession(input: z.infer<typeof bookSchema>) {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "client") {
    return { ok: false as const, error: "unauthorized" as const };
  }
  const parsed = bookSchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };

  const client = await db.query.clientProfiles.findFirst({
    where: eq(clientProfiles.userId, session.user.id),
  });
  if (!client) return { ok: false as const, error: "no_profile" as const };
  // Clients book only the therapist they accepted from matching.
  if (client.selectedTherapistId !== parsed.data.therapistId) {
    return { ok: false as const, error: "invalid" as const };
  }

  const therapist = await db.query.therapistProfiles.findFirst({
    where: and(
      eq(therapistProfiles.id, parsed.data.therapistId),
      eq(therapistProfiles.vettingStatus, "approved")
    ),
  });
  if (!therapist) return { ok: false as const, error: "invalid" as const };

  // Recompute open slots server-side; the client's pick must be one of them.
  const open = await getOpenSlots(therapist.id, therapist.timezone);
  const startsAt = open.find((s) => s.getTime() === parsed.data.startsAtMs);
  if (!startsAt) return { ok: false as const, error: "slot_taken" as const };

  const split = computePayoutSplit(therapist.sessionPriceCents);
  const stripe = getStripe();

  // Without Stripe configured (local dev): confirm immediately, no payment.
  if (!stripe) {
    let videoRoomUrl: string | null = null;
    try {
      const room = await createSessionRoom({ startsAt, durationMin: SESSION_DURATION_MIN });
      videoRoomUrl = room?.url ?? null;
    } catch {
      // Booking must not fail because video provisioning hiccuped; the session
      // page retries token minting and shows a fallback. No details logged.
      videoRoomUrl = null;
    }
    const [created] = await db
      .insert(bookings)
      .values({
        clientId: client.id,
        therapistId: therapist.id,
        startsAt,
        durationMin: SESSION_DURATION_MIN,
        status: "confirmed",
        priceCents: therapist.sessionPriceCents,
        currency: therapist.currency,
        platformFeeCents: split.platformFeeCents,
        therapistPayoutCents: split.therapistPayoutCents,
        videoRoomUrl,
      })
      .returning({ id: bookings.id });
    revalidatePath("/dashboard");
    revalidatePath("/book");
    return { ok: true as const, bookingId: created.id };
  }

  // Paid path: hold the slot as a pending booking, send the client to
  // Stripe Checkout; the webhook confirms it and provisions the video room.
  const [created] = await db
    .insert(bookings)
    .values({
      clientId: client.id,
      therapistId: therapist.id,
      startsAt,
      durationMin: SESSION_DURATION_MIN,
      status: "pending",
      priceCents: therapist.sessionPriceCents,
      currency: therapist.currency,
      platformFeeCents: split.platformFeeCents,
      therapistPayoutCents: split.therapistPayoutCents,
    })
    .returning({ id: bookings.id });

  const locale = await getLocale();
  const origin = process.env.BETTER_AUTH_URL ?? "http://localhost:3000";
  let checkoutUrl: string;
  try {
    const checkout = await stripe.checkout.sessions.create({
      mode: "payment",
      customer_email: session.user.email,
      line_items: [
        {
          quantity: 1,
          price_data: {
            currency: therapist.currency.toLowerCase(),
            unit_amount: therapist.sessionPriceCents,
            product_data: { name: `Therapy session — ${SESSION_DURATION_MIN} min` },
          },
        },
      ],
      metadata: { bookingId: created.id },
      payment_intent_data: { metadata: { bookingId: created.id } },
      expires_at: Math.floor(Date.now() / 1000) + CHECKOUT_TTL_MIN * 60,
      success_url: `${origin}/${locale}/dashboard?paid=1`,
      cancel_url: `${origin}/${locale}/book`,
    });
    checkoutUrl = checkout.url!;
    await db
      .update(bookings)
      .set({ stripeCheckoutSessionId: checkout.id, updatedAt: new Date() })
      .where(eq(bookings.id, created.id));
  } catch {
    // Couldn't start payment — release the held slot. No details logged.
    await db
      .update(bookings)
      .set({ status: "cancelled_by_client", updatedAt: new Date() })
      .where(eq(bookings.id, created.id));
    return { ok: false as const, error: "payment_failed" as const };
  }

  revalidatePath("/dashboard");
  revalidatePath("/book");
  return { ok: true as const, bookingId: created.id, checkoutUrl };
}

const cancelSchema = z.object({ bookingId: z.string().uuid() });

export async function cancelBooking(input: z.infer<typeof cancelSchema>) {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session) return { ok: false as const, error: "unauthorized" as const };
  const parsed = cancelSchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };

  const booking = await db.query.bookings.findFirst({
    where: eq(bookings.id, parsed.data.bookingId),
  });
  if (!booking) return { ok: false as const, error: "invalid" as const };
  if (booking.startsAt.getTime() <= Date.now()) {
    return { ok: false as const, error: "too_late" as const };
  }

  // Only a participant may cancel; the status records who did.
  let status: "cancelled_by_client" | "cancelled_by_therapist";
  if (session.user.role === "client") {
    const client = await db.query.clientProfiles.findFirst({
      where: eq(clientProfiles.userId, session.user.id),
    });
    if (!client || client.id !== booking.clientId) {
      return { ok: false as const, error: "unauthorized" as const };
    }
    status = "cancelled_by_client";
  } else {
    const therapist = await db.query.therapistProfiles.findFirst({
      where: eq(therapistProfiles.userId, session.user.id),
    });
    if (!therapist || therapist.id !== booking.therapistId) {
      return { ok: false as const, error: "unauthorized" as const };
    }
    status = "cancelled_by_therapist";
  }

  // Paid sessions are refunded in full on cancellation (MVP policy).
  let paymentStatus = booking.paymentStatus;
  const stripe = getStripe();
  if (stripe && booking.paymentStatus === "paid" && booking.stripePaymentIntentId) {
    try {
      await stripe.refunds.create({ payment_intent: booking.stripePaymentIntentId });
      paymentStatus = "refunded";
    } catch {
      return { ok: false as const, error: "refund_failed" as const };
    }
  }

  await db
    .update(bookings)
    .set({ status, paymentStatus, updatedAt: new Date() })
    .where(
      and(eq(bookings.id, booking.id), inArray(bookings.status, ["pending", "confirmed"]))
    );

  revalidatePath("/dashboard");
  revalidatePath("/book");
  return { ok: true as const };
}
