import Image from "next/image";
import { getTranslations, setRequestLocale } from "next-intl/server";
import { Link } from "@/i18n/navigation";
import { SiteHeader } from "@/components/site-header";
import { SiteFooter } from "@/components/site-footer";
import { FaqAccordion } from "@/components/faq-accordion";
import { RevealSection } from "@/components/motion/reveal-section";
import { PostCard } from "@/features/blog/components/post-card";
import { listPosts } from "@/features/blog/queries";
import type { Locale } from "@/i18n/routing";
import { apiFetch } from "@/lib/api";
import { getSessionUser } from "@/lib/session";
import type { PublicPricing } from "@/features/admin/types";
import {
  LIST_SESSION_PRICE_CENTS,
  SESSION_PACKAGE,
} from "@/features/payments/pricing";
import {
  IconCheck,
  IconChevronDown,
  IconGlobe,
  IconHeartMessage,
  IconPeople,
  IconShield,
} from "@/components/icons";

const FEATURES = [
  { key: "therapists", Icon: IconPeople, badge: true },
  { key: "timezone", Icon: IconGlobe, badge: false },
  { key: "culture", Icon: IconHeartMessage, badge: false },
  { key: "privacy", Icon: IconShield, badge: false },
] as const;

const STEPS = ["one", "two", "three"] as const;

const CREDENTIALS = ["one", "two", "three", "four", "five", "six"] as const;

const PEOPLE = [
  { key: "one", src: "/therapists/leila.webp" },
  { key: "two", src: "/therapists/kaveh.webp" },
] as const;

const FAQ_KEYS = ["one", "two", "three", "four"] as const;

export default async function LandingPage({
  params,
}: Readonly<{ params: Promise<{ locale: Locale }> }>) {
  const { locale } = await params;
  setRequestLocale(locale);
  const t = await getTranslations("Landing");
  const tBlog = await getTranslations("Blog");

  const latestPosts = listPosts(locale).slice(0, 3);

  const num = new Intl.NumberFormat(locale);
  const money = new Intl.NumberFormat(locale, {
    style: "currency",
    currency: "USD",
    maximumFractionDigits: 0,
  });

  const faqItems = FAQ_KEYS.map((key) => ({
    key,
    question: t(`faq.items.${key}.q`),
    answer: t(`faq.items.${key}.a`),
  }));

  // Load centralized pricing and current session in parallel
  const [pricingRes, sessionUser] = await Promise.all([
    apiFetch<PublicPricing>("/api/v1/pricing"),
    getSessionUser(),
  ]);
  const sessionRateCents = pricingRes.ok ? pricingRes.sessionPriceCents : LIST_SESSION_PRICE_CENTS;
  const activePkg = pricingRes.ok && pricingRes.packages.length > 0 ? pricingRes.packages[0] : null;
  const pkgSessions = activePkg ? activePkg.sessionsCount : SESSION_PACKAGE.sessions;
  const pkgDiscountBps = activePkg ? activePkg.discountBps : SESSION_PACKAGE.discountBps;
  const reducedDiscountBps = pricingRes.ok && pricingRes.tierDiscounts["reduced"] ? pricingRes.tierDiscounts["reduced"] : 2000;

  // Every advertised figure is derived from the billing engine rather than
  // typed in, so the pricing section cannot drift away from what a client is
  // actually charged. `money` prints major units, hence the /100.
  const dollars = (cents: number) => money.format(cents / 100);
  const packageUnitCents = sessionRateCents - Math.ceil((sessionRateCents * pkgDiscountBps) / 10000);
  const packageTotalCents = packageUnitCents * pkgSessions;
  // "For students" is the `reduced` budget tier, not a separate price list.
  const studentCents = sessionRateCents - Math.ceil((sessionRateCents * reducedDiscountBps) / 10000);

  // `unit` labels the headline figure, and has to be carried per tier rather
  // than inferred: the package headline is a total for all
  // sessions, not a per-session rate like the others.
  const rates = [
    {
      key: "intro",
      detail: t("pricing.tiers.intro.detail"),
      price: t("pricing.free"),
      unit: null,
      note: null,
    },
    {
      key: "single",
      detail: t("pricing.tiers.single.detail"),
      price: dollars(sessionRateCents),
      unit: t("pricing.perSession"),
      note: null,
    },
    {
      key: "package",
      detail: t("pricing.packageDetail", { count: num.format(pkgSessions) }),
      price: dollars(packageTotalCents),
      unit: t("pricing.total"),
      note: `${t("pricing.packagePerSession")} ${dollars(packageUnitCents)}`,
    },
    {
      key: "student",
      detail: t("pricing.tiers.student.detail"),
      price: dollars(studentCents),
      unit: t("pricing.perSession"),
      note: null,
    },
  ] as const;

  return (
    <>
      <SiteHeader locale={locale} user={sessionUser} />

      <main className="landing-page">
        {/*
          Hero: the photograph fills the viewport under a moss-to-sage veil. The
          section is a column — a spacer for the fixed masthead, the copy taking
          the space that is left and centring in it, then the scroll cue on its
          own row. Everything in the middle stacks on one even rhythm.
        */}
        <section className="hero-ref relative flex min-h-[max(100dvh,40rem)] flex-col overflow-hidden">
          <Image
            src="/hero.webp"
            alt={t("heroImageAlt")}
            fill
            priority
            sizes="100vw"
            className="scale-105 object-cover"
          />
          <div className="hero-veil" aria-hidden />

          {/* Clears the fixed masthead so the copy centres in the space below it */}
          <div className="h-20 shrink-0 lg:h-24" aria-hidden />

          <div className="relative z-10 mx-auto flex w-full max-w-4xl flex-1 flex-col items-center justify-center gap-7 px-5 py-16 text-center sm:px-6">
            <h1 className="display hero-title rise rise-1 text-balance text-white">
              {t("tagline")} <span className="accent">{t("taglineAccent")}</span>
            </h1>
            <p className="rise rise-2 max-w-[46ch] text-base leading-relaxed text-white/85 sm:text-lg">
              {t("subtitle")}
            </p>
            <div className="rise rise-3 mt-2 flex flex-col items-center gap-3 sm:flex-row">
              <Link href="/onboarding" className="btn btn-primary px-10 py-4 text-base">
                {t("ctaPrimary")}
              </Link>
              <a href="#how" className="btn btn-outline-band px-10 py-4 text-base">
                {t("ctaExplore")}
              </a>
            </div>
            <p className="rise rise-4 text-sm text-white/70">
              {t("ctaTherapistPrompt")}{" "}
              <Link
                href="/onboarding/therapist"
                className="font-medium text-white underline decoration-white/40 underline-offset-4 transition-colors hover:decoration-white"
              >
                {t("ctaTherapistLink")}
              </Link>
            </p>
          </div>

          <a
            href="#why"
            className="relative z-10 mx-auto flex w-fit shrink-0 flex-col items-center gap-2 pb-10 text-white/60 transition-colors hover:text-white"
          >
            <span className="text-[11px] font-medium uppercase tracking-[0.2em]">
              {t("scrollCue")}
            </span>
            <IconChevronDown size={20} className="scroll-cue" />
          </a>
        </section>

        {/* Why RONAS: four white cards on the cream ground, each led by a small
            sage icon tile. One gold badge, and only one, sits on the first. */}
        <section id="why" className="bg-canvas py-24 sm:py-28">
          <div className="mx-auto w-full max-w-6xl px-5 sm:px-6">
            <RevealSection className="mx-auto mb-14 max-w-2xl text-center">
              <span className="eyebrow">{t("featuresEyebrow")}</span>
              <h2 className="display section-title mt-3 text-balance">
                {t("featuresHeading")}
              </h2>
              <p className="mt-4 leading-relaxed text-mist">{t("featuresLede")}</p>
            </RevealSection>

            <div className="grid gap-6 sm:grid-cols-2 lg:grid-cols-4">
              {FEATURES.map(({ key, Icon, badge }, i) => (
                <RevealSection key={key} className="h-full" delay={i * 0.07}>
                  <article className="card card-hover group flex h-full flex-col p-7">
                    <div className="mb-5 flex items-start justify-between gap-3">
                      <span className="icon-tile h-12 w-12">
                        <Icon />
                      </span>
                      {badge ? (
                        <span className="badge-gold">{t("features.therapists.badge")}</span>
                      ) : null}
                    </div>
                    <h3 className="display mb-2 text-2xl">{t(`features.${key}.title`)}</h3>
                    <p className="flex-1 text-sm leading-relaxed text-mist">
                      {t(`features.${key}.body`)}
                    </p>
                    {key === "timezone" ? (
                      <p className="mt-4 text-sm font-medium text-brand-deep">
                        {t("features.timezone.cities")}
                      </p>
                    ) : null}
                  </article>
                </RevealSection>
              ))}
            </div>
          </div>
        </section>

        {/* How it works: a sticky lamplit photograph on one side, the three
            steps and the credential checklist on the other. */}
        <section id="how" className="bg-surface py-24 sm:py-28">
          <div className="mx-auto w-full max-w-6xl px-5 sm:px-6">
            <div className="grid grid-cols-1 items-start gap-14 lg:grid-cols-2 lg:gap-16">
              <RevealSection className="relative lg:sticky lg:top-28">
                <div className="relative mx-auto max-w-sm lg:mx-0">
                  <div className="relative aspect-[3/4] overflow-hidden rounded-card shadow-2xl">
                    <Image
                      src="/feature-lounge.webp"
                      alt={t("stepsImageAlt")}
                      fill
                      sizes="(min-width: 1024px) 24rem, (min-width: 640px) 24rem, 100vw"
                      className="object-cover"
                    />
                    <div
                      aria-hidden
                      className="absolute inset-0 bg-gradient-to-t from-band/25 to-transparent"
                    />
                  </div>
                  {/* The one element that breaks its frame on the whole page */}
                  <div className="absolute -bottom-5 -end-4 rounded-card border border-line bg-surface px-5 py-4 shadow-xl">
                    <p className="display text-sm">{t("stepsCard.title")}</p>
                  </div>
                </div>
              </RevealSection>

              <RevealSection delay={0.15} className="mt-8 lg:mt-0">
                <span className="eyebrow">{t("stepsEyebrow")}</span>
                <h2 className="display section-title mt-3 text-balance">
                  {t("stepsHeadingStart")}{" "}
                  <span className="accent">{t("stepsHeadingAccent")}</span>
                </h2>
                <p className="mt-5 leading-relaxed text-mist">{t("stepsLede")}</p>

                <ol className="mt-10 space-y-8">
                  {STEPS.map((key, i) => (
                    <li key={key} className="flex gap-5">
                      <span
                        aria-hidden
                        className="display flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-brand-tint text-base text-brand-deep"
                      >
                        {num.format(i + 1)}
                      </span>
                      <div className="pt-1">
                        <h3 className="display text-xl">{t(`steps.${key}.title`)}</h3>
                        <p className="mt-1.5 text-sm leading-relaxed text-mist">
                          {t(`steps.${key}.body`)}
                        </p>
                      </div>
                    </li>
                  ))}
                </ol>

                <div className="mt-10 border-t border-line pt-8">
                  <h3 className="text-sm font-semibold text-ink">{t("credentialsHeading")}</h3>
                  <ul className="mt-4 grid grid-cols-1 gap-2.5 sm:grid-cols-2">
                    {CREDENTIALS.map((key) => (
                      <li key={key} className="flex items-center gap-2.5">
                        <span className="flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-brand-tint text-brand-deep">
                          <IconCheck />
                        </span>
                        <span className="text-sm text-mist">{t(`credentials.${key}`)}</span>
                      </li>
                    ))}
                  </ul>
                </div>
              </RevealSection>
            </div>
          </div>
        </section>

        {/* Therapists: arch-framed portrait beside the words, two to a row,
            held together by spacing alone — no rule, no card edge */}
        <section id="therapists" className="bg-canvas py-24 sm:py-28">
          <div className="mx-auto w-full max-w-6xl px-5 sm:px-6">
            <RevealSection className="mx-auto mb-14 max-w-2xl text-center">
              <span className="eyebrow">{t("therapists.eyebrow")}</span>
              <h2 className="display section-title mt-3 text-balance">
                {t("therapists.heading")}
              </h2>
              <p className="mt-4 leading-relaxed text-mist">{t("therapists.body")}</p>
            </RevealSection>

            <div className="grid gap-x-14 gap-y-12 sm:grid-cols-2">
              {PEOPLE.map(({ key, src }, i) => (
                <RevealSection key={key} className="h-full" delay={i * 0.07}>
                  <article className="group flex h-full flex-col gap-6 sm:flex-row sm:items-start sm:gap-7">
                    <div className="portrait-arch relative aspect-[4/5] w-40 shrink-0 overflow-hidden bg-brand-wash sm:w-44">
                      <Image
                        src={src}
                        alt={t(`therapists.people.${key}.imageAlt`)}
                        fill
                        sizes="11rem"
                        className="object-cover object-top transition-transform duration-700 ease-out motion-safe:group-hover:scale-105"
                      />
                    </div>

                    <div className="flex flex-1 flex-col">
                      <h3 className="display text-2xl leading-tight">
                        {t(`therapists.people.${key}.name`)}
                      </h3>
                      <p className="mt-2 font-medium">{t(`therapists.people.${key}.focus`)}</p>
                      <p className="mt-1 text-sm text-mist">
                        {t(`therapists.people.${key}.title`)}
                      </p>
                      <blockquote className="pull-quote mt-5 leading-relaxed text-ink/80">
                        {t(`therapists.people.${key}.quote`)}
                      </blockquote>
                      <div className="mt-6 flex flex-wrap items-center gap-x-3 gap-y-1 text-sm">
                        <span className="text-brand-deep">
                          {t(`therapists.people.${key}.location`)}
                        </span>
                        <span aria-hidden className="h-1 w-1 rounded-full bg-line-strong" />
                        <span className="text-mist">
                          {t(`therapists.people.${key}.languages`)}
                        </span>
                      </div>
                    </div>
                  </article>
                </RevealSection>
              ))}
            </div>

            <RevealSection delay={0.2} className="mt-12 text-center">
              <Link href="/onboarding" className="btn btn-primary px-10 py-4 text-base">
                {t("therapists.cta")}
              </Link>
            </RevealSection>
          </div>
        </section>

        {/* The journal: the three most recent articles, so the landing page has
            somewhere to send a visitor who is not ready to book yet. */}
        <section className="bg-surface py-24 sm:py-28">
          <div className="mx-auto w-full max-w-6xl px-5 sm:px-6">
            <RevealSection className="mb-12 flex flex-col items-start justify-between gap-6 sm:flex-row sm:items-end">
              <div className="max-w-xl">
                <span className="eyebrow">{tBlog("eyebrow")}</span>
                <h2 className="display section-title mt-3 text-balance">
                  {tBlog("landingHeading")}
                </h2>
                <p className="mt-4 leading-relaxed text-mist">{tBlog("landingLede")}</p>
              </div>
              <Link href="/blog" className="btn btn-outline shrink-0 px-6 py-3 text-sm">
                {tBlog("viewAll")}
              </Link>
            </RevealSection>

            <div className="grid gap-6 sm:grid-cols-2 lg:grid-cols-3">
              {latestPosts.map((post, i) => (
                <RevealSection key={post.slug} className="h-full" delay={i * 0.07}>
                  <PostCard post={post} locale={locale} />
                </RevealSection>
              ))}
            </div>
          </div>
        </section>

        {/* Pricing: premium card grid, each tier distinct with visual hierarchy.
            The single session ($55) stands out as the most accessible entry point. */}
        <section id="pricing" className="bg-canvas py-24 sm:py-28">
          <div className="mx-auto w-full max-w-6xl px-5 sm:px-6">
            <RevealSection className="mx-auto mb-16 max-w-2xl text-center">
              <h2 className="display section-title text-balance">
                {t("pricing.headingStart")}{" "}
                <span className="accent">{t("pricing.headingAccent")}</span>{" "}
                {t("pricing.headingEnd")}
              </h2>
              <p className="mt-4 text-sm leading-relaxed text-mist">
                {t("pricing.sessionLength")}
              </p>
            </RevealSection>

            {/* Pricing cards: 4 tiers in a single horizontal line */}
            <RevealSection delay={0.1} className="mb-16">
              <div className="flex justify-center gap-4 overflow-x-auto pb-2">
                {rates.map((rate, i) => {
                  const isSingleSession = rate.key === "single";

                  return (
                    <RevealSection
                      key={rate.key}
                      delay={0.08 + i * 0.06}
                      className="flex flex-col"
                    >
                      <div
                        className={`group flex w-56 flex-1 flex-col rounded-card border transition-all duration-300 ${isSingleSession
                            ? "border-brand bg-gradient-to-br from-surface via-surface to-brand-wash shadow-lg ring-1 ring-brand/10"
                            : "border-line bg-surface hover:border-line-strong hover:shadow-md"
                          }`}
                      >
                        {/* Price tier header */}
                        <div className="flex flex-col border-b border-line/50 px-5 py-4">
                          <div className="flex items-start justify-between gap-2">
                            <div className="flex-1">
                              <p className="font-semibold leading-snug text-ink">
                                {t(`pricing.tiers.${rate.key}.title`)}
                              </p>
                            </div>
                            {isSingleSession ? (
                              <span className="ms-2 shrink-0 whitespace-nowrap rounded-full bg-gold/15 px-2.5 py-1 text-xs font-semibold text-gold-ink">
                                {t("pricing.popular")}
                              </span>
                            ) : null}
                          </div>
                          <p className="mt-2 text-xs leading-relaxed text-mist">
                            {rate.detail}
                          </p>
                        </div>

                        {/* Price display */}
                        <div className="flex items-baseline gap-2 px-5 py-5">
                          <span
                            className={`${isSingleSession ? "text-brand" : "text-ink"
                              } display text-3xl leading-none`}
                          >
                            {rate.price}
                          </span>
                          {rate.unit ? (
                            <span className="text-xs text-mist">{rate.unit}</span>
                          ) : null}
                        </div>

                        {/* Package note (if applicable) */}
                        {rate.note ? (
                          <div className="mb-3 px-5">
                            <p className="text-xs leading-relaxed text-mist">
                              {rate.note}{" "}
                              {/*
                                The single-session rate, struck through: what the
                                package saves against paying per session. Announced
                                for screen readers, which do not convey <s>.
                              */}
                              <s className="text-mist/50">
                                <span className="sr-only">
                                  {t("pricing.insteadOf", {
                                    price: dollars(sessionRateCents),
                                  })}
                                </span>
                                <span aria-hidden>{dollars(sessionRateCents)}</span>
                              </s>
                            </p>
                          </div>
                        ) : null}

                        {/* CTA Button */}
                        <div className="flex-1" aria-hidden />
                        <div className="px-5 py-3">
                          <Link
                            href="/onboarding"
                            className={`block w-full rounded-btn py-2.5 text-center text-xs font-semibold transition-all ${isSingleSession
                                ? "bg-brand text-on-brand shadow-md hover:bg-brand-deep hover:shadow-lg"
                                : "border border-line bg-surface text-ink hover:border-brand hover:text-brand"
                              }`}
                          >
                            {t("pricing.choose")}
                          </Link>
                        </div>
                      </div>
                    </RevealSection>
                  );
                })}
              </div>
            </RevealSection>

            {/* Sliding scale and guarantee section: flowing prose, no box */}
            <RevealSection delay={0.4} className="mx-auto mb-16 max-w-2xl text-center">
              <p className="text-sm leading-relaxed text-mist">
                {t("pricing.slidingScaleOne")}
              </p>
              <p className="mt-6 text-xs leading-relaxed text-mist/75">
                {t("pricing.guarantee")}
              </p>
            </RevealSection>

            <RevealSection className="mb-10 text-center">
              <h2 className="display text-3xl">{t("faq.heading")}</h2>
            </RevealSection>
            <FaqAccordion items={faqItems} />
          </div>
        </section>

        {/*
          The close: the page's second photograph, inset as a rounded band on
          the white ground, carrying one line and one action. Corners are wider
          than a card's here — the band reads as a plate, not as UI.
        */}
        <section className="bg-surface py-16 sm:py-20">
          <div className="mx-auto w-full max-w-6xl px-5 sm:px-6">
            <RevealSection>
              <div className="relative isolate overflow-hidden rounded-[1.5rem]">
                <Image
                  src="/cta-damavand.webp"
                  alt={t("closingBand.imageAlt")}
                  fill
                  sizes="(min-width: 1152px) 1088px, 100vw"
                  className="object-cover"
                />
                <div className="cta-veil" aria-hidden />

                <div className="relative flex min-h-[20rem] flex-col items-center justify-center px-6 py-20 text-center sm:min-h-[24rem] sm:px-10">
                  <h2 className="display section-title max-w-3xl text-balance text-white/80">
                    {t("closingBand.heading")}
                  </h2>
                  <Link
                    href="/onboarding"
                    className="btn btn-primary mt-10 px-10 py-4 text-base"
                  >
                    {t("ctaPrimary")}
                  </Link>
                </div>
              </div>
            </RevealSection>
          </div>
        </section>
      </main>

      <SiteFooter locale={locale} />
    </>
  );
}
