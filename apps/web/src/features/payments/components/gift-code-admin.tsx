"use client";

import { dateFormatter } from "@/lib/dates";
import { useState, useTransition } from "react";
import { useLocale, useTranslations } from "next-intl";
import { useRouter } from "@/i18n/navigation";
import { apiFetch } from "@/lib/api";
import { formatGiftCode } from "../gift-codes";
import { Field, Notice, Panel, StatusPill, TableMessageRow, TableShell } from "@/features/admin/components/admin-ui";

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

  return (
    <div className="space-y-6">
      <Panel title={t("gift.issueHeading")} description={t("gift.note")}>
        <div className="grid gap-4 sm:grid-cols-2">
          <Field id="gift-amount" label={t("gift.amount")}>
            <input
              id="gift-amount"
              type="number"
              min="1"
              step="1"
              inputMode="decimal"
              dir="ltr"
              value={amount}
              disabled={pending}
              onChange={(e) => setAmount(e.target.value)}
              className="input"
            />
          </Field>
          <Field id="gift-currency" label={t("gift.currency")}>
            <select
              id="gift-currency"
              value={currency}
              disabled={pending}
              onChange={(e) => setCurrency(e.target.value)}
              className="input"
            >
              {currencies.map((c) => (
                <option key={c} value={c}>
                  {c}
                </option>
              ))}
            </select>
          </Field>
          <Field id="gift-recipient" label={t("gift.recipient")}>
            <input
              id="gift-recipient"
              type="email"
              dir="ltr"
              autoComplete="off"
              placeholder={t("gift.recipientPlaceholder")}
              value={recipientEmail}
              disabled={pending}
              onChange={(e) => setRecipientEmail(e.target.value)}
              className="input"
            />
          </Field>
          <Field id="gift-expiry" label={t("gift.expiry")}>
            <input
              id="gift-expiry"
              type="date"
              dir="ltr"
              value={expiresOn}
              disabled={pending}
              onChange={(e) => setExpiresOn(e.target.value)}
              className="input"
            />
          </Field>
          <div className="sm:col-span-2">
            <Field id="gift-label" label={t("gift.label")}>
              <input
                id="gift-label"
                type="text"
                maxLength={120}
                placeholder={t("gift.labelPlaceholder")}
                value={note}
                disabled={pending}
                onChange={(e) => setNote(e.target.value)}
                className="input"
              />
            </Field>
          </div>
        </div>

        <div className="mt-5 flex justify-end">
          <button
            type="button"
            onClick={submit}
            disabled={pending}
            className="btn btn-primary px-5 py-2 text-sm disabled:opacity-50"
          >
            {pending ? t("gift.issuing") : t("gift.issue")}
          </button>
        </div>

        {issued && (
          <div className="mt-5" role="status">
            <Notice tone="success" title={t("gift.issuedOnce")}>
              <p className="font-mono text-lg tracking-widest text-ink" dir="ltr">
                {issued}
              </p>
            </Notice>
          </div>
        )}
        {error && (
          <div className="mt-4">
            <Notice tone="danger" role="alert">
              {error}
            </Notice>
          </div>
        )}
      </Panel>

      <TableShell caption={t("gift.heading")}>
        <thead>
          <tr>
            <th scope="col">{t("gift.codeColumn")}</th>
            <th scope="col">{t("gift.balanceColumn")}</th>
            <th scope="col">{t("gift.recipientColumn")}</th>
            <th scope="col">{t("gift.statusColumn")}</th>
            <th scope="col" className="text-end">
              {t("gift.actionsColumn")}
            </th>
          </tr>
        </thead>
        <tbody>
          {codes.length === 0 ? (
            <TableMessageRow colSpan={5} title={t("gift.empty")} />
          ) : (
            codes.map((row) => (
              <tr key={row.id}>
                <td>
                  <p className="font-mono text-sm tracking-wider text-ink" dir="ltr">
                    {formatGiftCode(row.code)}
                  </p>
                  {row.note && <p className="mt-1 text-xs text-mist">{row.note}</p>}
                </td>
                <td className="tabular-nums">
                  {t("gift.balance", {
                    remaining: money(row.remainingCents, row.currency),
                    amount: money(row.amountCents, row.currency),
                  })}
                </td>
                <td>
                  <p className="text-sm text-ink" dir="ltr">
                    {row.recipientEmail ?? t("gift.anyRecipient")}
                  </p>
                  {row.expiresAt && (
                    <p className="mt-1 text-xs text-mist">{t("gift.expiresOn", { date: date(row.expiresAt) })}</p>
                  )}
                </td>
                <td>
                  <StatusPill tone={row.status === "active" ? "success" : "neutral"}>
                    {t(`gift.status.${row.status}`)}
                  </StatusPill>
                </td>
                <td className="text-end">
                  {row.status === "active" && (
                    <button
                      type="button"
                      onClick={() => revoke(row.id)}
                      disabled={pending}
                      className="inline-flex min-h-11 items-center rounded-btn px-3 text-xs font-semibold text-danger-ink transition-colors hover:bg-canvas disabled:opacity-50"
                    >
                      {t("gift.void")}
                    </button>
                  )}
                </td>
              </tr>
            ))
          )}
        </tbody>
      </TableShell>
    </div>
  );
}
