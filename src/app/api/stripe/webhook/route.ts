import { NextResponse } from "next/server";
import type Stripe from "stripe";
import { and, eq, inArray, isNull } from "drizzle-orm";
import { db } from "@/db";
import { bookings, groupMemberships, subscriptions, therapistProfiles } from "@/db/schema";
import { getStripe } from "@/lib/stripe";
import { CARE_PLAN } from "@/features/payments/pricing";
import { createSessionRoom } from "@/lib/daily";
import { syncBookingToCalendars } from "@/lib/calendar-sync";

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
    // Paid group enrollment: activate the pending membership (PRD 4.7).
    const groupMembershipId = checkout.metadata?.groupMembershipId;
    if (groupMembershipId) {
      await db
        .update(groupMemberships)
        .set({ status: "active" })
        .where(eq(groupMemberships.id, groupMembershipId));
    }
    // Subscription checkout: provision the plan from the Stripe subscription.
    if (checkout.mode === "subscription" && checkout.subscription) {
      const subId =
        typeof checkout.subscription === "string"
          ? checkout.subscription
          : checkout.subscription.id;
      const sub = await stripe.subscriptions.retrieve(subId);
      await upsertSubscription(sub);
    }
  } else if (
    event.type === "customer.subscription.updated" ||
    event.type === "customer.subscription.deleted"
  ) {
    await upsertSubscription(event.data.object);
  } else if (event.type === "account.updated") {
    // Connect onboarding progress: payouts flip on only when Stripe says so.
    const account = event.data.object;
    const enabled = Boolean(account.payouts_enabled && account.charges_enabled);
    await db
      .update(therapistProfiles)
      .set({ payoutsEnabled: enabled, updatedAt: new Date() })
      .where(eq(therapistProfiles.stripeAccountId, account.id));
    if (enabled) await settleOwedPayouts(stripe, account.id);
  } else if (event.type === "checkout.session.expired") {
    // Unpaid group enrollment: release the held seat.
    const groupMembershipId = event.data.object.metadata?.groupMembershipId;
    if (groupMembershipId) {
      await db
        .delete(groupMemberships)
        .where(
          and(
            eq(groupMemberships.id, groupMembershipId),
            eq(groupMemberships.status, "pending")
          )
        );
    }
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

/**
 * Sessions delivered before Connect onboarding finished left the therapist's
 * share on the platform balance. Once payouts are enabled, transfer each
 * owed share. Covered bookings are always owed; paid ones only if they were
 * charged without a destination (pre-onboarding).
 */
async function settleOwedPayouts(stripe: Stripe, stripeAccountId: string) {
  const therapist = await db.query.therapistProfiles.findFirst({
    where: eq(therapistProfiles.stripeAccountId, stripeAccountId),
  });
  if (!therapist) return;

  const owed = await db.query.bookings.findMany({
    where: and(
      eq(bookings.therapistId, therapist.id),
      inArray(bookings.status, ["confirmed", "completed"]),
      inArray(bookings.paymentStatus, ["paid", "covered"]),
      isNull(bookings.stripeTransferId)
    ),
  });

  for (const booking of owed) {
    if (booking.therapistPayoutCents <= 0) continue;
    if (booking.paymentStatus === "paid") {
      if (!booking.stripePaymentIntentId) continue;
      try {
        const intent = await stripe.paymentIntents.retrieve(booking.stripePaymentIntentId);
        if (intent.transfer_data?.destination) continue; // already paid via destination charge
      } catch {
        continue; // can't verify — leave owed; the next account.updated retries
      }
    }
    try {
      const transfer = await stripe.transfers.create({
        amount: booking.therapistPayoutCents,
        currency: booking.currency.toLowerCase(),
        destination: stripeAccountId,
        metadata: { bookingId: booking.id },
      });
      await db
        .update(bookings)
        .set({ stripeTransferId: transfer.id, updatedAt: new Date() })
        .where(eq(bookings.id, booking.id));
    } catch {
      // leave owed; retried on the next account.updated event
    }
  }
}

function mapSubscriptionStatus(
  status: Stripe.Subscription.Status
): "active" | "past_due" | "canceled" | "incomplete" {
  switch (status) {
    case "active":
    case "trialing":
      return "active";
    case "past_due":
    case "unpaid":
      return "past_due";
    case "canceled":
    case "incomplete_expired":
      return "canceled";
    default:
      return "incomplete";
  }
}

/**
 * Sync a Stripe subscription into our table. The billing period lives on
 * the subscription item in current Stripe API versions (top-level on older
 * ones) — read the item first and fall back.
 */
async function upsertSubscription(sub: Stripe.Subscription) {
  const clientProfileId = sub.metadata?.clientProfileId;
  if (!clientProfileId) return;

  const item = sub.items.data[0];
  const legacy = sub as unknown as { current_period_start?: number; current_period_end?: number };
  const periodStart = item?.current_period_start ?? legacy.current_period_start;
  const periodEnd = item?.current_period_end ?? legacy.current_period_end;
  if (!periodStart || !periodEnd) return;

  const values = {
    clientId: clientProfileId,
    stripeSubscriptionId: sub.id,
    stripeCustomerId: typeof sub.customer === "string" ? sub.customer : sub.customer.id,
    plan: "care_monthly" as const,
    status: mapSubscriptionStatus(sub.status),
    sessionsPerPeriod: CARE_PLAN.sessionsPerPeriod,
    priceCents: item?.price.unit_amount ?? CARE_PLAN.priceCents,
    currency: (item?.price.currency ?? CARE_PLAN.currency).toUpperCase(),
    currentPeriodStart: new Date(periodStart * 1000),
    currentPeriodEnd: new Date(periodEnd * 1000),
    updatedAt: new Date(),
  };

  await db
    .insert(subscriptions)
    .values(values)
    .onConflictDoUpdate({ target: subscriptions.stripeSubscriptionId, set: values });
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
        format: booking.format,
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

  await syncBookingToCalendars(bookingId);
}
