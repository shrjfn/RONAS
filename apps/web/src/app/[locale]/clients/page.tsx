import { getLocale, getTranslations } from "next-intl/server";
import { apiFetch } from "@/lib/api";
import { getAccountContext } from "@/lib/session";
import { redirect, Link } from "@/i18n/navigation";
import type { TherapistClient } from "@/features/progress/types";

/** Therapist's client list; shared-progress links only where the client opted in. */
export default async function ClientsPage() {
  const locale = await getLocale();
  const account = await getAccountContext();
  if (!account || account.user.role !== "therapist") {
    redirect({ href: "/dashboard", locale });
    return null;
  }
  // 2FA is mandatory for therapist accounts (CLAUDE.md).
  if (!account.user.twoFactorEnabled) {
    redirect({ href: "/security", locale });
    return null;
  }
  if (account.role !== "therapist") {
    redirect({ href: "/onboarding/therapist", locale });
    return null;
  }

  const res = await apiFetch<{ clients: TherapistClient[] }>("/api/v1/therapist/clients");
  const clients = res.ok ? res.clients : [];
  const t = await getTranslations("Progress");

  return (
    <main className="min-h-dvh bg-canvas text-ink">
      <section className="mx-auto w-full max-w-3xl px-5 py-10 sm:px-8">
        <div className="flex items-center justify-between">
          <h1 className="display text-2xl font-semibold">{t("clientsHeading")}</h1>
          <Link href="/dashboard" className="text-sm font-medium text-brand hover:underline">
            {t("backToDashboard")}
          </Link>
        </div>
        {clients.length === 0 ? (
          <p className="mt-8 text-mist">{t("noClients")}</p>
        ) : (
          <ul className="mt-8 space-y-3">
            {clients.map((c) => (
              <li
                key={c.clientId}
                className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-line bg-surface p-4"
              >
                <span className="font-medium">{c.name}</span>
                {c.sharing ? (
                  <Link
                    href={`/clients/${c.clientId}`}
                    className="rounded-full border border-line px-5 py-1.5 text-sm font-medium transition hover:bg-canvas"
                  >
                    {t("viewProgress")}
                  </Link>
                ) : (
                  <span className="text-sm text-mist">{t("notShared")}</span>
                )}
              </li>
            ))}
          </ul>
        )}
      </section>
    </main>
  );
}
