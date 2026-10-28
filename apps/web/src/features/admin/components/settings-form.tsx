"use client";

import { useState, useTransition } from "react";
import { useLocale, useTranslations } from "next-intl";
import { useRouter } from "@/i18n/navigation";
import { apiFetch } from "@/lib/api";
import { GATEWAY_IDS, type GatewayId } from "@/features/payments/types";
import { SECRET_KEYS, type AdminSettingsView, type SecretKey } from "../types";

type Settings = AdminSettingsView["settings"];

const SECRET_FIELD: Record<SecretKey, string> = {
  "gateways.stripe.secret_key": "stripeSecretKey",
  "gateways.stripe.webhook_secret": "stripeWebhookSecret",
  "gateways.paypal.client_secret": "paypalClientSecret",
  "gateways.paypal.webhook_id": "paypalWebhookId",
};

const ENABLED_KEY: Record<GatewayId, keyof Settings> = {
  stripe: "gateways.stripe.enabled",
  paypal: "gateways.paypal.enabled",
  manual: "gateways.manual.enabled",
};

const TEXT_KEYS = [
  "gateways.paypal.client_id",
  "payments.manual_email",
  "payments.manual_whatsapp",
  "payments.manual_details",
] as const;

const fieldClass =
  "mt-1 w-full rounded-card border border-line bg-canvas px-4 py-2 text-sm disabled:opacity-50";

/**
 * Edits the payment-gateway settings (roadmap section 8.1). Secrets are
 * write-only: the inputs start empty, and the page says only whether a value
 * is set and where it comes from. Only what changed is sent, so a value the
 * server environment supplies is never copied into the database by saving.
 */
export function AdminSettingsForm({ initial }: { initial: AdminSettingsView }) {
  const t = useTranslations("Admin.settings");
  const tPay = useTranslations("Payments");
  const locale = useLocale();
  const router = useRouter();
  const [values, setValues] = useState<Settings>(initial.settings);
  const [secrets, setSecrets] = useState<Partial<Record<SecretKey, string>>>({});
  const [status, setStatus] = useState<"idle" | "saved" | "invalid" | "failed">("idle");
  const [pending, startTransition] = useTransition();

  const set = <K extends keyof Settings>(key: K, value: Settings[K]) => {
    setStatus("idle");
    setValues((v) => ({ ...v, [key]: value }));
  };

  const money = (cents: number, currency: string) =>
    new Intl.NumberFormat(locale, {
      style: "currency",
      currency,
      maximumFractionDigits: cents % 100 === 0 ? 0 : 2,
    }).format(cents / 100);

  const send = (patch: Record<string, string | boolean>, after?: () => void) => {
    startTransition(async () => {
      const res = await apiFetch("/api/v1/admin/settings", { method: "PUT", json: patch });
      if (!res.ok) {
        setStatus(res.error === "invalid" ? "invalid" : "failed");
        return;
      }
      setStatus("saved");
      after?.();
      router.refresh();
    });
  };

  const save = () => {
    const patch: Record<string, string | boolean> = {};
    for (const id of GATEWAY_IDS) {
      const key = ENABLED_KEY[id];
      if (values[key] !== initial.settings[key]) patch[key] = values[key];
    }
    if (values["gateways.default"] !== initial.settings["gateways.default"]) {
      patch["gateways.default"] = values["gateways.default"];
    }
    if (values["gateways.paypal.env"] !== initial.settings["gateways.paypal.env"]) {
      patch["gateways.paypal.env"] = values["gateways.paypal.env"];
    }
    for (const key of TEXT_KEYS) {
      if (values[key] !== initial.settings[key]) patch[key] = values[key];
    }
    for (const key of SECRET_KEYS) {
      const typed = secrets[key]?.trim();
      if (typed) patch[key] = typed;
    }
    if (Object.keys(patch).length === 0) {
      setStatus("saved");
      return;
    }
    send(patch, () => setSecrets({}));
  };

  const clearOverride = (key: SecretKey) => send({ [key]: "" });

  const enabledIds = GATEWAY_IDS.filter((id) => values[ENABLED_KEY[id]]);

  const secretField = (key: SecretKey) => {
    const name = SECRET_FIELD[key];
    const source = initial.secretSource[key];
    return (
      <div className="text-sm" key={key}>
        <label htmlFor={`secret-${name}`} className="font-medium">
          {t(`field.${name}`)}
        </label>
        <input
          id={`secret-${name}`}
          type="password"
          dir="ltr"
          autoComplete="new-password"
          spellCheck={false}
          value={secrets[key] ?? ""}
          disabled={pending}
          placeholder={t("secretPlaceholder")}
          onChange={(e) => {
            setStatus("idle");
            setSecrets((s) => ({ ...s, [key]: e.target.value }));
          }}
          className={fieldClass}
        />
        <p className="mt-1 text-xs text-mist">
          {initial.secretSet[key]
            ? source === "env"
              ? t("secret.env")
              : t("secret.settings")
            : t("secret.none")}
          {source === "settings" && (
            <>
              {" · "}
              <button
                type="button"
                disabled={pending}
                onClick={() => clearOverride(key)}
                className="font-medium text-brand underline-offset-4 hover:underline disabled:opacity-50"
              >
                {t("secretClear")}
              </button>
            </>
          )}
        </p>
      </div>
    );
  };

  const card = "mt-6 rounded-card bg-surface p-5 ring-1 ring-line";

  return (
    <section>
      <h1 className="display text-3xl font-semibold">{t("heading")}</h1>
      <p className="mt-3 max-w-prose text-sm text-mist">{t("note")}</p>

      <div className={card}>
        <h2 className="text-lg font-semibold">{t("gatewaysHeading")}</h2>
        <p className="mt-1 text-sm text-mist">{t("gatewaysNote")}</p>
        <div className="mt-4 grid gap-3">
          {GATEWAY_IDS.map((id) => (
            <label key={id} className="flex items-center gap-3 text-sm">
              <input
                type="checkbox"
                checked={values[ENABLED_KEY[id]] as boolean}
                disabled={pending}
                onChange={(e) => set(ENABLED_KEY[id], e.target.checked as never)}
                className="size-4 shrink-0 accent-[var(--color-brand)]"
              />
              <span className="font-medium">{t("enabled", { gateway: tPay(`gateway.${id}`) })}</span>
            </label>
          ))}
        </div>
        <label className="mt-5 block text-sm">
          <span className="font-medium">{t("defaultLabel")}</span>
          <select
            value={values["gateways.default"]}
            disabled={pending}
            onChange={(e) => set("gateways.default", e.target.value as GatewayId)}
            className={fieldClass}
          >
            {GATEWAY_IDS.map((id) => (
              <option key={id} value={id} disabled={!enabledIds.includes(id)}>
                {tPay(`gateway.${id}`)}
              </option>
            ))}
          </select>
        </label>
      </div>

      <div className={card}>
        <h2 className="text-lg font-semibold">{tPay("gateway.stripe")}</h2>
        <div className="mt-4 grid gap-4 sm:grid-cols-2">
          {secretField("gateways.stripe.secret_key")}
          {secretField("gateways.stripe.webhook_secret")}
        </div>
      </div>

      <div className={card}>
        <h2 className="text-lg font-semibold">{tPay("gateway.paypal")}</h2>
        <div className="mt-4 grid gap-4 sm:grid-cols-2">
          <label className="text-sm">
            <span className="font-medium">{t("field.paypalClientId")}</span>
            <input
              type="text"
              dir="ltr"
              autoComplete="off"
              spellCheck={false}
              value={values["gateways.paypal.client_id"]}
              disabled={pending}
              onChange={(e) => set("gateways.paypal.client_id", e.target.value)}
              className={fieldClass}
            />
          </label>
          <label className="text-sm">
            <span className="font-medium">{t("field.paypalEnv")}</span>
            <select
              value={values["gateways.paypal.env"]}
              disabled={pending}
              onChange={(e) => set("gateways.paypal.env", e.target.value as "sandbox" | "live")}
              className={fieldClass}
            >
              <option value="sandbox">{t("env.sandbox")}</option>
              <option value="live">{t("env.live")}</option>
            </select>
          </label>
          {secretField("gateways.paypal.client_secret")}
          {secretField("gateways.paypal.webhook_id")}
        </div>
      </div>

      <div className={card}>
        <h2 className="text-lg font-semibold">{tPay("gateway.manual")}</h2>
        <div className="mt-4 grid gap-4 sm:grid-cols-2">
          <label className="text-sm">
            <span className="font-medium">{t("field.manualEmail")}</span>
            <input
              type="email"
              dir="ltr"
              autoComplete="off"
              value={values["payments.manual_email"]}
              disabled={pending}
              onChange={(e) => set("payments.manual_email", e.target.value)}
              className={fieldClass}
            />
          </label>
          <label className="text-sm">
            <span className="font-medium">{t("field.manualWhatsapp")}</span>
            <input
              type="text"
              dir="ltr"
              inputMode="tel"
              autoComplete="off"
              value={values["payments.manual_whatsapp"]}
              disabled={pending}
              onChange={(e) => set("payments.manual_whatsapp", e.target.value)}
              className={fieldClass}
            />
          </label>
          <label className="text-sm sm:col-span-2">
            <span className="font-medium">{t("field.manualDetails")}</span>
            <textarea
              rows={4}
              maxLength={1000}
              value={values["payments.manual_details"]}
              disabled={pending}
              onChange={(e) => set("payments.manual_details", e.target.value)}
              className={fieldClass}
            />
          </label>
        </div>
      </div>

      <div className={card}>
        <h2 className="text-lg font-semibold">{t("owedHeading")}</h2>
        <p className="mt-1 text-sm text-mist">{t("owedNote")}</p>
        {initial.owed.length === 0 ? (
          <p className="mt-3 text-sm">{t("owedNone")}</p>
        ) : (
          <ul className="mt-3 grid gap-1 text-sm">
            {initial.owed.map((row) => (
              <li key={row.currency} className="font-medium">
                {money(row.cents, row.currency)}
              </li>
            ))}
          </ul>
        )}
      </div>

      <button
        type="button"
        onClick={save}
        disabled={pending}
        className="mt-6 rounded-full bg-brand px-8 py-3 font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98] disabled:opacity-50"
      >
        {pending ? t("saving") : t("save")}
      </button>
      {status === "saved" && (
        <p role="status" className="mt-4 text-sm font-medium">
          {t("saved")}
        </p>
      )}
      {(status === "invalid" || status === "failed") && (
        <p role="alert" className="mt-4 text-sm font-medium text-danger-ink">
          {status === "invalid" ? t("invalid") : t("failed")}
        </p>
      )}
    </section>
  );
}
