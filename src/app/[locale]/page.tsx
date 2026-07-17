import Image from "next/image";
import { getTranslations, setRequestLocale } from "next-intl/server";
import { Link } from "@/i18n/navigation";
import { BrandLogo } from "@/components/brand-logo";
import { LocaleSwitcher } from "@/components/locale-switcher";

export default async function LandingPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>) {
  const { locale } = await params;
  setRequestLocale(locale);
  const t = await getTranslations("Landing");
  const tAuth = await getTranslations("Auth");
  const year = new Intl.NumberFormat(locale, { useGrouping: false }).format(
    new Date().getFullYear()
  );
  const stepNumber = new Intl.NumberFormat(locale);
  const money = new Intl.NumberFormat(locale, {
    style: "currency",
    currency: "USD",
    maximumFractionDigits: 0,
  });

  const steps = ["one", "two", "three"] as const;

  return (
    <main className="text-ink">
      {/* Hero: full-bleed calm photo under a warm bordeaux scrim, content settled
          to the lower-left for an editorial, unhurried feel */}
      <section className="relative flex min-h-[100dvh] flex-col overflow-hidden bg-band text-on-band">
        <Image
          src="/hero.webp"
          alt={t("heroImageAlt")}
          fill
          priority
          sizes="100vw"
          className="object-cover"
        />
        <div className="hero-scrim" aria-hidden />

        <header className="relative z-20 pt-4 sm:pt-6">
          <div className="mx-auto flex h-20 w-full max-w-6xl items-center justify-between px-5 sm:h-[76px] sm:px-8">
            <BrandLogo
              locale={locale}
              alt={t("brand")}
              tone="onDark"
              priority
              className="h-14 w-auto shrink-0 sm:h-16"
            />
            <div className="flex items-center gap-2 sm:gap-3">
              <LocaleSwitcher tone="onDark" />
              <Link
                href="/sign-in"
                className="rounded-full border border-on-band/35 px-5 py-2 text-sm font-medium text-on-band transition hover:bg-on-band/10 active:scale-[0.98]"
              >
                {t("ctaSecondary")}
              </Link>
            </div>
          </div>
        </header>

        <div className="relative z-10 mx-auto flex w-full max-w-3xl flex-1 flex-col items-center justify-center px-5 pb-20 pt-16 text-center sm:px-8 sm:pb-28">
          <h1
            className={`display hero-title rise rise-1 font-medium ${
              locale === "fa" ? "whitespace-nowrap" : "max-w-[24ch] text-balance"
            }`}
          >
            {t("tagline")} <span className="accent">{t("taglineAccent")}</span>
          </h1>
          <p className="rise rise-2 mt-6 max-w-[46ch] text-lg leading-relaxed text-on-band/85">
            {t("subtitle")}
          </p>
          <div className="rise rise-3 mt-9 flex flex-col items-center gap-3 sm:flex-row sm:justify-center">
            <Link
              href="/onboarding"
              className="inline-block rounded-full bg-brand px-8 py-3.5 text-center text-lg font-semibold text-on-brand shadow-lg shadow-black/25 transition hover:bg-brand-deep active:scale-[0.98]"
            >
              {t("ctaPrimary")}
            </Link>
            <Link
              href="#how"
              className="inline-block rounded-full border border-on-band/40 px-8 py-3.5 text-center text-lg font-medium text-on-band transition hover:bg-on-band/10 active:scale-[0.98]"
            >
              {t("ctaExplore")}
            </Link>
          </div>
        </div>
      </section>

      {/* How it works: a vertical timeline — numbered brand medallions threaded
          on a hairline rail, heading held to the start in the editorial serif */}
      <section id="how" className="bg-canvas">
        <div className="mx-auto grid w-full max-w-6xl gap-12 px-5 py-24 sm:px-8 sm:py-28 lg:grid-cols-[0.85fr_1.15fr] lg:gap-20">
          <h2 className="display text-balance whitespace-nowrap text-2xl font-medium sm:text-3xl lg:sticky lg:top-28 lg:self-start">
            {t("stepsHeading")}
          </h2>
          <ol className="reveal relative">
            {steps.map((key, i) => (
              <li key={key} className="relative flex gap-5 pb-14 last:pb-0 sm:gap-7">
                {/* Rail linking each medallion to the next; the last step
                    terminates in a small brand node centered on the rail */}
                {i < steps.length - 1 ? (
                  <span
                    aria-hidden
                    className="absolute top-12 bottom-0 start-[calc(1.5rem-1px)] w-0.5 bg-line"
                  />
                ) : (
                  <>
                    <span
                      aria-hidden
                      className="absolute top-12 h-8 start-[calc(1.5rem-1px)] w-0.5 bg-line"
                    />
                    <span
                      aria-hidden
                      className="absolute top-[calc(3rem+2rem-5px)] h-2.5 w-2.5 start-[calc(1.5rem-5px)] rounded-full bg-brand/70"
                    />
                  </>
                )}
                <span
                  className="display relative z-10 flex h-12 w-12 shrink-0 items-center justify-center rounded-full bg-brand text-lg font-medium text-on-brand ring-4 ring-canvas"
                  aria-hidden
                >
                  {stepNumber.format(i + 1)}
                </span>
                <div className="pt-2.5">
                  <h3 className="text-xl font-semibold">{t(`steps.${key}.title`)}</h3>
                  <p className="mt-2 max-w-[42ch] leading-relaxed text-mist">
                    {t(`steps.${key}.body`)}
                  </p>
                </div>
              </li>
            ))}
          </ol>
        </div>
      </section>

      {/* Why RONAS: a bento of what sets RONAS apart — a tall lamp-lit mahogany
          panel anchors the start edge, an ivory timezone card and a warm-tinted
          culture card stack alongside, and a full-width mahogany band closes on
          the privacy promise */}
      <section className="bg-surface">
        <div className="mx-auto w-full max-w-6xl px-5 py-24 sm:px-8 sm:py-28">
          <span className="eyebrow">{t("featuresEyebrow")}</span>
          <h2 className="display mt-3 text-balance whitespace-nowrap text-2xl font-medium sm:text-3xl">
            {t("featuresHeading")}
          </h2>

          <div className="reveal mt-12 grid gap-4 sm:gap-5 lg:grid-cols-5 lg:grid-rows-[auto_auto]">
            {/* Native Persian therapists — the tall mahogany anchor, the brick
                vaults and carpets of a Tabriz shabestan beneath a bordeaux
                scrim, content settled to the base */}
            <article className="group relative flex min-h-[20rem] flex-col justify-end overflow-hidden rounded-[1.75rem] bg-band p-8 text-on-band shadow-[0_30px_60px_-30px_rgba(58,20,24,0.5)] sm:p-10 lg:col-span-2 lg:row-span-2 lg:min-h-0">
              <Image
                src="/feature-shabestan.webp"
                alt=""
                fill
                sizes="(min-width: 1024px) 40vw, 100vw"
                className="object-cover object-[50%_40%] transition-transform duration-700 ease-out motion-safe:group-hover:scale-[1.04]"
              />
              <div className="card-photo-scrim" aria-hidden />
              <div className="warm-glow" aria-hidden />
              <h3 className="relative z-10 text-xl font-semibold sm:text-2xl">
                {t("features.therapists.title")}
              </h3>
              <p className="relative z-10 mt-3 max-w-[26ch] leading-relaxed text-on-band/80">
                {t("features.therapists.body")}
              </p>
            </article>

            {/* Any time, any zone — ivory card, the cities set large in serif */}
            <article className="rounded-[1.75rem] bg-surface p-8 ring-1 ring-line transition-shadow duration-300 hover:shadow-[0_24px_48px_-32px_rgba(58,20,24,0.35)] sm:p-10 lg:col-span-3">
              <h3 className="text-lg font-semibold">{t("features.timezone.title")}</h3>
              <p className="display mt-3 text-3xl font-medium text-brand sm:text-4xl">
                {t("features.timezone.cities")}
              </p>
              <p className="mt-3 max-w-[40ch] leading-relaxed text-mist">
                {t("features.timezone.body")}
              </p>
            </article>

            {/* Cultural fluency — warm-tinted bordeaux-soft card */}
            <article className="rounded-[1.75rem] bg-brand-soft p-8 sm:p-10 lg:col-span-3">
              <h3 className="text-lg font-semibold text-brand-deep">
                {t("features.culture.title")}
              </h3>
              <p className="mt-3 max-w-[46ch] leading-relaxed text-ink/75">
                {t("features.culture.body")}
              </p>
            </article>

            {/* Safe & confidential — full-width mahogany band closing the grid */}
            <article className="relative flex flex-col overflow-hidden rounded-[1.75rem] bg-band p-8 text-on-band shadow-[0_30px_60px_-30px_rgba(58,20,24,0.5)] sm:p-10 lg:col-span-5">
              <div className="warm-glow" aria-hidden />
              <h3 className="display relative z-10 text-2xl font-medium sm:text-3xl">
                {t("features.privacy.title")}
              </h3>
              <p className="relative z-10 mt-3 max-w-[62ch] leading-relaxed text-on-band/80">
                {t("features.privacy.body")}
              </p>
            </article>
          </div>
        </div>
      </section>

      {/* Pricing: centered header, four tiers, package highlighted in bordeaux */}
      <section id="pricing" className="bg-canvas">
        <div className="mx-auto w-full max-w-6xl px-5 py-24 sm:px-8 sm:py-28">
          <div className="mx-auto max-w-2xl text-center">
            <h2 className="display text-balance text-4xl font-medium sm:text-5xl">
              {t("pricing.headingStart")}{" "}
              <span className="accent">{t("pricing.headingAccent")}</span>{" "}
              {t("pricing.headingEnd")}
            </h2>
            <p className="mt-4 text-mist">{t("pricing.sessionLength")}</p>
          </div>

          <div className="reveal mt-14 grid gap-5 sm:grid-cols-2 lg:grid-cols-4">
            {/* Intro: free 15-minute session */}
            <div className="flex flex-col rounded-[1.75rem] bg-surface p-8 text-center ring-1 ring-line">
              <h3 className="text-xl font-semibold">{t("pricing.tiers.intro.title")}</h3>
              <p className="mt-2 text-sm text-mist">{t("pricing.tiers.intro.detail")}</p>
              <p className="display my-auto py-8 text-4xl font-medium">{t("pricing.free")}</p>
              <Link
                href="/onboarding"
                className="rounded-full border border-line px-6 py-3 font-medium transition hover:border-brand hover:text-brand active:scale-[0.98]"
              >
                {t("pricing.choose")}
              </Link>
            </div>

            {/* Single session */}
            <div className="flex flex-col rounded-[1.75rem] bg-surface p-8 text-center ring-1 ring-line">
              <h3 className="text-xl font-semibold">{t("pricing.tiers.single.title")}</h3>
              <p className="mt-2 text-sm text-mist">{t("pricing.tiers.single.detail")}</p>
              <p className="display my-auto py-8 text-4xl font-medium">{money.format(55)}</p>
              <Link
                href="/onboarding"
                className="rounded-full border border-line px-6 py-3 font-medium transition hover:border-brand hover:text-brand active:scale-[0.98]"
              >
                {t("pricing.choose")}
              </Link>
            </div>

            {/* 5-session package: the highlighted bordeaux tier */}
            <div className="relative flex flex-col overflow-hidden rounded-[1.75rem] bg-band p-8 text-center text-on-band shadow-xl shadow-band/25">
              <div className="warm-glow" aria-hidden />
              <div className="relative z-10 flex items-baseline justify-between gap-2 text-start">
                <h3 className="text-xl font-semibold">{t("pricing.tiers.package.title")}</h3>
                <span className="display text-2xl font-medium">{money.format(245)}</span>
              </div>
              <p className="relative z-10 mt-2 text-start text-sm text-on-band/75">
                {t("pricing.packageDetail", { count: stepNumber.format(5) })}
              </p>
              <p className="relative z-10 mt-4 flex items-baseline justify-between gap-2 text-start">
                <span className="text-sm text-on-band/75">{t("pricing.packagePerSession")}</span>
                <span>
                  <s
                    className="me-2 text-sm text-on-band/55"
                    aria-label={t("pricing.wasPrice", { price: money.format(55) })}
                  >
                    {money.format(55)}
                  </s>
                  <span className="display text-xl font-medium">{money.format(49)}</span>
                </span>
              </p>
              <p className="relative z-10 my-auto py-6 text-sm leading-relaxed text-on-band/85">
                {t("pricing.guarantee")}
              </p>
              <Link
                href="/onboarding"
                className="relative z-10 rounded-full bg-on-band px-6 py-3 font-semibold text-band transition hover:opacity-90 active:scale-[0.98]"
              >
                {t("pricing.choose")}
              </Link>
            </div>

            {/* Student rate */}
            <div className="flex flex-col rounded-[1.75rem] bg-surface p-8 text-center ring-1 ring-line">
              <h3 className="text-xl font-semibold">{t("pricing.tiers.student.title")}</h3>
              <p className="mt-2 text-sm text-mist">{t("pricing.tiers.student.detail")}</p>
              <p className="display my-auto py-8 text-4xl font-medium">{money.format(40)}</p>
              <Link
                href="/onboarding"
                className="rounded-full border border-line px-6 py-3 font-medium transition hover:border-brand hover:text-brand active:scale-[0.98]"
              >
                {t("pricing.tiers.student.cta")}
              </Link>
            </div>
          </div>
        </div>
      </section>

      {/* Therapists: asymmetric header (heading left, CTA right), then a
          staggered editorial roster — arched portraits, a warm pull-quote in
          the serif italic, and languages/location resting on a hairline */}
      <section id="therapists" className="bg-surface">
        <div className="mx-auto w-full max-w-6xl px-5 py-24 sm:px-8 sm:py-28">
          <div className="flex flex-col gap-8 md:flex-row md:items-end md:justify-between">
            <div className="max-w-xl">
              <h2 className="display text-balance text-4xl font-medium sm:text-5xl">
                {t("therapists.heading")}
              </h2>
              <p className="mt-5 max-w-[52ch] text-lg leading-relaxed text-mist">
                {t("therapists.body")}
              </p>
            </div>
            <Link
              href="/onboarding"
              className="inline-block shrink-0 rounded-full bg-brand px-7 py-3.5 text-center font-semibold text-on-brand shadow-lg shadow-band/15 transition hover:bg-brand-deep active:scale-[0.98]"
            >
              {t("therapists.cta")}
            </Link>
          </div>

          <div className="reveal mt-16 grid gap-x-12 gap-y-10 sm:grid-cols-2">
            {(
              [
                { key: "two", src: "/therapists/kaveh.webp" },
                { key: "three", src: "/therapists/nasrin-v2.webp" },
              ] as const
            ).map(({ key, src }) => (
              <article
                key={key}
                className="group flex gap-5 border-t border-line pt-8 sm:gap-6"
              >
                <div className="arch relative aspect-[4/5] w-24 shrink-0 self-start outline-1 outline-line transition-[outline-color] duration-500 group-hover:outline-brand/40 sm:w-32">
                  <Image
                    src={src}
                    alt={t(`therapists.people.${key}.imageAlt`)}
                    fill
                    sizes="(min-width: 640px) 256px, 192px"
                    className="object-cover object-center transition-transform duration-700 ease-out motion-safe:group-hover:scale-[1.04]"
                  />
                  <div className="portrait-veil" aria-hidden />
                </div>

                <div className="min-w-0 flex-1">
                  <h3 className="display text-xl font-medium sm:text-2xl">
                    {t(`therapists.people.${key}.name`)}
                  </h3>
                  <p className="mt-1 text-[15px] font-medium text-ink">
                    {t(`therapists.people.${key}.focus`)}
                  </p>
                  <p className="mt-0.5 text-sm text-mist">
                    {t(`therapists.people.${key}.title`)}
                  </p>

                  <p className="therapist-quote mt-4 text-base leading-relaxed text-ink/85 sm:text-lg">
                    {t(`therapists.people.${key}.quote`)}
                  </p>

                  <div className="mt-5 flex flex-wrap items-baseline gap-x-3 gap-y-1">
                    <span className="text-sm font-medium text-brand">
                      {t(`therapists.people.${key}.location`)}
                    </span>
                    <span
                      className="hidden h-1 w-1 rounded-full bg-mist/50 sm:block"
                      aria-hidden
                    />
                    <span className="text-sm text-mist">
                      {t(`therapists.people.${key}.languages`)}
                    </span>
                  </div>
                </div>
              </article>
            ))}
          </div>
        </div>
      </section>

      {/* CTA band: Damavand at dawn under a dark veil — the closing invitation,
          hopeful and open where the interior shots are intimate */}
      <section className="bg-canvas">
        <div className="mx-auto w-full max-w-6xl px-5 py-24 sm:px-8 sm:py-28">
          <div className="reveal relative flex flex-col items-center gap-8 overflow-hidden rounded-[2rem] px-8 py-20 text-center sm:px-12 lg:py-24">
            <Image
              src="/cta-damavand.webp"
              alt=""
              fill
              sizes="(min-width: 1152px) 1088px, 100vw"
              className="object-cover object-[50%_58%]"
            />
            <div className="hero-scrim" aria-hidden />
            <h2 className="display relative z-10 mx-auto max-w-2xl text-balance text-4xl font-medium leading-[1.12] text-on-band sm:text-5xl">
              {t("ctaBandHeading")}
            </h2>
            <Link
              href="/onboarding"
              className="relative z-10 inline-block rounded-full bg-brand px-9 py-4 text-lg font-semibold text-on-brand shadow-lg shadow-black/30 transition hover:bg-brand-deep active:scale-[0.98]"
            >
              {t("ctaPrimary")}
            </Link>
          </div>
        </div>
      </section>

      {/* Footer: mahogany band — brand, the hero CTA pair, and quiet navigation */}
      <footer className="border-t border-on-band/15 bg-band text-on-band">
        <div className="mx-auto w-full max-w-6xl px-5 pb-10 pt-16 sm:px-8 sm:pt-20">
          <div className="flex flex-col gap-10 md:flex-row md:items-end md:justify-between">
            <div className="max-w-md">
              <BrandLogo
                locale={locale}
                alt={t("brand")}
                tone="onDark"
                className="h-12 w-auto"
              />
              <p className="mt-3 text-on-band/75">{t("footer.mission")}</p>
            </div>
            <div className="flex flex-col gap-3 sm:flex-row">
              <Link
                href="/onboarding"
                className="inline-block rounded-full bg-brand px-7 py-3 text-center font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98]"
              >
                {t("ctaPrimary")}
              </Link>
              <Link
                href="#how"
                className="inline-block rounded-full border border-on-band/30 px-7 py-3 text-center font-medium transition hover:bg-on-band/10 active:scale-[0.98]"
              >
                {t("ctaExplore")}
              </Link>
            </div>
          </div>

          <nav
            aria-label={t("footer.navLabel")}
            className="mt-14 grid gap-10 border-t border-on-band/15 pt-10 sm:grid-cols-3"
          >
            <div>
              <h2 className="text-sm font-semibold">{t("footer.explore")}</h2>
              <ul className="mt-4 space-y-3 text-sm">
                <li>
                  <Link href="#how" className="text-on-band/70 transition hover:text-on-band">
                    {t("ctaExplore")}
                  </Link>
                </li>
                <li>
                  <Link href="#therapists" className="text-on-band/70 transition hover:text-on-band">
                    {t("therapists.eyebrow")}
                  </Link>
                </li>
                <li>
                  <Link href="#pricing" className="text-on-band/70 transition hover:text-on-band">
                    {t("pricing.eyebrow")}
                  </Link>
                </li>
              </ul>
            </div>
            <div>
              <h2 className="text-sm font-semibold">{t("footer.account")}</h2>
              <ul className="mt-4 space-y-3 text-sm">
                <li>
                  <Link href="/sign-in" className="text-on-band/70 transition hover:text-on-band">
                    {t("ctaSecondary")}
                  </Link>
                </li>
                <li>
                  <Link href="/sign-up" className="text-on-band/70 transition hover:text-on-band">
                    {tAuth("signUp")}
                  </Link>
                </li>
              </ul>
            </div>
            <div>
              <h2 className="text-sm font-semibold">{t("footer.therapistsCol")}</h2>
              <ul className="mt-4 space-y-3 text-sm">
                <li>
                  <Link
                    href={{ pathname: "/sign-up", query: { role: "therapist" } }}
                    className="text-on-band/70 transition hover:text-on-band"
                  >
                    {t("footer.joinNetwork")}
                  </Link>
                </li>
              </ul>
            </div>
          </nav>

          <div className="mt-14 flex flex-col gap-4 border-t border-on-band/15 pt-6 md:flex-row md:items-center md:justify-between">
            <p className="text-sm text-on-band/75">{t("crisisNotice")}</p>
            <p className="shrink-0 text-sm text-on-band/60">
              {t("footer.rights", { year })}
            </p>
          </div>
        </div>
      </footer>
    </main>
  );
}
