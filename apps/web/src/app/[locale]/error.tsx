"use client";

import { useTranslations } from "next-intl";
import { Link } from "@/i18n/navigation";

/**
 * The localized error page for anything that fails while rendering under a
 * locale (audit F-43). The digest is the reference the server log line
 * (`src/instrumentation.ts`) carries, so support can find it; nothing else
 * about the error is shown.
 */
export default function LocaleError({
  error,
  reset,
}: Readonly<{ error: Error & { digest?: string }; reset: () => void }>) {
  const t = useTranslations("Common");
  return (
    <main className="mx-auto flex min-h-[60vh] w-full max-w-xl flex-col justify-center px-5 py-16">
      <h1 className="display text-2xl font-semibold">{t("errorTitle")}</h1>
      <p className="mt-3 text-mist">{t("errorBody")}</p>
      {error.digest && (
        <p className="mt-3 text-xs text-mist">
          {t("errorReference")} <code dir="ltr">{error.digest}</code>
        </p>
      )}
      <div className="mt-8 flex flex-wrap gap-3">
        <button type="button" onClick={reset} className="btn btn-primary px-6 py-2.5">
          {t("errorRetry")}
        </button>
        <Link
          href="/"
          className="rounded-full border border-line px-6 py-2.5 text-sm font-medium transition hover:bg-canvas"
        >
          {t("errorHome")}
        </Link>
        <Link href="/urgent-help" className="self-center text-sm font-medium text-brand underline underline-offset-4">
          {t("errorHelp")}
        </Link>
      </div>
    </main>
  );
}
