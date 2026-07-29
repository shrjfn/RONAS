import "server-only";
import { eq } from "drizzle-orm";
import { db } from "@/db";
import { bookings, sessionPackages } from "@/db/schema";
import { paymentReference, type ManualPaymentKind } from "./manual";

type Booking = typeof bookings.$inferSelect;

export type ManualQuote = {
  kind: ManualPaymentKind;
  /** the short code the client quotes back to us */
  reference: string;
  amountCents: number;
  currency: string;
  /** ManualPayment message key naming what is being paid for */
  itemKey: "itemSession" | "itemPackage";
};

/**
 * What an unpaid booking actually owes, off Stripe.
 *
 * A session booked as part of a still-unpaid package is quoted — and
 * referenced — as the package: the client buys four sessions up front, so
 * quoting the single-session price would ask for a fraction of it and leave
 * the package unmatchable when the transfer arrives. Once the package is
 * activated its bookings are "covered" and never reach this function.
 */
export async function quoteUnpaidBooking(booking: Booking): Promise<ManualQuote> {
  if (booking.packageId) {
    const pkg = await db.query.sessionPackages.findFirst({
      where: eq(sessionPackages.id, booking.packageId),
    });
    if (pkg?.status === "pending") {
      return {
        kind: "package",
        reference: paymentReference("package", pkg.id),
        amountCents: pkg.priceCents,
        currency: pkg.currency,
        itemKey: "itemPackage",
      };
    }
  }
  return {
    kind: "session",
    reference: paymentReference("session", booking.id),
    amountCents: booking.priceCents,
    currency: booking.currency,
    itemKey: "itemSession",
  };
}
