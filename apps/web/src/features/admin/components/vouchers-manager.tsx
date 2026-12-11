"use client";

import { useState, useEffect, useCallback } from "react";
import { useTranslations, useLocale } from "next-intl";
import { enumLabel } from "@/features/admin/enum-labels";
import { apiFetch } from "@/lib/api";
import { IconGift, IconCard, IconClose } from "@/components/icons";

export type ContractItem = {
  id: string;
  title: string;
  description?: string | null;
  discountType: string;
  discountValue: number;
  currency: string;
  targetScope: string;
  stripeDurationRule: string;
  durationInMonths?: number | null;
  maxRedemptionsTotal?: number | null;
  maxRedemptionsPerClient: number;
  status: string;
  createdAt: string;
};

export type VoucherItem = {
  id: string;
  contractId: string;
  contractTitle: string;
  code: string;
  recipientEmail?: string | null;
  redemptionCount: number;
  maxRedemptionsTotal?: number | null;
  discountType: string;
  discountValue: number;
  currency: string;
  status: string;
  createdAt: string;
};

export function VouchersManager() {
  const t = useTranslations("Admin.vouchers");
  const tAdmin = useTranslations("Admin");
  const tCommon = useTranslations("Common");
  const locale = useLocale();

  const [activeTab, setActiveTab] = useState<"contracts" | "vouchers">("contracts");
  const [contracts, setContracts] = useState<ContractItem[]>([]);
  const [vouchers, setVouchers] = useState<VoucherItem[]>([]);
  const [loading, setLoading] = useState(true);

  // Modals
  const [showContractModal, setShowContractModal] = useState(false);
  const [showMintModal, setShowMintModal] = useState(false);

  // Contract form
  const [cTitle, setCTitle] = useState("");
  const [cDesc, setCDesc] = useState("");
  const [cDiscountType, setCDiscountType] = useState("percentage");
  const [cDiscountValue, setCDiscountValue] = useState(20);
  const [cCurrency, setCCurrency] = useState("USD");
  const [cScope, setCScope] = useState("all");
  const [cDurationRule, setCDurationRule] = useState("once");
  const [cMonths, setCMonths] = useState<number | undefined>(undefined);
  const [cMaxTotal, setCMaxTotal] = useState<number | undefined>(undefined);
  const [cMaxPerClient, setCMaxPerClient] = useState(1);

  // Voucher form
  const [vContractId, setVContractId] = useState("");
  const [vCode, setVCode] = useState("");
  const [vRecipient, setVRecipient] = useState("");

  const [saving, setSaving] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const fetchData = useCallback(async () => {
    setLoading(true);
    try {
      const [cRes, vRes] = await Promise.all([
        apiFetch<{ ok: boolean; contracts: ContractItem[] }>("/api/v1/admin/voucher-contracts"),
        apiFetch<{ ok: boolean; vouchers: VoucherItem[] }>("/api/v1/admin/vouchers"),
      ]);
      if (cRes.ok && Array.isArray(cRes.contracts)) setContracts(cRes.contracts);
      else setContracts([]);
      if (vRes.ok && Array.isArray(vRes.vouchers)) setVouchers(vRes.vouchers);
      else setVouchers([]);
    } catch (err) {
      console.error("fetch voucher data error:", err);
      setContracts([]);
      setVouchers([]);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    fetchData();
  }, [fetchData]);

  const handleCreateContract = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setErrorMsg(null);
    try {
      const val =
        cDiscountType === "percentage"
          ? Math.round(cDiscountValue * 100)
          : Math.round(cDiscountValue * 100);

      const res = await apiFetch<{ ok: boolean; error?: string }>("/api/v1/admin/voucher-contracts", {
        method: "POST",
        json: {
          title: cTitle,
          description: cDesc || undefined,
          discountType: cDiscountType,
          discountValue: val,
          currency: cCurrency,
          targetScope: cScope,
          stripeDurationRule: cDurationRule,
          durationInMonths: cMonths || undefined,
          maxRedemptionsTotal: cMaxTotal || undefined,
          maxRedemptionsPerClient: cMaxPerClient,
        },
      });
      if (res.ok) {
        setShowContractModal(false);
        resetContractForm();
        fetchData();
      } else {
        setErrorMsg(res.error || "Failed to create contract");
      }
    } catch {
      setErrorMsg("Network error");
    } finally {
      setSaving(false);
    }
  };

  const handleMintVoucher = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setErrorMsg(null);
    try {
      const res = await apiFetch<{ ok: boolean; error?: string }>("/api/v1/admin/vouchers", {
        method: "POST",
        json: {
          contractId: vContractId,
          code: vCode,
          recipientEmail: vRecipient || undefined,
        },
      });
      if (res.ok) {
        setShowMintModal(false);
        setVCode("");
        setVRecipient("");
        fetchData();
      } else {
        setErrorMsg(res.error || "Failed to mint voucher");
      }
    } catch {
      setErrorMsg("Network error");
    } finally {
      setSaving(false);
    }
  };

  const handleVoidVoucher = async (id: string) => {
    try {
      const res = await apiFetch<{ ok: boolean }>(`/api/v1/admin/vouchers/${id}/void`, {
        method: "POST",
      });
      if (res.ok) {
        fetchData();
      }
    } catch {
      alert("Failed to void voucher");
    }
  };

  const resetContractForm = () => {
    setCTitle("");
    setCDesc("");
    setCDiscountType("percentage");
    setCDiscountValue(20);
    setCCurrency("USD");
    setCScope("all");
    setCDurationRule("once");
    setCMonths(undefined);
    setCMaxTotal(undefined);
    setCMaxPerClient(1);
    setErrorMsg(null);
  };

  const formatDiscount = (type: string, val: number, cur: string) => {
    if (type === "percentage") return `${val / 100}%`;
    if (type === "full_coverage") return "100%";
    try {
      return new Intl.NumberFormat(locale, { style: "currency", currency: cur }).format(val / 100);
    } catch {
      return `${val / 100} ${cur}`;
    }
  };

  return (
    <div className="space-y-6">
      {/* Tab Switcher & Actions */}
      <div className="flex flex-wrap items-center justify-between gap-4 border-b border-line pb-4">
        <div className="flex items-center gap-2">
          <button
            onClick={() => setActiveTab("contracts")}
            className={`px-4 py-2 rounded-lg text-sm font-semibold transition-all ${
              activeTab === "contracts"
                ? "bg-brand-deep text-white shadow-sm"
                : "text-mist hover:text-ink hover:bg-brand-wash"
            }`}
          >
            {t("tabContracts")} ({(contracts || []).length})
          </button>
          <button
            onClick={() => setActiveTab("vouchers")}
            className={`px-4 py-2 rounded-lg text-sm font-semibold transition-all ${
              activeTab === "vouchers"
                ? "bg-brand-deep text-white shadow-sm"
                : "text-mist hover:text-ink hover:bg-brand-wash"
            }`}
          >
            {t("tabVouchers")} ({(vouchers || []).length})
          </button>
        </div>

        <div className="flex items-center gap-2">
          {activeTab === "contracts" ? (
            <button
              onClick={() => {
                resetContractForm();
                setShowContractModal(true);
              }}
              className="btn btn-primary text-sm flex items-center gap-2"
            >
              <IconCard size={16} />
              {t("createContract")}
            </button>
          ) : (
            <button
              onClick={() => {
                if (contracts.length > 0) setVContractId(contracts[0].id);
                setShowMintModal(true);
              }}
              className="btn btn-primary text-sm flex items-center gap-2"
            >
              <IconGift size={16} />
              {t("mintVoucher")}
            </button>
          )}
        </div>
      </div>

      {/* Contracts Tab View */}
      {activeTab === "contracts" && (
        <div className="card overflow-hidden">
          <div className="overflow-x-auto">
            <table className="w-full text-start text-sm">
              <thead className="bg-canvas border-b border-line text-mist font-medium text-xs">
                <tr>
                  <th className="p-3 text-start">{t("contractColumn")}</th>
                  <th className="p-3 text-start">{t("discountColumn")}</th>
                  <th className="p-3 text-start">{t("scopeColumn")}</th>
                  <th className="p-3 text-start">{t("stripeDurationColumn")}</th>
                  <th className="p-3 text-start">{t("capsColumn")}</th>
                  <th className="p-3 text-end">{t("statusColumn")}</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-line">
                {loading ? (
                  <tr>
                    <td colSpan={6} className="p-8 text-center text-mist">
                      {tCommon("loading")}
                    </td>
                  </tr>
                ) : contracts.length === 0 ? (
                  <tr>
                    <td colSpan={6} className="p-8 text-center text-mist">
                      {t("noContractsFound")}
                    </td>
                  </tr>
                ) : (
                  (contracts || []).map((c) => (
                    <tr key={c.id} className="hover:bg-brand-wash/50 transition-colors">
                      <td className="p-3">
                        <div className="font-semibold text-ink">{c.title}</div>
                        {c.description && <div className="text-xs text-mist">{c.description}</div>}
                      </td>
                      <td className="p-3 font-semibold text-ink">
                        {formatDiscount(c.discountType, c.discountValue, c.currency)}
                      </td>
                      <td className="p-3">
                        <span className="text-xs font-mono uppercase bg-canvas border border-line px-2 py-0.5 rounded">
                          {c.targetScope}
                        </span>
                      </td>
                      <td className="p-3">
                        <span className="text-xs font-semibold text-brand-deep">
                          {c.stripeDurationRule === "once"
                            ? t("durationOnce")
                            : c.stripeDurationRule === "repeating"
                            ? t("durationRepeating", { months: c.durationInMonths || 1 })
                            : t("durationForever")}
                        </span>
                      </td>
                      <td className="p-3 text-xs text-mist">
                        {c.maxRedemptionsTotal ? `${c.maxRedemptionsTotal} total` : "Unlimited"} (max {c.maxRedemptionsPerClient}/user)
                      </td>
                      <td className="p-3 text-end">
                        <span
                          className={`text-xs px-2 py-0.5 rounded font-semibold ${
                            c.status === "active"
                              ? "bg-emerald-100 text-emerald-800"
                              : "bg-amber-100 text-amber-800"
                          }`}
                        >
                          {enumLabel(tAdmin, "contractStatus", c.status)}
                        </span>
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {/* Vouchers Tab View */}
      {activeTab === "vouchers" && (
        <div className="card overflow-hidden">
          <div className="overflow-x-auto">
            <table className="w-full text-start text-sm">
              <thead className="bg-canvas border-b border-line text-mist font-medium text-xs">
                <tr>
                  <th className="p-3 text-start">{t("codeColumn")}</th>
                  <th className="p-3 text-start">{t("contractColumn")}</th>
                  <th className="p-3 text-start">{t("discountColumn")}</th>
                  <th className="p-3 text-start">{t("recipientColumn")}</th>
                  <th className="p-3 text-start">{t("usageColumn")}</th>
                  <th className="p-3 text-start">{t("statusColumn")}</th>
                  <th className="p-3 text-end">{t("actionsColumn")}</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-line">
                {loading ? (
                  <tr>
                    <td colSpan={7} className="p-8 text-center text-mist">
                      {tCommon("loading")}
                    </td>
                  </tr>
                ) : vouchers.length === 0 ? (
                  <tr>
                    <td colSpan={7} className="p-8 text-center text-mist">
                      {t("noVouchersFound")}
                    </td>
                  </tr>
                ) : (
                  (vouchers || []).map((v) => (
                    <tr key={v.id} className="hover:bg-brand-wash/50 transition-colors">
                      <td className="p-3 font-mono font-bold text-ink tracking-wider">
                        {v.code}
                      </td>
                      <td className="p-3 font-medium text-ink">{v.contractTitle}</td>
                      <td className="p-3 font-semibold text-ink">
                        {formatDiscount(v.discountType, v.discountValue, v.currency)}
                      </td>
                      <td className="p-3 text-xs text-mist">{v.recipientEmail || t("publicOpen")}</td>
                      <td className="p-3 font-medium text-ink">
                        {v.redemptionCount} {v.maxRedemptionsTotal ? `/ ${v.maxRedemptionsTotal}` : ""}
                      </td>
                      <td className="p-3">
                        <span
                          className={`text-xs px-2 py-0.5 rounded font-semibold ${
                            v.status === "active"
                              ? "bg-emerald-100 text-emerald-800"
                              : "bg-rose-100 text-rose-800"
                          }`}
                        >
                          {enumLabel(tAdmin, "voucherStatus", v.status)}
                        </span>
                      </td>
                      <td className="p-3 text-end">
                        {v.status === "active" && (
                          <button
                            onClick={() => handleVoidVoucher(v.id)}
                            className="text-xs font-semibold text-rose-600 hover:underline"
                          >
                            {t("voidAction")}
                          </button>
                        )}
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {/* Create Contract Modal */}
      {showContractModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4">
          <div className="card w-full max-w-lg p-6 bg-white relative max-h-[90vh] overflow-y-auto">
            <button
              onClick={() => setShowContractModal(false)}
              className="absolute top-4 end-4 text-mist hover:text-ink"
            >
              <IconClose size={20} />
            </button>
            <h2 className="display text-xl font-bold mb-4">{t("createContract")}</h2>
            {errorMsg && (
              <div className="p-3 mb-4 rounded bg-rose-50 text-rose-700 text-xs">
                {errorMsg}
              </div>
            )}
            <form onSubmit={handleCreateContract} className="space-y-4">
              <div>
                <label className="block text-xs font-semibold mb-1">{t("contractTitle")}</label>
                <input
                  required
                  type="text"
                  placeholder="e.g. Norouz 2026 30% Promo"
                  value={cTitle}
                  onChange={(e) => setCTitle(e.target.value)}
                  className="input w-full text-sm"
                />
              </div>
              <div>
                <label className="block text-xs font-semibold mb-1">{t("contractDesc")}</label>
                <input
                  type="text"
                  value={cDesc}
                  onChange={(e) => setCDesc(e.target.value)}
                  className="input w-full text-sm"
                />
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="block text-xs font-semibold mb-1">{t("discountType")}</label>
                  <select
                    value={cDiscountType}
                    onChange={(e) => setCDiscountType(e.target.value)}
                    className="input w-full text-sm"
                  >
                    <option value="percentage">{t("typePercentage")}</option>
                    <option value="fixed_amount">{t("typeFixedAmount")}</option>
                    <option value="full_coverage">{t("typeFullCoverage")}</option>
                  </select>
                </div>
                <div>
                  <label className="block text-xs font-semibold mb-1">
                    {cDiscountType === "percentage" ? t("discountPercent") : t("discountValue")}
                  </label>
                  <input
                    type="number"
                    min="1"
                    value={cDiscountValue}
                    onChange={(e) => setCDiscountValue(Number(e.target.value))}
                    className="input w-full text-sm"
                  />
                </div>
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="block text-xs font-semibold mb-1">{t("targetScope")}</label>
                  <select
                    value={cScope}
                    onChange={(e) => setCScope(e.target.value)}
                    className="input w-full text-sm"
                  >
                    <option value="all">{t("scopeAll")}</option>
                    <option value="single_session">{t("scopeSingleSession")}</option>
                    <option value="session_package">{t("scopePackage")}</option>
                    <option value="subscription">{t("scopeSubscription")}</option>
                  </select>
                </div>
                <div>
                  <label className="block text-xs font-semibold mb-1">{t("stripeDurationRule")}</label>
                  <select
                    value={cDurationRule}
                    onChange={(e) => setCDurationRule(e.target.value)}
                    className="input w-full text-sm"
                  >
                    <option value="once">{t("durationOnce")}</option>
                    <option value="repeating">{t("durationRepeatingSelect")}</option>
                    <option value="forever">{t("durationForever")}</option>
                  </select>
                </div>
              </div>
              {cDurationRule === "repeating" && (
                <div>
                  <label className="block text-xs font-semibold mb-1">{t("durationMonths")}</label>
                  <input
                    type="number"
                    min="1"
                    max="12"
                    value={cMonths || 3}
                    onChange={(e) => setCMonths(Number(e.target.value))}
                    className="input w-full text-sm"
                  />
                </div>
              )}
              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="block text-xs font-semibold mb-1">{t("maxTotalCap")}</label>
                  <input
                    type="number"
                    placeholder="Unlimited"
                    value={cMaxTotal || ""}
                    onChange={(e) => setCMaxTotal(e.target.value ? Number(e.target.value) : undefined)}
                    className="input w-full text-sm"
                  />
                </div>
                <div>
                  <label className="block text-xs font-semibold mb-1">{t("maxPerClient")}</label>
                  <input
                    type="number"
                    min="1"
                    value={cMaxPerClient}
                    onChange={(e) => setCMaxPerClient(Number(e.target.value))}
                    className="input w-full text-sm"
                  />
                </div>
              </div>
              <div className="flex justify-end gap-2 pt-2">
                <button
                  type="button"
                  onClick={() => setShowContractModal(false)}
                  className="btn btn-secondary text-sm"
                >
                  {tCommon("cancel")}
                </button>
                <button
                  type="submit"
                  disabled={saving}
                  className="btn btn-primary text-sm"
                >
                  {saving ? tCommon("saving") : t("createContract")}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* Mint Voucher Modal */}
      {showMintModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4">
          <div className="card w-full max-w-md p-6 bg-white relative">
            <button
              onClick={() => setShowMintModal(false)}
              className="absolute top-4 end-4 text-mist hover:text-ink"
            >
              <IconClose size={20} />
            </button>
            <h2 className="display text-xl font-bold mb-4">{t("mintVoucher")}</h2>
            {errorMsg && (
              <div className="p-3 mb-4 rounded bg-rose-50 text-rose-700 text-xs">
                {errorMsg}
              </div>
            )}
            <form onSubmit={handleMintVoucher} className="space-y-4">
              <div>
                <label className="block text-xs font-semibold mb-1">{t("selectContract")}</label>
                <select
                  required
                  value={vContractId}
                  onChange={(e) => setVContractId(e.target.value)}
                  className="input w-full text-sm font-semibold"
                >
                  {contracts.map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.title} ({formatDiscount(c.discountType, c.discountValue, c.currency)})
                    </option>
                  ))}
                </select>
              </div>
              <div>
                <label className="block text-xs font-semibold mb-1">{t("voucherCode")}</label>
                <input
                  required
                  type="text"
                  placeholder="e.g. NOROUZ30"
                  value={vCode}
                  onChange={(e) => setVCode(e.target.value.toUpperCase())}
                  className="input w-full text-sm font-mono tracking-wider"
                />
              </div>
              <div>
                <label className="block text-xs font-semibold mb-1">{t("recipientEmailOptional")}</label>
                <input
                  type="email"
                  placeholder="Leave empty for public code"
                  value={vRecipient}
                  onChange={(e) => setVRecipient(e.target.value)}
                  className="input w-full text-sm"
                />
              </div>
              <div className="flex justify-end gap-2 pt-2">
                <button
                  type="button"
                  onClick={() => setShowMintModal(false)}
                  className="btn btn-secondary text-sm"
                >
                  {tCommon("cancel")}
                </button>
                <button
                  type="submit"
                  disabled={saving || !vContractId}
                  className="btn btn-primary text-sm"
                >
                  {saving ? tCommon("saving") : t("mintVoucher")}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}
    </div>
  );
}
