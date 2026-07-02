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
    <main className="min-h-dvh bg-canvas text-ink">
      <header className="mx-auto flex h-16 w-full max-w-6xl items-center justify-between px-5 sm:px-8">
        <span className="text-lg font-bold">{t("brand")}</span>
        <div className="flex items-center gap-3">
          <LocaleSwitcher />
          <Link
            href="/sign-in"
            className="rounded-full border border-line px-4 py-1.5 text-sm font-medium transition hover:bg-surface active:scale-[0.98]"
          >
            {t("ctaSecondary")}
          </Link>
        </div>
      </header>

      {/* Hero: split, start-aligned text + arch-masked photograph */}
      <section className="mx-auto grid w-full max-w-6xl gap-12 px-5 pb-24 pt-10 sm:px-8 lg:grid-cols-[7fr_5fr] lg:items-center lg:gap-16 lg:pt-16">
        <div>
          <h1 className="display hero-title rise text-balance text-4xl/[1.12] font-semibold sm:text-5xl/[1.1]">
            {t("tagline")}
          </h1>
          <p className="rise rise-1 mt-6 max-w-[42ch] text-lg text-mist">{t("subtitle")}</p>
          <div className="rise rise-2 mt-9">
            <Link
              href="/sign-up"
              className="inline-block rounded-full bg-brand px-8 py-3.5 text-lg font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98]"
            >
              {t("ctaPrimary")}
            </Link>
          </div>
        </div>
        <div className="rise rise-2 mx-auto w-full max-w-sm lg:max-w-none">
          <Image
            src="https://picsum.photos/seed/roshan-mind-4/900/1200"
            alt={t("heroImageAlt")}
            width={900}
            height={1200}
            priority
            className="aspect-3/4 w-full rounded-t-full rounded-b-3xl object-cover"
          />
        </div>
      </section>

      {/* Features: asymmetric bento, varied backgrounds */}
      <section className="mx-auto w-full max-w-6xl px-5 pb-24 sm:px-8">
        <h2 className="display text-2xl font-semibold sm:text-3xl">{t("featuresHeading")}</h2>
        <div className="mt-10 grid gap-4 md:grid-cols-3">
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
      </section>

      {/* How it works: vertical numbered rows */}
      <section className="border-t border-line bg-surface">
        <div className="mx-auto w-full max-w-6xl px-5 py-20 sm:px-8">
          <h2 className="display text-2xl font-semibold sm:text-3xl">{t("stepsHeading")}</h2>
          <ol className="mt-8 divide-y divide-line">
            {steps.map((key, i) => (
              <li key={key} className="grid gap-2 py-8 sm:grid-cols-[5rem_1fr] sm:gap-6">
                <span className="display text-3xl font-bold text-brand" aria-hidden>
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
      <section className="mx-auto w-full max-w-6xl px-5 py-20 sm:px-8">
        <div className="flex flex-col gap-8 rounded-3xl bg-band px-8 py-12 text-on-band sm:px-12 lg:flex-row lg:items-center lg:justify-between">
          <h2 className="display max-w-xl text-balance text-2xl font-semibold sm:text-3xl">
            {t("ctaBandHeading")}
          </h2>
          <Link
            href="/sign-up"
            className="inline-block shrink-0 rounded-full bg-on-band px-8 py-3.5 text-lg font-semibold text-band transition hover:opacity-90 active:scale-[0.98]"
          >
            {t("ctaPrimary")}
          </Link>
        </div>
      </section>

      <footer className="border-t border-line">
        <div className="mx-auto flex w-full max-w-6xl flex-col gap-4 px-5 py-10 sm:px-8">
          <span className="font-bold">{t("brand")}</span>
          <p className="max-w-prose text-sm text-mist">{t("crisisNotice")}</p>
        </div>
      </footer>
    </main>
  );
}
