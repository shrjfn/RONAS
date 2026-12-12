"use client";

import { useTransition } from "react";
import { useLocale, useTranslations } from "next-intl";
import { Link, useRouter } from "@/i18n/navigation";
import { apiFetch } from "@/lib/api";
import type { MatchCandidate } from "../types";

export function MatchList({
  matches,
  selectedTherapistId,
  intro = false,
}: {
  matches: MatchCandidate[];
  selectedTherapistId: string | null;
  /** the client's free intro session is still theirs to book */
  intro?: boolean;
}) {
  const t = useTranslations("Matching");
  const tOnboarding = useTranslations("Onboarding");
  const locale = useLocale();
  const router = useRouter();
  const [pending, startTransition] = useTransition();

  const price = (cents: number, currency: string) =>
    new Intl.NumberFormat(locale, { style: "currency", currency, maximumFractionDigits: 0 }).format(
      cents / 100
    );

  if (matches.length === 0) {
    return <p className="max-w-prose text-mist">{t("empty")}</p>;
  }

  return (
    <ol className="grid gap-4">
      {matches.map((m, i) => {
        const isSelected = m.therapistId === selectedTherapistId;
        const isBest = i === 0 && !selectedTherapistId;
        const isFa = locale === "fa";
        const name = (isFa && m.nameFa) || m.name;
        const headline = (isFa && m.headlineFa) || m.headline;
        const bio = (isFa && m.bioFa) || m.bio;
        return (
          <li
            key={m.therapistId}
            className={`rounded-3xl bg-surface p-6 ring-1 sm:p-8 ${
              isSelected ? "ring-2 ring-brand" : "ring-line"
            }`}
          >
            {(isBest || isSelected) && (
              <span className="eyebrow">{isSelected ? t("selectedBadge") : t("bestBadge")}</span>
            )}
            <div className="mt-1 flex flex-wrap items-baseline justify-between gap-2">
              <h2 className="text-xl font-semibold">{name}</h2>
              <span className="display text-lg font-semibold text-brand">
                {t("perSession", { price: price(m.sessionPriceCents, m.currency) })}
              </span>
            </div>
            {headline && <p className="mt-1 font-medium">{headline}</p>}
            {bio && <p className="mt-3 line-clamp-3 max-w-prose text-sm text-mist">{bio}</p>}
            <div className="mt-4 flex flex-wrap gap-1.5">
              {m.specialties.map((s) => (
                <span
                  key={s}
                  className={`rounded-full px-3 py-1 text-xs font-medium ${
                    m.sharedConcerns.includes(s) ? "bg-brand-soft" : "bg-canvas text-mist"
                  }`}
                >
                  {tOnboarding(`concerns.${s}`)}
                </span>
              ))}
              {m.dialects.map((d) => (
                <span key={d} className="rounded-full bg-canvas px-3 py-1 text-xs font-medium text-mist">
                  {tOnboarding(`dialects.${d}`)}
                </span>
              ))}
            </div>
            {/* How the therapist works, in plain words (audit F-44). */}
            {(m.approaches?.length ?? 0) > 0 && (
              <details className="mt-4 max-w-prose text-sm">
                <summary className="cursor-pointer font-medium text-ink">
                  {t("approachesHeading")}:{" "}
                  <span className="font-normal text-mist">
                    {m.approaches!
                      .filter((a) => tOnboarding.has(`approaches.${a}.label`))
                      .map((a) => tOnboarding(`approaches.${a}.label`))
                      .join(t("listSeparator"))}
                  </span>
                </summary>
                <dl className="mt-2 space-y-2">
                  {m.approaches!
                    .filter((a) => tOnboarding.has(`approaches.${a}.label`))
                    .map((a) => (
                      <div key={a}>
                        <dt className="font-medium">{tOnboarding(`approaches.${a}.label`)}</dt>
                        <dd className="text-mist">{tOnboarding(`approaches.${a}.detail`)}</dd>
                      </div>
                    ))}
                </dl>
              </details>
            )}
            <div className="mt-6 flex flex-wrap items-center gap-3">
              {isSelected ? (
                <>
                  {/* The free intro is what this client claimed at the offer
                      step, so it's what the card offers to book. */}
                  <Link
                    href={intro ? "/book/intro" : "/book"}
                    className="rounded-full bg-brand px-6 py-2.5 text-sm font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98]"
                  >
                    {intro ? t("bookIntroCta") : t("bookCta")}
                  </Link>
                  <button
                    type="button"
                    disabled={pending}
                    onClick={() =>
                      startTransition(async () => {
                        await apiFetch("/api/v1/matches/selection", { method: "DELETE" });
                        router.refresh();
                      })
                    }
                    className="rounded-full border border-line px-6 py-2.5 text-sm font-medium transition hover:bg-canvas active:scale-[0.98] disabled:opacity-50"
                  >
                    {t("rematch")}
                  </button>
                </>
              ) : (
                <button
                  type="button"
                  disabled={pending || !!selectedTherapistId}
                  onClick={() =>
                    startTransition(async () => {
                      await apiFetch("/api/v1/matches/selection", {
                        method: "POST",
                        json: { therapistId: m.therapistId },
                      });
                      router.refresh();
                    })
                  }
                  className="rounded-full bg-brand px-6 py-2.5 text-sm font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98] disabled:opacity-50"
                >
                  {t("select")}
                </button>
              )}
            </div>
          </li>
        );
      })}
    </ol>
  );
}
