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
import { mailtoHref, manualPaymentChannels, whatsappHref } from "@/features/payments/manual";
import { quoteUnpaidBooking } from "@/features/payments/manual-quote";
import { CopyReference } from "@/features/payments/components/copy-reference";

/**
 * Landing step right after a booking is made. The slot is held either way;
 * what varies is the payment story. Without a Stripe checkout the booking is
 * still unpaid, and settling it is a human conversation — so this page says
 * exactly that: payment happens over email or WhatsApp, with the prefilled
 * drafts and the reference to quote. Credit-covered and gift-paid bookings
 * see a plain confirmation instead.
 */
export default async function BookingConfirmedPage({
  searchParams,
}: {
  searchParams: Promise<{ booking?: string }>;
}) {
  const { booking: bookingId } = await searchParams;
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

  // Only the client's own live booking is confirmable here; anything else
  // (foreign id, cancelled, missing) just lands on the dashboard.
  const booking = bookingId ? await getBookingById(bookingId) : undefined;
  if (
    !booking ||
    booking.clientId !== client.id ||
    (booking.status !== "pending" && booking.status !== "confirmed")
  ) {
    redirect({ href: "/dashboard", locale });
    return null;
  }

  const t = await getTranslations("BookingConfirmed");
  const tBooking = await getTranslations("Booking");
  const tManual = await getTranslations("ManualPayment");
  const tLanding = await getTranslations("Landing");

  const when = new Intl.DateTimeFormat(locale, {
    timeZone: client.timezone,
    weekday: "long",
    month: "long",
    day: "numeric",
    hour: "numeric",
    minute: "2-digit",
  }).format(booking.startsAt);

  const unpaid = booking.paymentStatus === "unpaid";
  // A session bought inside an unpaid package is quoted as the package, so the
  // client is asked for what they actually owe.
  const quote = await quoteUnpaidBooking(booking);
  const { reference } = quote;
  const item = tManual(quote.itemKey);
  const amount = new Intl.NumberFormat(locale, {
    style: "currency",
    currency: quote.currency,
    maximumFractionDigits: quote.amountCents % 100 === 0 ? 0 : 2,
  }).format(quote.amountCents / 100);

  // Same draft the manual-payment page composes: reference, item and amount
  // only — never the therapist or the session time.
  const subject = tManual("messageSubject", { reference });
  const body = tManual("messageBody", { reference, item, amount });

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
              {tBooking("dashboard")}
            </Link>
          </div>
        </div>
      </header>

      <section className="mx-auto w-full max-w-2xl flex-1 px-5 py-14 sm:px-8">
        <span className="eyebrow">{t("eyebrow")}</span>
        <h1 className="display mt-3 text-3xl font-semibold sm:text-4xl">{t("heading")}</h1>
        <p className="mt-3 max-w-prose text-mist">{t("lede")}</p>

        <div className="mt-8 rounded-3xl border border-line bg-surface p-6 sm:p-8">
          <h2 className="text-sm font-semibold uppercase tracking-wide text-mist">
            {t("whenLabel")}
          </h2>
          <p className="mt-2 text-xl font-semibold">{when}</p>
          <p className="mt-1 text-sm text-mist">{tBooking(`format.${booking.format}`)}</p>
        </div>

        {unpaid ? (
          <div className="mt-8 rounded-3xl border border-line bg-surface p-6 sm:p-8">
            <h2 className="text-lg font-semibold">{t("payHeading")}</h2>
            <p className="mt-2 max-w-prose text-sm text-mist">{t("payLede")}</p>

            <hr className="my-6 border-line" />

            <h3 className="text-sm font-semibold uppercase tracking-wide text-mist">
              {tManual("amountLabel")}
            </h3>
            <p className="mt-2 text-3xl font-bold">{amount}</p>
            <p className="mt-1 text-sm text-mist">{item}</p>

            <h3 className="mt-6 text-sm font-semibold uppercase tracking-wide text-mist">
              {tManual("referenceLabel")}
            </h3>
            <div className="mt-3">
              <CopyReference
                reference={reference}
                copyLabel={tManual("copy")}
                copiedLabel={tManual("copied")}
              />
            </div>
            <p className="mt-3 text-sm text-mist">{tManual("referenceHint")}</p>

            {hasChannel ? (
              <div className="mt-6 flex flex-wrap gap-3">
                {channels.email && (
                  <a
                    href={mailtoHref({ email: channels.email, subject, body })}
                    className="rounded-full bg-brand px-8 py-3 font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98]"
                  >
                    {tManual("emailCta")}
                  </a>
                )}
                {channels.whatsapp && (
                  <a
                    href={whatsappHref({ phone: channels.whatsapp, text: `${subject}\n\n${body}` })}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="rounded-full border border-line bg-canvas px-8 py-3 font-semibold transition hover:border-line-strong active:scale-[0.98]"
                  >
                    {tManual("whatsappCta")}
                  </a>
                )}
              </div>
            ) : (
              <p role="alert" className="mt-6 rounded-xl border border-line bg-brand-soft p-4 text-sm">
                {tManual("channelsUnavailable")}
              </p>
            )}

            <p className="mt-4 max-w-prose text-sm text-mist">{tManual("pendingNotice")}</p>
            <p className="mt-2 max-w-prose text-sm text-mist">{tManual("privacyNote")}</p>

            <Link
              href={{ pathname: "/pay", query: { booking: booking.id } }}
              className="mt-6 inline-block text-sm font-medium text-brand hover:underline"
            >
              {t("viewDetails")}
            </Link>
          </div>
        ) : (
          <p className="mt-8 max-w-prose text-mist">
            {booking.isIntroSession
              ? t("introNote", {
                  minutes: new Intl.NumberFormat(locale).format(booking.durationMin),
                })
              : booking.paymentStatus === "covered"
                ? t("coveredNote")
                : t("paidNote")}
          </p>
        )}

        <Link
          href="/dashboard"
          className="mt-10 inline-block rounded-full border border-line px-8 py-3 font-semibold transition hover:bg-surface active:scale-[0.98]"
        >
          {t("dashboard")}
        </Link>
      </section>
    </main>
  );
}
