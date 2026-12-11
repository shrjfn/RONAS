"use client";

import { useState, useTransition } from "react";
import { useLocale, useTranslations } from "next-intl";
import { apiFetch } from "@/lib/api";
import type { GiftPreview } from "../types";
import { formatGiftCode, GIFT_CODE_LENGTH } from "../gift-codes";

type Props = {
  /** the credit currently applied to this checkout, or null */
  applied: GiftPreview | null;
  onChange: (preview: GiftPreview | null) => void;
  disabled?: boolean;
};

/**
 * Redeem a gift code at checkout. The field only ever sends the code: what
 * it is worth against this session is priced on the server, so the amount
 * shown here is the amount that will actually be applied.
 */
export function GiftCodeField({ applied, onChange, disabled = false }: Props) {
  const t = useTranslations("GiftCode");
  const locale = useLocale();
  const [code, setCode] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [pending, startTransition] = useTransition();

  const money = (cents: number, currency: string) =>
    new Intl.NumberFormat(locale, {
      style: "currency",
      currency,
      maximumFractionDigits: cents % 100 === 0 ? 0 : 2,
    }).format(cents / 100);

  const apply = () => {
    if (!code.trim() || pending) return;
    setError(null);
    startTransition(async () => {
      const res = await apiFetch<{ preview: GiftPreview }>("/api/v1/gift-codes/preview", {
        method: "POST",
        json: { code },
      });
      if (!res.ok) {
        onChange(null);
        // Every rejection reason has its own message; anything else (an
        // expired session, a missing profile) reads as a generic failure.
        setError(
          ["not_found", "void", "expired", "spent", "currency", "recipient", "too_small", "already_covered", "too_many"].includes(
            res.error
          )
            ? t(`error.${res.error}`)
            : t("error.generic")
        );
        return;
      }
      setCode("");
      onChange(res.preview);
    });
  };

  const remove = () => {
    setError(null);
    setCode("");
    onChange(null);
  };

  if (applied) {
    return (
      <div className="rounded-3xl bg-surface p-6 ring-1 ring-brand/40">
        <p className="text-sm font-semibold">
          {t("appliedAmount", { credit: money(applied.creditCents, applied.currency) })}
        </p>
        <p className="mt-1 text-sm text-mist">
          {applied.chargeCents === 0
            ? t("coversAll")
            : t("payRest", { charge: money(applied.chargeCents, applied.currency) })}
        </p>
        <p className="mt-2 font-mono text-xs tracking-wider text-mist" dir="ltr">
          {formatGiftCode(applied.code)}
        </p>
        <button
          type="button"
          onClick={remove}
          disabled={disabled}
          className="mt-4 text-sm font-medium text-brand underline-offset-4 hover:underline disabled:opacity-50"
        >
          {t("remove")}
        </button>
      </div>
    );
  }

  return (
    <div className="rounded-3xl bg-surface p-6 ring-1 ring-line">
      <label htmlFor="gift-code" className="text-sm font-semibold">
        {t("label")}
      </label>
      <p className="mt-1 text-sm text-mist">{t("hint")}</p>
      <div className="mt-4 flex flex-wrap items-center gap-3">
        <input
          id="gift-code"
          name="gift-code"
          type="text"
          value={code}
          // A code is Latin letters and digits whichever way the page reads.
          dir="ltr"
          inputMode="text"
          autoComplete="off"
          spellCheck={false}
          maxLength={GIFT_CODE_LENGTH + 4}
          placeholder={t("placeholder")}
          disabled={disabled || pending}
          onChange={(e) => setCode(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter") {
              e.preventDefault();
              apply();
            }
          }}
          className="min-w-[12rem] flex-1 rounded-full border border-line bg-canvas px-5 py-2.5 font-mono uppercase tracking-wider placeholder:font-sans placeholder:tracking-normal placeholder:text-mist/60 disabled:opacity-50"
        />
        <button
          type="button"
          onClick={apply}
          disabled={disabled || pending || code.trim().length === 0}
          className="rounded-full border border-line px-6 py-2.5 text-sm font-semibold transition hover:bg-canvas active:scale-[0.98] disabled:opacity-50"
        >
          {pending ? t("applying") : t("apply")}
        </button>
      </div>
      {error && (
        <p role="alert" className="mt-3 text-sm font-medium text-red-700">
          {error}
        </p>
      )}
    </div>
  );
}
