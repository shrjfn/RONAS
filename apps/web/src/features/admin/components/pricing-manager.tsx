"use client";

import { useState, useTransition } from "react";
import { useLocale, useTranslations } from "next-intl";
import { useRouter } from "@/i18n/navigation";
import { apiFetch } from "@/lib/api";
import { IconCheck } from "@/components/icons";
import type { AdminPlanView, AdminPricingView } from "../types";

const fieldClass =
  "mt-1 w-full rounded-card border border-line bg-canvas px-4 py-2 text-sm disabled:opacity-50 text-ink";

interface Props {
  initial: AdminPricingView;
}

export function AdminPricingManager({ initial }: Props) {
  const t = useTranslations("Admin.pricing");
  const locale = useLocale();
  const router = useRouter();

  const [data, setData] = useState<AdminPricingView>(initial);
  const [editingPlan, setEditingPlan] = useState<AdminPlanView | null>(null);
  const [modalValues, setModalValues] = useState<{
    name: string;
    nameFa: string;
    description: string;
    descriptionFa: string;
    priceDollars: number;
    sessionsCount: number;
    discountPercent: number;
    validityDays: number;
    active: boolean;
  } | null>(null);

  const [tierValues, setTierValues] = useState({
    sessionRateDollars: initial.sessionPriceCents / 100,
    platformFeePercent: initial.platformFeeBps / 100,
    standardDiscount: (initial.tierDiscounts["standard"] || 0) / 100,
    standardMax: (initial.tierMaxPrices["standard"] || 5000) / 100,
    reducedDiscount: (initial.tierDiscounts["reduced"] || 2000) / 100,
    reducedMax: (initial.tierMaxPrices["reduced"] || 4000) / 100,
    slidingDiscount: (initial.tierDiscounts["sliding"] || 4000) / 100,
    slidingMax: (initial.tierMaxPrices["sliding"] || 3000) / 100,
  });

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

  const openEdit = (plan: AdminPlanView) => {
    setEditingPlan(plan);
    setModalValues({
      name: plan.name,
      nameFa: plan.nameFa,
      description: plan.description,
      descriptionFa: plan.descriptionFa,
      priceDollars: plan.priceCents / 100,
      sessionsCount: plan.sessionsCount,
      discountPercent: plan.discountBps / 100,
      validityDays: plan.validityDays,
      active: plan.active,
    });
  };

  const handleSavePlan = () => {
    if (!editingPlan || !modalValues) return;
    setStatus("idle");
    startTransition(async () => {
      const patch = {
        name: modalValues.name,
        nameFa: modalValues.nameFa,
        description: modalValues.description,
        descriptionFa: modalValues.descriptionFa,
        priceCents: Math.round(modalValues.priceDollars * 100),
        sessionsCount: modalValues.sessionsCount,
        discountBps: Math.round(modalValues.discountPercent * 100),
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

      setData((prev) => {
        const updateList = (list: AdminPlanView[]) =>
          list.map((item) => (item.id === res.plan.id ? res.plan : item));
        return {
          ...prev,
          plans: updateList(prev.plans),
          packages: updateList(prev.packages),
          rates: updateList(prev.rates),
        };
      });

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

      setData((prev) => {
        const updateList = (list: AdminPlanView[]) =>
          list.map((item) => (item.id === res.plan.id ? res.plan : item));
        return {
          ...prev,
          plans: updateList(prev.plans),
          packages: updateList(prev.packages),
          rates: updateList(prev.rates),
        };
      });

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

      setData((prev) => {
        const plansMap = new Map(res.plans.map((p) => [p.id, p]));
        const updateList = (list: AdminPlanView[]) =>
          list.map((item) => plansMap.get(item.id) || item);
        return {
          ...prev,
          plans: updateList(prev.plans),
          packages: updateList(prev.packages),
          rates: updateList(prev.rates),
        };
      });

      setStatus("synced");
      router.refresh();
    });
  };

  const handleSaveTiers = () => {
    setStatus("idle");
    startTransition(async () => {
      const patch = {
        sessionPriceCents: Math.round(tierValues.sessionRateDollars * 100),
        platformFeeBps: Math.round(tierValues.platformFeePercent * 100),
        tierDiscounts: {
          standard: Math.round(tierValues.standardDiscount * 100),
          reduced: Math.round(tierValues.reducedDiscount * 100),
          sliding: Math.round(tierValues.slidingDiscount * 100),
        },
        tierMaxPrices: {
          standard: Math.round(tierValues.standardMax * 100),
          reduced: Math.round(tierValues.reducedMax * 100),
          sliding: Math.round(tierValues.slidingMax * 100),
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

  return (
    <div className="mx-auto max-w-5xl space-y-10">
      {/* Header */}
      <div className="flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between">
        <div>
          <h1 className="display text-3xl font-semibold tracking-tight text-ink">
            {t("heading")}
          </h1>
          <p className="mt-2 max-w-2xl text-sm leading-relaxed text-mist">{t("note")}</p>
        </div>

        <button
          type="button"
          onClick={handleSyncAll}
          disabled={pending || syncingAll || !data.stripeConfigured}
          className="btn btn-primary shrink-0 self-start text-sm"
        >
          {syncingAll ? t("syncingAll") : t("syncAll")}
        </button>
      </div>

      {/* Gateway status badge */}
      <div className="rounded-card border border-line bg-surface p-4 text-sm flex items-center justify-between">
        <div className="flex items-center gap-3">
          <span
            className={`inline-block h-2.5 w-2.5 rounded-full ${
              data.stripeConfigured ? "bg-brand" : "bg-danger"
            }`}
          />
          <span className="font-medium text-ink">{t("stripeStatus")}</span>
        </div>
        <span className="text-xs text-mist">
          {data.stripeConfigured ? t("stripeActive") : t("stripeInactive")}
        </span>
      </div>

      {/* Alerts */}
      {status === "saved" && (
        <div className="rounded-card border border-brand bg-brand-wash p-4 text-sm text-brand-deep">
          {t("saveSuccess")}
        </div>
      )}
      {status === "synced" && (
        <div className="rounded-card border border-brand bg-brand-wash p-4 text-sm text-brand-deep">
          {t("syncSuccess")}
        </div>
      )}
      {status === "error" && (
        <div className="rounded-card border border-line bg-danger-wash p-4 text-sm text-danger-ink">
          {errorMessage || t("saveError")}
        </div>
      )}

      {/* Section 1: Subscription Plans */}
      <section className="space-y-4">
        <div>
          <h2 className="display text-xl font-medium text-ink">{t("sections.plans")}</h2>
          <p className="mt-1 text-xs text-mist">{t("sections.plansNote")}</p>
        </div>

        <div className="overflow-x-auto rounded-card border border-line bg-surface">
          <table className="w-full text-start text-sm">
            <thead className="border-b border-line bg-canvas text-xs text-mist">
              <tr>
                <th className="px-4 py-3 text-start font-medium">{t("table.name")}</th>
                <th className="px-4 py-3 text-start font-medium">{t("table.price")}</th>
                <th className="px-4 py-3 text-start font-medium">{t("table.details")}</th>
                <th className="px-4 py-3 text-start font-medium">{t("table.stripeStatus")}</th>
                <th className="px-4 py-3 text-start font-medium">{t("table.status")}</th>
                <th className="px-4 py-3 text-end font-medium">{t("table.actions")}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line">
              {data.plans.map((p) => (
                <tr key={p.id} className="hover:bg-canvas/50">
                  <td className="px-4 py-3">
                    <p className="font-medium text-ink">
                      {locale === "fa" && p.nameFa ? p.nameFa : p.name}
                    </p>
                    <p className="text-xs text-mist">{p.key}</p>
                  </td>
                  <td className="px-4 py-3 font-medium text-ink">
                    {formatMoney(p.priceCents, p.currency)}
                    {p.interval ? ` / ${p.interval}` : ""}
                  </td>
                  <td className="px-4 py-3 text-xs text-mist">
                    {p.sessionsCount} sessions / month
                  </td>
                  <td className="px-4 py-3">
                    {p.stripePriceId ? (
                      <div className="space-y-0.5">
                        <span className="inline-flex items-center gap-1 rounded bg-brand-wash px-2 py-0.5 text-xs font-mono text-brand-deep">
                          <IconCheck size={10} />
                          {p.stripePriceId}
                        </span>
                        {p.stripeProductId && (
                          <p className="text-[10px] font-mono text-mist">
                            prod: {p.stripeProductId}
                          </p>
                        )}
                      </div>
                    ) : (
                      <span className="inline-block rounded bg-canvas px-2 py-0.5 text-xs text-mist">
                        {t("status.unsynced")}
                      </span>
                    )}
                  </td>
                  <td className="px-4 py-3">
                    <span
                      className={`inline-block rounded px-2 py-0.5 text-xs ${
                        p.active
                          ? "bg-brand-wash text-brand-deep"
                          : "bg-canvas text-mist"
                      }`}
                    >
                      {p.active ? t("status.active") : t("status.inactive")}
                    </span>
                  </td>
                  <td className="px-4 py-3 text-end space-x-2 rtl:space-x-reverse">
                    <button
                      type="button"
                      onClick={() => openEdit(p)}
                      className="btn btn-outline py-1 px-3 text-xs"
                    >
                      {t("actions.edit")}
                    </button>
                    <button
                      type="button"
                      onClick={() => handleSyncPlan(p.id)}
                      disabled={pending || syncingId === p.id || !data.stripeConfigured}
                      className="btn btn-primary py-1 px-3 text-xs"
                    >
                      {syncingId === p.id ? t("actions.syncing") : t("actions.sync")}
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>

      {/* Section 2: Prepaid Packages */}
      <section className="space-y-4">
        <div>
          <h2 className="display text-xl font-medium text-ink">{t("sections.packages")}</h2>
          <p className="mt-1 text-xs text-mist">{t("sections.packagesNote")}</p>
        </div>

        <div className="overflow-x-auto rounded-card border border-line bg-surface">
          <table className="w-full text-start text-sm">
            <thead className="border-b border-line bg-canvas text-xs text-mist">
              <tr>
                <th className="px-4 py-3 text-start font-medium">{t("table.name")}</th>
                <th className="px-4 py-3 text-start font-medium">{t("table.price")}</th>
                <th className="px-4 py-3 text-start font-medium">{t("table.details")}</th>
                <th className="px-4 py-3 text-start font-medium">{t("table.stripeStatus")}</th>
                <th className="px-4 py-3 text-start font-medium">{t("table.status")}</th>
                <th className="px-4 py-3 text-end font-medium">{t("table.actions")}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line">
              {data.packages.map((pkg) => (
                <tr key={pkg.id} className="hover:bg-canvas/50">
                  <td className="px-4 py-3">
                    <p className="font-medium text-ink">
                      {locale === "fa" && pkg.nameFa ? pkg.nameFa : pkg.name}
                    </p>
                    <p className="text-xs text-mist">{pkg.key}</p>
                  </td>
                  <td className="px-4 py-3 font-medium text-ink">
                    {formatMoney(pkg.priceCents, pkg.currency)}
                  </td>
                  <td className="px-4 py-3 text-xs text-mist">
                    {pkg.sessionsCount} sessions · {pkg.discountBps / 100}% discount · {pkg.validityDays}d validity
                  </td>
                  <td className="px-4 py-3">
                    {pkg.stripePriceId ? (
                      <div className="space-y-0.5">
                        <span className="inline-flex items-center gap-1 rounded bg-brand-wash px-2 py-0.5 text-xs font-mono text-brand-deep">
                          <IconCheck size={10} />
                          {pkg.stripePriceId}
                        </span>
                        {pkg.stripeProductId && (
                          <p className="text-[10px] font-mono text-mist">
                            prod: {pkg.stripeProductId}
                          </p>
                        )}
                      </div>
                    ) : (
                      <span className="inline-block rounded bg-canvas px-2 py-0.5 text-xs text-mist">
                        {t("status.unsynced")}
                      </span>
                    )}
                  </td>
                  <td className="px-4 py-3">
                    <span
                      className={`inline-block rounded px-2 py-0.5 text-xs ${
                        pkg.active
                          ? "bg-brand-wash text-brand-deep"
                          : "bg-canvas text-mist"
                      }`}
                    >
                      {pkg.active ? t("status.active") : t("status.inactive")}
                    </span>
                  </td>
                  <td className="px-4 py-3 text-end space-x-2 rtl:space-x-reverse">
                    <button
                      type="button"
                      onClick={() => openEdit(pkg)}
                      className="btn btn-outline py-1 px-3 text-xs"
                    >
                      {t("actions.edit")}
                    </button>
                    <button
                      type="button"
                      onClick={() => handleSyncPlan(pkg.id)}
                      disabled={pending || syncingId === pkg.id || !data.stripeConfigured}
                      className="btn btn-primary py-1 px-3 text-xs"
                    >
                      {syncingId === pkg.id ? t("actions.syncing") : t("actions.sync")}
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>

      {/* Section 3: Budget Tiers and Fees */}
      <section className="space-y-4">
        <div>
          <h2 className="display text-xl font-medium text-ink">{t("sections.tiers")}</h2>
          <p className="mt-1 text-xs text-mist">{t("sections.tiersNote")}</p>
        </div>

        <div className="rounded-card border border-line bg-surface p-6 space-y-6">
          <div className="grid grid-cols-1 gap-6 sm:grid-cols-2">
            <div>
              <label className="text-xs font-medium text-mist">
                {t("tiers.sessionRate")}
              </label>
              <input
                type="number"
                min="10"
                max="500"
                step="1"
                value={tierValues.sessionRateDollars}
                onChange={(e) =>
                  setTierValues((prev) => ({
                    ...prev,
                    sessionRateDollars: Number(e.target.value),
                  }))
                }
                className={fieldClass}
              />
            </div>
            <div>
              <label className="text-xs font-medium text-mist">
                {t("tiers.platformFee")}
              </label>
              {/* Every payout split uses the fee fixed in the API; the API
                  refuses a different value, so it is shown, not edited. */}
              <input
                type="number"
                value={tierValues.platformFeePercent}
                readOnly
                aria-describedby="platform-fee-note"
                className={`${fieldClass} bg-brand-wash/40`}
              />
              <p id="platform-fee-note" className="mt-1 text-xs text-mist">
                {t("tiers.platformFeeFixed")}
              </p>
            </div>
          </div>

          <div className="border-t border-line pt-6 space-y-4">
            {/* Standard */}
            <div className="grid grid-cols-1 items-center gap-4 sm:grid-cols-3">
              <span className="font-medium text-sm text-ink">{t("tiers.standard")}</span>
              <div>
                <label className="text-xs text-mist">{t("tiers.discount")}</label>
                <input
                  type="number"
                  disabled
                  value={tierValues.standardDiscount}
                  className={fieldClass}
                />
              </div>
              <div>
                <label className="text-xs text-mist">{t("tiers.maxPrice")}</label>
                <input
                  type="number"
                  min="10"
                  max="500"
                  step="1"
                  value={tierValues.standardMax}
                  onChange={(e) =>
                    setTierValues((prev) => ({
                      ...prev,
                      standardMax: Number(e.target.value),
                    }))
                  }
                  className={fieldClass}
                />
              </div>
            </div>

            {/* Reduced */}
            <div className="grid grid-cols-1 items-center gap-4 sm:grid-cols-3">
              <span className="font-medium text-sm text-ink">{t("tiers.reduced")}</span>
              <div>
                <label className="text-xs text-mist">{t("tiers.discount")}</label>
                <input
                  type="number"
                  min="0"
                  max="100"
                  step="1"
                  value={tierValues.reducedDiscount}
                  onChange={(e) =>
                    setTierValues((prev) => ({
                      ...prev,
                      reducedDiscount: Number(e.target.value),
                    }))
                  }
                  className={fieldClass}
                />
              </div>
              <div>
                <label className="text-xs text-mist">{t("tiers.maxPrice")}</label>
                <input
                  type="number"
                  min="10"
                  max="500"
                  step="1"
                  value={tierValues.reducedMax}
                  onChange={(e) =>
                    setTierValues((prev) => ({
                      ...prev,
                      reducedMax: Number(e.target.value),
                    }))
                  }
                  className={fieldClass}
                />
              </div>
            </div>

            {/* Sliding */}
            <div className="grid grid-cols-1 items-center gap-4 sm:grid-cols-3">
              <span className="font-medium text-sm text-ink">{t("tiers.sliding")}</span>
              <div>
                <label className="text-xs text-mist">{t("tiers.discount")}</label>
                <input
                  type="number"
                  min="0"
                  max="100"
                  step="1"
                  value={tierValues.slidingDiscount}
                  onChange={(e) =>
                    setTierValues((prev) => ({
                      ...prev,
                      slidingDiscount: Number(e.target.value),
                    }))
                  }
                  className={fieldClass}
                />
              </div>
              <div>
                <label className="text-xs text-mist">{t("tiers.maxPrice")}</label>
                <input
                  type="number"
                  min="10"
                  max="500"
                  step="1"
                  value={tierValues.slidingMax}
                  onChange={(e) =>
                    setTierValues((prev) => ({
                      ...prev,
                      slidingMax: Number(e.target.value),
                    }))
                  }
                  className={fieldClass}
                />
              </div>
            </div>
          </div>

          <div className="pt-2 text-end">
            <button
              type="button"
              onClick={handleSaveTiers}
              disabled={pending}
              className="btn btn-primary text-sm"
            >
              {pending ? t("tiers.saving") : t("tiers.save")}
            </button>
          </div>
        </div>
      </section>

      {/* Edit Modal */}
      {editingPlan && modalValues && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-band/50 p-4">
          <div className="w-full max-w-lg rounded-card border border-line bg-surface p-6 shadow-xl space-y-5">
            <div className="flex items-center justify-between border-b border-line pb-3">
              <h3 className="display text-lg font-semibold text-ink">
                {t("editModal.title")} ({editingPlan.key})
              </h3>
              <button
                type="button"
                onClick={() => setEditingPlan(null)}
                className="text-mist hover:text-ink text-sm"
              >
                ✕
              </button>
            </div>

            <div className="space-y-4 max-h-[70vh] overflow-y-auto px-1">
              <div>
                <label className="text-xs text-mist">{t("editModal.nameEn")}</label>
                <input
                  type="text"
                  value={modalValues.name}
                  onChange={(e) =>
                    setModalValues((prev) => prev && { ...prev, name: e.target.value })
                  }
                  className={fieldClass}
                />
              </div>

              <div>
                <label className="text-xs text-mist">{t("editModal.nameFa")}</label>
                <input
                  type="text"
                  value={modalValues.nameFa}
                  onChange={(e) =>
                    setModalValues((prev) => prev && { ...prev, nameFa: e.target.value })
                  }
                  className={fieldClass}
                  dir="rtl"
                />
              </div>

              <div>
                <label className="text-xs text-mist">{t("editModal.descriptionEn")}</label>
                <textarea
                  rows={2}
                  value={modalValues.description}
                  onChange={(e) =>
                    setModalValues((prev) => prev && { ...prev, description: e.target.value })
                  }
                  className={fieldClass}
                />
              </div>

              <div>
                <label className="text-xs text-mist">{t("editModal.descriptionFa")}</label>
                <textarea
                  rows={2}
                  value={modalValues.descriptionFa}
                  onChange={(e) =>
                    setModalValues((prev) => prev && { ...prev, descriptionFa: e.target.value })
                  }
                  className={fieldClass}
                  dir="rtl"
                />
              </div>

              <div className="grid grid-cols-2 gap-4">
                <div>
                  <label className="text-xs text-mist">{t("editModal.price")}</label>
                  <input
                    type="number"
                    min="0"
                    step="0.01"
                    value={modalValues.priceDollars}
                    onChange={(e) =>
                      setModalValues((prev) => prev && {
                        ...prev,
                        priceDollars: Number(e.target.value),
                      })
                    }
                    className={fieldClass}
                  />
                </div>
                <div>
                  <label className="text-xs text-mist">{t("editModal.sessions")}</label>
                  <input
                    type="number"
                    min="1"
                    value={modalValues.sessionsCount}
                    onChange={(e) =>
                      setModalValues((prev) => prev && {
                        ...prev,
                        sessionsCount: Number(e.target.value),
                      })
                    }
                    className={fieldClass}
                  />
                </div>
              </div>

              {editingPlan.type === "package" && (
                <div className="grid grid-cols-2 gap-4">
                  <div>
                    <label className="text-xs text-mist">{t("editModal.discount")}</label>
                    <input
                      type="number"
                      min="0"
                      max="100"
                      step="0.1"
                      value={modalValues.discountPercent}
                      onChange={(e) =>
                        setModalValues((prev) => prev && {
                          ...prev,
                          discountPercent: Number(e.target.value),
                        })
                      }
                      className={fieldClass}
                    />
                  </div>
                  <div>
                    <label className="text-xs text-mist">{t("editModal.validity")}</label>
                    <input
                      type="number"
                      min="1"
                      value={modalValues.validityDays}
                      onChange={(e) =>
                        setModalValues((prev) => prev && {
                          ...prev,
                          validityDays: Number(e.target.value),
                        })
                      }
                      className={fieldClass}
                    />
                  </div>
                </div>
              )}

              <div className="pt-2">
                <label className="flex items-center gap-2 cursor-pointer text-sm text-ink">
                  <input
                    type="checkbox"
                    checked={modalValues.active}
                    onChange={(e) =>
                      setModalValues((prev) => prev && { ...prev, active: e.target.checked })
                    }
                    className="rounded border-line text-brand focus:ring-brand"
                  />
                  <span>{t("editModal.active")}</span>
                </label>
              </div>
            </div>

            <div className="flex justify-end gap-3 border-t border-line pt-4">
              <button
                type="button"
                onClick={() => setEditingPlan(null)}
                className="btn btn-outline text-xs"
              >
                {t("actions.cancel")}
              </button>
              <button
                type="button"
                onClick={handleSavePlan}
                disabled={pending}
                className="btn btn-primary text-xs"
              >
                {pending ? t("actions.saving") : t("actions.save")}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
