import "server-only";
import { and, eq, gte, gt, inArray, or, count, type SQL } from "drizzle-orm";
import { db } from "@/db";
import { bookings, clientProfiles, sessionPackages, subscriptions } from "@/db/schema";
import {
  countDeliveredSessions,
  hasCompletedFullPackage,
  pickPackageForBooking,
  remainingCredits,
  type PackageCredit,
} from "./packages";
import {
  applySlidingScale,
  packagePriceCents,
  packageSessionPriceCents,
  SESSION_PACKAGE,
  subscriptionPriceForTier,
  type BudgetTier,
} from "./pricing";

/**
 * A booking has consumed its prepaid credit unless it was cancelled — a late
 * cancellation keeps the credit spent (the therapist still gets paid).
 * Shared by subscription and package accounting so both free credits alike.
 */
function creditConsumed(): SQL | undefined {
  return or(
    inArray(bookings.status, ["pending", "confirmed", "completed"]),
    and(eq(bookings.status, "cancelled_by_client"), eq(bookings.lateCancelled, true))
  );
}

export type SubscriptionCredits = {
  subscription: typeof subscriptions.$inferSelect;
  used: number;
  remaining: number;
};

/**
 * The client's active subscription with session credits for the current
 * billing period. Credits are consumed by non-cancelled covered bookings
 * created within the period; cancelling a covered booking frees its credit —
 * unless the client cancelled late, which keeps the credit consumed.
 */
export async function getSubscriptionCredits(
  clientId: string
): Promise<SubscriptionCredits | null> {
  const subscription = await db.query.subscriptions.findFirst({
    where: and(eq(subscriptions.clientId, clientId), eq(subscriptions.status, "active")),
  });
  if (!subscription) return null;

  const [{ value: used }] = await db
    .select({ value: count() })
    .from(bookings)
    .where(
      and(
        eq(bookings.subscriptionId, subscription.id),
        creditConsumed(),
        gte(bookings.createdAt, subscription.currentPeriodStart)
      )
    );

  return {
    subscription,
    used,
    remaining: Math.max(0, subscription.sessionsPerPeriod - used),
  };
}

export type PackageCredits = {
  packages: PackageCredit[];
  /** unspent credits across every live package */
  remaining: number;
  /** the package a new booking should draw from, if any */
  next: PackageCredit | null;
};

/**
 * Prepaid package credits for a client. Credits are counted from the bookings
 * that reference each package, so cancelling frees the credit automatically —
 * unless the client cancelled late, which keeps it spent.
 */
export async function getPackageCredits(
  clientId: string,
  now = new Date()
): Promise<PackageCredits> {
  const rows = await db.query.sessionPackages.findMany({
    where: and(
      eq(sessionPackages.clientId, clientId),
      eq(sessionPackages.status, "active"),
      gt(sessionPackages.expiresAt, now)
    ),
  });
  if (rows.length === 0) return { packages: [], remaining: 0, next: null };

  const usedRows = await db
    .select({ packageId: bookings.packageId, value: count() })
    .from(bookings)
    .where(
      and(
        inArray(
          bookings.packageId,
          rows.map((r) => r.id)
        ),
        creditConsumed()
      )
    )
    .groupBy(bookings.packageId);
  const usedByPackage = new Map(usedRows.map((r) => [r.packageId, r.value]));

  const packages: PackageCredit[] = rows.map((r) => {
    const used = usedByPackage.get(r.id) ?? 0;
    return {
      id: r.id,
      sessionsTotal: r.sessionsTotal,
      used,
      remaining: remainingCredits(r.sessionsTotal, used),
      sessionPriceCents: r.sessionPriceCents,
      currency: r.currency,
      expiresAt: r.expiresAt,
    };
  });

  return {
    packages,
    remaining: packages.reduce((n, p) => n + p.remaining, 0),
    next: pickPackageForBooking(packages, now),
  };
}

/**
 * Sessions this client has actually sat through, all-time. Only paid or
 * prepaid sessions count — an unpaid hold is not a delivered session.
 */
export async function getDeliveredSessionCount(clientId: string, now = new Date()) {
  const rows = await db
    .select({
      startsAt: bookings.startsAt,
      durationMin: bookings.durationMin,
      status: bookings.status,
    })
    .from(bookings)
    .where(
      and(
        eq(bookings.clientId, clientId),
        inArray(bookings.status, ["confirmed", "completed"]),
        inArray(bookings.paymentStatus, ["paid", "covered"])
      )
    );
  return countDeliveredSessions(rows, now);
}

export type SessionModelState = {
  /** unspent subscription credits in the current billing period */
  subscriptionRemaining: number;
  /** unspent prepaid package credits */
  packageRemaining: number;
  /** which balance the next booking would draw from */
  creditSource: "subscription" | "package" | null;
  /** price of a single session at the client's sliding-scale rate, minor units */
  singlePriceCents: number;
  /** per-session and total price of a package, minor units */
  packageUnitPriceCents: number;
  packageTotalCents: number;
  sessionsPerPackage: number;
  /** monthly plan price the client would step up to, minor units */
  subscriptionPriceCents: number;
  currency: string;
  deliveredSessions: number;
  /** a full package has been delivered — the monthly plan can take over */
  planReady: boolean;
  autoRenewOptIn: boolean;
  hasSubscription: boolean;
};

/**
 * Everything the booking flow needs to offer the two purchase models, plus
 * the state of the automatic step up to a subscription. Prices are the ones
 * the client would actually pay — sliding scale already applied.
 */
export async function getSessionModelState(
  client: { id: string; budgetTier: BudgetTier; autoRenewOptIn: boolean },
  therapist: { sessionPriceCents: number; currency: string },
  now = new Date()
): Promise<SessionModelState> {
  const [subscriptionCredits, packageCredits, deliveredSessions, subscription] = await Promise.all([
    getSubscriptionCredits(client.id),
    getPackageCredits(client.id, now),
    getDeliveredSessionCount(client.id, now),
    getClientSubscription(client.id),
  ]);

  const subscriptionRemaining = subscriptionCredits?.remaining ?? 0;
  return {
    subscriptionRemaining,
    packageRemaining: packageCredits.remaining,
    creditSource:
      subscriptionRemaining > 0 ? "subscription" : packageCredits.remaining > 0 ? "package" : null,
    singlePriceCents: applySlidingScale(therapist.sessionPriceCents, client.budgetTier),
    packageUnitPriceCents: packageSessionPriceCents(therapist.sessionPriceCents, client.budgetTier),
    packageTotalCents: packagePriceCents(therapist.sessionPriceCents, client.budgetTier),
    sessionsPerPackage: SESSION_PACKAGE.sessions,
    subscriptionPriceCents: subscriptionPriceForTier(client.budgetTier),
    currency: therapist.currency,
    deliveredSessions,
    planReady: hasCompletedFullPackage(deliveredSessions),
    autoRenewOptIn: client.autoRenewOptIn,
    hasSubscription: Boolean(subscription),
  };
}

/** The client's stored consent to continue as a monthly plan. */
export async function getAutoRenewOptIn(clientId: string) {
  const row = await db.query.clientProfiles.findFirst({
    where: eq(clientProfiles.id, clientId),
    columns: { autoRenewOptIn: true, autoSubscriptionActivatedAt: true },
  });
  return {
    optedIn: row?.autoRenewOptIn ?? false,
    activatedAt: row?.autoSubscriptionActivatedAt ?? null,
  };
}

/** Any subscription row for the client (for dashboard display, incl. past_due). */
export async function getClientSubscription(clientId: string) {
  return db.query.subscriptions.findFirst({
    where: and(
      eq(subscriptions.clientId, clientId),
      inArray(subscriptions.status, ["active", "past_due"])
    ),
  });
}
