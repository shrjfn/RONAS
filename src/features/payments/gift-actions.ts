"use server";

import { z } from "zod";
import { and, eq } from "drizzle-orm";
import { headers } from "next/headers";
import { revalidatePath } from "next/cache";
import { auth } from "@/lib/auth";
import { hasAdminAccess } from "@/lib/admin-access";
import { db } from "@/db";
import { clientProfiles, giftCodes, therapistProfiles } from "@/db/schema";
import { applySlidingScale } from "./pricing";
import { formatGiftCode, generateGiftCode, normalizeGiftCode } from "./gift-codes";
import { quoteGiftCode } from "./gift-ledger";
import { getPackageCredits, getSubscriptionCredits } from "./queries";

/**
 * Gift codes: redemption preview for the client at checkout, issuance and
 * voiding for admins.
 *
 * The preview never accepts an amount from the browser — it re-derives the
 * session price server-side and prices the code against it, exactly as
 * `bookSession` does when the booking is actually made.
 */

const previewSchema = z.object({
  code: z.string().trim().min(1).max(32),
});

export type GiftPreview = {
  /** canonical code, for the client to confirm what was applied */
  code: string;
  creditCents: number;
  chargeCents: number;
  currency: string;
};

export async function previewGiftCode(input: z.infer<typeof previewSchema>) {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "client") {
    return { ok: false as const, error: "unauthorized" as const };
  }
  const parsed = previewSchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "not_found" as const };

  const client = await db.query.clientProfiles.findFirst({
    where: eq(clientProfiles.userId, session.user.id),
  });
  if (!client?.selectedTherapistId) return { ok: false as const, error: "no_profile" as const };

  const therapist = await db.query.therapistProfiles.findFirst({
    where: and(
      eq(therapistProfiles.id, client.selectedTherapistId),
      eq(therapistProfiles.vettingStatus, "approved")
    ),
  });
  if (!therapist) return { ok: false as const, error: "no_profile" as const };

  // A prepaid credit already covers the session — spending gift credit on
  // top of it would burn the gift for nothing. `bookSession` spends those
  // credits before it ever looks at a gift code, so this mirrors it.
  const credits = await getSubscriptionCredits(client.id);
  const prepaid = await getPackageCredits(client.id);
  if ((credits && credits.remaining > 0) || prepaid.next) {
    return { ok: false as const, error: "already_covered" as const };
  }

  const priceCents = applySlidingScale(therapist.sessionPriceCents, client.budgetTier);
  const quoted = await quoteGiftCode({
    code: parsed.data.code,
    priceCents,
    currency: therapist.currency,
    email: session.user.email,
  });
  if (!quoted.ok) return { ok: false as const, error: quoted.reason };

  return {
    ok: true as const,
    preview: {
      code: normalizeGiftCode(parsed.data.code),
      creditCents: quoted.quote.creditCents,
      chargeCents: quoted.quote.chargeCents,
      currency: quoted.quote.currency,
    } satisfies GiftPreview,
  };
}

const ISO_DATE = /^\d{4}-\d{2}-\d{2}$/;

const issueSchema = z.object({
  // face value, minor units — $1 to $5,000 worth
  amountCents: z.number().int().min(100).max(500_000),
  currency: z
    .string()
    .trim()
    .regex(/^[A-Za-z]{3}$/)
    .transform((c) => c.toUpperCase()),
  // when set, only this address may redeem the code
  recipientEmail: z.string().trim().email().max(160).optional().or(z.literal("")),
  // internal label; never client content
  note: z.string().trim().max(120).optional(),
  // last day the code works, in UTC
  expiresOn: z.string().regex(ISO_DATE).optional().or(z.literal("")),
});

/** Collisions are astronomically unlikely, but a unique index is a unique index. */
const MAX_CODE_ATTEMPTS = 5;

/**
 * Mint a gift code. Admin-only: issuing credit is spending platform money,
 * so it is never automated or exposed to clients. The plaintext code is
 * returned once, here — it is a bearer credential and is not logged.
 */
export async function issueGiftCode(input: z.infer<typeof issueSchema>) {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!hasAdminAccess(session)) {
    return { ok: false as const, error: "unauthorized" as const };
  }
  const parsed = issueSchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };

  // Valid through the whole named day: expiry lands at the following UTC
  // midnight, so a code dated "2026-12-31" still works that evening.
  let expiresAt: Date | null = null;
  if (parsed.data.expiresOn) {
    const [y, m, d] = parsed.data.expiresOn.split("-").map(Number);
    expiresAt = new Date(Date.UTC(y, m - 1, d + 1));
    if (Number.isNaN(expiresAt.getTime())) return { ok: false as const, error: "invalid" as const };
  }

  for (let attempt = 0; attempt < MAX_CODE_ATTEMPTS; attempt++) {
    const code = generateGiftCode();
    try {
      await db.insert(giftCodes).values({
        code,
        amountCents: parsed.data.amountCents,
        remainingCents: parsed.data.amountCents,
        currency: parsed.data.currency,
        recipientEmail: parsed.data.recipientEmail || null,
        note: parsed.data.note || null,
        issuedByUserId: session?.user.id ?? null,
        expiresAt,
      });
      revalidatePath("/admin/gift-codes");
      return { ok: true as const, code: formatGiftCode(code) };
    } catch {
      // Unique-index collision on `code` — draw another and retry.
    }
  }
  return { ok: false as const, error: "invalid" as const };
}

const voidSchema = z.object({ id: z.string().uuid() });

/**
 * Stop a code from being redeemed further. Credit already held against a
 * booking stays held — voiding must not pull the rug out from under a
 * session someone has already scheduled.
 */
export async function voidGiftCode(input: z.infer<typeof voidSchema>) {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!hasAdminAccess(session)) {
    return { ok: false as const, error: "unauthorized" as const };
  }
  const parsed = voidSchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };

  await db
    .update(giftCodes)
    .set({ status: "void", updatedAt: new Date() })
    .where(eq(giftCodes.id, parsed.data.id));

  revalidatePath("/admin/gift-codes");
  return { ok: true as const };
}
