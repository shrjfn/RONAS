import { btn, callout, details, divider, h, note, p } from "../blocks";
import { formatMoney } from "../format";
import type { EmailContent, Locale } from "../types";

/**
 * Billing mail.
 *
 * Amounts arrive as integer minor units plus a currency, exactly as they are
 * stored, and are formatted here — a receipt must never be built from a float.
 * Line items stay generic ("therapy session"); the sliding-scale tier a client
 * is on is not printed, since it says something about their circumstances.
 */

/* ── Receipt for a paid session or invoice ──────────────────────────────── */

export function paymentReceipt({
  locale,
  amountMinor,
  currency,
  paidOnLabel,
  descriptionLabel,
  invoiceUrl,
}: {
  locale: Locale;
  amountMinor: number;
  currency: string;
  paidOnLabel: string;
  /** Generic line description, e.g. "Therapy session" or "Monthly plan". */
  descriptionLabel: string;
  invoiceUrl: string;
}): EmailContent {
  const amount = formatMoney(amountMinor, currency, locale);
  return locale === "fa"
    ? {
        subject: "رسید پرداخت روناس",
        preheader: `پرداخت ${amount} ثبت شد.`,
        blocks: [
          h("پرداخت شما ثبت شد"),
          details([
            { label: "مبلغ", value: amount },
            { label: "بابت", value: descriptionLabel },
            { label: "تاریخ", value: paidOnLabel },
          ]),
          btn("دریافت فاکتور", invoiceUrl),
          divider(),
          note("این رسید برای بازپرداخت از سوی بیمه یا کارفرما کافی است و نامی از موضوع درمان در آن نیست."),
        ],
      }
    : {
        subject: "Your RONAS receipt",
        preheader: `Payment of ${amount} received.`,
        blocks: [
          h("Payment received"),
          details([
            { label: "Amount", value: amount },
            { label: "For", value: descriptionLabel },
            { label: "Date", value: paidOnLabel },
          ]),
          btn("Download invoice", invoiceUrl),
          divider(),
          note("This receipt is enough for insurance or employer reimbursement, and names nothing about what you discussed."),
        ],
      };
}

/* ── Card declined ──────────────────────────────────────────────────────── */

export function paymentFailed({
  locale,
  amountMinor,
  currency,
  retryOnLabel,
  billingUrl,
}: {
  locale: Locale;
  amountMinor: number;
  currency: string;
  /** When the automatic retry happens, so the reader knows their deadline. */
  retryOnLabel: string;
  billingUrl: string;
}): EmailContent {
  const amount = formatMoney(amountMinor, currency, locale);
  return locale === "fa"
    ? {
        subject: "پرداخت انجام نشد",
        preheader: "کارت شما پذیرفته نشد — جلسه‌های آینده در خطرند.",
        blocks: [
          h("پرداخت انجام نشد"),
          p(`تلاش برای دریافت ${amount} از کارت شما ناموفق بود. بانک‌ها معمولاً این کار را بابت انقضای کارت یا محدودیت پرداخت برون‌مرزی انجام می‌دهند.`),
          btn("به‌روزرسانی روش پرداخت", billingUrl),
          callout(`در ${retryOnLabel} یک بار دیگر تلاش می‌کنیم. تا آن زمان جلسه‌های رزروشده سر جای خودشان می‌مانند.`, "warn"),
        ],
      }
    : {
        subject: "Your payment didn't go through",
        preheader: "Your card was declined — upcoming sessions are at risk.",
        blocks: [
          h("Your payment didn't go through"),
          p(`We couldn't take ${amount} from your card. Banks usually decline for an expired card or a block on cross-border payments.`),
          btn("Update payment method", billingUrl),
          callout(`We'll try once more on ${retryOnLabel}. Your booked sessions stay in place until then.`, "warn"),
        ],
      };
}

/* ── Subscription renewing ──────────────────────────────────────────────── */

export function subscriptionRenewing({
  locale,
  amountMinor,
  currency,
  renewsOnLabel,
  planLabel,
  billingUrl,
}: {
  locale: Locale;
  amountMinor: number;
  currency: string;
  renewsOnLabel: string;
  planLabel: string;
  billingUrl: string;
}): EmailContent {
  const amount = formatMoney(amountMinor, currency, locale);
  return locale === "fa"
    ? {
        subject: "تمدید خودکار اشتراک",
        preheader: `اشتراک شما در ${renewsOnLabel} تمدید می‌شود.`,
        blocks: [
          h("اشتراک شما به‌زودی تمدید می‌شود"),
          details([
            { label: "طرح", value: planLabel },
            { label: "مبلغ", value: amount },
            { label: "تاریخ تمدید", value: renewsOnLabel },
          ]),
          p("کاری لازم نیست؛ این پیام فقط برای اینکه غافلگیر نشوید."),
          btn("مدیریت اشتراک", billingUrl, "quiet"),
        ],
      }
    : {
        subject: "Your plan renews soon",
        preheader: `Your subscription renews on ${renewsOnLabel}.`,
        blocks: [
          h("Your plan renews soon"),
          details([
            { label: "Plan", value: planLabel },
            { label: "Amount", value: amount },
            { label: "Renews", value: renewsOnLabel },
          ]),
          p("There's nothing to do — this is just so the charge isn't a surprise."),
          btn("Manage subscription", billingUrl, "quiet"),
        ],
      };
}

/* ── Subscription cancelled ─────────────────────────────────────────────── */

export function subscriptionCancelled({
  locale,
  accessUntilLabel,
  resubscribeUrl,
}: {
  locale: Locale;
  accessUntilLabel: string;
  resubscribeUrl: string;
}): EmailContent {
  return locale === "fa"
    ? {
        subject: "اشتراک شما لغو شد",
        preheader: `دسترسی شما تا ${accessUntilLabel} برقرار است.`,
        blocks: [
          h("اشتراک شما لغو شد"),
          p(`تمدید خودکار خاموش شد. تا ${accessUntilLabel} همه‌چیز مثل قبل کار می‌کند و پس از آن پرداخت تازه‌ای انجام نمی‌شود.`),
          p("پرونده، پیام‌ها و یادداشت‌های پیشرفت شما پاک نمی‌شوند و هر وقت برگردید سر جای خودشان‌اند."),
          btn("فعال‌سازی دوباره", resubscribeUrl, "quiet"),
        ],
      }
    : {
        subject: "Your subscription is cancelled",
        preheader: `You keep access until ${accessUntilLabel}.`,
        blocks: [
          h("Your subscription is cancelled"),
          p(`Automatic renewal is off. Everything keeps working until ${accessUntilLabel}, and you won't be charged again after that.`),
          p("Your history, messages and progress notes aren't deleted — they'll be there if you come back."),
          btn("Start again", resubscribeUrl, "quiet"),
        ],
      };
}

/* ── Payout sent (therapist) ────────────────────────────────────────────── */

export function payoutSent({
  locale,
  amountMinor,
  currency,
  sessionCount,
  arrivesByLabel,
  earningsUrl,
}: {
  locale: Locale;
  amountMinor: number;
  currency: string;
  sessionCount: number;
  arrivesByLabel: string;
  earningsUrl: string;
}): EmailContent {
  const amount = formatMoney(amountMinor, currency, locale);
  const count = new Intl.NumberFormat(locale === "fa" ? "fa-IR" : "en-GB").format(sessionCount);
  return locale === "fa"
    ? {
        subject: "پرداخت شما ارسال شد",
        preheader: `${amount} در راه حساب شماست.`,
        blocks: [
          h("پرداخت شما ارسال شد"),
          details([
            { label: "مبلغ خالص", value: amount },
            { label: "تعداد جلسه", value: count },
            { label: "رسیدن به حساب", value: arrivesByLabel },
          ]),
          p("ریز جلسه‌ها و کسر کارمزد سکو در صفحه‌ی درآمد شما آمده است."),
          btn("مشاهده‌ی درآمد", earningsUrl),
        ],
      }
    : {
        subject: "Your payout is on its way",
        preheader: `${amount} is heading to your account.`,
        blocks: [
          h("Your payout is on its way"),
          details([
            { label: "Net amount", value: amount },
            { label: "Sessions", value: count },
            { label: "Expected", value: arrivesByLabel },
          ]),
          p("The session-by-session breakdown and platform fee are on your earnings page."),
          btn("View earnings", earningsUrl),
        ],
      };
}
