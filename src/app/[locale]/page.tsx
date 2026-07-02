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
  const stepNumber = new Intl.NumberFormat(locale);

  const steps = ["one", "two", "three"] as const;

  return (
    <main className="min-h-dvh text-ink">
      {/* Hero: full-bleed forest photograph, centered editorial headline */}
      <section className="on-photo relative flex min-h-dvh flex-col">
        <Image
          src="https://images.unsplash.com/photo-1470071459604-3b5ec3a7fe05?q=80&w=2400&auto=format&fit=crop"
          alt={t("heroImageAlt")}
          fill
          priority
          sizes="100vw"
          className="hero-photo"
        />
        <div className="hero-veil" aria-hidden />

        <header className="relative z-10 mx-auto flex h-20 w-full max-w-6xl items-center justify-between px-5 sm:px-8">
          <span className="display text-xl font-semibold">{t("brand")}</span>
          <div className="flex items-center gap-3">
            <LocaleSwitcher />
            <Link
              href="/sign-in"
              className="rounded-full border border-white/40 px-5 py-2 text-sm font-medium text-white/90 backdrop-blur-sm transition hover:bg-white/10 active:scale-[0.98]"
            >
              {t("ctaSecondary")}
            </Link>
          </div>
        </header>

        <div className="relative z-10 mx-auto flex w-full max-w-4xl flex-1 flex-col items-center justify-center gap-7 px-5 py-16 text-center sm:px-8">
          <span className="rise eyebrow rounded-full border border-white/35 bg-white/5 px-4 py-1.5 !text-white/80 backdrop-blur-sm">
            {t("heroEyebrow")}
          </span>
          <h1 className="display hero-title rise rise-1 text-balance font-semibold text-white">
            {t("tagline")} <span className="accent">{t("taglineAccent")}</span>
          </h1>
          <p className="rise rise-2 max-w-[46ch] text-lg text-white/85">
            {t("subtitle")}
          </p>
          <div className="rise rise-3 mt-2 flex flex-col items-center gap-3 sm:flex-row">
            <Link
              href="/sign-up"
              className="inline-block rounded-full bg-brand px-8 py-3.5 text-lg font-semibold text-on-brand shadow-lg shadow-black/20 transition hover:bg-brand-deep active:scale-[0.98]"
            >
              {t("ctaPrimary")}
            </Link>
            <Link
              href="#how"
              className="inline-block rounded-full border border-white/45 px-8 py-3.5 text-lg font-medium text-white backdrop-blur-sm transition hover:bg-white/10 active:scale-[0.98]"
            >
              {t("ctaExplore")}
            </Link>
          </div>
        </div>

        <div className="pointer-events-none relative z-10 pb-10 text-center">
          <span className="eyebrow scroll-cue !text-xs !text-white/70">
            {t("scrollCue")}
          </span>
        </div>
      </section>

      {/* Features: asymmetric bento on warm paper */}
      <section className="bg-canvas">
        <div className="mx-auto w-full max-w-6xl px-5 py-24 sm:px-8">
          <span className="eyebrow">{t("featuresEyebrow")}</span>
          <h2 className="display mt-3 max-w-2xl text-balance text-3xl font-semibold sm:text-4xl">
            {t("featuresHeading")}
          </h2>
          <div className="mt-12 grid gap-4 md:grid-cols-3">
            <div className="grid overflow-hidden rounded-3xl bg-surface ring-1 ring-line sm:grid-cols-2 md:col-span-2">
              <div className="p-8">
                <h3 className="text-xl font-semibold">{t("features.therapists.title")}</h3>
                <p className="mt-3 text-mist">{t("features.therapists.body")}</p>
              </div>
              <Image
                src="https://picsum.photos/seed/roshan-tea-warm/800/600"
                alt={t("features.therapists.imageAlt")}
                width={800}
                height={600}
                className="h-48 w-full object-cover sm:h-full"
              />
            </div>

            <div className="rounded-3xl bg-brand-soft p-8">
              <h3 className="text-xl font-semibold">{t("features.culture.title")}</h3>
              <p className="mt-3 text-mist">{t("features.culture.body")}</p>
            </div>

            <div className="rounded-3xl bg-surface p-8 ring-1 ring-line">
              <h3 className="text-xl font-semibold">{t("features.timezone.title")}</h3>
              <p className="display mt-3 text-2xl font-semibold text-brand">
                {t("features.timezone.cities")}
              </p>
              <p className="mt-3 text-mist">{t("features.timezone.body")}</p>
            </div>

            <div className="rounded-3xl bg-band p-8 text-on-band md:col-span-2">
              <h3 className="text-xl font-semibold">{t("features.privacy.title")}</h3>
              <p className="mt-3 max-w-[52ch] opacity-80">{t("features.privacy.body")}</p>
            </div>
          </div>
        </div>
      </section>

      {/* How it works: vertical numbered rows */}
      <section id="how" className="border-t border-line bg-surface">
        <div className="mx-auto w-full max-w-6xl px-5 py-24 sm:px-8">
          <span className="eyebrow">{t("stepsEyebrow")}</span>
          <h2 className="display mt-3 text-3xl font-semibold sm:text-4xl">
            {t("stepsHeading")}
          </h2>
          <ol className="mt-10 divide-y divide-line">
            {steps.map((key, i) => (
              <li key={key} className="grid gap-2 py-8 sm:grid-cols-[5rem_1fr] sm:gap-6">
                <span className="display text-4xl font-semibold text-brand" aria-hidden>
                  {stepNumber.format(i + 1)}
                </span>
                <div>
                  <h3 className="text-lg font-semibold">{t(`steps.${key}.title`)}</h3>
                  <p className="mt-2 max-w-prose text-mist">{t(`steps.${key}.body`)}</p>
                </div>
              </li>
            ))}
          </ol>
        </div>
      </section>

      {/* CTA band */}
      <section className="bg-canvas">
        <div className="mx-auto w-full max-w-6xl px-5 py-24 sm:px-8">
          <div className="on-photo relative flex flex-col gap-8 overflow-hidden rounded-3xl px-8 py-16 text-center sm:px-12 lg:py-20">
            <Image
              src="https://picsum.photos/seed/roshan-forest-calm/1600/900"
              alt=""
              fill
              sizes="(min-width: 1152px) 1088px, 100vw"
              className="hero-photo"
            />
            <div className="hero-veil" aria-hidden />
            <h2 className="display relative z-10 mx-auto max-w-2xl text-balance text-3xl font-semibold text-white sm:text-4xl">
              {t("ctaBandHeading")}
            </h2>
            <Link
              href="/sign-up"
              className="relative z-10 mx-auto inline-block rounded-full bg-brand px-8 py-3.5 text-lg font-semibold text-on-brand shadow-lg shadow-black/20 transition hover:bg-brand-deep active:scale-[0.98]"
            >
              {t("ctaPrimary")}
            </Link>
          </div>
        </div>
      </section>

      <footer className="border-t border-line bg-surface">
        <div className="mx-auto flex w-full max-w-6xl flex-col gap-4 px-5 py-12 sm:px-8">
          <span className="display text-lg font-semibold">{t("brand")}</span>
          <p className="max-w-prose text-sm text-mist">{t("crisisNotice")}</p>
        </div>
      </footer>
    </main>
  );
}
