import "server-only";
import { and, eq, gte, inArray, or, count } from "drizzle-orm";
import { db } from "@/db";
import { bookings, subscriptions } from "@/db/schema";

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
        or(
          inArray(bookings.status, ["pending", "confirmed", "completed"]),
          and(eq(bookings.status, "cancelled_by_client"), eq(bookings.lateCancelled, true))
        ),
        gte(bookings.createdAt, subscription.currentPeriodStart)
      )
    );

  return {
    subscription,
    used,
    remaining: Math.max(0, subscription.sessionsPerPeriod - used),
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
