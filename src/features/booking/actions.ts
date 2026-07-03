"use server";

import { z } from "zod";
import { and, eq, inArray } from "drizzle-orm";
import { headers } from "next/headers";
import { revalidatePath } from "next/cache";
import { getLocale } from "next-intl/server";
import { auth } from "@/lib/auth";
import { db } from "@/db";
import { availability, bookings, clientProfiles, therapistProfiles } from "@/db/schema";
import { createSessionRoom } from "@/lib/daily";
import { getStripe } from "@/lib/stripe";
import { computePayoutSplit } from "@/features/payments/fees";
import { applySlidingScale } from "@/features/payments/pricing";
import { getSubscriptionCredits } from "@/features/payments/queries";
import { SESSION_DURATION_MIN } from "./slots";
import { getOpenSlots } from "./queries";
import { isLateCancellation, MAX_CANCELLATION_WINDOW_HOURS } from "./policy";
import {
  removeBookingFromCalendars,
  resyncBookingCalendars,
  syncBookingToCalendars,
} from "@/lib/calendar-sync";

const CHECKOUT_TTL_MIN = 30; // unpaid holds expire and free the slot

const bookSchema = z.object({
  therapistId: z.string().uuid(),
  // UTC instant chosen from the offered slots, echoed back as epoch ms
  startsAtMs: z.number().int().positive(),
  // session format the client chose for this booking (PRD 4.3)
  format: z.enum(["video", "audio", "chat"]).default("video"),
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

  // Sliding scale: the client's budget tier discounts the therapist's rate;
  // the payout split is computed on the discounted price (shared discount).
  const priceCents = applySlidingScale(therapist.sessionPriceCents, client.budgetTier);
  const split = computePayoutSplit(priceCents);
  const stripe = getStripe();

  // Subscription-covered path: an active plan with a remaining credit pays
  // for the session — no charge; the therapist is paid by direct transfer.
  const credits = stripe ? await getSubscriptionCredits(client.id) : null;
  if (stripe && credits && credits.remaining > 0) {
    let videoRoomUrl: string | null = null;
    try {
      const room = await createSessionRoom({ startsAt, durationMin: SESSION_DURATION_MIN, format: parsed.data.format });
      videoRoomUrl = room?.url ?? null;
    } catch {
      videoRoomUrl = null;
    }
    const [created] = await db
      .insert(bookings)
      .values({
        clientId: client.id,
        therapistId: therapist.id,
        startsAt,
        durationMin: SESSION_DURATION_MIN,
        format: parsed.data.format,
        status: "confirmed",
        priceCents,
        currency: therapist.currency,
        paymentStatus: "covered",
        subscriptionId: credits.subscription.id,
        platformFeeCents: split.platformFeeCents,
        therapistPayoutCents: split.therapistPayoutCents,
        videoRoomUrl,
      })
      .returning({ id: bookings.id });

    // Pay the therapist from the platform balance. If Connect onboarding
    // isn't finished yet the payout stays owed (transfer id null) and is
    // settled once payouts are enabled.
    if (therapist.payoutsEnabled && therapist.stripeAccountId && split.therapistPayoutCents > 0) {
      try {
        const transfer = await stripe.transfers.create({
          amount: split.therapistPayoutCents,
          currency: therapist.currency.toLowerCase(),
          destination: therapist.stripeAccountId,
          metadata: { bookingId: created.id },
        });
        await db
          .update(bookings)
          .set({ stripeTransferId: transfer.id, updatedAt: new Date() })
          .where(eq(bookings.id, created.id));
      } catch {
        // Payout retried out-of-band; the session itself must not fail.
      }
    }

    await syncBookingToCalendars(created.id);
    revalidatePath("/dashboard");
    revalidatePath("/book");
    return { ok: true as const, bookingId: created.id };
  }

  // Without Stripe configured (local dev): confirm immediately, no payment.
  if (!stripe) {
    let videoRoomUrl: string | null = null;
    try {
      const room = await createSessionRoom({ startsAt, durationMin: SESSION_DURATION_MIN, format: parsed.data.format });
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
        format: parsed.data.format,
        status: "confirmed",
        priceCents,
        currency: therapist.currency,
        platformFeeCents: split.platformFeeCents,
        therapistPayoutCents: split.therapistPayoutCents,
        videoRoomUrl,
      })
      .returning({ id: bookings.id });
    await syncBookingToCalendars(created.id);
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
      format: parsed.data.format,
      status: "pending",
      priceCents,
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
            unit_amount: priceCents,
            product_data: { name: `Therapy session — ${SESSION_DURATION_MIN} min` },
          },
        },
      ],
      metadata: { bookingId: created.id },
      // Destination charge: the therapist's connected account receives the
      // funds minus our platform fee. Before Connect onboarding completes,
      // it's a plain platform charge and the payout is settled later.
      payment_intent_data: {
        metadata: { bookingId: created.id },
        ...(therapist.payoutsEnabled && therapist.stripeAccountId
          ? {
              transfer_data: { destination: therapist.stripeAccountId },
              application_fee_amount: split.platformFeeCents,
            }
          : {}),
      },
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

const availabilitySchema = z.object({
  windows: z
    .array(
      z
        .object({
          weekday: z.number().int().min(0).max(6),
          startMinute: z.number().int().min(0).max(24 * 60),
          endMinute: z.number().int().min(0).max(24 * 60),
        })
        .refine((w) => w.startMinute < w.endMinute)
    )
    .max(21),
});

/**
 * Replace the therapist's weekly availability (defined in their local
 * timezone; concrete UTC slots are derived per-date, DST-safe). Existing
 * bookings are untouched — availability only shapes future open slots.
 */
export async function saveAvailability(input: z.infer<typeof availabilitySchema>) {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "therapist") {
    return { ok: false as const, error: "unauthorized" as const };
  }
  const parsed = availabilitySchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };

  const therapist = await db.query.therapistProfiles.findFirst({
    where: eq(therapistProfiles.userId, session.user.id),
  });
  if (!therapist) return { ok: false as const, error: "no_profile" as const };

  await db.delete(availability).where(eq(availability.therapistId, therapist.id));
  if (parsed.data.windows.length > 0) {
    await db
      .insert(availability)
      .values(parsed.data.windows.map((w) => ({ ...w, therapistId: therapist.id })));
  }

  revalidatePath("/availability");
  revalidatePath("/book");
  return { ok: true as const };
}

const cancellationPolicySchema = z.object({
  windowHours: z.number().int().min(0).max(MAX_CANCELLATION_WINDOW_HOURS),
});

/** Therapist-configurable cancellation window (PRD 4.2). */
export async function saveCancellationPolicy(input: z.infer<typeof cancellationPolicySchema>) {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "therapist") {
    return { ok: false as const, error: "unauthorized" as const };
  }
  const parsed = cancellationPolicySchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };

  const therapist = await db.query.therapistProfiles.findFirst({
    where: eq(therapistProfiles.userId, session.user.id),
  });
  if (!therapist) return { ok: false as const, error: "no_profile" as const };

  await db
    .update(therapistProfiles)
    .set({ cancellationWindowHours: parsed.data.windowHours, updatedAt: new Date() })
    .where(eq(therapistProfiles.id, therapist.id));

  revalidatePath("/availability");
  return { ok: true as const };
}

const rescheduleSchema = z.object({
  bookingId: z.string().uuid(),
  startsAtMs: z.number().int().positive(),
});

/**
 * Move a confirmed booking to another open slot with the same therapist.
 * Payment carries over unchanged; a fresh video room is provisioned for the
 * new time (the old room simply expires) and reminders re-arm.
 */
export async function rescheduleBooking(input: z.infer<typeof rescheduleSchema>) {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "client") {
    return { ok: false as const, error: "unauthorized" as const };
  }
  const parsed = rescheduleSchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };

  const client = await db.query.clientProfiles.findFirst({
    where: eq(clientProfiles.userId, session.user.id),
  });
  const booking = await db.query.bookings.findFirst({
    where: eq(bookings.id, parsed.data.bookingId),
  });
  if (!client || !booking || booking.clientId !== client.id) {
    return { ok: false as const, error: "unauthorized" as const };
  }
  if (booking.status !== "confirmed" || booking.startsAt.getTime() <= Date.now()) {
    return { ok: false as const, error: "too_late" as const };
  }

  const therapist = await db.query.therapistProfiles.findFirst({
    where: eq(therapistProfiles.id, booking.therapistId),
  });
  if (!therapist) return { ok: false as const, error: "invalid" as const };

  const open = await getOpenSlots(therapist.id, therapist.timezone);
  const startsAt = open.find((s) => s.getTime() === parsed.data.startsAtMs);
  if (!startsAt) return { ok: false as const, error: "slot_taken" as const };

  let videoRoomUrl: string | null = null;
  try {
    const room = await createSessionRoom({
      startsAt,
      durationMin: booking.durationMin,
      format: booking.format,
    });
    videoRoomUrl = room?.url ?? null;
  } catch {
    videoRoomUrl = null;
  }

  await db
    .update(bookings)
    .set({
      startsAt,
      videoRoomUrl,
      reminder24hSentAt: null,
      reminder1hSentAt: null,
      updatedAt: new Date(),
    })
    .where(and(eq(bookings.id, booking.id), eq(bookings.status, "confirmed")));

  await resyncBookingCalendars(booking.id);
  revalidatePath("/dashboard");
  revalidatePath("/book");
  return { ok: true as const };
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
  let lateCancelled = false;
  if (session.user.role === "client") {
    const client = await db.query.clientProfiles.findFirst({
      where: eq(clientProfiles.userId, session.user.id),
    });
    if (!client || client.id !== booking.clientId) {
      return { ok: false as const, error: "unauthorized" as const };
    }
    status = "cancelled_by_client";
    // Cancellation policy (PRD 4.2): inside the therapist's window the
    // client forfeits the payment/credit; the therapist keeps their payout.
    const bookedTherapist = await db.query.therapistProfiles.findFirst({
      where: eq(therapistProfiles.id, booking.therapistId),
    });
    lateCancelled = isLateCancellation(
      booking.startsAt,
      bookedTherapist?.cancellationWindowHours ?? 24
    );
  } else {
    const therapist = await db.query.therapistProfiles.findFirst({
      where: eq(therapistProfiles.userId, session.user.id),
    });
    if (!therapist || therapist.id !== booking.therapistId) {
      return { ok: false as const, error: "unauthorized" as const };
    }
    status = "cancelled_by_therapist";
  }

  // Refund in full unless the client cancelled late (policy above).
  let paymentStatus = booking.paymentStatus;
  const stripe = getStripe();
  if (lateCancelled) {
    // No refund, no transfer reversal — the session slot frees up but the
    // payment (or subscription credit) stays consumed.
  } else if (stripe && booking.paymentStatus === "paid" && booking.stripePaymentIntentId) {
    try {
      // Destination charges must also pull the funds back from the
      // therapist's connected account and return our application fee.
      const intent = await stripe.paymentIntents.retrieve(booking.stripePaymentIntentId);
      const isDestinationCharge = Boolean(intent.transfer_data?.destination);
      await stripe.refunds.create({
        payment_intent: booking.stripePaymentIntentId,
        ...(isDestinationCharge
          ? { reverse_transfer: true, refund_application_fee: true }
          : {}),
      });
      paymentStatus = "refunded";
    } catch {
      return { ok: false as const, error: "refund_failed" as const };
    }
  } else if (stripe && booking.paymentStatus === "covered" && booking.stripeTransferId) {
    // Covered sessions: pull the payout back; the subscription credit is
    // freed automatically because cancelled bookings don't count as used.
    try {
      await stripe.transfers.createReversal(booking.stripeTransferId);
    } catch {
      return { ok: false as const, error: "refund_failed" as const };
    }
  }

  await db
    .update(bookings)
    .set({ status, paymentStatus, lateCancelled, updatedAt: new Date() })
    .where(
      and(eq(bookings.id, booking.id), inArray(bookings.status, ["pending", "confirmed"]))
    );

  await removeBookingFromCalendars(booking.id);
  revalidatePath("/dashboard");
  revalidatePath("/book");
  return { ok: true as const };
}
