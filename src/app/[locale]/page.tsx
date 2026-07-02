import { getTranslations, setRequestLocale } from "next-intl/server";
import { Link } from "@/i18n/navigation";
import { LocaleSwitcher } from "@/components/locale-switcher";

const featureKeys = ["therapists", "culture", "timezone", "privacy"] as const;

export default async function LandingPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>) {
  const { locale } = await params;
  setRequestLocale(locale);
  const t = await getTranslations("Landing");

  return (
    <main className="flex min-h-screen flex-col bg-[#faf7f2] text-stone-900">
      <header className="flex items-center justify-between px-6 py-4 sm:px-10">
        <span className="text-lg font-bold tracking-tight">{t("brand")}</span>
        <div className="flex items-center gap-4">
          <LocaleSwitcher />
          <Link
            href="/sign-in"
            className="rounded-full border border-stone-300 px-4 py-1.5 text-sm hover:bg-stone-100"
          >
            {t("ctaSecondary")}
          </Link>
        </div>
      </header>

      <section className="mx-auto flex max-w-3xl flex-1 flex-col items-center justify-center px-6 py-20 text-center">
        <h1 className="text-4xl font-extrabold leading-tight sm:text-6xl">{t("tagline")}</h1>
        <p className="mt-6 max-w-xl text-lg text-stone-600">{t("subtitle")}</p>
        <Link
          href="/sign-up"
          className="mt-10 rounded-full bg-emerald-700 px-8 py-3 text-lg font-semibold text-white shadow-sm transition hover:bg-emerald-800"
        >
          {t("ctaPrimary")}
        </Link>
      </section>

      <section className="mx-auto grid w-full max-w-5xl grid-cols-1 gap-4 px-6 pb-20 sm:grid-cols-2 lg:grid-cols-4">
        {featureKeys.map((key) => (
          <div key={key} className="rounded-2xl bg-white p-6 shadow-sm ring-1 ring-stone-200/60">
            <h3 className="font-semibold">{t(`features.${key}.title`)}</h3>
            <p className="mt-2 text-sm text-stone-600">{t(`features.${key}.body`)}</p>
          </div>
        ))}
      </section>

      <footer className="border-t border-stone-200 bg-white px-6 py-6 text-center text-xs text-stone-500">
        {t("crisisNotice")}
      </footer>
    </main>
  );
}
