import { NextResponse } from "next/server";
import type Stripe from "stripe";
import { and, eq } from "drizzle-orm";
import { db } from "@/db";
import { bookings } from "@/db/schema";
import { getStripe } from "@/lib/stripe";
import { createSessionRoom } from "@/lib/daily";

/**
 * Stripe webhook: payment completion confirms the booking and provisions
 * the Daily room; checkout expiry releases the held slot.
 * Dev: `stripe listen --forward-to localhost:3000/api/stripe/webhook`
 */
export async function POST(req: Request) {
  const stripe = getStripe();
  const secret = process.env.STRIPE_WEBHOOK_SECRET;
  if (!stripe || !secret) {
    return NextResponse.json({ error: "not configured" }, { status: 503 });
  }

  const signature = req.headers.get("stripe-signature");
  if (!signature) return NextResponse.json({ error: "missing signature" }, { status: 400 });

  let event: Stripe.Event;
  try {
    event = stripe.webhooks.constructEvent(await req.text(), signature, secret);
  } catch {
    return NextResponse.json({ error: "invalid signature" }, { status: 400 });
  }

  if (event.type === "checkout.session.completed") {
    const checkout = event.data.object;
    const bookingId = checkout.metadata?.bookingId;
    if (bookingId) await confirmPaidBooking(bookingId, checkout);
  } else if (event.type === "checkout.session.expired") {
    const bookingId = event.data.object.metadata?.bookingId;
    if (bookingId) {
      // Only release if still awaiting payment — never touch a paid booking.
      await db
        .update(bookings)
        .set({ status: "cancelled_by_client", updatedAt: new Date() })
        .where(
          and(
            eq(bookings.id, bookingId),
            eq(bookings.status, "pending"),
            eq(bookings.paymentStatus, "unpaid")
          )
        );
    }
  }

  return NextResponse.json({ received: true });
}

async function confirmPaidBooking(bookingId: string, checkout: Stripe.Checkout.Session) {
  const booking = await db.query.bookings.findFirst({ where: eq(bookings.id, bookingId) });
  if (!booking || booking.paymentStatus === "paid") return; // idempotent on retries

  let videoRoomUrl = booking.videoRoomUrl;
  if (!videoRoomUrl) {
    try {
      const room = await createSessionRoom({
        startsAt: booking.startsAt,
        durationMin: booking.durationMin,
      });
      videoRoomUrl = room?.url ?? null;
    } catch {
      videoRoomUrl = null; // session page shows a localized fallback
    }
  }

  await db
    .update(bookings)
    .set({
      status: "confirmed",
      paymentStatus: "paid",
      stripePaymentIntentId:
        typeof checkout.payment_intent === "string"
          ? checkout.payment_intent
          : checkout.payment_intent?.id ?? null,
      videoRoomUrl,
      updatedAt: new Date(),
    })
    .where(eq(bookings.id, bookingId));
}
