"use client";

import { dateFormatter } from "@/lib/dates";
import { useState, useTransition } from "react";
import { useLocale, useTranslations } from "next-intl";
import { useRouter } from "@/i18n/navigation";
import { apiFetch } from "@/lib/api";
import { formatGiftCode } from "../gift-codes";

export type GiftCodeRow = {
  id: string;
  code: string;
  amountCents: number;
  remainingCents: number;
  currency: string;
  recipientEmail: string | null;
  note: string | null;
  status: "active" | "void";
  expiresAt: string | null;
  createdAt: string;
};

type Props = {
  codes: GiftCodeRow[];
  /** currencies therapists are actually priced in, first one preselected */
  currencies: string[];
};

/**
 * Admin issuance for gift codes. Minting one spends platform money, so it
 * stays a deliberate, manual act — the same rule the vetting steps follow.
 * The code is shown once, right after it is created, for the admin to pass
 * on; it is a bearer credential and is never logged.
 */
export function GiftCodeAdmin({ codes, currencies }: Props) {
  const t = useTranslations("Admin");
  const locale = useLocale();
  const router = useRouter();
  const [amount, setAmount] = useState("50");
  const [currency, setCurrency] = useState(currencies[0] ?? "USD");
  const [recipientEmail, setRecipientEmail] = useState("");
  const [note, setNote] = useState("");
  const [expiresOn, setExpiresOn] = useState("");
  const [issued, setIssued] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [pending, startTransition] = useTransition();

  const money = (cents: number, code: string) =>
    new Intl.NumberFormat(locale, {
      style: "currency",
      currency: code,
      maximumFractionDigits: cents % 100 === 0 ? 0 : 2,
    }).format(cents / 100);

  const date = (value: string) =>
    dateFormatter(locale, { dateStyle: "medium", timeZone: "UTC" }).format(
      new Date(value)
    );

  const submit = () => {
    setError(null);
    setIssued(null);
    // Whole currency units in the form; minor units everywhere else.
    const amountCents = Math.round(Number(amount) * 100);
    if (!Number.isFinite(amountCents) || amountCents <= 0) {
      setError(t("gift.invalidAmount"));
      return;
    }
    startTransition(async () => {
      const res = await apiFetch<{ code: string }>("/api/v1/admin/gift-codes", {
        method: "POST",
        json: {
          amountCents,
          currency,
          recipientEmail: recipientEmail.trim(),
          note: note.trim(),
          expiresOn,
        },
      });
      if (!res.ok) {
        setError(res.error === "unauthorized" ? t("gift.unauthorized") : t("gift.invalidAmount"));
        return;
      }
      setIssued(res.code);
      setRecipientEmail("");
      setNote("");
      setExpiresOn("");
      router.refresh();
    });
  };

  const revoke = (id: string) => {
    setError(null);
    startTransition(async () => {
      const res = await apiFetch(`/api/v1/admin/gift-codes/${encodeURIComponent(id)}/void`, {
        method: "POST",
      });
      if (!res.ok) setError(t("gift.unauthorized"));
      else router.refresh();
    });
  };

  const fieldClass =
    "mt-1 w-full rounded-card border border-line bg-canvas px-4 py-2 text-sm disabled:opacity-50";

  return (
    <section>
      <h1 className="display text-3xl font-semibold">{t("gift.heading")}</h1>
      <p className="mt-3 max-w-prose text-sm text-mist">{t("gift.note")}</p>

      <div className="mt-6 rounded-card bg-surface p-5 ring-1 ring-line">
        <div className="grid gap-4 sm:grid-cols-2">
          <label className="text-sm">
            <span className="font-medium">{t("gift.amount")}</span>
            <input
              type="number"
              min="1"
              step="1"
              inputMode="decimal"
              dir="ltr"
              value={amount}
              disabled={pending}
              onChange={(e) => setAmount(e.target.value)}
              className={fieldClass}
            />
          </label>
          <label className="text-sm">
            <span className="font-medium">{t("gift.currency")}</span>
            <select
              value={currency}
              disabled={pending}
              onChange={(e) => setCurrency(e.target.value)}
              className={fieldClass}
            >
              {currencies.map((c) => (
                <option key={c} value={c}>
                  {c}
                </option>
              ))}
            </select>
          </label>
          <label className="text-sm">
            <span className="font-medium">{t("gift.recipient")}</span>
            <input
              type="email"
              dir="ltr"
              autoComplete="off"
              placeholder={t("gift.recipientPlaceholder")}
              value={recipientEmail}
              disabled={pending}
              onChange={(e) => setRecipientEmail(e.target.value)}
              className={fieldClass}
            />
          </label>
          <label className="text-sm">
            <span className="font-medium">{t("gift.expiry")}</span>
            <input
              type="date"
              dir="ltr"
              value={expiresOn}
              disabled={pending}
              onChange={(e) => setExpiresOn(e.target.value)}
              className={fieldClass}
            />
          </label>
          <label className="text-sm sm:col-span-2">
            <span className="font-medium">{t("gift.label")}</span>
            <input
              type="text"
              maxLength={120}
              placeholder={t("gift.labelPlaceholder")}
              value={note}
              disabled={pending}
              onChange={(e) => setNote(e.target.value)}
              className={fieldClass}
            />
          </label>
        </div>

        <button
          type="button"
          onClick={submit}
          disabled={pending}
          className="mt-5 rounded-full bg-brand px-6 py-2.5 text-sm font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98] disabled:opacity-50"
        >
          {pending ? t("gift.issuing") : t("gift.issue")}
        </button>

        {issued && (
          <div className="mt-5 rounded-card bg-canvas p-4 ring-1 ring-brand/40">
            <p className="text-sm font-semibold">{t("gift.issuedOnce")}</p>
            <p className="mt-2 font-mono text-lg tracking-widest" dir="ltr">
              {issued}
            </p>
          </div>
        )}
        {error && (
          <p role="alert" className="mt-4 text-sm font-medium text-danger-ink">
            {error}
          </p>
        )}
      </div>

      <ul className="mt-6 grid gap-3">
        {codes.map((row) => (
          <li
            key={row.id}
            className="flex flex-wrap items-center justify-between gap-3 rounded-card bg-surface p-4 ring-1 ring-line"
          >
            <div>
              <p className="font-mono text-sm tracking-wider" dir="ltr">
                {formatGiftCode(row.code)}
              </p>
              <p className="mt-1 text-sm text-mist">
                {t("gift.balance", {
                  remaining: money(row.remainingCents, row.currency),
                  amount: money(row.amountCents, row.currency),
                })}
              </p>
              {row.note && <p className="mt-1 text-xs text-mist">{row.note}</p>}
              <p className="mt-1 text-xs text-mist" dir="ltr">
                {row.recipientEmail ?? t("gift.anyRecipient")}
                {row.expiresAt ? ` · ${t("gift.expiresOn", { date: date(row.expiresAt) })}` : ""}
              </p>
            </div>
            <div className="flex items-center gap-3">
              <span className="rounded-full bg-canvas px-3 py-1 text-xs font-semibold">
                {t(`gift.status.${row.status}`)}
              </span>
              {row.status === "active" && (
                <button
                  type="button"
                  onClick={() => revoke(row.id)}
                  disabled={pending}
                  className="text-sm font-medium text-danger-ink underline-offset-4 hover:underline disabled:opacity-50"
                >
                  {t("gift.void")}
                </button>
              )}
            </div>
          </li>
        ))}
      </ul>
      {codes.length === 0 && <p className="mt-6 text-sm text-mist">{t("gift.empty")}</p>}
    </section>
  );
}
