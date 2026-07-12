import Image from "next/image";
import { getTranslations, setRequestLocale } from "next-intl/server";
import { Link } from "@/i18n/navigation";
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
      {/* Top navigation — single line, on the warm canvas (no longer over a photo) */}
      <header className="relative z-20 mx-auto flex h-18 w-full max-w-6xl items-center justify-between px-5 sm:px-8">
        <span className="display text-xl font-semibold tracking-tight">{t("brand")}</span>
        <div className="flex items-center gap-2 sm:gap-3">
          <LocaleSwitcher />
          <Link
            href={{ pathname: "/sign-up", query: { role: "therapist" } }}
            className="hidden text-sm font-medium text-mist transition hover:text-ink sm:inline-block"
          >
            {t("footer.therapistsCol")}
          </Link>
          <Link
            href="/sign-in"
            className="rounded-full border border-line px-5 py-2 text-sm font-medium transition hover:border-brand hover:text-brand active:scale-[0.98]"
          >
            {t("ctaSecondary")}
          </Link>
        </div>
      </header>

      {/* Hero: asymmetric split — editorial headline beside a dawn-lit photo panel */}
      <section className="relative overflow-hidden">
        <div className="hero-glow" aria-hidden />
        <div className="relative mx-auto grid w-full max-w-6xl items-center gap-10 px-5 pb-16 pt-8 sm:px-8 lg:min-h-[calc(100dvh-4.5rem)] lg:grid-cols-[1.05fr_0.95fr] lg:gap-14 lg:pb-24 lg:pt-4">
          <div className="flex flex-col items-start gap-6">
            <span className="rise eyebrow">{t("heroEyebrow")}</span>
            <h1 className="display hero-title rise rise-1 text-balance font-semibold text-ink">
              {t("tagline")} <span className="accent">{t("taglineAccent")}</span>
            </h1>
            <p className="rise rise-2 max-w-[44ch] text-lg leading-relaxed text-mist">
              {t("subtitle")}
            </p>
            <div className="rise rise-3 mt-1 flex flex-col gap-3 sm:flex-row sm:items-center">
              <Link
                href="/onboarding"
                className="inline-block rounded-full bg-brand px-8 py-3.5 text-lg font-semibold text-on-brand shadow-lg shadow-brand/25 transition hover:bg-brand-deep active:scale-[0.98]"
              >
                {t("ctaPrimary")}
              </Link>
              <Link
                href="#how"
                className="inline-block rounded-full border border-line px-8 py-3.5 text-lg font-medium text-ink transition hover:border-brand hover:text-brand active:scale-[0.98]"
              >
                {t("ctaExplore")}
              </Link>
            </div>
          </div>

          <div className="rise rise-2 relative mx-auto w-full max-w-md lg:max-w-none">
            <div className="hero-frame aspect-[4/5]">
              <Image
                src="/hero.webp"
                alt={t("heroImageAlt")}
                fill
                priority
                sizes="(min-width: 1024px) 46vw, 100vw"
                className="object-cover"
              />
            </div>
          </div>
        </div>
      </section>

      {/* How it works: sticky heading beside a connected step path */}
      <section id="how" className="border-t border-line bg-surface">
        <div className="mx-auto grid w-full max-w-6xl gap-12 px-5 py-24 sm:px-8 md:grid-cols-[2fr_3fr] md:gap-16">
          <div className="md:sticky md:top-24 md:self-start">
            <h2 className="display text-balance text-3xl font-semibold sm:text-4xl">
              {t("stepsHeading")}
            </h2>
          </div>

          <ol className="reveal relative space-y-14 border-s-2 border-brand-soft ps-10 sm:ps-12">
            {steps.map((key, i) => (
              <li key={key} className="relative">
                <span
                  className="display absolute -start-10 top-0 flex size-12 -translate-x-1/2 items-center justify-center rounded-full bg-brand text-lg font-semibold text-on-brand rtl:translate-x-1/2 sm:-start-12"
                  aria-hidden
                >
                  {stepNumber.format(i + 1)}
                </span>
                <h3 className="pt-2.5 text-xl font-semibold">{t(`steps.${key}.title`)}</h3>
                <p className="mt-2 max-w-[46ch] text-mist">{t(`steps.${key}.body`)}</p>
              </li>
            ))}
            <li className="relative list-none" aria-hidden>
              <span className="absolute -start-10 top-1 size-3 -translate-x-1/2 rounded-full bg-brand-deep rtl:translate-x-1/2 sm:-start-12" />
            </li>
          </ol>
        </div>
      </section>

      {/* Features: asymmetric bento on warm canvas */}
      <section className="bg-canvas">
        <div className="mx-auto w-full max-w-6xl px-5 py-24 sm:px-8">
          <h2 className="display max-w-2xl text-balance text-3xl font-semibold sm:text-4xl">
            {t("featuresHeading")}
          </h2>
          <div className="reveal mt-12 grid gap-4 md:grid-cols-12">
            {/* Therapists: tall photo-led card */}
            <div className="relative flex min-h-[22rem] flex-col justify-end overflow-hidden rounded-[2rem] md:col-span-5 md:row-span-2">
              <Image
                src="https://picsum.photos/seed/roshan-warm-portrait/800/1100"
                alt={t("features.therapists.imageAlt")}
                fill
                sizes="(min-width: 768px) 40vw, 100vw"
                className="object-cover"
              />
              <div
                className="absolute inset-0 bg-gradient-to-t from-black/70 via-black/20 to-transparent"
                aria-hidden
              />
              <div className="relative p-8 text-white">
                <h3 className="text-xl font-semibold">{t("features.therapists.title")}</h3>
                <p className="mt-3 max-w-[40ch] text-white/85">{t("features.therapists.body")}</p>
              </div>
            </div>

            {/* Timezone: wide, cities as the display moment */}
            <div className="rounded-[2rem] bg-surface p-8 ring-1 ring-line md:col-span-7">
              <h3 className="text-xl font-semibold">{t("features.timezone.title")}</h3>
              <p className="display mt-4 text-balance text-3xl font-semibold text-brand sm:text-4xl">
                {t("features.timezone.cities")}
              </p>
              <p className="mt-4 text-mist">{t("features.timezone.body")}</p>
            </div>

            {/* Culture: soft blush tint */}
            <div className="rounded-[2rem] bg-brand-soft p-8 md:col-span-7">
              <h3 className="text-xl font-semibold">{t("features.culture.title")}</h3>
              <p className="mt-3 text-mist">{t("features.culture.body")}</p>
            </div>

            {/* Privacy: full-width deep plum band */}
            <div className="relative overflow-hidden rounded-[2rem] bg-band px-8 py-10 text-on-band md:col-span-12">
              <div className="cta-glow" aria-hidden />
              <h3 className="display relative z-10 text-2xl font-semibold">{t("features.privacy.title")}</h3>
              <p className="relative z-10 mt-3 max-w-[52ch] opacity-80">{t("features.privacy.body")}</p>
            </div>
          </div>
        </div>
      </section>

      {/* Pricing: four tiers, package highlighted */}
      <section id="pricing" className="bg-canvas">
        <div className="mx-auto w-full max-w-6xl px-5 py-24 sm:px-8">
          <div className="text-center">
            <span className="eyebrow">{t("pricing.eyebrow")}</span>
            <h2 className="display mt-3 text-balance text-3xl font-semibold sm:text-4xl">
              {t("pricing.headingStart")}{" "}
              <span className="accent">{t("pricing.headingAccent")}</span>{" "}
              {t("pricing.headingEnd")}
            </h2>
          </div>

          <div className="reveal mt-12 grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            {/* Intro: free 15-minute session */}
            <div className="flex flex-col rounded-[2rem] bg-surface p-8 text-center ring-1 ring-line">
              <h3 className="text-xl font-semibold">{t("pricing.tiers.intro.title")}</h3>
              <p className="mt-2 text-sm text-mist">{t("pricing.tiers.intro.detail")}</p>
              <p className="display my-auto py-8 text-4xl font-semibold">
                {t("pricing.free")}
              </p>
              <Link
                href="/onboarding"
                className="rounded-full border border-line px-6 py-3 font-medium transition hover:border-brand hover:text-brand active:scale-[0.98]"
              >
                {t("pricing.choose")}
              </Link>
            </div>

            {/* Single session */}
            <div className="flex flex-col rounded-[2rem] bg-surface p-8 text-center ring-1 ring-line">
              <h3 className="text-xl font-semibold">{t("pricing.tiers.single.title")}</h3>
              <p className="mt-2 text-sm text-mist">{t("pricing.tiers.single.detail")}</p>
              <p className="display my-auto py-8 text-4xl font-semibold">
                {money.format(55)}
              </p>
              <Link
                href="/onboarding"
                className="rounded-full border border-line px-6 py-3 font-medium transition hover:border-brand hover:text-brand active:scale-[0.98]"
              >
                {t("pricing.choose")}
              </Link>
            </div>

            {/* 5-session package — highlighted */}
            <div className="relative flex flex-col overflow-hidden rounded-[2rem] bg-band p-8 text-center text-on-band shadow-lg">
              <div className="cta-glow" aria-hidden />
              <div className="relative z-10 flex items-baseline justify-between gap-2">
                <h3 className="text-xl font-semibold">{t("pricing.tiers.package.title")}</h3>
                <span className="display text-2xl font-semibold">{money.format(245)}</span>
              </div>
              <p className="relative z-10 mt-2 text-start text-sm opacity-80">
                {t("pricing.packageDetail", { count: stepNumber.format(5) })}
              </p>
              <p className="relative z-10 mt-4 flex items-baseline justify-between gap-2 text-start">
                <span className="text-sm opacity-80">{t("pricing.packagePerSession")}</span>
                <span>
                  <s className="me-2 text-sm opacity-60" aria-label={t("pricing.wasPrice", { price: money.format(55) })}>
                    {money.format(55)}
                  </s>
                  <span className="display text-xl font-semibold">{money.format(49)}</span>
                </span>
              </p>
              <p className="relative z-10 my-auto py-6 text-sm leading-relaxed opacity-90">
                {t("pricing.guarantee")}
              </p>
              <Link
                href="/onboarding"
                className="relative z-10 rounded-full bg-surface px-6 py-3 font-semibold text-ink transition hover:opacity-90 active:scale-[0.98]"
              >
                {t("pricing.choose")}
              </Link>
            </div>

            {/* Student rate */}
            <div className="flex flex-col rounded-[2rem] bg-surface p-8 text-center ring-1 ring-line">
              <h3 className="text-xl font-semibold">{t("pricing.tiers.student.title")}</h3>
              <p className="mt-2 text-sm text-mist">{t("pricing.tiers.student.detail")}</p>
              <p className="display my-auto py-8 text-4xl font-semibold">
                {money.format(40)}
              </p>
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

      {/* Therapists: vetting-forward showcase */}
      <section id="therapists" className="bg-canvas">
        <div className="mx-auto w-full max-w-6xl px-5 py-24 sm:px-8">
          <div className="grid items-end gap-6 md:grid-cols-[1fr_auto]">
            <div>
              <h2 className="display max-w-2xl text-balance text-3xl font-semibold sm:text-4xl">
                {t("therapists.heading")}
              </h2>
              <p className="mt-4 max-w-[52ch] text-mist">{t("therapists.body")}</p>
            </div>
            <Link
              href="/onboarding"
              className="hidden rounded-full border border-line px-6 py-3 font-medium transition hover:border-brand hover:text-brand active:scale-[0.98] md:inline-block"
            >
              {t("therapists.cta")}
            </Link>
          </div>

          <div className="reveal mt-10 grid gap-4 sm:grid-cols-3">
            {(
              [
                {
                  key: "one",
                  src: "https://images.unsplash.com/photo-1573496359142-b8d87734a5a2?q=80&w=640&h=560&auto=format&fit=crop&crop=faces",
                },
                {
                  key: "two",
                  src: "https://images.unsplash.com/photo-1633332755192-727a05c4013d?q=80&w=640&h=560&auto=format&fit=crop&crop=faces",
                },
                {
                  key: "three",
                  src: "https://images.unsplash.com/photo-1544005313-94ddf0286df2?q=80&w=640&h=560&auto=format&fit=crop&crop=faces",
                },
              ] as const
            ).map(({ key, src }) => (
              <div key={key} className="overflow-hidden rounded-[2rem] bg-surface ring-1 ring-line">
                <Image
                  src={src}
                  alt={t(`therapists.people.${key}.imageAlt`)}
                  width={640}
                  height={560}
                  className="h-56 w-full object-cover"
                />
                <div className="p-6">
                  <h3 className="text-lg font-semibold">{t(`therapists.people.${key}.name`)}</h3>
                  <p className="mt-1 text-sm text-mist">{t(`therapists.people.${key}.role`)}</p>
                  <p className="mt-3 text-sm font-medium text-brand">
                    {t(`therapists.people.${key}.meta`)}
                  </p>
                </div>
              </div>
            ))}
          </div>

          <Link
            href="/onboarding"
            className="mt-8 inline-block rounded-full border border-line px-6 py-3 font-medium transition hover:border-brand hover:text-brand active:scale-[0.98] md:hidden"
          >
            {t("therapists.cta")}
          </Link>
        </div>
      </section>

      {/* CTA band: solid deep-plum with a dawn glow */}
      <section className="bg-canvas">
        <div className="mx-auto w-full max-w-6xl px-5 pb-24 sm:px-8">
          <div className="reveal relative flex flex-col gap-8 overflow-hidden rounded-[2rem] bg-band px-8 py-16 text-center sm:px-12 lg:py-20">
            <div className="cta-glow" aria-hidden />
            <h2 className="display relative z-10 mx-auto max-w-2xl text-balance text-3xl font-semibold text-on-band sm:text-4xl">
              {t("ctaBandHeading")}
            </h2>
            <Link
              href="/onboarding"
              className="relative z-10 mx-auto inline-block rounded-full bg-brand px-8 py-3.5 text-lg font-semibold text-on-brand shadow-lg shadow-black/20 transition hover:bg-brand-deep active:scale-[0.98]"
            >
              {t("ctaPrimary")}
            </Link>
          </div>
        </div>
      </section>

      {/* Footer: deep-plum band — brand, the hero CTA pair, and quiet navigation */}
      <footer className="bg-band text-on-band">
        <div className="mx-auto w-full max-w-6xl px-5 pb-10 pt-16 sm:px-8 sm:pt-20">
          <div className="flex flex-col gap-10 md:flex-row md:items-end md:justify-between">
            <div className="max-w-md">
              <span className="display text-2xl font-semibold">{t("brand")}</span>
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
