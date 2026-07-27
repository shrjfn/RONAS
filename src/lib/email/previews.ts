import { appUrl, formatDay, formatWhen } from "./format";
import type { TemplateName, TemplateProps } from "./index";
import type { Locale } from "./types";

/**
 * Sample props for every template, used by the dev preview route.
 *
 * All fixture data is invented and the timestamps are fixed, so a preview
 * renders identically on every load and two locales can be compared
 * side by side.
 */

const AT = new Date("2026-08-04T18:30:00Z");
const LATER = new Date("2026-08-11T15:00:00Z");
const ZONE = "Asia/Dubai";

type PreviewMap = { [N in TemplateName]: TemplateProps<N> };

export function previewProps(locale: Locale): PreviewMap {
  const when = formatWhen(AT, ZONE, locale);
  const later = formatWhen(LATER, ZONE, locale);
  const day = formatDay(LATER, ZONE, locale);
  const fa = locale === "fa";

  return {
    "verify-email": { locale, url: appUrl(locale, "/verify?token=preview"), expiresMinutes: 60 },
    "password-reset": { locale, url: appUrl(locale, "/reset?token=preview"), expiresMinutes: 30 },
    "password-changed": { locale, whenLabel: when, supportUrl: appUrl(locale, "/support") },
    "new-device-sign-in": {
      locale,
      whenLabel: when,
      device: fa ? "کروم روی مک‌او‌اس" : "Chrome on macOS",
      secureUrl: appUrl(locale, "/security"),
    },
    "two-factor-enabled": { locale, recoveryCode: "K7M4-92QD", securityUrl: appUrl(locale, "/security") },

    welcome: { locale, firstName: fa ? "نازنین" : "Nazanin", startUrl: appUrl(locale, "/onboarding") },
    "matches-ready": { locale, count: 3, matchesUrl: appUrl(locale, "/matches") },
    "intake-abandoned": { locale, resumeUrl: appUrl(locale, "/onboarding") },

    "booking-confirmed": {
      locale,
      whenLabel: when,
      durationLabel: fa ? "۵۰ دقیقه" : "50 minutes",
      sessionUrl: appUrl(locale, "/sessions/preview"),
      calendarUrl: appUrl(locale, "/sessions/preview/calendar.ics"),
    },
    "booking-cancelled": {
      locale,
      whenLabel: when,
      by: "them",
      refundNote: fa
        ? "مبلغ این جلسه به‌طور کامل به کارت شما بازمی‌گردد؛ بسته به بانک ۵ تا ۱۰ روز کاری زمان می‌برد."
        : "You'll be refunded in full — expect it back on your card within 5–10 working days.",
      rebookUrl: appUrl(locale, "/book"),
    },
    "booking-rescheduled": {
      locale,
      previousWhenLabel: when,
      whenLabel: later,
      sessionUrl: appUrl(locale, "/sessions/preview"),
      calendarUrl: appUrl(locale, "/sessions/preview/calendar.ics"),
    },
    "session-reminder": { locale, whenLabel: when, horizon: "1h", sessionUrl: appUrl(locale, "/sessions/preview") },
    "session-no-show": {
      locale,
      whenLabel: when,
      chargeNote: fa
        ? "بر پایه‌ی قانون لغو دیرهنگام، نیمی از هزینه‌ی این جلسه محاسبه شد."
        : "Under the late-cancellation policy, half the session fee was charged.",
      rebookUrl: appUrl(locale, "/book"),
    },

    "payment-receipt": {
      locale,
      amountMinor: 6500,
      currency: "EUR",
      paidOnLabel: day,
      descriptionLabel: fa ? "یک جلسه‌ی درمان" : "Therapy session",
      invoiceUrl: appUrl(locale, "/plans/invoices/preview"),
    },
    "payment-failed": {
      locale,
      amountMinor: 6500,
      currency: "EUR",
      retryOnLabel: day,
      billingUrl: appUrl(locale, "/plans"),
    },
    "subscription-renewing": {
      locale,
      amountMinor: 19900,
      currency: "EUR",
      renewsOnLabel: day,
      planLabel: fa ? "چهار جلسه در ماه" : "Four sessions a month",
      billingUrl: appUrl(locale, "/plans"),
    },
    "subscription-cancelled": { locale, accessUntilLabel: day, resubscribeUrl: appUrl(locale, "/plans") },
    "payout-sent": {
      locale,
      amountMinor: 48200,
      currency: "EUR",
      sessionCount: 11,
      arrivesByLabel: day,
      earningsUrl: appUrl(locale, "/dashboard/earnings"),
    },

    "new-message": { locale, from: "care-team", messagesUrl: appUrl(locale, "/messages") },

    "booking-new-therapist": {
      locale,
      whenLabel: when,
      durationLabel: fa ? "۵۰ دقیقه" : "50 minutes",
      isFirstSession: true,
      dashboardUrl: appUrl(locale, "/dashboard"),
    },
    "application-approved": { locale, onboardingUrl: appUrl(locale, "/dashboard") },
    "application-rejected": {
      locale,
      reasonLabel: fa ? "پروانه‌ی کار قابل راستی‌آزمایی نبود" : "Licence could not be verified",
      reapplyAfterLabel: day,
      contactUrl: appUrl(locale, "/support"),
    },
    "licence-expiring": {
      locale,
      expiresOnLabel: day,
      daysLeft: 14,
      credentialsUrl: appUrl(locale, "/dashboard/credentials"),
    },

    "group-enrolled": {
      locale,
      startsWhenLabel: when,
      cadenceLabel: fa ? "هفتگی، ۶ نشست" : "Weekly, 6 sessions",
      groupUrl: appUrl(locale, "/groups/preview"),
    },
    "group-session-starting": { locale, whenLabel: when, joinUrl: appUrl(locale, "/groups/preview") },
    "group-waitlist-open": {
      locale,
      claimByLabel: day,
      startsWhenLabel: later,
      claimUrl: appUrl(locale, "/groups/preview"),
    },
  };
}
