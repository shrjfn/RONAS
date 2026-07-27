import "server-only";
import { and, eq, isNull } from "drizzle-orm";
import type Stripe from "stripe";
import { db } from "@/db";
import { clientProfiles } from "@/db/schema";
import { getStripe } from "@/lib/stripe";
import { isAutoSubscriptionEligible } from "./packages";
import { CARE_PLAN, subscriptionPriceForTier } from "./pricing";
import { getClientSubscription, getDeliveredSessionCount, getPackageCredits } from "./queries";

/**
 * The automatic step up from prepaid packages to a subscription: once a
 * client has actually been through a full package (4 delivered sessions) and
 * their prepaid credits are spent, the monthly plan takes over and renews one
 * package worth of sessions per month.
 *
 * Two invariants:
 *  - Consent first. `autoRenewOptIn` is set by the client (at package
 *    checkout or from the dashboard) and is a hard gate — a threshold alone
 *    never starts a recurring charge.
 *  - At most once. `autoSubscriptionActivatedAt` is claimed with a
 *    conditional update before Stripe is called, so overlapping cron passes
 *    can't create two subscriptions; it is released again if Stripe fails.
 *
 * The subscription row itself is written by the Stripe webhook, never here.
 */

export type AutoSubscriptionResult =
  | "activated"
  | "not_eligible"
  | "no_customer"
  | "no_payment_method"
  | "not_configured"
  | "failed";

/** Product the recurring plan bills against; created once, then reused. */
async function carePlanProductId(stripe: Stripe): Promise<string> {
  const id = process.env.STRIPE_CARE_PRODUCT_ID ?? "ronas_care_monthly";
  try {
    await stripe.products.retrieve(id);
  } catch {
    await stripe.products.create({
      id,
      name: `RONAS Care — ${CARE_PLAN.sessionsPerPeriod} sessions / month`,
    });
  }
  return id;
}

/**
 * A card we may charge off-session — saved when the client bought their
 * package with auto-renew enabled. Without one there is nothing to bill, and
 * the client is prompted to subscribe manually instead.
 */
async function offSessionPaymentMethod(
  stripe: Stripe,
  customerId: string
): Promise<string | null> {
  try {
    const customer = await stripe.customers.retrieve(customerId);
    if (!customer.deleted) {
      const preferred = customer.invoice_settings?.default_payment_method;
      if (preferred) return typeof preferred === "string" ? preferred : preferred.id;
    }
    const cards = await stripe.paymentMethods.list({ customer: customerId, type: "card", limit: 1 });
    return cards.data[0]?.id ?? null;
  } catch {
    return null;
  }
}

/**
 * Activate the monthly plan for one client if the rules allow it. Safe to
 * call repeatedly and from anywhere — every precondition is re-checked here.
 */
export async function maybeActivateAutoSubscription(
  clientId: string,
  now = new Date()
): Promise<AutoSubscriptionResult> {
  const stripe = getStripe();
  if (!stripe) return "not_configured";

  const client = await db.query.clientProfiles.findFirst({
    where: eq(clientProfiles.id, clientId),
  });
  if (!client) return "not_eligible";

  const [delivered, credits, subscription] = await Promise.all([
    getDeliveredSessionCount(clientId, now),
    getPackageCredits(clientId, now),
    getClientSubscription(clientId),
  ]);

  const eligible = isAutoSubscriptionEligible({
    deliveredSessions: delivered,
    optedIn: client.autoRenewOptIn,
    hasSubscription: Boolean(subscription),
    prepaidRemaining: credits.remaining,
    alreadyActivated: Boolean(client.autoSubscriptionActivatedAt),
  });
  if (!eligible) return "not_eligible";
  if (!client.stripeCustomerId) return "no_customer";

  const paymentMethod = await offSessionPaymentMethod(stripe, client.stripeCustomerId);
  if (!paymentMethod) return "no_payment_method";

  // Claim the one activation before charging; a concurrent pass that loses
  // the race sees zero rows updated and stops here.
  const claimed = await db
    .update(clientProfiles)
    .set({ autoSubscriptionActivatedAt: now, updatedAt: now })
    .where(
      and(eq(clientProfiles.id, clientId), isNull(clientProfiles.autoSubscriptionActivatedAt))
    )
    .returning({ id: clientProfiles.id });
  if (claimed.length === 0) return "not_eligible";

  try {
    const product = await carePlanProductId(stripe);
    await stripe.subscriptions.create({
      customer: client.stripeCustomerId,
      items: [
        {
          quantity: 1,
          price_data: {
            currency: CARE_PLAN.currency.toLowerCase(),
            product,
            recurring: { interval: "month" },
            unit_amount: subscriptionPriceForTier(client.budgetTier),
          },
        },
      ],
      default_payment_method: paymentMethod,
      off_session: true,
      // Fail loudly rather than leaving a half-activated plan behind: the
      // rollback below hands the client back to the manual flow.
      payment_behavior: "error_if_incomplete",
      metadata: {
        clientProfileId: clientId,
        plan: CARE_PLAN.id,
        source: "package_auto_renew",
      },
    });
    return "activated";
  } catch {
    // Release the claim so a later attempt (or the client) can retry. No
    // details logged — this path is tied to an identified client.
    await db
      .update(clientProfiles)
      .set({ autoSubscriptionActivatedAt: null, updatedAt: new Date() })
      .where(eq(clientProfiles.id, clientId));
    return "failed";
  }
}

/**
 * Sweep every opted-in client who hasn't been activated yet. Invoked by the
 * scheduler after the reminder pass, so the plan starts within minutes of the
 * fourth session ending rather than at the client's next visit.
 */
export async function sweepAutoSubscriptions(now = new Date()) {
  if (!getStripe()) return { checked: 0, activated: 0 };

  const candidates = await db
    .select({ id: clientProfiles.id })
    .from(clientProfiles)
    .where(
      and(
        eq(clientProfiles.autoRenewOptIn, true),
        isNull(clientProfiles.autoSubscriptionActivatedAt)
      )
    );

  let activated = 0;
  for (const candidate of candidates) {
    if ((await maybeActivateAutoSubscription(candidate.id, now)) === "activated") activated += 1;
  }
  return { checked: candidates.length, activated };
}
