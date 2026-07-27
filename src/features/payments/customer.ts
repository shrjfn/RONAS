import "server-only";
import { eq } from "drizzle-orm";
import type Stripe from "stripe";
import { db } from "@/db";
import { clientProfiles } from "@/db/schema";

/**
 * The client's Stripe customer, created lazily. Everything that may later
 * need to charge off-session (package auto-renew, the monthly plan) has to
 * bill a customer rather than a bare email, so checkouts go through here.
 */
export async function getOrCreateCustomer(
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
