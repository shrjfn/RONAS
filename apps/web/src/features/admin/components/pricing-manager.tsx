"use client";

import { useState, useTransition } from "react";
import { useLocale, useTranslations } from "next-intl";
import { useRouter } from "@/i18n/navigation";
import { apiFetch } from "@/lib/api";
import { IconCard } from "@/components/icons";
import type { AdminPlanView, AdminPricingView } from "../types";
import { Field, Notice, Panel, StatusPill, TableMessageRow, TableShell } from "./admin-ui";
import { Dialog } from "./dialog";

interface Props {
  initial: AdminPricingView;
}

/**
 * "12.5" → 1250: a decimal with at most two places as a whole number of
 * hundredths (minor units, or basis points from a percentage). Pure string
 * work, so no float ever touches the amount. Null when it is not such a number.
 */
function parseHundredths(raw: string): number | null {
  const m = /^\s*(\d{1,9})(?:[.,](\d{0,2}))?\s*$/.exec(raw);
  if (!m) return null;
  return Number(m[1]) * 100 + Number((m[2] ?? "").padEnd(2, "0"));
}

/** 1250 → "12.5": the inverse of parseHundredths, for a form's starting value. */
function formatHundredths(value: number): string {
  const whole = Math.trunc(value / 100);
  const frac = Math.abs(value % 100);
  if (frac === 0) return String(whole);
  return `${whole}.${String(frac).padStart(2, "0").replace(/0$/, "")}`;
}

type PlanForm = {
  name: string;
  nameFa: string;
  description: string;
  descriptionFa: string;
  price: string;
  sessionsCount: number;
  discountPercent: string;
  validityDays: number;
  active: boolean;
};

type TierForm = {
  sessionRate: string;
  platformFee: string;
  standardDiscount: string;
  standardMax: string;
  reducedDiscount: string;
  reducedMax: string;
  slidingDiscount: string;
  slidingMax: string;
};

const TIERS = ["standard", "reduced", "sliding"] as const;

export function AdminPricingManager({ initial }: Props) {
  const t = useTranslations("Admin.pricing");
  const locale = useLocale();
  const router = useRouter();

  const [data, setData] = useState<AdminPricingView>(initial);
  const [editingPlan, setEditingPlan] = useState<AdminPlanView | null>(null);
  const [modalValues, setModalValues] = useState<PlanForm | null>(null);
  const [planErrors, setPlanErrors] = useState<{ price?: boolean; discount?: boolean }>({});

  const [tierValues, setTierValues] = useState<TierForm>({
    sessionRate: formatHundredths(initial.sessionPriceCents),
    platformFee: formatHundredths(initial.platformFeeBps),
    standardDiscount: formatHundredths(initial.tierDiscounts["standard"] || 0),
    standardMax: formatHundredths(initial.tierMaxPrices["standard"] || 5000),
    reducedDiscount: formatHundredths(initial.tierDiscounts["reduced"] || 2000),
    reducedMax: formatHundredths(initial.tierMaxPrices["reduced"] || 4000),
    slidingDiscount: formatHundredths(initial.tierDiscounts["sliding"] || 4000),
    slidingMax: formatHundredths(initial.tierMaxPrices["sliding"] || 3000),
  });
  const [tierErrors, setTierErrors] = useState<Partial<Record<keyof TierForm, boolean>>>({});

  const [status, setStatus] = useState<"idle" | "saved" | "synced" | "error">("idle");
  const [errorMessage, setErrorMessage] = useState("");
  const [syncingId, setSyncingId] = useState<string | null>(null);
  const [syncingAll, setSyncingAll] = useState(false);
  const [pending, startTransition] = useTransition();

  const formatMoney = (cents: number, currency = "USD") =>
    new Intl.NumberFormat(locale, {
      style: "currency",
      currency,
      maximumFractionDigits: cents % 100 === 0 ? 0 : 2,
    }).format(cents / 100);
  const formatPercent = (bps: number) =>
    new Intl.NumberFormat(locale, { style: "percent", maximumFractionDigits: 2 }).format(bps / 10000);

  const replacePlans = (updated: AdminPlanView[]) =>
    setData((prev) => {
      const byId = new Map(updated.map((p) => [p.id, p]));
      const updateList = (list: AdminPlanView[]) => list.map((item) => byId.get(item.id) || item);
      return {
        ...prev,
        plans: updateList(prev.plans),
        packages: updateList(prev.packages),
        rates: updateList(prev.rates),
      };
    });

  const openEdit = (plan: AdminPlanView) => {
    setStatus("idle");
    setPlanErrors({});
    setEditingPlan(plan);
    setModalValues({
      name: plan.name,
      nameFa: plan.nameFa,
      description: plan.description,
      descriptionFa: plan.descriptionFa,
      price: formatHundredths(plan.priceCents),
      sessionsCount: plan.sessionsCount,
      discountPercent: formatHundredths(plan.discountBps),
      validityDays: plan.validityDays,
      active: plan.active,
    });
  };

  const handleSavePlan = (event: React.FormEvent) => {
    event.preventDefault();
    if (!editingPlan || !modalValues) return;
    const priceCents = parseHundredths(modalValues.price);
    const discountBps = parseHundredths(modalValues.discountPercent);
    const errors = {
      price: priceCents === null,
      discount: editingPlan.type === "package" && (discountBps === null || discountBps > 10000),
    };
    setPlanErrors(errors);
    if (errors.price || errors.discount || priceCents === null) return;
    setStatus("idle");
    startTransition(async () => {
      const patch = {
        name: modalValues.name,
        nameFa: modalValues.nameFa,
        description: modalValues.description,
        descriptionFa: modalValues.descriptionFa,
        priceCents,
        sessionsCount: modalValues.sessionsCount,
        discountBps: discountBps ?? editingPlan.discountBps,
        validityDays: modalValues.validityDays,
        active: modalValues.active,
      };

      const res = await apiFetch<{ ok: boolean; plan: AdminPlanView }>(
        `/api/v1/admin/pricing/plans/${editingPlan.id}`,
        { method: "PUT", json: patch }
      );

      if (!res.ok) {
        setStatus("error");
        setErrorMessage(t("saveError"));
        return;
      }

      replacePlans([res.plan]);
      setStatus("saved");
      setEditingPlan(null);
      router.refresh();
    });
  };

  const handleSyncPlan = (id: string) => {
    setStatus("idle");
    setSyncingId(id);
    startTransition(async () => {
      const res = await apiFetch<{ ok: boolean; plan: AdminPlanView }>(
        `/api/v1/admin/pricing/plans/${id}/sync`,
        { method: "POST" }
      );
      setSyncingId(null);

      if (!res.ok) {
        setStatus("error");
        setErrorMessage(t("syncError"));
        return;
      }

      replacePlans([res.plan]);
      setStatus("synced");
      router.refresh();
    });
  };

  const handleSyncAll = () => {
    setStatus("idle");
    setSyncingAll(true);
    startTransition(async () => {
      const res = await apiFetch<{ ok: boolean; plans: AdminPlanView[] }>(
        "/api/v1/admin/pricing/sync",
        { method: "POST" }
      );
      setSyncingAll(false);

      if (!res.ok) {
        setStatus("error");
        setErrorMessage(t("syncError"));
        return;
      }

      replacePlans(res.plans);
      setStatus("synced");
      router.refresh();
    });
  };

  const handleSaveTiers = (event: React.FormEvent) => {
    event.preventDefault();
    const parsed = Object.fromEntries(
      (Object.keys(tierValues) as (keyof TierForm)[]).map((key) => [key, parseHundredths(tierValues[key])])
    ) as Record<keyof TierForm, number | null>;
    const errors = Object.fromEntries(
      (Object.keys(parsed) as (keyof TierForm)[]).map((key) => [
        key,
        parsed[key] === null || (key.endsWith("Discount") && (parsed[key] ?? 0) > 10000),
      ])
    ) as Record<keyof TierForm, boolean>;
    setTierErrors(errors);
    if (Object.values(errors).some(Boolean)) return;
    const n = (key: keyof TierForm) => parsed[key] ?? 0;

    setStatus("idle");
    startTransition(async () => {
      const patch = {
        sessionPriceCents: n("sessionRate"),
        platformFeeBps: n("platformFee"),
        tierDiscounts: {
          standard: n("standardDiscount"),
          reduced: n("reducedDiscount"),
          sliding: n("slidingDiscount"),
        },
        tierMaxPrices: {
          standard: n("standardMax"),
          reduced: n("reducedMax"),
          sliding: n("slidingMax"),
        },
      };

      const res = await apiFetch<{ ok: boolean }>("/api/v1/admin/pricing/tiers", {
        method: "PUT",
        json: patch,
      });

      if (!res.ok) {
        setStatus("error");
        setErrorMessage(t("saveError"));
        return;
      }

      setStatus("saved");
      router.refresh();
    });
  };

  const setTier = (key: keyof TierForm, value: string) => {
    setTierErrors((e) => ({ ...e, [key]: false }));
    setTierValues((prev) => ({ ...prev, [key]: value }));
  };

  const tierInput = (key: keyof TierForm, label: string, opts: { max?: string; disabled?: boolean } = {}) => {
    const id = `tier-${key}`;
    const invalid = Boolean(tierErrors[key]);
    return (
      <Field id={id} label={label} error={invalid ? t("invalidNumber") : null}>
        <input
          id={id}
          type="number"
          inputMode="decimal"
          dir="ltr"
          min="0"
          max={opts.max}
          step="0.01"
          disabled={opts.disabled}
          value={tierValues[key]}
          onChange={(e) => setTier(key, e.target.value)}
          aria-invalid={invalid || undefined}
          aria-describedby={invalid ? `${id}-error` : undefined}
          className="input tabular-nums"
        />
      </Field>
    );
  };

  const planName = (p: AdminPlanView) => (locale === "fa" && p.nameFa ? p.nameFa : p.name);

  const planTable = (
    kind: "plans" | "packages",
    list: AdminPlanView[],
    details: (p: AdminPlanView) => string
  ) => (
    <TableShell
      caption={t(`sections.${kind}`)}
      toolbar={
        <div>
          <h2 className="display text-lg font-semibold text-ink">{t(`sections.${kind}`)}</h2>
          <p className="mt-1 text-sm text-mist">{t(`sections.${kind}Note`)}</p>
        </div>
      }
    >
      <thead>
        <tr>
          <th scope="col">{t("table.name")}</th>
          <th scope="col">{t("table.price")}</th>
          <th scope="col">{t("table.details")}</th>
          <th scope="col">{t("table.stripeStatus")}</th>
          <th scope="col">{t("table.status")}</th>
          <th scope="col" className="text-end">
            {t("table.actions")}
          </th>
        </tr>
      </thead>
      <tbody>
        {list.length === 0 ? (
          <TableMessageRow colSpan={6} title={t(`empty.${kind}`)} />
        ) : (
          list.map((p) => (
            <tr key={p.id}>
              <td>
                <p className="font-medium text-ink">{planName(p)}</p>
                <p className="font-mono text-xs text-mist" dir="ltr">
                  {p.key}
                </p>
              </td>
              <td className="whitespace-nowrap font-semibold tabular-nums text-ink">
                {formatMoney(p.priceCents, p.currency)}
                {p.interval && (
                  <span className="ms-1 text-xs font-normal text-mist">
                    {p.interval === "month" ? t("interval.month") : p.interval}
                  </span>
                )}
              </td>
              <td className="text-xs text-mist">{details(p)}</td>
              <td>
                {p.stripePriceId ? (
                  <div className="space-y-1">
                    <StatusPill tone="success">{t("status.synced")}</StatusPill>
                    <p className="font-mono text-xs text-mist" dir="ltr">
                      {p.stripePriceId}
                    </p>
                    {p.stripeProductId && (
                      <p className="text-xs text-mist">
                        <span>{t("table.product")} </span>
                        <span className="font-mono" dir="ltr">
                          {p.stripeProductId}
                        </span>
                      </p>
                    )}
                  </div>
                ) : (
                  <StatusPill tone="neutral">{t("status.unsynced")}</StatusPill>
                )}
              </td>
              <td>
                <StatusPill tone={p.active ? "success" : "neutral"}>
                  {p.active ? t("status.active") : t("status.inactive")}
                </StatusPill>
              </td>
              <td className="text-end">
                <div className="inline-flex flex-wrap items-center justify-end gap-1">
                  <RowAction onClick={() => openEdit(p)} label={t("actions.editItem", { name: planName(p) })}>
                    {t("actions.edit")}
                  </RowAction>
                  <RowAction
                    onClick={() => handleSyncPlan(p.id)}
                    disabled={pending || syncingId === p.id || !data.stripeConfigured}
                    label={t("actions.syncItem", { name: planName(p) })}
                  >
                    {syncingId === p.id ? t("actions.syncing") : t("actions.sync")}
                  </RowAction>
                </div>
              </td>
            </tr>
          ))
        )}
      </tbody>
    </TableShell>
  );

  const editing = editingPlan && modalValues;

  return (
    <div className="space-y-8">
      {/* Gateway status and the bulk action */}
      <div className="card flex flex-wrap items-center justify-between gap-4 px-5 py-4 sm:px-6">
        <div className="flex min-w-0 items-center gap-3">
          <span className="icon-tile size-10 shrink-0">
            <IconCard size={18} />
          </span>
          <div className="min-w-0">
            <p className="font-semibold text-ink">{t("stripeStatus")}</p>
            <p className="mt-1">
              <StatusPill tone={data.stripeConfigured ? "success" : "warning"}>
                {data.stripeConfigured ? t("stripeActive") : t("stripeInactive")}
              </StatusPill>
            </p>
          </div>
        </div>
        <button
          type="button"
          onClick={handleSyncAll}
          disabled={pending || syncingAll || !data.stripeConfigured}
          className="btn btn-primary min-h-11 px-4 text-sm disabled:opacity-50"
        >
          {syncingAll ? t("syncingAll") : t("syncAll")}
        </button>
      </div>

      {(status === "saved" || status === "synced") && (
        <div role="status">
          <Notice tone="success">{status === "saved" ? t("saveSuccess") : t("syncSuccess")}</Notice>
        </div>
      )}
      {status === "error" && !editing && (
        <Notice tone="danger" role="alert">
          {errorMessage || t("saveError")}
        </Notice>
      )}

      {planTable("plans", data.plans, (p) => t("details.plan", { count: p.sessionsCount }))}

      {planTable("packages", data.packages, (p) =>
        t("details.package", {
          count: p.sessionsCount,
          discount: formatPercent(p.discountBps),
          days: p.validityDays,
        })
      )}

      <Panel
        id="pricing-tiers"
        title={t("sections.tiers")}
        description={t("sections.tiersNote")}
        footer={
          <div className="flex justify-end">
            <button
              type="submit"
              form="pricing-tiers-form"
              disabled={pending}
              className="btn btn-primary min-h-11 px-5 text-sm disabled:opacity-50"
            >
              {pending ? t("tiers.saving") : t("tiers.save")}
            </button>
          </div>
        }
      >
        <form id="pricing-tiers-form" onSubmit={handleSaveTiers} noValidate className="space-y-6">
          <div className="grid gap-4 sm:grid-cols-2">
            {tierInput("sessionRate", t("tiers.sessionRate"))}
            <Field id="tier-platformFee" label={t("tiers.platformFee")} help={t("tiers.platformFeeFixed")}>
              {/* Every payout split uses the fee fixed in the API; the API
                  refuses a different value, so it is shown, not edited. */}
              <input
                id="tier-platformFee"
                type="number"
                dir="ltr"
                value={tierValues.platformFee}
                readOnly
                aria-describedby="tier-platformFee-help"
                className="input tabular-nums opacity-70"
              />
            </Field>
          </div>

          <div className="space-y-4 border-t border-line pt-6">
            {TIERS.map((tier) => (
              <fieldset key={tier} className="grid items-start gap-4 sm:grid-cols-3">
                <legend className="sr-only">{t(`tiers.${tier}`)}</legend>
                <p aria-hidden="true" className="pt-1 text-sm font-semibold text-ink sm:pt-8">
                  {t(`tiers.${tier}`)}
                </p>
                {tierInput(`${tier}Discount`, t("tiers.discount"), {
                  max: "100",
                  // The standard tier is the list price: it never carries a discount.
                  disabled: tier === "standard",
                })}
                {tierInput(`${tier}Max`, t("tiers.maxPrice"))}
              </fieldset>
            ))}
          </div>
        </form>
      </Panel>

      {editing && (
        <Dialog
          title={t("editModal.title")}
          description={editingPlan.key}
          size="lg"
          onClose={() => setEditingPlan(null)}
          footer={
            <>
              <button
                type="button"
                onClick={() => setEditingPlan(null)}
                className="btn btn-secondary min-h-11 px-4 text-sm"
              >
                {t("actions.cancel")}
              </button>
              <button
                type="submit"
                form="pricing-plan-edit"
                disabled={pending}
                className="btn btn-primary min-h-11 px-4 text-sm disabled:opacity-50"
              >
                {pending ? t("actions.saving") : t("actions.save")}
              </button>
            </>
          }
        >
          <form id="pricing-plan-edit" onSubmit={handleSavePlan} noValidate className="space-y-4">
            {status === "error" && (
              <Notice tone="danger" role="alert">
                {errorMessage || t("saveError")}
              </Notice>
            )}
            <div className="grid gap-4 sm:grid-cols-2">
              <Field id="plan-name" label={t("editModal.nameEn")}>
                <input
                  id="plan-name"
                  type="text"
                  dir="ltr"
                  value={modalValues.name}
                  onChange={(e) => setModalValues((prev) => prev && { ...prev, name: e.target.value })}
                  className="input"
                />
              </Field>
              <Field id="plan-name-fa" label={t("editModal.nameFa")}>
                <input
                  id="plan-name-fa"
                  type="text"
                  dir="rtl"
                  value={modalValues.nameFa}
                  onChange={(e) => setModalValues((prev) => prev && { ...prev, nameFa: e.target.value })}
                  className="input"
                />
              </Field>
              <Field id="plan-desc" label={t("editModal.descriptionEn")}>
                <textarea
                  id="plan-desc"
                  rows={3}
                  dir="ltr"
                  value={modalValues.description}
                  onChange={(e) => setModalValues((prev) => prev && { ...prev, description: e.target.value })}
                  className="input"
                />
              </Field>
              <Field id="plan-desc-fa" label={t("editModal.descriptionFa")}>
                <textarea
                  id="plan-desc-fa"
                  rows={3}
                  dir="rtl"
                  value={modalValues.descriptionFa}
                  onChange={(e) => setModalValues((prev) => prev && { ...prev, descriptionFa: e.target.value })}
                  className="input"
                />
              </Field>
            </div>

            <div className="grid gap-4 border-t border-line pt-4 sm:grid-cols-2">
              <Field id="plan-price" label={t("editModal.price")} error={planErrors.price ? t("invalidNumber") : null}>
                <input
                  id="plan-price"
                  type="number"
                  inputMode="decimal"
                  dir="ltr"
                  min="0"
                  step="0.01"
                  value={modalValues.price}
                  onChange={(e) => {
                    setPlanErrors((err) => ({ ...err, price: false }));
                    setModalValues((prev) => prev && { ...prev, price: e.target.value });
                  }}
                  aria-invalid={planErrors.price || undefined}
                  aria-describedby={planErrors.price ? "plan-price-error" : undefined}
                  className="input tabular-nums"
                />
              </Field>
              <Field id="plan-sessions" label={t("editModal.sessions")}>
                <input
                  id="plan-sessions"
                  type="number"
                  dir="ltr"
                  min="1"
                  value={modalValues.sessionsCount}
                  onChange={(e) =>
                    setModalValues((prev) => prev && { ...prev, sessionsCount: Number(e.target.value) })
                  }
                  className="input tabular-nums"
                />
              </Field>

              {editingPlan.type === "package" && (
                <>
                  <Field
                    id="plan-discount"
                    label={t("editModal.discount")}
                    error={planErrors.discount ? t("invalidPercent") : null}
                  >
                    <input
                      id="plan-discount"
                      type="number"
                      inputMode="decimal"
                      dir="ltr"
                      min="0"
                      max="100"
                      step="0.01"
                      value={modalValues.discountPercent}
                      onChange={(e) => {
                        setPlanErrors((err) => ({ ...err, discount: false }));
                        setModalValues((prev) => prev && { ...prev, discountPercent: e.target.value });
                      }}
                      aria-invalid={planErrors.discount || undefined}
                      aria-describedby={planErrors.discount ? "plan-discount-error" : undefined}
                      className="input tabular-nums"
                    />
                  </Field>
                  <Field id="plan-validity" label={t("editModal.validity")}>
                    <input
                      id="plan-validity"
                      type="number"
                      dir="ltr"
                      min="1"
                      value={modalValues.validityDays}
                      onChange={(e) =>
                        setModalValues((prev) => prev && { ...prev, validityDays: Number(e.target.value) })
                      }
                      className="input tabular-nums"
                    />
                  </Field>
                </>
              )}
            </div>

            <label className="flex min-h-11 cursor-pointer items-center gap-3 border-t border-line pt-4 text-sm text-ink">
              <input
                type="checkbox"
                checked={modalValues.active}
                onChange={(e) => setModalValues((prev) => prev && { ...prev, active: e.target.checked })}
                className="size-4 shrink-0 accent-brand"
              />
              <span>{t("editModal.active")}</span>
            </label>
          </form>
        </Dialog>
      )}
    </div>
  );
}

function RowAction({
  onClick,
  disabled = false,
  label,
  children,
}: {
  onClick: () => void;
  disabled?: boolean;
  /** the full name of the action, for a screen reader moving between rows */
  label: string;
  children: React.ReactNode;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      disabled={disabled}
      aria-label={label}
      className="inline-flex min-h-11 items-center gap-1 rounded-btn px-2.5 text-xs font-semibold text-ink transition-colors hover:bg-canvas disabled:cursor-not-allowed disabled:opacity-50"
    >
      {children}
    </button>
  );
}
