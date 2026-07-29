/**
 * Manual (off-platform) payment — bank transfer arranged over email or
 * WhatsApp instead of Stripe Checkout.
 *
 * Everything here is pure string work. Nothing in this flow ever marks a
 * booking paid: a human reconciles the transfer and confirms the session,
 * so the reference below is only a label the client quotes back to us.
 *
 * Privacy: the prefilled messages carry a reference and an amount, never a
 * therapist name, session time, or anything from the client's record — a
 * WhatsApp draft leaves our infrastructure the moment it is composed.
 */

export type ManualPaymentKind = "session" | "package" | "plan" | "general";

export type ManualPaymentChannels = {
  /** support inbox — the configured address, or the placeholder fallback */
  email: string;
  /** digits only, ready to drop into a wa.me link */
  whatsapp: string;
  /** transfer details (IBAN, account holder…) shown verbatim, if provided */
  details: string | null;
};

const KIND_PREFIX: Record<ManualPaymentKind, string> = {
  session: "S",
  package: "PK",
  plan: "P",
  general: "G",
};

const REFERENCE_LENGTH = 6;

/**
 * Short, human-quotable reference derived from the record id, so it is stable
 * across page loads and needs no extra column. Not a secret and not a
 * credential — it only helps us match an incoming transfer to a record.
 */
export function paymentReference(kind: ManualPaymentKind, id: string): string {
  const body = id
    .replace(/[^0-9a-z]/gi, "")
    .slice(0, REFERENCE_LENGTH)
    .toUpperCase()
    .padEnd(REFERENCE_LENGTH, "0");
  return `RNS-${KIND_PREFIX[kind]}-${body}`;
}

/**
 * wa.me only accepts a full international number as bare digits. We accept
 * `+`- or `00`-prefixed config and reject anything outside E.164 length,
 * rather than silently linking to a wrong number.
 */
export function normalizeWhatsAppNumber(raw: string): string | null {
  const trimmed = raw.trim();
  const withoutPrefix = trimmed.startsWith("+") ? trimmed.slice(1) : trimmed.replace(/^00/, "");
  const digits = withoutPrefix.replace(/\D/g, "");
  if (digits.length < 8 || digits.length > 15) return null;
  return digits;
}

/**
 * Both payment buttons are always offered, so each channel has a fallback for
 * when its variable is unset or malformed. These are placeholders, not live
 * contact points — the number is in Ofcom's reserved 07700 900xxx range, which
 * is never assigned, so a mis-set deploy shows WhatsApp's "invalid number"
 * screen instead of messaging a stranger. Set both variables before launch.
 */
const FALLBACK_EMAIL = "pay@ronas.care";
const FALLBACK_WHATSAPP = "447700900123";

/** Reads the manual-payment configuration; contact channels degrade to the
 * placeholders above, `details` (free text, no button) still degrades to null. */
export function manualPaymentChannels(): ManualPaymentChannels {
  const email = process.env.MANUAL_PAYMENT_EMAIL?.trim();
  const whatsapp = process.env.MANUAL_PAYMENT_WHATSAPP?.trim();
  const details = process.env.MANUAL_PAYMENT_DETAILS?.trim();
  return {
    email: email && /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email) ? email : FALLBACK_EMAIL,
    whatsapp: (whatsapp ? normalizeWhatsAppNumber(whatsapp) : null) ?? FALLBACK_WHATSAPP,
    details: details ? details : null,
  };
}

/**
 * `mailto:` with a prefilled subject and body. URLSearchParams encodes spaces
 * as `+`, which mail clients render literally, so they are re-encoded — a
 * literal `+` in the text is already `%2B` by then and survives.
 */
export function mailtoHref({
  email,
  subject,
  body,
}: {
  email: string;
  subject: string;
  body: string;
}): string {
  const query = new URLSearchParams({ subject, body }).toString().replace(/\+/g, "%20");
  return `mailto:${email}?${query}`;
}

/** wa.me deep link with a prefilled draft; the client still presses send. */
export function whatsappHref({ phone, text }: { phone: string; text: string }): string {
  return `https://wa.me/${phone}?text=${encodeURIComponent(text)}`;
}
