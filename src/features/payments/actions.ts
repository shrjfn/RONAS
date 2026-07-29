"use server";

import { headers } from "next/headers";
import { redirect } from "next/navigation";
import { revalidatePath } from "next/cache";
import { eq } from "drizzle-orm";
import { getLocale } from "next-intl/server";
import { z } from "zod";
import { auth } from "@/lib/auth";
import { db } from "@/db";
import { clientProfiles, therapistProfiles } from "@/db/schema";
import { getStripe } from "@/lib/stripe";
import { fulfillRecurringPlan } from "@/features/booking/recurring";
import { getOrCreateCustomer } from "./customer";
import { maybeActivateAutoSubscription } from "./auto-subscription";
import { CARE_PLAN, subscriptionPriceForTier } from "./pricing";
import { getClientSubscription, getSubscriptionCredits } from "./queries";

function appOrigin() {
  return process.env.BETTER_AUTH_URL ?? "http://localhost:3000";
}

/**
 * Start a Stripe Checkout for the Care plan. The subscription row is
 * created by the webhook on `checkout.session.completed` — never here.
 * Sliding-scale tiers discount the recurring price deterministically.
 */
export async function startSubscriptionCheckout() {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "client") return { ok: false as const, error: "unauthorized" as const };

  const stripe = getStripe();
  if (!stripe) return { ok: false as const, error: "not_configured" as const };

  const client = await db.query.clientProfiles.findFirst({
    where: eq(clientProfiles.userId, session.user.id),
  });
  if (!client) return { ok: false as const, error: "no_profile" as const };

  const existing = await getClientSubscription(client.id);
  if (existing) return { ok: false as const, error: "already_subscribed" as const };

  const customerId = await getOrCreateCustomer(stripe, client, session.user.email);
  const locale = await getLocale();
  const origin = appOrigin();

  const checkout = await stripe.checkout.sessions.create({
    mode: "subscription",
    customer: customerId,
    line_items: [
      {
        quantity: 1,
        price_data: {
          currency: CARE_PLAN.currency.toLowerCase(),
          unit_amount: subscriptionPriceForTier(client.budgetTier),
          recurring: { interval: "month" },
          product_data: {
            name: `RONAS Care — ${CARE_PLAN.sessionsPerPeriod} sessions / month`,
          },
        },
      },
    ],
    metadata: { clientProfileId: client.id, plan: CARE_PLAN.id },
    subscription_data: { metadata: { clientProfileId: client.id, plan: CARE_PLAN.id } },
    success_url: `${origin}/${locale}/dashboard?subscribed=1`,
    cancel_url: `${origin}/${locale}/plans`,
  });

  redirect(checkout.url!);
}

const monthlyPlanSchema = z.object({
  // the slot the client picked on /book — the weekday and time the series
  // repeats on; echoed back as epoch ms and re-validated server-side
  startsAtMs: z.number().int().positive(),
  format: z.enum(["video", "audio", "chat"]).default("video"),
});

/**
 * Monthly plan for a chosen slot (PRD 4.4): subscribe, then reserve that same
 * weekday and time for four consecutive weeks (RECURRING_WEEKS).
 *
 * With Stripe, the reservation happens in the `checkout.session.completed`
 * webhook — sessions are never held before the plan is actually paid for. An
 * already-subscribed client spends existing credits immediately instead of
 * subscribing twice.
 */
export async function startMonthlyPlan(input: z.infer<typeof monthlyPlanSchema>) {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "client") {
    return { ok: false as const, error: "unauthorized" as const };
  }
  const parsed = monthlyPlanSchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };

  const client = await db.query.clientProfiles.findFirst({
    where: eq(clientProfiles.userId, session.user.id),
  });
  if (!client) return { ok: false as const, error: "no_profile" as const };
  // The series runs with the therapist the client accepted from matching.
  const therapistId = client.selectedTherapistId;
  if (!therapistId) return { ok: false as const, error: "no_therapist" as const };

  const stripe = getStripe();

  // Already on a plan: reserve straight away against the remaining credits
  // rather than starting a second subscription.
  const credits = await getSubscriptionCredits(client.id);
  if (credits) {
    if (credits.remaining < 1) return { ok: false as const, error: "no_credits" as const };
    const result = await fulfillRecurringPlan({
      clientProfileId: client.id,
      therapistId,
      firstStartsAtMs: parsed.data.startsAtMs,
      format: parsed.data.format,
      subscriptionId: credits.subscription.id,
      limit: credits.remaining,
    });
    if (result.bookingIds.length === 0) return { ok: false as const, error: "slot_taken" as const };
    revalidatePath("/dashboard");
    revalidatePath("/book");
    return { ok: true as const, reserved: result.bookingIds.length, skipped: result.skipped };
  }

  // Without Stripe configured (local dev): reserve the series unpaid, the
  // same way a single booking confirms without a checkout.
  if (!stripe) {
    const result = await fulfillRecurringPlan({
      clientProfileId: client.id,
      therapistId,
      firstStartsAtMs: parsed.data.startsAtMs,
      format: parsed.data.format,
      subscriptionId: null,
      limit: CARE_PLAN.sessionsPerPeriod,
    });
    if (result.bookingIds.length === 0) return { ok: false as const, error: "slot_taken" as const };
    revalidatePath("/dashboard");
    revalidatePath("/book");
    return { ok: true as const, reserved: result.bookingIds.length, skipped: result.skipped };
  }

  const customerId = await getOrCreateCustomer(stripe, client, session.user.email);
  const locale = await getLocale();
  const origin = appOrigin();
  // Carried to the webhook, which does the reserving once the plan is active.
  const recurring = {
    clientProfileId: client.id,
    plan: CARE_PLAN.id,
    recurringTherapistId: therapistId,
    recurringStartsAtMs: String(parsed.data.startsAtMs),
    recurringFormat: parsed.data.format,
  };

  let checkoutUrl: string;
  try {
    const checkout = await stripe.checkout.sessions.create({
      mode: "subscription",
      customer: customerId,
      line_items: [
        {
          quantity: 1,
          price_data: {
            currency: CARE_PLAN.currency.toLowerCase(),
            unit_amount: subscriptionPriceForTier(client.budgetTier),
            recurring: { interval: "month" },
            product_data: {
              name: `RONAS Care — ${CARE_PLAN.sessionsPerPeriod} sessions / month`,
            },
          },
        },
      ],
      metadata: recurring,
      subscription_data: { metadata: recurring },
      success_url: `${origin}/${locale}/dashboard?subscribed=1`,
      // Back to the booking page with the plan, slot and format intact, so an
      // abandoned payment doesn't cost the client their choices.
      cancel_url: `${origin}/${locale}/book?plan=monthly&slot=${parsed.data.startsAtMs}&format=${parsed.data.format}`,
    });
    checkoutUrl = checkout.url!;
  } catch {
    // No details logged — the client just retries.
    return { ok: false as const, error: "payment_failed" as const };
  }

  return { ok: true as const, checkoutUrl };
}

const autoRenewSchema = z.object({ enabled: z.boolean() });

/**
 * The client's own switch for "continue as a monthly plan once my package is
 * delivered" (PRD 4.4 session models). Turning it on is the consent that lets
 * the step-up charge happen at all; turning it off stops it. Switching on when
 * the client is already past the threshold activates the plan right away
 * rather than waiting for the next sweep.
 */
export async function setAutoRenewPreference(input: z.infer<typeof autoRenewSchema>) {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "client") {
    return { ok: false as const, error: "unauthorized" as const };
  }
  const parsed = autoRenewSchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };

  const client = await db.query.clientProfiles.findFirst({
    where: eq(clientProfiles.userId, session.user.id),
  });
  if (!client) return { ok: false as const, error: "no_profile" as const };

  await db
    .update(clientProfiles)
    .set({ autoRenewOptIn: parsed.data.enabled, updatedAt: new Date() })
    .where(eq(clientProfiles.id, client.id));

  const activation = parsed.data.enabled
    ? await maybeActivateAutoSubscription(client.id)
    : "not_eligible";

  revalidatePath("/dashboard");
  revalidatePath("/book");
  return { ok: true as const, enabled: parsed.data.enabled, activated: activation === "activated" };
}

/** Stripe Billing customer portal: manage/cancel the plan, update card. */
export async function openBillingPortal() {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "client") return { ok: false as const, error: "unauthorized" as const };

  const stripe = getStripe();
  if (!stripe) return { ok: false as const, error: "not_configured" as const };

  const client = await db.query.clientProfiles.findFirst({
    where: eq(clientProfiles.userId, session.user.id),
  });
  if (!client?.stripeCustomerId) return { ok: false as const, error: "no_customer" as const };

  const locale = await getLocale();
  const portal = await stripe.billingPortal.sessions.create({
    customer: client.stripeCustomerId,
    return_url: `${appOrigin()}/${locale}/dashboard`,
  });
  redirect(portal.url);
}

/**
 * Stripe Connect (Express) onboarding for therapist payouts. Creates the
 * connected account on first use; `payouts_enabled` flips via the
 * `account.updated` webhook, never from the client.
 */
export async function startPayoutOnboarding() {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "therapist") return { ok: false as const, error: "unauthorized" as const };

  const stripe = getStripe();
  if (!stripe) return { ok: false as const, error: "not_configured" as const };

  const therapist = await db.query.therapistProfiles.findFirst({
    where: eq(therapistProfiles.userId, session.user.id),
  });
  if (!therapist) return { ok: false as const, error: "no_profile" as const };

  let accountId = therapist.stripeAccountId;
  if (!accountId) {
    const account = await stripe.accounts.create({
      type: "express",
      email: session.user.email,
      metadata: { therapistProfileId: therapist.id },
    });
    accountId = account.id;
    await db
      .update(therapistProfiles)
      .set({ stripeAccountId: accountId, updatedAt: new Date() })
      .where(eq(therapistProfiles.id, therapist.id));
  }

  const locale = await getLocale();
  const origin = appOrigin();
  const link = await stripe.accountLinks.create({
    account: accountId,
    type: "account_onboarding",
    refresh_url: `${origin}/${locale}/dashboard?payouts=retry`,
    return_url: `${origin}/${locale}/dashboard?payouts=done`,
  });
  redirect(link.url);
}
