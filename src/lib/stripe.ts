import "server-only";
import Stripe from "stripe";

/**
 * Stripe is optional in local dev: without STRIPE_SECRET_KEY, bookings
 * confirm immediately with no payment (the pre-Stripe behavior).
 */
let client: Stripe | null | undefined;

export function getStripe(): Stripe | null {
  if (client !== undefined) return client;
  const key = process.env.STRIPE_SECRET_KEY;
  client = key ? new Stripe(key) : null;
  return client;
}
