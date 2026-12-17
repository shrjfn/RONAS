"use client";

import { useState, useTransition } from "react";
import { useLocale, useTranslations } from "next-intl";
import { useRouter } from "@/i18n/navigation";
import { apiFetch } from "@/lib/api";
import type { MatchCandidate } from "../types";

/**
 * The matches list. Every card has one action, "Book": it makes that therapist
 * the client's therapist and opens the booking page in the same click, so
 * there is no separate choose step and no card is ever locked. Switching is
 * just booking with someone else. The client's current therapist is pinned
 * first; the matches keep the ranking order, and the approved therapists
 * outside the match who have open time (`others`) follow in their own section.
 */
export function MatchList({
  matches,
  others = [],
  selectedTherapistId,
  intro = false,
}: {
  matches: MatchCandidate[];
  others?: MatchCandidate[];
  selectedTherapistId: string | null;
  /** the client's free intro session is still theirs to book */
  intro?: boolean;
}) {
  const t = useTranslations("Matching");
  const router = useRouter();
  const [pending, startTransition] = useTransition();
  const [busyId, setBusyId] = useState<string | null>(null);
  const [failedId, setFailedId] = useState<string | null>(null);

  if (matches.length === 0 && others.length === 0) {
    return <p className="max-w-prose text-mist">{t("empty")}</p>;
  }

  const selected = [...matches, ...others].find((m) => m.therapistId === selectedTherapistId);
  const notSelected = (m: MatchCandidate) => m.therapistId !== selectedTherapistId;
  const top = selected ? [selected, ...matches.filter(notSelected)] : matches;
  const rest = others.filter(notSelected);
  const bookHref = intro ? "/book/intro" : "/book";

  const book = (therapistId: string) => {
    setBusyId(therapistId);
    setFailedId(null);
    startTransition(async () => {
      if (therapistId !== selectedTherapistId) {
        const res = await apiFetch("/api/v1/matches/selection", {
          method: "POST",
          json: { therapistId },
        });
        if (!res.ok) {
          setFailedId(therapistId);
          setBusyId(null);
          router.refresh();
          return;
        }
      }
      router.push(bookHref);
    });
  };

  const card = (m: MatchCandidate, primary: boolean) => (
    <MatchCard
      key={m.therapistId}
      match={m}
      badge={
        m.therapistId === selectedTherapistId
          ? t("selectedBadge")
          : !selectedTherapistId && m.therapistId === matches[0]?.therapistId
            ? t("bestBadge")
            : null
      }
      selected={m.therapistId === selectedTherapistId}
      primary={primary}
      intro={intro}
      disabled={pending}
      busy={pending && busyId === m.therapistId}
      failed={failedId === m.therapistId}
      onBook={() => book(m.therapistId)}
    />
  );

  return (
    <div className="grid gap-10">
      {top.length > 0 ? (
        <ol className="grid gap-4">{top.map((m, i) => card(m, i === 0))}</ol>
      ) : (
        <p className="max-w-prose text-mist">{t("emptyWithOthers")}</p>
      )}
      {rest.length > 0 && (
        <section aria-labelledby="match-others-heading">
          <h2 id="match-others-heading" className="text-lg font-semibold">
            {t("othersHeading")}
          </h2>
          <p className="mt-1 max-w-prose text-sm text-mist">{t("othersNote")}</p>
          <ol className="mt-4 grid gap-4">
            {rest.map((m, i) => card(m, top.length === 0 && i === 0))}
          </ol>
        </section>
      )}
    </div>
  );
}

function MatchCard({
  match: m,
  badge,
  selected,
  primary,
  intro,
  disabled,
  busy,
  failed,
  onBook,
}: {
  match: MatchCandidate;
  badge: string | null;
  selected: boolean;
  primary: boolean;
  intro: boolean;
  disabled: boolean;
  busy: boolean;
  failed: boolean;
  onBook: () => void;
}) {
  const t = useTranslations("Matching");
  const tOnboarding = useTranslations("Onboarding");
  const locale = useLocale();
  const isFa = locale === "fa";
  const name = (isFa && m.nameFa) || m.name;
  const headline = (isFa && m.headlineFa) || m.headline;
  const bio = (isFa && m.bioFa) || m.bio;
  const errorId = `match-error-${m.therapistId}`;
  const price = new Intl.NumberFormat(locale, {
    style: "currency",
    currency: m.currency,
    maximumFractionDigits: 0,
  }).format(m.sessionPriceCents / 100);
  const approaches = (m.approaches ?? []).filter((a) => tOnboarding.has(`approaches.${a}.label`));

  return (
    <li className={`card p-6 sm:p-8 ${selected ? "border-brand ring-1 ring-brand" : "card-hover"}`}>
      {badge && <span className="eyebrow">{badge}</span>}
      <div className="mt-1 flex flex-wrap items-baseline justify-between gap-2">
        <h3 className="text-xl font-semibold">{name}</h3>
        <span className="display text-lg font-semibold text-brand">{t("perSession", { price })}</span>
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
      {approaches.length > 0 && (
        <details className="mt-4 max-w-prose text-sm">
          <summary className="cursor-pointer font-medium text-ink">
            {t("approachesHeading")}:{" "}
            <span className="font-normal text-mist">
              {approaches.map((a) => tOnboarding(`approaches.${a}.label`)).join(t("listSeparator"))}
            </span>
          </summary>
          <dl className="mt-2 space-y-2">
            {approaches.map((a) => (
              <div key={a}>
                <dt className="font-medium">{tOnboarding(`approaches.${a}.label`)}</dt>
                <dd className="text-mist">{tOnboarding(`approaches.${a}.detail`)}</dd>
              </div>
            ))}
          </dl>
        </details>
      )}
      <div className="mt-6">
        {/* The free intro is what this client claimed at the offer step, so
            it's what every card offers to book. */}
        <button
          type="button"
          disabled={disabled}
          aria-busy={busy}
          aria-describedby={failed ? errorId : undefined}
          onClick={onBook}
          className={`btn min-h-11 px-6 py-2.5 text-sm disabled:opacity-50 ${
            primary ? "btn-primary" : "btn-outline"
          }`}
        >
          {busy ? t("opening") : intro ? t("bookIntroWith", { name }) : t("bookWith", { name })}
        </button>
        {failed && (
          <p id={errorId} role="alert" className="mt-3 text-sm font-medium text-danger-ink">
            {t("selectError")}
          </p>
        )}
      </div>
    </li>
  );
}
