import { headers } from "next/headers";
import { eq } from "drizzle-orm";
import { getLocale, getTranslations } from "next-intl/server";
import { auth } from "@/lib/auth";
import { redirect, Link } from "@/i18n/navigation";
import { db } from "@/db";
import { clientProfiles } from "@/db/schema";
import { BrandLogo } from "@/components/brand-logo";
import { LocaleSwitcher } from "@/components/locale-switcher";
import { getBookingById } from "@/features/booking/queries";
import { CARE_PLAN, subscriptionPriceForTier } from "@/features/payments/pricing";
import {
  mailtoHref,
  manualPaymentChannels,
  paymentReference,
  whatsappHref,
  type ManualPaymentKind,
} from "@/features/payments/manual";
import { quoteUnpaidBooking } from "@/features/payments/manual-quote";
import { CopyReference } from "@/features/payments/components/copy-reference";

/**
 * Manual payment — the off-Stripe route: the client settles by bank transfer
 * arranged over email or WhatsApp, and a human confirms the session.
 *
 * `?booking=<id>` prices that booking — the session alone, or the whole
 * package when it was bought as part of one that hasn't been paid for yet —
 * and `?plan=care` the monthly plan; neither leaves the amount to be agreed
 * in the conversation. A booking that isn't the signed-in client's own (or is
 * already settled) silently falls back to the general mode rather than 404ing
 * on someone else's id.
 */
export default async function PayPage({
  searchParams,
}: {
  searchParams: Promise<{ booking?: string; plan?: string }>;
}) {
  const { booking: bookingId, plan } = await searchParams;
  const locale = await getLocale();

  const session = await auth.api.getSession({ headers: await headers() });
  if (!session) {
    redirect({ href: "/sign-in", locale });
    return null;
  }
  if (session.user.role !== "client") {
    redirect({ href: "/dashboard", locale });
    return null;
  }

  const client = await db.query.clientProfiles.findFirst({
    where: eq(clientProfiles.userId, session.user.id),
  });
  if (!client) {
    redirect({ href: "/onboarding", locale });
    return null;
  }

  const t = await getTranslations("ManualPayment");
  const tLanding = await getTranslations("Landing");

  // Work out what is being paid for. Only outstanding, still-live bookings
  // owned by this client are quotable.
  let kind: ManualPaymentKind = "general";
  let reference = paymentReference("general", client.id);
  let itemKey: "itemSession" | "itemPackage" | "itemPlan" | "itemGeneral" = "itemGeneral";
  let amountCents: number | null = null;
  let currency = CARE_PLAN.currency;

  if (bookingId) {
    const booking = await getBookingById(bookingId);
    if (
      booking &&
      booking.clientId === client.id &&
      booking.paymentStatus === "unpaid" &&
      (booking.status === "pending" || booking.status === "confirmed")
    ) {
      // A session bought inside an unpaid package is quoted as the package.
      const quote = await quoteUnpaidBooking(booking);
      kind = quote.kind;
      reference = quote.reference;
      itemKey = quote.itemKey;
      amountCents = quote.amountCents;
      currency = quote.currency;
    }
  } else if (plan === CARE_PLAN.id || plan === "care") {
    kind = "plan";
    reference = paymentReference("plan", client.id);
    itemKey = "itemPlan";
    amountCents = subscriptionPriceForTier(client.budgetTier);
  }

  const item = t(itemKey);
  const amount =
    amountCents === null
      ? null
      : new Intl.NumberFormat(locale, {
          style: "currency",
          currency,
          maximumFractionDigits: amountCents % 100 === 0 ? 0 : 2,
        }).format(amountCents / 100);

  // The draft the client sends us: reference and amount only — never the
  // therapist, the session time, or anything else from their record.
  const subject = t("messageSubject", { reference });
  const body = amount
    ? t("messageBody", { reference, item, amount })
    : t("messageBodyNoAmount", { reference, item });

  const channels = manualPaymentChannels();
  const hasChannel = Boolean(channels.email || channels.whatsapp);

  return (
    <main className="flex min-h-dvh flex-col bg-canvas text-ink">
      <header className="border-b border-line">
        <div className="mx-auto flex h-16 w-full max-w-6xl items-center justify-between px-5 sm:px-8">
          <BrandLogo locale={locale} alt={tLanding("brand")} className="h-12 w-auto shrink-0" />
          <div className="flex items-center gap-3">
            <LocaleSwitcher />
            <Link
              href="/dashboard"
              className="rounded-full border border-line px-4 py-1.5 text-sm font-medium transition hover:bg-surface active:scale-[0.98]"
            >
              {t("backToDashboard")}
            </Link>
          </div>
        </div>
      </header>

      <section className="mx-auto w-full max-w-2xl flex-1 px-5 py-14 sm:px-8">
        <span className="eyebrow">{t("eyebrow")}</span>
        <h1 className="display mt-3 text-3xl font-semibold sm:text-4xl">{t("heading")}</h1>
        <p className="mt-3 max-w-prose text-mist">{t("lede")}</p>

        <div className="mt-10 rounded-3xl border border-line bg-surface p-6 sm:p-8">
          <h2 className="text-sm font-semibold uppercase tracking-wide text-mist">
            {t("amountLabel")}
          </h2>
          {amount ? (
            <>
              <p className="mt-2 text-4xl font-bold">{amount}</p>
              <p className="mt-1 text-sm text-mist">{item}</p>
              {kind === "plan" && client.budgetTier !== "standard" && (
                <p className="mt-1 text-sm text-mist">{t("slidingScaleApplied")}</p>
              )}
            </>
          ) : (
            <p className="mt-2 text-sm">{t("amountUnknown")}</p>
          )}

          <hr className="my-6 border-line" />

          <h2 className="text-sm font-semibold uppercase tracking-wide text-mist">
            {t("referenceLabel")}
          </h2>
          <div className="mt-3">
            <CopyReference reference={reference} copyLabel={t("copy")} copiedLabel={t("copied")} />
          </div>
          <p className="mt-3 text-sm text-mist">{t("referenceHint")}</p>

          {channels.details && (
            <>
              <hr className="my-6 border-line" />
              <h2 className="text-sm font-semibold uppercase tracking-wide text-mist">
                {t("detailsHeading")}
              </h2>
              <p className="mt-3 whitespace-pre-line text-sm">{channels.details}</p>
            </>
          )}
        </div>

        <h2 className="mt-12 text-lg font-semibold">{t("channelsHeading")}</h2>
        {hasChannel ? (
          <div className="mt-4 flex flex-wrap gap-3">
            {channels.email && (
              <a
                href={mailtoHref({ email: channels.email, subject, body })}
                className="rounded-full bg-brand px-8 py-3 font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98]"
              >
                {t("emailCta")}
              </a>
            )}
            {channels.whatsapp && (
              <a
                href={whatsappHref({ phone: channels.whatsapp, text: `${subject}\n\n${body}` })}
                target="_blank"
                rel="noopener noreferrer"
                className="rounded-full border border-line bg-surface px-8 py-3 font-semibold transition hover:border-line-strong active:scale-[0.98]"
              >
                {t("whatsappCta")}
              </a>
            )}
          </div>
        ) : (
          <p role="alert" className="mt-4 rounded-xl border border-line bg-brand-soft p-4 text-sm">
            {t("channelsUnavailable")}
          </p>
        )}
        <p className="mt-4 max-w-prose text-sm text-mist">{t("privacyNote")}</p>

        <h2 className="mt-12 text-lg font-semibold">{t("stepsHeading")}</h2>
        <ol className="mt-4 grid gap-3">
          {(["step1", "step2", "step3"] as const).map((step, i) => (
            <li key={step} className="flex gap-3 rounded-2xl bg-surface p-4 ring-1 ring-line">
              <span className="flex size-7 shrink-0 items-center justify-center rounded-full bg-brand-soft text-sm font-semibold">
                {new Intl.NumberFormat(locale).format(i + 1)}
              </span>
              <span className="text-sm">{t(step)}</span>
            </li>
          ))}
        </ol>
        <p className="mt-4 max-w-prose text-sm text-mist">{t("pendingNotice")}</p>
      </section>
    </main>
  );
}
