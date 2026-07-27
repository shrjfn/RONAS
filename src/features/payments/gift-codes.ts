/**
 * Gift codes — prepaid credit one person buys for another (PRD 4.4 pricing).
 *
 * A code carries a balance in integer minor units and a currency. Redeeming
 * it at checkout covers part or all of a session; whatever is left stays on
 * the code for the next booking. The therapist is always paid their full
 * share — a gift is funded by the platform (the gifter already paid), never
 * by discounting the therapist. See `gift-ledger.ts` for the balance ledger.
 *
 * Everything here is pure so the redemption math can be unit-tested. Codes
 * are bearer credentials: never log them, and never echo one back in an
 * error report.
 */

export const GIFT_CODE_GROUP_SIZE = 4;
export const GIFT_CODE_GROUPS = 3;
export const GIFT_CODE_LENGTH = GIFT_CODE_GROUP_SIZE * GIFT_CODE_GROUPS;

/**
 * Alphabet without I, L, O, U or 0/1: a gift code gets read aloud on the
 * phone, copied off a card, and retyped on a Persian keyboard, so every
 * pair that looks or sounds alike is left out. ~59 bits over 12 characters.
 */
const ALPHABET = "ABCDEFGHJKMNPQRSTVWXYZ23456789";

const PERSIAN_DIGITS = "۰۱۲۳۴۵۶۷۸۹";
const ARABIC_DIGITS = "٠١٢٣٤٥٦٧٨٩";

/**
 * Canonical form of whatever the client typed: Persian/Arabic-Indic digits
 * folded to ASCII, letters upper-cased, separators and spaces dropped. This
 * is the form stored in the database, so lookups are exact-match.
 */
export function normalizeGiftCode(raw: string): string {
  let out = "";
  for (const char of raw) {
    const fa = PERSIAN_DIGITS.indexOf(char);
    const ar = ARABIC_DIGITS.indexOf(char);
    const ascii = fa >= 0 ? String(fa) : ar >= 0 ? String(ar) : char.toUpperCase();
    if (ascii >= "A" && ascii <= "Z") out += ascii;
    else if (ascii >= "0" && ascii <= "9") out += ascii;
  }
  return out;
}

/** Display form, grouped in fours ("ABCD-EFGH-JKMN"). Always rendered LTR. */
export function formatGiftCode(code: string): string {
  const normalized = normalizeGiftCode(code);
  const groups: string[] = [];
  for (let i = 0; i < normalized.length; i += GIFT_CODE_GROUP_SIZE) {
    groups.push(normalized.slice(i, i + GIFT_CODE_GROUP_SIZE));
  }
  return groups.join("-");
}

/**
 * A fresh code from the CSPRNG. Rejection sampling keeps the distribution
 * uniform — modulo over 256 would quietly favour the first characters of the
 * alphabet and shrink the search space.
 */
export function generateGiftCode(length: number = GIFT_CODE_LENGTH): string {
  const limit = Math.floor(256 / ALPHABET.length) * ALPHABET.length;
  let out = "";
  const buffer = new Uint8Array(length);
  while (out.length < length) {
    crypto.getRandomValues(buffer);
    for (const byte of buffer) {
      if (byte >= limit) continue; // biased tail — draw again
      out += ALPHABET[byte % ALPHABET.length];
      if (out.length === length) break;
    }
  }
  return out;
}

export type GiftCodeRejection =
  | "not_found"
  | "void"
  | "expired"
  | "spent"
  | "currency"
  | "recipient"
  | "too_small";

/** The parts of a stored gift code the checks below depend on. */
export type GiftCodeState = {
  status: "active" | "void";
  remainingCents: number;
  currency: string;
  expiresAt: Date | null;
  /** when the gifter named a recipient, only that address may redeem */
  recipientEmail: string | null;
};

export type GiftCodeContext = {
  /** currency of the thing being paid for; a gift can't cross currencies */
  currency: string;
  /** the signed-in client's email */
  email: string;
  now?: Date;
};

/**
 * Why this code can't be used right now, or null when it can. Reasons are
 * specific on purpose: the person holding a 59-bit code already knows it
 * exists, so "expired" is useful to them and useless to anyone else.
 */
export function checkGiftCode(
  code: GiftCodeState,
  { currency, email, now = new Date() }: GiftCodeContext
): GiftCodeRejection | null {
  if (code.status !== "active") return "void";
  if (code.expiresAt && code.expiresAt.getTime() <= now.getTime()) return "expired";
  if (code.remainingCents <= 0) return "spent";
  if (code.currency.toUpperCase() !== currency.toUpperCase()) return "currency";
  if (code.recipientEmail && code.recipientEmail.trim().toLowerCase() !== email.trim().toLowerCase()) {
    return "recipient";
  }
  return null;
}

/**
 * Card networks reject charges under roughly half a unit of currency, so a
 * gift that would leave a sub-minimum remainder can't simply be applied in
 * full — the client would be sent to a checkout Stripe refuses to create.
 */
export const MIN_CHARGE_CENTS = 50;

export type GiftSettlement = {
  /** covered by the gift, minor units */
  creditCents: number;
  /** what the client still pays, minor units — 0, or at least the minimum */
  chargeCents: number;
};

/**
 * Split a session price between the gift balance and the client's card.
 *
 * The gift covers as much as it can. If that would leave a remainder the
 * processor won't accept, the credit is shaved back so the client is charged
 * exactly the minimum — the shaved amount stays on the code rather than
 * being lost. Balances are never overdrawn, so the result is safe to hold
 * against the code as-is.
 */
export function settleGiftCredit(
  priceCents: number,
  remainingCents: number,
  minChargeCents: number = MIN_CHARGE_CENTS
): GiftSettlement {
  if (!Number.isInteger(priceCents) || priceCents < 0) {
    throw new Error("priceCents must be a non-negative integer");
  }
  if (!Number.isInteger(remainingCents) || remainingCents < 0) {
    throw new Error("remainingCents must be a non-negative integer");
  }
  let creditCents = Math.min(priceCents, remainingCents);
  const chargeCents = priceCents - creditCents;
  if (chargeCents > 0 && chargeCents < minChargeCents) {
    // Leave the client a chargeable remainder; never push the credit up
    // past what the balance holds.
    creditCents = Math.max(0, priceCents - minChargeCents);
  }
  return { creditCents, chargeCents: priceCents - creditCents };
}
