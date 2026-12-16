import { dateFormatter } from "@/lib/dates";
import { getLocale, getTranslations } from "next-intl/server";
import { apiFetch, withQuery } from "@/lib/api";
import { getAccountContext } from "@/lib/session";
import { redirect, Link } from "@/i18n/navigation";
import { BrandLogo } from "@/components/brand-logo";
import { LocaleSwitcher } from "@/components/locale-switcher";
import { CARE_PLAN } from "@/features/payments/pricing";
import type { ManualQuote } from "@/features/payments/types";
import { CopyReference } from "@/features/payments/components/copy-reference";

/**
 * Manual payment — the off-Stripe route: the client pays by bank transfer to
 * the details shown here, quoting the reference, and a human confirms the
 * session (audit F-23). Email is there for questions; WhatsApp is not offered.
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

  const account = await getAccountContext();
  if (!account) {
    redirect({ href: "/sign-in", locale });
    return null;
  }
  if (account.user.role !== "client") {
    redirect({ href: "/dashboard", locale });
    return null;
  }
  if (account.role !== "client") {
    redirect({ href: "/onboarding", locale });
    return null;
  }
  const client = account.profile;

  const t = await getTranslations("ManualPayment");
  const tLanding = await getTranslations("Landing");

  // What is being paid for is the API's call: only an outstanding, still-live
  // booking of this client is quoted as a session or package, anything else
  // falls back to the general quote. A session bought inside an unpaid package
  // is quoted as the package.
  const quotePath = bookingId
    ? `/api/v1/bookings/${encodeURIComponent(bookingId)}/manual-payment`
    : withQuery("/api/v1/billing/manual-payment", {
        plan: plan === CARE_PLAN.id || plan === "care" ? "care" : undefined,
      });
  const quoteRes = await apiFetch<ManualQuote>(quotePath, { locale });
  if (!quoteRes.ok) {
    redirect({ href: "/dashboard", locale });
    return null;
  }
  const { kind, reference, itemKey, amountCents, currency } = quoteRes;

  const item = t(itemKey);
  const amount =
    amountCents === null
      ? null
      : new Intl.NumberFormat(locale, {
          style: "currency",
          currency,
          maximumFractionDigits: amountCents % 100 === 0 ? 0 : 2,
        }).format(amountCents / 100);

  // The email draft comes from the API with the reference and amount only,
  // never the therapist or the session time.
  const channels = quoteRes;
  const payBy = quoteRes.payBy
    ? dateFormatter(locale, {
        timeZone: client.timezone,
        weekday: "long",
        month: "long",
        day: "numeric",
        hour: "numeric",
        minute: "2-digit",
      }).format(new Date(quoteRes.payBy))
    : null;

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
              {payBy && <p className="mt-2 text-sm font-medium text-warning-ink">{t("payBy", { date: payBy })}</p>}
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

          {channels.details ? (
            <>
              <hr className="my-6 border-line" />
              <h2 className="text-sm font-semibold uppercase tracking-wide text-mist">
                {t("detailsHeading")}
              </h2>
              <p dir="auto" className="mt-3 whitespace-pre-line text-sm select-all">
                {channels.details}
              </p>
            </>
          ) : (
            <>
              <hr className="my-6 border-line" />
              <p className="text-sm">{t("detailsMissing")}</p>
            </>
          )}
        </div>

        <h2 className="mt-12 text-lg font-semibold">{t("channelsHeading")}</h2>
        <div className="mt-4 flex flex-wrap gap-3">
          <a
            href={channels.mailto}
            className="rounded-full border border-line bg-surface px-8 py-3 font-semibold transition hover:border-line-strong active:scale-[0.98]"
          >
            {t("emailCta")}
          </a>
        </div>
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
