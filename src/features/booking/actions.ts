"use server";

import { z } from "zod";
import { and, eq, gte, inArray, lt } from "drizzle-orm";
import { headers } from "next/headers";
import { revalidatePath } from "next/cache";
import { getLocale } from "next-intl/server";
import { auth } from "@/lib/auth";
import { db } from "@/db";
import {
  availability,
  bookings,
  busyBlocks,
  clientProfiles,
  sessionPackages,
  therapistProfiles,
  timeOff,
} from "@/db/schema";
import { createSessionRoom } from "@/lib/daily";
import { getStripe } from "@/lib/stripe";
import { computePayoutSplit } from "@/features/payments/fees";
import {
  applySlidingScale,
  packageExpiresAt,
  packageSessionPriceCents,
  SESSION_PACKAGE,
} from "@/features/payments/pricing";
import { getPackageCredits, getSubscriptionCredits } from "@/features/payments/queries";
import { getOrCreateCustomer } from "@/features/payments/customer";
import { payTherapistForCoveredBooking } from "@/features/payments/payouts";
import {
  holdGiftCredit,
  quoteGiftCode,
  refundGiftCredit,
  settleGiftHold,
  type GiftQuote,
} from "@/features/payments/gift-ledger";
import {
  addDaysToIsoDate,
  busyBlockToUtcInterval,
  MAX_WINDOWS_PER_DAY,
  SESSION_DURATION_MIN,
  todayInZone,
} from "./slots";
import { getOpenSlots, hasIntroSessionBooking } from "./queries";
import { isLateCancellation, MAX_CANCELLATION_WINDOW_HOURS } from "./policy";
import {
  removeBookingFromCalendars,
  resyncBookingCalendars,
  syncBookingToCalendars,
} from "@/lib/calendar-sync";
import { createSettledBooking } from "./recurring";

const CHECKOUT_TTL_MIN = 30; // unpaid holds expire and free the slot

const bookSchema = z.object({
  therapistId: z.string().uuid(),
  // UTC instant chosen from the offered slots, echoed back as epoch ms
  startsAtMs: z.number().int().positive(),
  // session format the client chose for this booking (PRD 4.3)
  format: z.enum(["video", "audio", "chat"]).default("video"),
  // How the client pays when they hold no prepaid credit: this session only,
  // or a package of four sessions bought up front at the package rate.
  payWith: z.enum(["single", "package"]).default("single"),
  // Consent to continue as a monthly plan once the package has been
  // delivered. Only meaningful together with payWith "package", and never
  // assumed — the client ticks it themselves.
  autoRenew: z.boolean().default(false),
  // Gift-code balance to put toward this session. Only the code travels from
  // the browser — the credit it is worth is re-quoted server-side.
  giftCode: z.string().trim().max(32).optional(),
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

  const stripe = getStripe();
  const wantsPackage = parsed.data.payWith === "package";

  // ---- Prepaid credits come first, whatever the client picked: nobody pays
  // twice for a session they already hold. Subscription credits expire with
  // the billing period while package credits keep, so plans are spent first.
  const credits = stripe ? await getSubscriptionCredits(client.id) : null;
  if (stripe && credits && credits.remaining > 0) {
    const bookingId = await createSettledBooking({
      client,
      therapist,
      startsAt,
      format: parsed.data.format,
      subscriptionId: credits.subscription.id,
    });
    revalidatePath("/dashboard");
    revalidatePath("/book");
    return { ok: true as const, bookingId };
  }

  const prepaid = await getPackageCredits(client.id);
  if (prepaid.next) {
    const bookingId = await createSettledBooking({
      client,
      therapist,
      startsAt,
      format: parsed.data.format,
      packageId: prepaid.next.id,
      // worth what the client paid for the credit, not today's list price
      priceCents: prepaid.next.sessionPriceCents,
    });
    revalidatePath("/dashboard");
    revalidatePath("/book");
    return { ok: true as const, bookingId };
  }

  // Sliding scale: the client's budget tier discounts the therapist's rate,
  // and buying four up front discounts it again. The payout split is computed
  // on the per-session value either way (shared discount).
  const priceCents = wantsPackage
    ? packageSessionPriceCents(therapist.sessionPriceCents, client.budgetTier)
    : applySlidingScale(therapist.sessionPriceCents, client.budgetTier);
  const split = computePayoutSplit(priceCents);

  // Without Stripe configured: hold the slot and leave the booking unpaid —
  // the confirmation page then asks for the transfer (email/WhatsApp). A
  // package is held "pending" so its credits only exist once we've been paid;
  // until then it just tells the payment page to quote the package total.
  if (!stripe) {
    let packageId: string | null = null;
    if (wantsPackage) {
      packageId = await createPendingPackage({
        client,
        therapist,
        priceCents,
        autoRenew: parsed.data.autoRenew,
        status: "pending",
      });
      if (parsed.data.autoRenew) await recordAutoRenewConsent(client.id);
    }
    const bookingId = await createSettledBooking({
      client,
      therapist,
      startsAt,
      format: parsed.data.format,
      unpaidPackageId: packageId,
      priceCents,
    });
    revalidatePath("/dashboard");
    revalidatePath("/book");
    return { ok: true as const, bookingId };
  }

  // ---- Gift code (PRD 4.4): credit someone bought for this client covers
  // part or all of the session. Re-quoted here from the code alone, so a
  // tampered-with amount from the browser can't reach the checkout.
  //
  // Not offered alongside a package: a package is itself a purchase of
  // credit, and settling one credit instrument with another would make a
  // later refund ambiguous. The off-Stripe path above settles by transfer
  // instead, so it returns before this and leaves the balance untouched.
  let gift: GiftQuote | null = null;
  if (parsed.data.giftCode) {
    if (wantsPackage) {
      return { ok: false as const, error: "gift_rejected" as const, reason: "unavailable" as const };
    }
    const quoted = await quoteGiftCode({
      code: parsed.data.giftCode,
      priceCents,
      currency: therapist.currency,
      email: session.user.email,
    });
    if (!quoted.ok) return { ok: false as const, error: "gift_rejected" as const, reason: quoted.reason };
    gift = quoted.quote;
  }

  // Paid path: hold the slot as a pending booking, send the client to
  // Stripe Checkout; the webhook confirms it and provisions the video room.
  // A package is held the same way — it only becomes spendable once paid.
  const packageId = wantsPackage
    ? await createPendingPackage({
        client,
        therapist,
        priceCents,
        autoRenew: parsed.data.autoRenew,
        status: "pending",
      })
    : null;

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
      packageId,
      platformFeeCents: split.platformFeeCents,
      therapistPayoutCents: split.therapistPayoutCents,
    })
    .returning({ id: bookings.id });

  // Reserve the gift credit against this booking before the checkout is
  // priced. The hold is a compare-and-swap on the code's balance, so if the
  // last of it went to another booking in between, this client simply pays
  // the full price instead of the booking failing.
  let giftCreditCents = 0;
  if (gift) {
    const held = await holdGiftCredit({
      giftCodeId: gift.giftCodeId,
      clientId: client.id,
      bookingId: created.id,
      amountCents: gift.creditCents,
    });
    if (held) giftCreditCents = gift.creditCents;
  }
  const chargeCents = priceCents - giftCreditCents;

  // Gift covers the whole session: there is nothing to charge, so confirm it
  // here and move the therapist's share off the platform balance, exactly as
  // a prepaid credit is settled. The gifter's money already came in.
  if (giftCreditCents > 0 && chargeCents === 0) {
    let videoRoomUrl: string | null = null;
    try {
      const room = await createSessionRoom({
        startsAt,
        durationMin: SESSION_DURATION_MIN,
        format: parsed.data.format,
      });
      videoRoomUrl = room?.url ?? null;
    } catch {
      // The session page retries token minting and shows a localized
      // fallback; a video hiccup must not fail a paid-for booking.
      videoRoomUrl = null;
    }
    await db
      .update(bookings)
      .set({
        status: "confirmed",
        paymentStatus: "paid",
        giftCreditCents,
        videoRoomUrl,
        updatedAt: new Date(),
      })
      .where(eq(bookings.id, created.id));
    await settleGiftHold(created.id);
    await payTherapistForCoveredBooking(created.id);
    await syncBookingToCalendars(created.id);
    revalidatePath("/dashboard");
    revalidatePath("/book");
    return { ok: true as const, bookingId: created.id, giftCreditCents };
  }

  const locale = await getLocale();
  const origin = process.env.BETTER_AUTH_URL ?? "http://localhost:3000";
  const metadata = { bookingId: created.id, ...(packageId ? { packageId } : {}) };
  let checkoutUrl: string;
  try {
    // A package must bill a customer rather than a bare email: the saved card
    // is what the monthly plan later charges if the client opted in.
    const customerId = packageId
      ? await getOrCreateCustomer(stripe, client, session.user.email)
      : null;
    const checkout = await stripe.checkout.sessions.create({
      mode: "payment",
      ...(customerId ? { customer: customerId } : { customer_email: session.user.email }),
      line_items: [
        {
          quantity: 1,
          price_data: {
            currency: therapist.currency.toLowerCase(),
            // exactly what the held package row was priced at; a single
            // session is charged net of any gift credit held above
            unit_amount: packageId ? priceCents * SESSION_PACKAGE.sessions : chargeCents,
            product_data: {
              name: packageId
                ? `Therapy package — ${SESSION_PACKAGE.sessions} sessions`
                : `Therapy session — ${SESSION_DURATION_MIN} min`,
            },
          },
        },
      ],
      metadata,
      payment_intent_data: {
        metadata,
        ...(packageId
          ? // A package pays for four sessions while only one is being booked
            // now, so the charge stays on the platform balance and each
            // delivered session is transferred out on its own.
            parsed.data.autoRenew
            ? { setup_future_usage: "off_session" as const }
            : {}
          : // Destination charge: the therapist's connected account receives
            // the funds minus our platform fee. Before Connect onboarding
            // completes it's a plain platform charge, settled later.
            //
            // A part-gifted session can't ride a destination charge: the
            // therapist is owed their full share while the card is charged
            // less than that, so the charge stays on the platform balance
            // and the payout moves by transfer once the webhook confirms.
            giftCreditCents === 0 && therapist.payoutsEnabled && therapist.stripeAccountId
            ? {
                transfer_data: { destination: therapist.stripeAccountId },
                application_fee_amount: split.platformFeeCents,
              }
            : {}),
      },
      expires_at: Math.floor(Date.now() / 1000) + CHECKOUT_TTL_MIN * 60,
      success_url: `${origin}/${locale}/dashboard?paid=1`,
      // Back to the booking page with the same plan, slot and format, so an
      // abandoned payment doesn't cost the client their choices.
      cancel_url: `${origin}/${locale}/book?plan=${parsed.data.payWith}&slot=${startsAt.getTime()}&format=${parsed.data.format}`,
    });
    checkoutUrl = checkout.url!;
    await db
      .update(bookings)
      .set({ stripeCheckoutSessionId: checkout.id, giftCreditCents, updatedAt: new Date() })
      .where(eq(bookings.id, created.id));
    if (packageId) {
      await db
        .update(sessionPackages)
        .set({ stripeCheckoutSessionId: checkout.id, updatedAt: new Date() })
        .where(eq(sessionPackages.id, packageId));
    }
  } catch {
    // Couldn't start payment — release the held slot, the held package and
    // any gift credit reserved for it. No details logged.
    await db
      .update(bookings)
      .set({ status: "cancelled_by_client", updatedAt: new Date() })
      .where(eq(bookings.id, created.id));
    await refundGiftCredit(created.id);
    if (packageId) {
      await db
        .update(sessionPackages)
        .set({ status: "cancelled", updatedAt: new Date() })
        .where(eq(sessionPackages.id, packageId));
    }
    return { ok: false as const, error: "payment_failed" as const };
  }

  revalidatePath("/dashboard");
  revalidatePath("/book");
  return { ok: true as const, bookingId: created.id, checkoutUrl };
}

const introSchema = z.object({
  therapistId: z.string().uuid(),
  startsAtMs: z.number().int().positive(),
  format: z.enum(["video", "audio", "chat"]).default("video"),
});

/**
 * Book the free 15-minute intro session (the offer made between intake and
 * matching). No price, no payout and no Stripe: the booking is confirmed on
 * the spot with its video room, like a credit-covered one. Eligibility is
 * re-decided here from the bookings table — a client gets exactly one live
 * intro, whatever the browser sends.
 */
export async function bookIntroSession(input: z.infer<typeof introSchema>) {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "client") {
    return { ok: false as const, error: "unauthorized" as const };
  }
  const parsed = introSchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };

  const client = await db.query.clientProfiles.findFirst({
    where: eq(clientProfiles.userId, session.user.id),
  });
  if (!client) return { ok: false as const, error: "no_profile" as const };
  // Clients book only the therapist they accepted from matching.
  if (client.selectedTherapistId !== parsed.data.therapistId) {
    return { ok: false as const, error: "invalid" as const };
  }
  if (await hasIntroSessionBooking(client.id)) {
    return { ok: false as const, error: "intro_used" as const };
  }

  const therapist = await db.query.therapistProfiles.findFirst({
    where: and(
      eq(therapistProfiles.id, parsed.data.therapistId),
      eq(therapistProfiles.vettingStatus, "approved")
    ),
  });
  if (!therapist) return { ok: false as const, error: "invalid" as const };

  // The intro starts at the top of an open slot and simply ends earlier, so
  // the same server-side slot check applies.
  const open = await getOpenSlots(therapist.id, therapist.timezone);
  const startsAt = open.find((s) => s.getTime() === parsed.data.startsAtMs);
  if (!startsAt) return { ok: false as const, error: "slot_taken" as const };

  const bookingId = await createSettledBooking({
    client,
    therapist,
    startsAt,
    format: parsed.data.format,
    intro: true,
  });

  revalidatePath("/dashboard");
  revalidatePath("/book");
  return { ok: true as const, bookingId };
}

/**
 * Hold a package of session credits for the client. Rows start "pending" and
 * only become spendable once the money is in: the Stripe webhook activates
 * them when the charge lands, and off Stripe a human does after reconciling
 * the transfer. A pending package grants no credits.
 */
async function createPendingPackage(opts: {
  client: typeof clientProfiles.$inferSelect;
  therapist: typeof therapistProfiles.$inferSelect;
  /** per-credit value, already discounted */
  priceCents: number;
  autoRenew: boolean;
  status: "pending" | "active";
}): Promise<string> {
  const [pkg] = await db
    .insert(sessionPackages)
    .values({
      clientId: opts.client.id,
      therapistId: opts.therapist.id,
      sessionsTotal: SESSION_PACKAGE.sessions,
      sessionPriceCents: opts.priceCents,
      priceCents: opts.priceCents * SESSION_PACKAGE.sessions,
      currency: opts.therapist.currency,
      status: opts.status,
      autoRenew: opts.autoRenew,
      expiresAt: packageExpiresAt(new Date()),
    })
    .returning({ id: sessionPackages.id });
  return pkg.id;
}

/** Store the client's opt-in to continue as a monthly plan after the package. */
async function recordAutoRenewConsent(clientProfileId: string) {
  await db
    .update(clientProfiles)
    .set({ autoRenewOptIn: true, updatedAt: new Date() })
    .where(eq(clientProfiles.id, clientProfileId));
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
    .max(MAX_WINDOWS_PER_DAY * 7)
    // Windows on the same weekday must not overlap: overlapping rules would
    // emit duplicate start instants and let two clients hold one hour.
    .refine((windows) => {
      for (let weekday = 0; weekday < 7; weekday++) {
        const day = windows
          .filter((w) => w.weekday === weekday)
          .sort((a, b) => a.startMinute - b.startMinute);
        if (day.length > MAX_WINDOWS_PER_DAY) return false;
        for (let i = 1; i < day.length; i++) {
          if (day[i].startMinute < day[i - 1].endMinute) return false;
        }
      }
      return true;
    }, "overlapping windows"),
});

/**
 * Replace the therapist's weekly availability (defined in their local
 * timezone; concrete UTC slots are derived per-date, DST-safe). A weekday may
 * hold several non-overlapping windows. Existing bookings are untouched —
 * availability only shapes future open slots.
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

const ISO_DATE = /^\d{4}-\d{2}-\d{2}$/;

const timeOffSchema = z
  .object({
    startDate: z.string().regex(ISO_DATE),
    endDate: z.string().regex(ISO_DATE),
    note: z.string().trim().max(80).optional(),
  })
  // Lexicographic order matches date order for "yyyy-MM-dd".
  .refine((r) => r.startDate <= r.endDate, "end before start");

const MAX_TIME_OFF_RANGES = 40;

/**
 * Block an inclusive range of local calendar dates (vacation, holidays).
 * Whole-day blocks in the therapist's own zone, so no instant math is
 * involved and DST can't shift the boundaries. Already-booked sessions in the
 * range stay booked — the therapist cancels those explicitly.
 */
export async function addTimeOff(input: z.infer<typeof timeOffSchema>) {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "therapist") {
    return { ok: false as const, error: "unauthorized" as const };
  }
  const parsed = timeOffSchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };

  const therapist = await db.query.therapistProfiles.findFirst({
    where: eq(therapistProfiles.userId, session.user.id),
  });
  if (!therapist) return { ok: false as const, error: "no_profile" as const };

  const existing = await db
    .select({ id: timeOff.id })
    .from(timeOff)
    .where(eq(timeOff.therapistId, therapist.id));
  if (existing.length >= MAX_TIME_OFF_RANGES) {
    return { ok: false as const, error: "too_many" as const };
  }

  await db.insert(timeOff).values({
    therapistId: therapist.id,
    startDate: parsed.data.startDate,
    endDate: parsed.data.endDate,
    note: parsed.data.note || null,
  });

  revalidatePath("/availability");
  revalidatePath("/book");
  return { ok: true as const };
}

const removeTimeOffSchema = z.object({ id: z.string().uuid() });

export async function removeTimeOff(input: z.infer<typeof removeTimeOffSchema>) {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "therapist") {
    return { ok: false as const, error: "unauthorized" as const };
  }
  const parsed = removeTimeOffSchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };

  const therapist = await db.query.therapistProfiles.findFirst({
    where: eq(therapistProfiles.userId, session.user.id),
  });
  if (!therapist) return { ok: false as const, error: "no_profile" as const };

  // Scoped to the owner so an id from another therapist is a no-op.
  await db
    .delete(timeOff)
    .where(and(eq(timeOff.id, parsed.data.id), eq(timeOff.therapistId, therapist.id)));

  revalidatePath("/availability");
  revalidatePath("/book");
  return { ok: true as const };
}

// ---------- Hand-entered busy hours ----------

/** Blocks may be placed this far ahead; beyond that is noise, not planning. */
const MAX_BUSY_BLOCK_DAYS_AHEAD = 365;
const MAX_BUSY_BLOCKS = 200;

const busyBlockSchema = z
  .object({
    // local calendar date in the therapist's own zone
    date: z.string().regex(ISO_DATE),
    startMinute: z.number().int().min(0).max(24 * 60),
    endMinute: z.number().int().min(0).max(24 * 60),
    // private to the therapist — clients only ever see the slot disappear
    reason: z.enum(["own_client", "other_clinic", "other"]).default("other"),
    note: z.string().trim().max(80).optional(),
  })
  .refine((b) => b.startMinute < b.endMinute, "end before start");

/**
 * Mark a stretch of one day as taken — a client the therapist sees privately,
 * a shift at another clinic, anything off-platform. Stored as wall-clock
 * minutes on a local date (like the weekly windows), so DST never moves it.
 * Sessions already booked inside the block stay booked; the count of those is
 * returned so the therapist can cancel them deliberately.
 */
export async function addBusyBlock(input: z.infer<typeof busyBlockSchema>) {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "therapist") {
    return { ok: false as const, error: "unauthorized" as const };
  }
  const parsed = busyBlockSchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };

  const therapist = await db.query.therapistProfiles.findFirst({
    where: eq(therapistProfiles.userId, session.user.id),
  });
  if (!therapist) return { ok: false as const, error: "no_profile" as const };

  // Bounds are checked in the therapist's own zone: "today" for someone in
  // Tehran is not "today" on the server. Lexicographic order = date order.
  const today = todayInZone(therapist.timezone);
  if (parsed.data.date < today) return { ok: false as const, error: "past" as const };
  if (parsed.data.date > addDaysToIsoDate(today, MAX_BUSY_BLOCK_DAYS_AHEAD)) {
    return { ok: false as const, error: "too_far" as const };
  }

  const existing = await db
    .select({
      id: busyBlocks.id,
      date: busyBlocks.date,
      startMinute: busyBlocks.startMinute,
      endMinute: busyBlocks.endMinute,
    })
    .from(busyBlocks)
    .where(and(eq(busyBlocks.therapistId, therapist.id), gte(busyBlocks.date, today)));
  if (existing.length >= MAX_BUSY_BLOCKS) {
    return { ok: false as const, error: "too_many" as const };
  }
  // Overlapping blocks on one day would only duplicate the same closure.
  const overlaps = existing.some(
    (b) =>
      b.date === parsed.data.date &&
      parsed.data.startMinute < b.endMinute &&
      b.startMinute < parsed.data.endMinute
  );
  if (overlaps) return { ok: false as const, error: "overlap" as const };

  await db.insert(busyBlocks).values({
    therapistId: therapist.id,
    date: parsed.data.date,
    startMinute: parsed.data.startMinute,
    endMinute: parsed.data.endMinute,
    reason: parsed.data.reason,
    note: parsed.data.note || null,
  });

  // Already-booked sessions are untouched — report how many fall inside so the
  // therapist can cancel them explicitly.
  const { start, end } = busyBlockToUtcInterval(parsed.data, therapist.timezone);
  const nearby = await db
    .select({ startsAt: bookings.startsAt, durationMin: bookings.durationMin })
    .from(bookings)
    .where(
      and(
        eq(bookings.therapistId, therapist.id),
        inArray(bookings.status, ["pending", "confirmed"]),
        // widest a session can start before the block and still run into it
        gte(bookings.startsAt, new Date(start.getTime() - 24 * 60 * 60 * 1000)),
        lt(bookings.startsAt, end)
      )
    );
  const bookedInside = nearby.filter(
    (b) => b.startsAt.getTime() + b.durationMin * 60_000 > start.getTime()
  ).length;

  revalidatePath("/availability");
  revalidatePath("/book");
  return { ok: true as const, bookedInside };
}

const removeBusyBlockSchema = z.object({ id: z.string().uuid() });

export async function removeBusyBlock(input: z.infer<typeof removeBusyBlockSchema>) {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "therapist") {
    return { ok: false as const, error: "unauthorized" as const };
  }
  const parsed = removeBusyBlockSchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };

  const therapist = await db.query.therapistProfiles.findFirst({
    where: eq(therapistProfiles.userId, session.user.id),
  });
  if (!therapist) return { ok: false as const, error: "no_profile" as const };

  // Scoped to the owner so an id from another therapist is a no-op.
  await db
    .delete(busyBlocks)
    .where(and(eq(busyBlocks.id, parsed.data.id), eq(busyBlocks.therapistId, therapist.id)));

  revalidatePath("/availability");
  revalidatePath("/book");
  return { ok: true as const };
}

const timezoneSchema = z.object({
  timezone: z
    .string()
    .min(1)
    .max(64)
    // Reject anything the platform can't resolve — availability windows are
    // interpreted in this zone, so a bad value would silently misplace slots.
    .refine((tz) => {
      try {
        new Intl.DateTimeFormat("en-US", { timeZone: tz });
        return true;
      } catch {
        return false;
      }
    }, "unknown timezone"),
});

/**
 * Change the zone the weekly windows are interpreted in. The stored windows
 * are wall-clock local, so they follow the new zone; upcoming bookings keep
 * their agreed UTC instants and are unaffected.
 */
export async function saveTherapistTimezone(input: z.infer<typeof timezoneSchema>) {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "therapist") {
    return { ok: false as const, error: "unauthorized" as const };
  }
  const parsed = timezoneSchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };

  const therapist = await db.query.therapistProfiles.findFirst({
    where: eq(therapistProfiles.userId, session.user.id),
  });
  if (!therapist) return { ok: false as const, error: "no_profile" as const };

  await db
    .update(therapistProfiles)
    .set({ timezone: parsed.data.timezone, updatedAt: new Date() })
    .where(eq(therapistProfiles.id, therapist.id));

  revalidatePath("/availability");
  revalidatePath("/book");
  revalidatePath("/dashboard");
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
    // payment (or subscription/gift credit) stays consumed.
  } else {
    if (stripe && booking.paymentStatus === "paid" && booking.stripePaymentIntentId) {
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
    }
    // Payouts we moved ourselves — a prepaid credit, or a session a gift code
    // paid for — sit on the connected account with no charge to refund them
    // through, so the transfer is reversed directly.
    if (
      stripe &&
      booking.stripeTransferId &&
      (booking.paymentStatus === "covered" || booking.giftCreditCents > 0)
    ) {
      try {
        await stripe.transfers.createReversal(booking.stripeTransferId);
      } catch {
        return { ok: false as const, error: "refund_failed" as const };
      }
    }
    // Gift credit goes back on the code, whether it was still only held for
    // an unpaid booking or already spent on a confirmed one. A subscription
    // credit needs no equivalent: cancelled bookings don't count as used.
    await refundGiftCredit(booking.id);
    if (booking.giftCreditCents > 0 && paymentStatus === "paid") paymentStatus = "refunded";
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
