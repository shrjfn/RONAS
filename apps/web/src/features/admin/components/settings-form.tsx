"use client";

import { useState, useTransition } from "react";
import { useLocale, useTranslations } from "next-intl";
import { useRouter } from "@/i18n/navigation";
import { apiFetch } from "@/lib/api";
import { GATEWAY_IDS, type GatewayId } from "@/features/payments/types";
import { SECRET_KEYS, type AdminSettingsView, type SecretKey } from "../types";
import { Field, Notice, Panel, StatusPill } from "./admin-ui";
import { Dialog } from "./dialog";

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
  "payments.manual_details",
] as const;

/**
 * Edits the payment-gateway settings (roadmap section 8.1). Secrets are
 * write-only: the inputs start empty, and the page says only whether a value
 * is set and where it comes from. Only what changed is sent, so a value the
 * server environment supplies is never copied into the database by saving.
 */
export function AdminSettingsForm({ initial }: { initial: AdminSettingsView }) {
  const t = useTranslations("Admin.settings");
  const tPay = useTranslations("Payments");
  const tCommon = useTranslations("Common");
  const locale = useLocale();
  const router = useRouter();
  const [values, setValues] = useState<Settings>(initial.settings);
  const [secrets, setSecrets] = useState<Partial<Record<SecretKey, string>>>({});
  const [status, setStatus] = useState<"idle" | "saved" | "invalid" | "failed">("idle");
  const [clearing, setClearing] = useState<SecretKey | null>(null);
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

  const save = (event: React.FormEvent) => {
    event.preventDefault();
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

  const clearOverride = (key: SecretKey) => send({ [key]: "" }, () => setClearing(null));

  const enabledIds = GATEWAY_IDS.filter((id) => values[ENABLED_KEY[id]]);

  const secretField = (key: SecretKey) => {
    const name = SECRET_FIELD[key];
    const source = initial.secretSource[key];
    const id = `secret-${name}`;
    const isSet = initial.secretSet[key];
    return (
      <div key={key}>
        <Field id={id} label={t(`field.${name}`)}>
          <input
            id={id}
            type="password"
            dir="ltr"
            autoComplete="new-password"
            spellCheck={false}
            value={secrets[key] ?? ""}
            disabled={pending}
            placeholder={t("secretPlaceholder")}
            aria-describedby={`${id}-state`}
            onChange={(e) => {
              setStatus("idle");
              setSecrets((s) => ({ ...s, [key]: e.target.value }));
            }}
            className="input"
          />
        </Field>
        <div id={`${id}-state`} className="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-1">
          <StatusPill tone={isSet ? (source === "env" ? "info" : "success") : "neutral"}>
            {isSet ? (source === "env" ? t("secret.env") : t("secret.settings")) : t("secret.none")}
          </StatusPill>
          {source === "settings" && (
            <button
              type="button"
              disabled={pending}
              onClick={() => {
                setStatus("idle");
                setClearing(key);
              }}
              className="inline-flex min-h-11 items-center rounded-btn px-2 text-xs font-semibold text-brand-deep underline-offset-4 hover:underline disabled:opacity-50"
            >
              {t("secretClear")}
            </button>
          )}
        </div>
      </div>
    );
  };

  return (
    <div className="max-w-3xl space-y-6">
      {initial.testMode.length > 0 && (
        <div role="alert">
          <Notice tone="warning" title={t("testModeTitle")}>
            <div className="space-y-1">
              {initial.testMode.includes("stripe") && <p>{t("testModeStripe")}</p>}
              {initial.testMode.includes("paypal") && <p>{t("testModePaypal")}</p>}
            </div>
          </Notice>
        </div>
      )}

      <form onSubmit={save} className="space-y-6">
        <Panel id="settings-gateways" title={t("gatewaysHeading")} description={t("gatewaysNote")}>
          <fieldset>
            <legend className="sr-only">{t("gatewaysHeading")}</legend>
            <ul className="divide-y divide-line rounded-card border border-line">
              {GATEWAY_IDS.map((id) => {
                const on = values[ENABLED_KEY[id]] as boolean;
                return (
                  <li key={id}>
                    <label className="flex min-h-12 cursor-pointer items-center gap-3 px-4 py-2 text-sm">
                      <input
                        type="checkbox"
                        checked={on}
                        disabled={pending}
                        onChange={(e) => set(ENABLED_KEY[id], e.target.checked as never)}
                        className="size-4 shrink-0 accent-brand"
                      />
                      <span className="flex-1 font-medium text-ink">{t("enabled", { gateway: tPay(`gateway.${id}`) })}</span>
                      <StatusPill tone={on ? "success" : "neutral"}>{on ? t("stateOn") : t("stateOff")}</StatusPill>
                    </label>
                  </li>
                );
              })}
            </ul>
          </fieldset>
          <div className="mt-5 max-w-sm">
            <Field id="settings-default" label={t("defaultLabel")}>
              <select
                id="settings-default"
                value={values["gateways.default"]}
                disabled={pending}
                onChange={(e) => set("gateways.default", e.target.value as GatewayId)}
                className="input"
              >
                {GATEWAY_IDS.map((id) => (
                  <option key={id} value={id} disabled={!enabledIds.includes(id)}>
                    {tPay(`gateway.${id}`)}
                  </option>
                ))}
              </select>
            </Field>
          </div>
        </Panel>

        <Panel id="settings-stripe" title={tPay("gateway.stripe")} description={t("stripeNote")}>
          <div className="grid gap-5 sm:grid-cols-2">
            {secretField("gateways.stripe.secret_key")}
            {secretField("gateways.stripe.webhook_secret")}
          </div>
        </Panel>

        <Panel id="settings-paypal" title={tPay("gateway.paypal")} description={t("paypalNote")}>
          <div className="grid gap-5 sm:grid-cols-2">
            <Field id="settings-paypal-client" label={t("field.paypalClientId")}>
              <input
                id="settings-paypal-client"
                type="text"
                dir="ltr"
                autoComplete="off"
                spellCheck={false}
                value={values["gateways.paypal.client_id"]}
                disabled={pending}
                onChange={(e) => set("gateways.paypal.client_id", e.target.value)}
                className="input"
              />
            </Field>
            <Field id="settings-paypal-env" label={t("field.paypalEnv")}>
              <select
                id="settings-paypal-env"
                value={values["gateways.paypal.env"]}
                disabled={pending}
                onChange={(e) => set("gateways.paypal.env", e.target.value as "sandbox" | "live")}
                className="input"
              >
                <option value="sandbox">{t("env.sandbox")}</option>
                <option value="live">{t("env.live")}</option>
              </select>
            </Field>
            {secretField("gateways.paypal.client_secret")}
            {secretField("gateways.paypal.webhook_id")}
          </div>
        </Panel>

        <Panel id="settings-manual" title={tPay("gateway.manual")} description={t("manualNote")}>
          <div className="space-y-5">
            <div className="max-w-sm">
              <Field id="settings-manual-email" label={t("field.manualEmail")}>
                <input
                  id="settings-manual-email"
                  type="email"
                  dir="ltr"
                  autoComplete="off"
                  value={values["payments.manual_email"]}
                  disabled={pending}
                  onChange={(e) => set("payments.manual_email", e.target.value)}
                  className="input"
                />
              </Field>
            </div>
            <Field id="settings-manual-details" label={t("field.manualDetails")} help={t("manualDetailsHelp")}>
              <textarea
                id="settings-manual-details"
                rows={5}
                maxLength={1000}
                value={values["payments.manual_details"]}
                disabled={pending}
                aria-describedby="settings-manual-details-help"
                onChange={(e) => set("payments.manual_details", e.target.value)}
                className="input"
              />
            </Field>
          </div>
        </Panel>

        <div className="card sticky bottom-4 z-10 flex flex-wrap items-center justify-between gap-3 px-5 py-3 shadow-lg sm:px-6">
          <div className="min-w-0 flex-1 text-sm">
            {status === "saved" && (
              <p role="status" className="font-medium text-success-ink">
                {t("saved")}
              </p>
            )}
            {(status === "invalid" || status === "failed") && (
              <p role="alert" className="font-medium text-danger-ink">
                {status === "invalid" ? t("invalid") : t("failed")}
              </p>
            )}
            {status === "idle" && <p className="text-mist">{t("saveHint")}</p>}
          </div>
          <button
            type="submit"
            disabled={pending}
            className="btn btn-primary min-h-11 px-6 text-sm disabled:opacity-50"
          >
            {pending ? t("saving") : t("save")}
          </button>
        </div>
      </form>

      <Panel id="settings-owed" title={t("owedHeading")} description={t("owedNote")}>
        {initial.owed.length === 0 ? (
          <p className="text-sm text-mist">{t("owedNone")}</p>
        ) : (
          <ul className="divide-y divide-line text-sm">
            {initial.owed.map((row) => (
              <li key={row.currency} className="flex items-center justify-between gap-4 py-2.5 first:pt-0 last:pb-0">
                <span className="font-mono text-xs text-mist" dir="ltr">
                  {row.currency}
                </span>
                <span className="display text-lg font-semibold tabular-nums text-ink">
                  {money(row.cents, row.currency)}
                </span>
              </li>
            ))}
          </ul>
        )}
      </Panel>

      {clearing && (
        <Dialog
          title={t("clearTitle")}
          description={t("clearBody")}
          size="sm"
          onClose={() => setClearing(null)}
          footer={
            <>
              <button type="button" onClick={() => setClearing(null)} className="btn btn-secondary min-h-11 px-4 text-sm">
                {tCommon("cancel")}
              </button>
              <button
                type="button"
                disabled={pending}
                onClick={() => clearOverride(clearing)}
                className="btn btn-primary min-h-11 px-4 text-sm disabled:opacity-50"
              >
                {pending ? t("saving") : t("secretClear")}
              </button>
            </>
          }
        >
          {(status === "invalid" || status === "failed") && (
            <Notice tone="danger" role="alert">
              {status === "invalid" ? t("invalid") : t("failed")}
            </Notice>
          )}
          <p className="text-sm font-semibold text-ink">{t(`field.${SECRET_FIELD[clearing]}`)}</p>
        </Dialog>
      )}
    </div>
  );
}
