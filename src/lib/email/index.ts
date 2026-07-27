import { render } from "./render";
import * as account from "./templates/account";
import * as booking from "./templates/booking";
import * as groups from "./templates/groups";
import * as messaging from "./templates/messaging";
import * as onboarding from "./templates/onboarding";
import * as payments from "./templates/payments";
import * as therapist from "./templates/therapist";
import type { EmailContent, Locale, RenderedEmail } from "./types";

export type { Locale, RenderedEmail } from "./types";
export { formatDay, formatMoney, formatNumber, formatWhen, appUrl, absoluteUrl } from "./format";

/**
 * Every transactional email the platform can send, in one registry.
 *
 * Adding a scenario means adding a template and a line here — nothing else
 * builds message bodies, so the privacy rules the templates follow (no health
 * context, no names, no message previews) hold everywhere by construction.
 */
export const templates = {
  // Account and security
  "verify-email": account.verifyEmail,
  "password-reset": account.passwordReset,
  "password-changed": account.passwordChanged,
  "new-device-sign-in": account.newDeviceSignIn,
  "two-factor-enabled": account.twoFactorEnabled,

  // Onboarding
  welcome: onboarding.welcome,
  "matches-ready": onboarding.matchesReady,
  "intake-abandoned": onboarding.intakeAbandoned,

  // Sessions, client-facing
  "booking-confirmed": booking.bookingConfirmed,
  "booking-cancelled": booking.bookingCancelled,
  "booking-rescheduled": booking.bookingRescheduled,
  "session-reminder": booking.sessionReminder,
  "session-no-show": booking.sessionNoShow,

  // Billing
  "payment-receipt": payments.paymentReceipt,
  "payment-failed": payments.paymentFailed,
  "subscription-renewing": payments.subscriptionRenewing,
  "subscription-cancelled": payments.subscriptionCancelled,
  "payout-sent": payments.payoutSent,

  // Messaging
  "new-message": messaging.newMessage,

  // Therapist operations
  "booking-new-therapist": therapist.bookingNewForTherapist,
  "application-approved": therapist.applicationApproved,
  "application-rejected": therapist.applicationRejected,
  "licence-expiring": therapist.licenceExpiring,

  // Groups
  "group-enrolled": groups.groupEnrolled,
  "group-session-starting": groups.groupSessionStarting,
  "group-waitlist-open": groups.groupWaitlistOpen,
} as const;

export type TemplateName = keyof typeof templates;
export type TemplateProps<N extends TemplateName> = Parameters<(typeof templates)[N]>[0];

export const templateNames = Object.keys(templates) as TemplateName[];

/** Builds the subject, HTML and plain-text parts of one message. */
export function renderEmail<N extends TemplateName>(name: N, props: TemplateProps<N>): RenderedEmail {
  const build = templates[name] as (input: TemplateProps<N>) => EmailContent;
  const { locale } = props as { locale: Locale };
  return render(build(props), locale);
}
