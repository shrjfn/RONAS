"use server";

import { headers } from "next/headers";
import { redirect } from "next/navigation";
import { eq } from "drizzle-orm";
import { getLocale } from "next-intl/server";
import type Stripe from "stripe";
import { auth } from "@/lib/auth";
import { db } from "@/db";
import { clientProfiles, therapistProfiles } from "@/db/schema";
import { getStripe } from "@/lib/stripe";
import { CARE_PLAN, subscriptionPriceForTier } from "./pricing";
import { getClientSubscription } from "./queries";

function appOrigin() {
  return process.env.BETTER_AUTH_URL ?? "http://localhost:3000";
}

async function getOrCreateCustomer(
  stripe: Stripe,
  client: typeof clientProfiles.$inferSelect,
  email: string
): Promise<string> {
  if (client.stripeCustomerId) return client.stripeCustomerId;
  const customer = await stripe.customers.create({
    email,
    metadata: { clientProfileId: client.id },
  });
  await db
    .update(clientProfiles)
    .set({ stripeCustomerId: customer.id, updatedAt: new Date() })
    .where(eq(clientProfiles.id, client.id));
  return customer.id;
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
            name: `Roshan Care — ${CARE_PLAN.sessionsPerPeriod} sessions / month`,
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
