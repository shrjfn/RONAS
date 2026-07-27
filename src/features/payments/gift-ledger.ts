import "server-only";
import { and, eq, gte, inArray, sql } from "drizzle-orm";
import { db } from "@/db";
import { giftCodes, giftRedemptions } from "@/db/schema";
import {
  checkGiftCode,
  normalizeGiftCode,
  settleGiftCredit,
  type GiftCodeRejection,
} from "./gift-codes";

/**
 * Balance ledger for gift codes.
 *
 * `gift_codes.remaining_cents` is the live balance and `gift_redemptions` is
 * the record of what moved it. Every write here is a guarded, single-statement
 * update — no read-modify-write — so two checkouts racing for the last of a
 * balance can't both win.
 *
 * Codes are bearer credentials: nothing in this module logs one, and errors
 * carry a reason, never the code.
 */

export type GiftQuote = {
  giftCodeId: string;
  /** covered by the gift, minor units */
  creditCents: number;
  /** what the client still pays, minor units */
  chargeCents: number;
  currency: string;
};

export type GiftQuoteResult =
  | { ok: true; quote: GiftQuote }
  | { ok: false; reason: GiftCodeRejection };

/**
 * Price a code against a session without touching its balance — used both by
 * the checkout preview and by the booking action, which re-quotes rather
 * than trusting any amount the browser sends.
 */
export async function quoteGiftCode({
  code,
  priceCents,
  currency,
  email,
  now = new Date(),
}: {
  code: string;
  priceCents: number;
  currency: string;
  email: string;
  now?: Date;
}): Promise<GiftQuoteResult> {
  const normalized = normalizeGiftCode(code);
  if (!normalized) return { ok: false, reason: "not_found" };

  const row = await db.query.giftCodes.findFirst({ where: eq(giftCodes.code, normalized) });
  if (!row) return { ok: false, reason: "not_found" };

  const rejection = checkGiftCode(row, { currency, email, now });
  if (rejection) return { ok: false, reason: rejection };

  const settled = settleGiftCredit(priceCents, row.remainingCents);
  // A balance too small to leave a chargeable remainder can't be applied to
  // this session — it stays on the code for a cheaper one.
  if (settled.creditCents <= 0) return { ok: false, reason: "too_small" };

  return {
    ok: true,
    quote: {
      giftCodeId: row.id,
      creditCents: settled.creditCents,
      chargeCents: settled.chargeCents,
      currency: row.currency,
    },
  };
}

/**
 * Reserve `amountCents` of a code for a booking. The balance is debited by a
 * conditional update, so it only succeeds while the code is still active and
 * still covers the amount; the ledger row's unique booking id then caps the
 * session at one gift.
 *
 * Returns false when the credit was taken in between — callers fall back to
 * charging the full price rather than failing the booking.
 */
export async function holdGiftCredit({
  giftCodeId,
  clientId,
  bookingId,
  amountCents,
}: {
  giftCodeId: string;
  clientId: string;
  bookingId: string;
  amountCents: number;
}): Promise<boolean> {
  if (amountCents <= 0) return false;

  const debited = await db
    .update(giftCodes)
    .set({
      remainingCents: sql`${giftCodes.remainingCents} - ${amountCents}`,
      updatedAt: new Date(),
    })
    .where(
      and(
        eq(giftCodes.id, giftCodeId),
        eq(giftCodes.status, "active"),
        gte(giftCodes.remainingCents, amountCents)
      )
    )
    .returning({ id: giftCodes.id });
  if (debited.length === 0) return false;

  try {
    await db.insert(giftRedemptions).values({ giftCodeId, clientId, bookingId, amountCents });
  } catch {
    // Couldn't record the hold (a redemption for this booking already
    // exists) — put the money back rather than leaving it debited.
    await restoreBalance(giftCodeId, amountCents);
    return false;
  }
  return true;
}

/** Payment went through: the held amount is spent for good. */
export async function settleGiftHold(bookingId: string): Promise<void> {
  await db
    .update(giftRedemptions)
    .set({ status: "consumed", updatedAt: new Date() })
    .where(and(eq(giftRedemptions.bookingId, bookingId), eq(giftRedemptions.status, "held")));
}

/**
 * Give the credit back — an expired checkout, or a booking cancelled inside
 * the refund window. The status transition is the guard, so replaying a
 * webhook or cancelling twice returns the amount exactly once.
 *
 * A late cancellation must NOT call this: like a forfeited payment, the gift
 * credit stays spent.
 */
export async function refundGiftCredit(bookingId: string): Promise<void> {
  const released = await db
    .update(giftRedemptions)
    .set({ status: "released", updatedAt: new Date() })
    .where(
      and(
        eq(giftRedemptions.bookingId, bookingId),
        inArray(giftRedemptions.status, ["held", "consumed"])
      )
    )
    .returning({ giftCodeId: giftRedemptions.giftCodeId, amountCents: giftRedemptions.amountCents });

  for (const row of released) {
    await restoreBalance(row.giftCodeId, row.amountCents);
  }
}

function restoreBalance(giftCodeId: string, amountCents: number) {
  return db
    .update(giftCodes)
    .set({
      remainingCents: sql`${giftCodes.remainingCents} + ${amountCents}`,
      updatedAt: new Date(),
    })
    .where(eq(giftCodes.id, giftCodeId));
}
