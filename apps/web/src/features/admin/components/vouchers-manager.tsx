"use client";

import { useState, useCallback } from "react";
import { useTranslations, useLocale } from "next-intl";
import { enumLabel } from "@/features/admin/enum-labels";
import { apiFetch } from "@/lib/api";
import { useLoader } from "@/lib/use-loader";
import { IconGift, IconCard } from "@/components/icons";
import { Field, Notice, StatusPill, TableMessageRow, TableShell, Toolbar, type Tone } from "./admin-ui";
import { Dialog } from "./dialog";

type VouchersData = { contracts: ContractItem[]; vouchers: VoucherItem[] };
const EMPTY_VOUCHERS: VouchersData = { contracts: [], vouchers: [] };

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

/**
 * "12.5" → 1250: a decimal with at most two places as a whole number of
 * hundredths (minor units, or basis points from a percentage), by string work
 * alone so no float touches the amount. Null when it is not such a number.
 */
function parseHundredths(raw: string): number | null {
  const m = /^\s*(\d{1,9})(?:[.,](\d{0,2}))?\s*$/.exec(raw);
  if (!m) return null;
  return Number(m[1]) * 100 + Number((m[2] ?? "").padEnd(2, "0"));
}

const SCOPE_KEY: Record<string, string> = {
  all: "scopeAll",
  single_session: "scopeSingleSession",
  session_package: "scopePackage",
  subscription: "scopeSubscription",
};

function contractTone(status: string): Tone {
  if (status === "active") return "success";
  if (status === "paused") return "warning";
  return "neutral";
}

function voucherTone(status: string): Tone {
  if (status === "active") return "success";
  if (status === "voided") return "danger";
  return "neutral";
}

export function VouchersManager() {
  const t = useTranslations("Admin.vouchers");
  const tAdmin = useTranslations("Admin");
  const tCommon = useTranslations("Common");
  const locale = useLocale();
  const num = new Intl.NumberFormat(locale);

  const [activeTab, setActiveTab] = useState<"contracts" | "vouchers">("contracts");

  // Dialogs
  const [showContractModal, setShowContractModal] = useState(false);
  const [showMintModal, setShowMintModal] = useState(false);
  const [voiding, setVoiding] = useState<VoucherItem | null>(null);

  // Contract form
  const [cTitle, setCTitle] = useState("");
  const [cDesc, setCDesc] = useState("");
  const [cDiscountType, setCDiscountType] = useState("percentage");
  const [cDiscountValue, setCDiscountValue] = useState("20");
  const [cCurrency, setCCurrency] = useState("USD");
  const [cScope, setCScope] = useState("all");
  const [cDurationRule, setCDurationRule] = useState("once");
  const [cMonths, setCMonths] = useState<number | undefined>(undefined);
  const [cMaxTotal, setCMaxTotal] = useState<number | undefined>(undefined);
  const [cMaxPerClient, setCMaxPerClient] = useState(1);
  const [valueInvalid, setValueInvalid] = useState(false);

  // Voucher form
  const [vContractId, setVContractId] = useState("");
  const [vCode, setVCode] = useState("");
  const [vRecipient, setVRecipient] = useState("");

  const [saving, setSaving] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [flash, setFlash] = useState<string | null>(null);

  const loadData = useCallback(async (): Promise<VouchersData> => {
    try {
      const [cRes, vRes] = await Promise.all([
        apiFetch<{ ok: boolean; contracts: ContractItem[] }>("/api/v1/admin/voucher-contracts"),
        apiFetch<{ ok: boolean; vouchers: VoucherItem[] }>("/api/v1/admin/vouchers"),
      ]);
      return {
        contracts: cRes.ok && Array.isArray(cRes.contracts) ? cRes.contracts : [],
        vouchers: vRes.ok && Array.isArray(vRes.vouchers) ? vRes.vouchers : [],
      };
    } catch {
      // An unreadable list shows as empty.
      return EMPTY_VOUCHERS;
    }
  }, []);
  const {
    data: { contracts, vouchers },
    loading,
    reload: fetchData,
  } = useLoader(loadData, EMPTY_VOUCHERS);

  const errorText = (code: string | undefined) => {
    switch (code) {
      case "invalid":
        return t("errorInvalid");
      case "not_found":
        return t("errorNotFound");
      default:
        return t("errorGeneric");
    }
  };

  const handleCreateContract = async (e: React.FormEvent) => {
    e.preventDefault();
    // Percentages travel as basis points, amounts as minor units: both are
    // the typed number times one hundred.
    const val = parseHundredths(cDiscountValue);
    if (val === null || val <= 0 || (cDiscountType === "percentage" && val > 10000)) {
      setValueInvalid(true);
      return;
    }
    setSaving(true);
    setErrorMsg(null);
    try {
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
          // The field shows 3 until edited, so 3 is what a repeating contract gets.
          durationInMonths: cDurationRule === "repeating" ? cMonths || 3 : undefined,
          maxRedemptionsTotal: cMaxTotal || undefined,
          maxRedemptionsPerClient: cMaxPerClient,
        },
      });
      if (res.ok) {
        setShowContractModal(false);
        resetContractForm();
        setFlash(t("contractCreated"));
        fetchData();
      } else {
        setErrorMsg(errorText(res.error));
      }
    } catch {
      setErrorMsg(t("errorNetwork"));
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
        setFlash(t("voucherMinted"));
        fetchData();
      } else {
        setErrorMsg(errorText(res.error));
      }
    } catch {
      setErrorMsg(t("errorNetwork"));
    } finally {
      setSaving(false);
    }
  };

  const handleVoidVoucher = async (id: string) => {
    setSaving(true);
    setErrorMsg(null);
    try {
      const res = await apiFetch<{ ok: boolean }>(`/api/v1/admin/vouchers/${id}/void`, {
        method: "POST",
      });
      if (res.ok) {
        setVoiding(null);
        setFlash(t("voucherVoided"));
        fetchData();
      } else {
        setErrorMsg(t("errorVoid"));
      }
    } catch {
      setErrorMsg(t("errorVoid"));
    } finally {
      setSaving(false);
    }
  };

  const resetContractForm = () => {
    setCTitle("");
    setCDesc("");
    setCDiscountType("percentage");
    setCDiscountValue("20");
    setCCurrency("USD");
    setCScope("all");
    setCDurationRule("once");
    setCMonths(undefined);
    setCMaxTotal(undefined);
    setCMaxPerClient(1);
    setValueInvalid(false);
    setErrorMsg(null);
  };

  const formatDiscount = (type: string, val: number, cur: string) => {
    const percent = new Intl.NumberFormat(locale, { style: "percent", maximumFractionDigits: 2 });
    if (type === "percentage") return percent.format(val / 10000);
    if (type === "full_coverage") return percent.format(1);
    try {
      return new Intl.NumberFormat(locale, { style: "currency", currency: cur }).format(val / 100);
    } catch {
      return `${num.format(val / 100)} ${cur}`;
    }
  };

  const durationLabel = (c: ContractItem) =>
    c.stripeDurationRule === "once"
      ? t("durationOnce")
      : c.stripeDurationRule === "repeating"
        ? t("durationRepeating", { months: c.durationInMonths || 1 })
        : t("durationForever");

  const tabs = [
    { id: "contracts", label: t("tabContracts"), count: contracts.length },
    { id: "vouchers", label: t("tabVouchers"), count: vouchers.length },
  ] as const;

  const openMint = () => {
    setErrorMsg(null);
    if (contracts.length > 0) setVContractId(contracts[0].id);
    setShowMintModal(true);
  };

  const toolbar = (
    <Toolbar
      end={
        activeTab === "contracts" ? (
          <button
            type="button"
            onClick={() => {
              resetContractForm();
              setShowContractModal(true);
            }}
            className="btn btn-primary min-h-11 gap-2 px-4 text-sm"
          >
            <IconCard size={16} />
            {t("createContract")}
          </button>
        ) : (
          <button type="button" onClick={openMint} className="btn btn-primary min-h-11 gap-2 px-4 text-sm">
            <IconGift size={16} />
            {t("mintVoucher")}
          </button>
        )
      }
    >
      <div role="group" aria-label={t("viewLabel")} className="inline-flex rounded-btn border border-line bg-canvas p-1">
        {tabs.map((tab) => {
          const active = activeTab === tab.id;
          return (
            <button
              key={tab.id}
              type="button"
              aria-pressed={active}
              onClick={() => setActiveTab(tab.id)}
              className={`inline-flex min-h-11 items-center gap-2 rounded-btn px-4 text-sm font-semibold transition-colors ${
                active ? "bg-surface text-ink shadow-sm" : "text-mist hover:text-ink"
              }`}
            >
              {tab.label}
              <span className="rounded-full bg-brand-wash px-2 text-xs tabular-nums text-brand-deep">
                {num.format(tab.count)}
              </span>
            </button>
          );
        })}
      </div>
    </Toolbar>
  );

  return (
    <div className="space-y-6">
      {flash && (
        <div role="status">
          <Notice tone="success">{flash}</Notice>
        </div>
      )}

      {activeTab === "contracts" && (
        <TableShell caption={t("tabContracts")} toolbar={toolbar}>
          <thead>
            <tr>
              <th scope="col">{t("contractColumn")}</th>
              <th scope="col">{t("discountColumn")}</th>
              <th scope="col">{t("scopeColumn")}</th>
              <th scope="col">{t("stripeDurationColumn")}</th>
              <th scope="col">{t("capsColumn")}</th>
              <th scope="col">{t("statusColumn")}</th>
            </tr>
          </thead>
          <tbody>
            {loading && contracts.length === 0 ? (
              <TableMessageRow colSpan={6} loading title={tCommon("loading")} />
            ) : contracts.length === 0 ? (
              <TableMessageRow colSpan={6} title={t("noContractsFound")} body={t("noContractsHint")} />
            ) : (
              contracts.map((c) => (
                <tr key={c.id}>
                  <td>
                    <p className="font-semibold text-ink">{c.title}</p>
                    {c.description && <p className="text-xs text-mist">{c.description}</p>}
                  </td>
                  <td className="whitespace-nowrap font-semibold tabular-nums text-ink">
                    {formatDiscount(c.discountType, c.discountValue, c.currency)}
                  </td>
                  <td className="text-sm text-ink">
                    {SCOPE_KEY[c.targetScope] ? t(SCOPE_KEY[c.targetScope]) : c.targetScope}
                  </td>
                  <td className="text-sm text-ink">{durationLabel(c)}</td>
                  <td className="text-xs text-mist">
                    <p>
                      {c.maxRedemptionsTotal
                        ? t("capsTotal", { count: num.format(c.maxRedemptionsTotal) })
                        : t("capsUnlimited")}
                    </p>
                    <p>{t("capsPerClient", { count: num.format(c.maxRedemptionsPerClient) })}</p>
                  </td>
                  <td>
                    <StatusPill tone={contractTone(c.status)}>
                      {enumLabel(tAdmin, "contractStatus", c.status)}
                    </StatusPill>
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </TableShell>
      )}

      {activeTab === "vouchers" && (
        <TableShell caption={t("tabVouchers")} toolbar={toolbar}>
          <thead>
            <tr>
              <th scope="col">{t("codeColumn")}</th>
              <th scope="col">{t("contractColumn")}</th>
              <th scope="col">{t("discountColumn")}</th>
              <th scope="col">{t("recipientColumn")}</th>
              <th scope="col">{t("usageColumn")}</th>
              <th scope="col">{t("statusColumn")}</th>
              <th scope="col" className="text-end">
                {t("actionsColumn")}
              </th>
            </tr>
          </thead>
          <tbody>
            {loading && vouchers.length === 0 ? (
              <TableMessageRow colSpan={7} loading title={tCommon("loading")} />
            ) : vouchers.length === 0 ? (
              <TableMessageRow colSpan={7} title={t("noVouchersFound")} body={t("noVouchersHint")} />
            ) : (
              vouchers.map((v) => (
                <tr key={v.id}>
                  <td className="font-mono font-semibold tracking-wider text-ink" dir="ltr">
                    {v.code}
                  </td>
                  <td className="font-medium text-ink">{v.contractTitle}</td>
                  <td className="whitespace-nowrap font-semibold tabular-nums text-ink">
                    {formatDiscount(v.discountType, v.discountValue, v.currency)}
                  </td>
                  <td className="text-xs text-mist">
                    {v.recipientEmail ? <span dir="ltr">{v.recipientEmail}</span> : t("publicOpen")}
                  </td>
                  <td className="whitespace-nowrap tabular-nums text-ink">
                    {v.maxRedemptionsTotal
                      ? t("usageOf", { used: num.format(v.redemptionCount), total: num.format(v.maxRedemptionsTotal) })
                      : num.format(v.redemptionCount)}
                  </td>
                  <td>
                    <StatusPill tone={voucherTone(v.status)}>{enumLabel(tAdmin, "voucherStatus", v.status)}</StatusPill>
                  </td>
                  <td className="text-end">
                    {v.status === "active" && (
                      <button
                        type="button"
                        onClick={() => {
                          setErrorMsg(null);
                          setVoiding(v);
                        }}
                        aria-label={t("voidCodeLabel", { code: v.code })}
                        className="inline-flex min-h-11 items-center rounded-btn px-2.5 text-xs font-semibold text-danger-ink transition-colors hover:bg-danger-wash"
                      >
                        {t("voidAction")}
                      </button>
                    )}
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </TableShell>
      )}

      {showContractModal && (
        <Dialog
          title={t("createContract")}
          description={t("createContractIntro")}
          size="lg"
          onClose={() => setShowContractModal(false)}
          footer={
            <>
              <button
                type="button"
                onClick={() => setShowContractModal(false)}
                className="btn btn-secondary min-h-11 px-4 text-sm"
              >
                {tCommon("cancel")}
              </button>
              <button
                type="submit"
                form="create-contract"
                disabled={saving}
                className="btn btn-primary min-h-11 px-4 text-sm disabled:opacity-50"
              >
                {saving ? tCommon("saving") : t("createContract")}
              </button>
            </>
          }
        >
          <form id="create-contract" onSubmit={handleCreateContract} className="space-y-4">
            {errorMsg && (
              <Notice tone="danger" role="alert">
                {errorMsg}
              </Notice>
            )}
            <Field id="contract-title" label={t("contractTitle")}>
              <input
                id="contract-title"
                required
                type="text"
                placeholder={t("contractTitlePlaceholder")}
                value={cTitle}
                onChange={(e) => setCTitle(e.target.value)}
                className="input"
              />
            </Field>
            <Field id="contract-desc" label={t("contractDesc")}>
              <input
                id="contract-desc"
                type="text"
                value={cDesc}
                onChange={(e) => setCDesc(e.target.value)}
                className="input"
              />
            </Field>
            <div className="grid gap-4 sm:grid-cols-2">
              <Field id="contract-type" label={t("discountType")}>
                <select
                  id="contract-type"
                  value={cDiscountType}
                  onChange={(e) => {
                    setValueInvalid(false);
                    setCDiscountType(e.target.value);
                  }}
                  className="input"
                >
                  <option value="percentage">{t("typePercentage")}</option>
                  <option value="fixed_amount">{t("typeFixedAmount")}</option>
                  <option value="full_coverage">{t("typeFullCoverage")}</option>
                </select>
              </Field>
              <Field
                id="contract-value"
                label={cDiscountType === "percentage" ? t("discountPercent") : t("discountAmount", { currency: cCurrency })}
                help={cDiscountType === "percentage" ? undefined : t("discountAmountHelp")}
                error={valueInvalid ? t("errorDiscountValue") : null}
              >
                <input
                  id="contract-value"
                  type="number"
                  inputMode="decimal"
                  dir="ltr"
                  min="0.01"
                  max={cDiscountType === "percentage" ? "100" : undefined}
                  step="0.01"
                  value={cDiscountValue}
                  onChange={(e) => {
                    setValueInvalid(false);
                    setCDiscountValue(e.target.value);
                  }}
                  aria-invalid={valueInvalid || undefined}
                  aria-describedby={
                    valueInvalid
                      ? "contract-value-error"
                      : cDiscountType === "percentage"
                        ? undefined
                        : "contract-value-help"
                  }
                  className="input tabular-nums"
                />
              </Field>
            </div>
            <div className="grid gap-4 sm:grid-cols-2">
              <Field id="contract-scope" label={t("targetScope")}>
                <select id="contract-scope" value={cScope} onChange={(e) => setCScope(e.target.value)} className="input">
                  <option value="all">{t("scopeAll")}</option>
                  <option value="single_session">{t("scopeSingleSession")}</option>
                  <option value="session_package">{t("scopePackage")}</option>
                  <option value="subscription">{t("scopeSubscription")}</option>
                </select>
              </Field>
              <Field id="contract-duration" label={t("stripeDurationRule")}>
                <select
                  id="contract-duration"
                  value={cDurationRule}
                  onChange={(e) => setCDurationRule(e.target.value)}
                  className="input"
                >
                  <option value="once">{t("durationOnce")}</option>
                  <option value="repeating">{t("durationRepeatingSelect")}</option>
                  <option value="forever">{t("durationForever")}</option>
                </select>
              </Field>
            </div>
            {cDurationRule === "repeating" && (
              <Field id="contract-months" label={t("durationMonths")}>
                <input
                  id="contract-months"
                  type="number"
                  dir="ltr"
                  min="1"
                  max="12"
                  value={cMonths || 3}
                  onChange={(e) => setCMonths(Number(e.target.value))}
                  className="input tabular-nums"
                />
              </Field>
            )}
            <div className="grid gap-4 sm:grid-cols-2">
              <Field id="contract-max-total" label={t("maxTotalCap")} help={t("maxTotalHelp")}>
                <input
                  id="contract-max-total"
                  type="number"
                  dir="ltr"
                  min="1"
                  placeholder={t("capsUnlimited")}
                  value={cMaxTotal || ""}
                  onChange={(e) => setCMaxTotal(e.target.value ? Number(e.target.value) : undefined)}
                  aria-describedby="contract-max-total-help"
                  className="input tabular-nums"
                />
              </Field>
              <Field id="contract-max-client" label={t("maxPerClient")}>
                <input
                  id="contract-max-client"
                  type="number"
                  dir="ltr"
                  min="1"
                  value={cMaxPerClient}
                  onChange={(e) => setCMaxPerClient(Number(e.target.value))}
                  className="input tabular-nums"
                />
              </Field>
            </div>
          </form>
        </Dialog>
      )}

      {showMintModal && (
        <Dialog
          title={t("mintVoucher")}
          description={t("mintVoucherIntro")}
          onClose={() => setShowMintModal(false)}
          footer={
            <>
              <button
                type="button"
                onClick={() => setShowMintModal(false)}
                className="btn btn-secondary min-h-11 px-4 text-sm"
              >
                {tCommon("cancel")}
              </button>
              <button
                type="submit"
                form="mint-voucher"
                disabled={saving || !vContractId}
                className="btn btn-primary min-h-11 px-4 text-sm disabled:opacity-50"
              >
                {saving ? tCommon("saving") : t("mintVoucher")}
              </button>
            </>
          }
        >
          <form id="mint-voucher" onSubmit={handleMintVoucher} className="space-y-4">
            {errorMsg && (
              <Notice tone="danger" role="alert">
                {errorMsg}
              </Notice>
            )}
            {contracts.length === 0 && <Notice tone="info">{t("mintNeedsContract")}</Notice>}
            <Field id="mint-contract" label={t("selectContract")}>
              <select
                id="mint-contract"
                required
                value={vContractId}
                onChange={(e) => setVContractId(e.target.value)}
                className="input"
              >
                {contracts.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.title} ({formatDiscount(c.discountType, c.discountValue, c.currency)})
                  </option>
                ))}
              </select>
            </Field>
            <Field id="mint-code" label={t("voucherCode")}>
              <input
                id="mint-code"
                required
                type="text"
                dir="ltr"
                autoComplete="off"
                spellCheck={false}
                placeholder={t("voucherCodePlaceholder")}
                value={vCode}
                onChange={(e) => setVCode(e.target.value.toUpperCase())}
                className="input font-mono tracking-wider"
              />
            </Field>
            <Field id="mint-recipient" label={t("recipientEmailOptional")} help={t("recipientEmailHelp")}>
              <input
                id="mint-recipient"
                type="email"
                dir="ltr"
                autoComplete="off"
                value={vRecipient}
                onChange={(e) => setVRecipient(e.target.value)}
                aria-describedby="mint-recipient-help"
                className="input"
              />
            </Field>
          </form>
        </Dialog>
      )}

      {voiding && (
        <Dialog
          title={t("voidTitle")}
          description={t("voidBody")}
          size="sm"
          tone="danger"
          onClose={() => setVoiding(null)}
          footer={
            <>
              <button type="button" onClick={() => setVoiding(null)} className="btn btn-secondary min-h-11 px-4 text-sm">
                {tCommon("cancel")}
              </button>
              <button
                type="button"
                onClick={() => handleVoidVoucher(voiding.id)}
                disabled={saving}
                className="btn btn-danger min-h-11 px-4 text-sm disabled:opacity-50"
              >
                {saving ? tCommon("saving") : t("voidConfirm")}
              </button>
            </>
          }
        >
          <div className="space-y-4">
            {errorMsg && (
              <Notice tone="danger" role="alert">
                {errorMsg}
              </Notice>
            )}
            <p className="text-sm text-ink">
              <span className="font-mono font-semibold tracking-wider" dir="ltr">
                {voiding.code}
              </span>
              <span className="text-mist"> · {voiding.contractTitle}</span>
            </p>
          </div>
        </Dialog>
      )}
    </div>
  );
}
