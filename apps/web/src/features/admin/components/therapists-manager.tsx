"use client";

import { useState, useEffect, useCallback } from "react";
import { useTranslations, useLocale } from "next-intl";
import { Link } from "@/i18n/navigation";
import { apiFetch } from "@/lib/api";
import { IconShield, IconChart, IconClose } from "@/components/icons";

export type TherapistItem = {
  id: string;
  userId: string;
  name: string;
  nameFa?: string | null;
  email: string;
  headline?: string | null;
  headlineFa?: string | null;
  licenseCountry?: string | null;
  licenseRegion?: string | null;
  licenseNumber?: string | null;
  sessionPriceCents: number;
  currency: string;
  timezone: string;
  stripeAccountId?: string | null;
  payoutsEnabled: boolean;
  vettingStatus: string;
  cancellationWindowHours: number;
  createdAt: string;
  bookingsCount: number;
};

export function TherapistsManager() {
  const t = useTranslations("Admin.therapists");
  const tCommon = useTranslations("Common");
  const locale = useLocale();

  const [therapists, setTherapists] = useState<TherapistItem[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [query, setQuery] = useState("");
  const [statusFilter, setStatusFilter] = useState("");
  const [page, setPage] = useState(1);

  // Modal states
  const [showCreateModal, setShowCreateModal] = useState(false);
  const [editTherapist, setEditTherapist] = useState<TherapistItem | null>(null);
  const [viewTherapist, setViewTherapist] = useState<TherapistItem | null>(null);

  // Form states
  const [formName, setFormName] = useState("");
  const [formNameFa, setFormNameFa] = useState("");
  const [formEmail, setFormEmail] = useState("");
  const [formPassword, setFormPassword] = useState("");
  const [formHeadline, setFormHeadline] = useState("");
  const [formPrice, setFormPrice] = useState(50);
  const [formTimezone, setFormTimezone] = useState("UTC");
  const [formLicenseCountry, setFormLicenseCountry] = useState("");
  const [formLicenseNumber, setFormLicenseNumber] = useState("");
  const [formPayouts, setFormPayouts] = useState(false);
  const [formVettingStatus, setFormVettingStatus] = useState("pending");
  const [saving, setSaving] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const fetchTherapists = useCallback(async () => {
    setLoading(true);
    try {
      const q = new URLSearchParams();
      q.set("page", page.toString());
      q.set("limit", "20");
      if (query) q.set("query", query);
      if (statusFilter) q.set("status", statusFilter);

      const res = await apiFetch<{ ok: boolean; therapists: TherapistItem[]; total: number }>(
        `/api/v1/admin/therapists?${q.toString()}`
      );
      if (res.ok && Array.isArray(res.therapists)) {
        setTherapists(res.therapists);
        setTotal(res.total ?? 0);
      } else {
        setTherapists([]);
        setTotal(0);
      }
    } catch (err) {
      console.error("fetch therapists error:", err);
      setTherapists([]);
      setTotal(0);
    } finally {
      setLoading(false);
    }
  }, [page, query, statusFilter]);

  useEffect(() => {
    fetchTherapists();
  }, [fetchTherapists]);

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setErrorMsg(null);
    try {
      const res = await apiFetch<{ ok: boolean; error?: string }>("/api/v1/admin/therapists", {
        method: "POST",
        json: {
          name: formName,
          nameFa: formNameFa || undefined,
          email: formEmail,
          password: formPassword,
          headline: formHeadline || undefined,
          sessionPriceCents: Math.round(formPrice * 100),
          timezone: formTimezone,
          licenseCountry: formLicenseCountry || undefined,
          licenseNumber: formLicenseNumber || undefined,
        },
      });
      if (res.ok) {
        setShowCreateModal(false);
        resetForm();
        fetchTherapists();
      } else {
        setErrorMsg(res.error || "Failed to create therapist");
      }
    } catch {
      setErrorMsg("Network error");
    } finally {
      setSaving(false);
    }
  };

  const handleUpdate = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!editTherapist) return;
    setSaving(true);
    setErrorMsg(null);
    try {
      const res = await apiFetch<{ ok: boolean; error?: string }>(
        `/api/v1/admin/therapists/${editTherapist.id}`,
        {
          method: "PATCH",
          json: {
            nameFa: formNameFa || null,
            headline: formHeadline || null,
            sessionPriceCents: Math.round(formPrice * 100),
            timezone: formTimezone,
            licenseCountry: formLicenseCountry || null,
            licenseNumber: formLicenseNumber || null,
            payoutsEnabled: formPayouts,
            vettingStatus: formVettingStatus,
          },
        }
      );
      if (res.ok) {
        setEditTherapist(null);
        resetForm();
        fetchTherapists();
      } else {
        setErrorMsg(res.error || "Failed to update therapist");
      }
    } catch {
      setErrorMsg("Network error");
    } finally {
      setSaving(false);
    }
  };

  const openEdit = (tItem: TherapistItem) => {
    setEditTherapist(tItem);
    setFormName(tItem.name);
    setFormNameFa(tItem.nameFa || "");
    setFormEmail(tItem.email);
    setFormHeadline(tItem.headline || "");
    setFormPrice(tItem.sessionPriceCents / 100);
    setFormTimezone(tItem.timezone);
    setFormLicenseCountry(tItem.licenseCountry || "");
    setFormLicenseNumber(tItem.licenseNumber || "");
    setFormPayouts(tItem.payoutsEnabled);
    setFormVettingStatus(tItem.vettingStatus);
    setErrorMsg(null);
  };

  const resetForm = () => {
    setFormName("");
    setFormNameFa("");
    setFormEmail("");
    setFormPassword("");
    setFormHeadline("");
    setFormPrice(50);
    setFormTimezone("UTC");
    setFormLicenseCountry("");
    setFormLicenseNumber("");
    setFormPayouts(false);
    setFormVettingStatus("pending");
    setErrorMsg(null);
  };

  const formatPrice = (cents: number, cur: string) => {
    try {
      return new Intl.NumberFormat(locale, { style: "currency", currency: cur }).format(cents / 100);
    } catch {
      return `${cents / 100} ${cur}`;
    }
  };

  return (
    <div className="space-y-6">
      {/* Controls Bar */}
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div className="flex flex-wrap items-center gap-3">
          <input
            type="search"
            placeholder={t("searchPlaceholder")}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            className="input w-64 text-sm"
          />
          <select
            value={statusFilter}
            onChange={(e) => setStatusFilter(e.target.value)}
            className="input w-40 text-sm"
          >
            <option value="">{t("allStatuses")}</option>
            <option value="pending">{t("statusPending")}</option>
            <option value="in_review">{t("statusInReview")}</option>
            <option value="approved">{t("statusApproved")}</option>
            <option value="rejected">{t("statusRejected")}</option>
          </select>
          <button
            onClick={() => fetchTherapists()}
            className="btn btn-secondary text-sm"
          >
            {tCommon("refresh")}
          </button>
        </div>

        <div className="flex items-center gap-3">
          <Link
            href="/admin/therapists/status"
            className="btn btn-secondary text-sm flex items-center gap-2"
          >
            <IconChart size={16} />
            {t("statusPipeline")}
          </Link>
          <button
            onClick={() => {
              resetForm();
              setShowCreateModal(true);
            }}
            className="btn btn-primary text-sm flex items-center gap-2"
          >
            <IconShield size={16} />
            {t("onboardTherapist")}
          </button>
        </div>
      </div>

      {/* Therapists Table */}
      <div className="card overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-start text-sm">
            <thead className="bg-canvas border-b border-line text-mist font-medium text-xs">
              <tr>
                <th className="p-3 text-start">{t("therapistColumn")}</th>
                <th className="p-3 text-start">{t("licenseColumn")}</th>
                <th className="p-3 text-start">{t("rateColumn")}</th>
                <th className="p-3 text-start">{t("statusColumn")}</th>
                <th className="p-3 text-start">{t("payoutColumn")}</th>
                <th className="p-3 text-start">{t("bookingsColumn")}</th>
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
              ) : !therapists || therapists.length === 0 ? (
                <tr>
                  <td colSpan={7} className="p-8 text-center text-mist">
                    {t("noTherapistsFound")}
                  </td>
                </tr>
              ) : (
                (therapists || []).map((tItem) => (
                  <tr key={tItem.id} className="hover:bg-brand-wash/50 transition-colors">
                    <td className="p-3">
                      <div className="font-semibold text-ink">
                        {tItem.name}
                        {tItem.nameFa && <span className="ms-2 font-normal text-mist">({tItem.nameFa})</span>}
                      </div>
                      <div className="text-xs text-mist">{tItem.email}</div>
                      {tItem.headline && (
                        <div className="text-xs text-ink/80 mt-0.5 line-clamp-1">{tItem.headline}</div>
                      )}
                    </td>
                    <td className="p-3">
                      <div className="text-xs font-mono text-ink">
                        {tItem.licenseNumber || "—"}
                      </div>
                      <div className="text-xs text-mist">{tItem.licenseCountry || "—"}</div>
                    </td>
                    <td className="p-3 font-semibold text-ink">
                      {formatPrice(tItem.sessionPriceCents, tItem.currency)}
                    </td>
                    <td className="p-3">
                      <span
                        className={`inline-block px-2 py-0.5 rounded text-xs font-semibold border ${
                          tItem.vettingStatus === "approved"
                            ? "bg-brand-wash text-success-ink border-line"
                            : tItem.vettingStatus === "rejected"
                            ? "bg-danger-wash text-danger-ink border-line"
                            : "bg-canvas text-warning-ink border-line"
                        }`}
                      >
                        {tItem.vettingStatus}
                      </span>
                    </td>
                    <td className="p-3">
                      {tItem.payoutsEnabled ? (
                        <span className="text-xs font-medium text-success-ink">{t("payoutActive")}</span>
                      ) : (
                        <span className="text-xs text-mist">{t("payoutDisabled")}</span>
                      )}
                    </td>
                    <td className="p-3 font-medium text-ink">
                      {tItem.bookingsCount}
                    </td>
                    <td className="p-3 text-end">
                      <div className="inline-flex items-center gap-2">
                        <button
                          onClick={() => setViewTherapist(tItem)}
                          className="text-xs font-semibold text-brand-deep hover:underline"
                        >
                          {t("view")}
                        </button>
                        <button
                          onClick={() => openEdit(tItem)}
                          className="text-xs font-semibold text-ink hover:underline"
                        >
                          {t("edit")}
                        </button>
                        <Link
                          href={`/admin/therapists/status?id=${tItem.id}`}
                          className="text-xs font-semibold text-brand-deep hover:underline"
                        >
                          {t("vettingAction")}
                        </Link>
                      </div>
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>

        {/* Total & Pagination */}
        <div className="flex items-center justify-between p-4 border-t border-line text-xs text-mist">
          <span>{t("totalCount", { count: total })}</span>
          <div className="flex gap-2">
            <button
              disabled={page <= 1}
              onClick={() => setPage((p) => p - 1)}
              className="btn btn-secondary text-xs px-2.5 py-1"
            >
              {t("prevPage")}
            </button>
            <button
              disabled={therapists.length < 20}
              onClick={() => setPage((p) => p + 1)}
              className="btn btn-secondary text-xs px-2.5 py-1"
            >
              {t("nextPage")}
            </button>
          </div>
        </div>
      </div>

      {/* Onboard / Create Modal */}
      {showCreateModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4">
          <div className="card w-full max-w-lg p-6 bg-white relative max-h-[90vh] overflow-y-auto">
            <button
              onClick={() => setShowCreateModal(false)}
              className="absolute top-4 end-4 text-mist hover:text-ink"
            >
              <IconClose size={20} />
            </button>
            <h2 className="display text-xl font-bold mb-4">{t("onboardTherapist")}</h2>
            {errorMsg && (
              <div className="p-3 mb-4 rounded border border-danger bg-danger-wash text-danger-ink text-xs">
                {errorMsg}
              </div>
            )}
            <form onSubmit={handleCreate} className="space-y-4">
              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="block text-xs font-semibold mb-1">{t("name")}</label>
                  <input
                    required
                    type="text"
                    value={formName}
                    onChange={(e) => setFormName(e.target.value)}
                    className="input w-full text-sm"
                  />
                </div>
                <div>
                  <label className="block text-xs font-semibold mb-1">{t("nameFa")}</label>
                  <input
                    type="text"
                    value={formNameFa}
                    onChange={(e) => setFormNameFa(e.target.value)}
                    className="input w-full text-sm"
                    dir="rtl"
                  />
                </div>
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="block text-xs font-semibold mb-1">{t("email")}</label>
                  <input
                    required
                    type="email"
                    value={formEmail}
                    onChange={(e) => setFormEmail(e.target.value)}
                    className="input w-full text-sm"
                  />
                </div>
                <div>
                  <label className="block text-xs font-semibold mb-1">{t("password")}</label>
                  <input
                    required
                    type="password"
                    value={formPassword}
                    onChange={(e) => setFormPassword(e.target.value)}
                    className="input w-full text-sm"
                  />
                </div>
              </div>
              <div>
                <label className="block text-xs font-semibold mb-1">{t("headline")}</label>
                <input
                  type="text"
                  value={formHeadline}
                  onChange={(e) => setFormHeadline(e.target.value)}
                  className="input w-full text-sm"
                />
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="block text-xs font-semibold mb-1">{t("rateLabel")}</label>
                  <input
                    type="number"
                    min="10"
                    step="5"
                    value={formPrice}
                    onChange={(e) => setFormPrice(Number(e.target.value))}
                    className="input w-full text-sm"
                  />
                </div>
                <div>
                  <label className="block text-xs font-semibold mb-1">{t("timezone")}</label>
                  <input
                    type="text"
                    value={formTimezone}
                    onChange={(e) => setFormTimezone(e.target.value)}
                    className="input w-full text-sm font-mono"
                  />
                </div>
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="block text-xs font-semibold mb-1">{t("licenseCountry")}</label>
                  <input
                    type="text"
                    value={formLicenseCountry}
                    onChange={(e) => setFormLicenseCountry(e.target.value)}
                    className="input w-full text-sm"
                  />
                </div>
                <div>
                  <label className="block text-xs font-semibold mb-1">{t("licenseNumber")}</label>
                  <input
                    type="text"
                    value={formLicenseNumber}
                    onChange={(e) => setFormLicenseNumber(e.target.value)}
                    className="input w-full text-sm font-mono"
                  />
                </div>
              </div>
              <div className="flex justify-end gap-2 pt-2">
                <button
                  type="button"
                  onClick={() => setShowCreateModal(false)}
                  className="btn btn-secondary text-sm"
                >
                  {tCommon("cancel")}
                </button>
                <button
                  type="submit"
                  disabled={saving}
                  className="btn btn-primary text-sm"
                >
                  {saving ? tCommon("saving") : t("create")}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* Edit Modal */}
      {editTherapist && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4">
          <div className="card w-full max-w-lg p-6 bg-white relative max-h-[90vh] overflow-y-auto">
            <button
              onClick={() => setEditTherapist(null)}
              className="absolute top-4 end-4 text-mist hover:text-ink"
            >
              <IconClose size={20} />
            </button>
            <h2 className="display text-xl font-bold mb-4">{t("editTherapist")}</h2>
            {errorMsg && (
              <div className="p-3 mb-4 rounded border border-danger bg-danger-wash text-danger-ink text-xs">
                {errorMsg}
              </div>
            )}
            <form onSubmit={handleUpdate} className="space-y-4">
              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="block text-xs font-semibold mb-1">{t("name")}</label>
                  <input
                    disabled
                    type="text"
                    value={formName}
                    className="input w-full text-sm bg-canvas opacity-75"
                  />
                </div>
                <div>
                  <label className="block text-xs font-semibold mb-1">{t("nameFa")}</label>
                  <input
                    type="text"
                    value={formNameFa}
                    onChange={(e) => setFormNameFa(e.target.value)}
                    className="input w-full text-sm"
                    dir="rtl"
                  />
                </div>
              </div>
              <div>
                <label className="block text-xs font-semibold mb-1">{t("headline")}</label>
                <input
                  type="text"
                  value={formHeadline}
                  onChange={(e) => setFormHeadline(e.target.value)}
                  className="input w-full text-sm"
                />
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="block text-xs font-semibold mb-1">{t("rateLabel")}</label>
                  <input
                    type="number"
                    min="10"
                    step="5"
                    value={formPrice}
                    onChange={(e) => setFormPrice(Number(e.target.value))}
                    className="input w-full text-sm"
                  />
                </div>
                <div>
                  <label className="block text-xs font-semibold mb-1">{t("timezone")}</label>
                  <input
                    type="text"
                    value={formTimezone}
                    onChange={(e) => setFormTimezone(e.target.value)}
                    className="input w-full text-sm font-mono"
                  />
                </div>
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="block text-xs font-semibold mb-1">{t("licenseCountry")}</label>
                  <input
                    type="text"
                    value={formLicenseCountry}
                    onChange={(e) => setFormLicenseCountry(e.target.value)}
                    className="input w-full text-sm"
                  />
                </div>
                <div>
                  <label className="block text-xs font-semibold mb-1">{t("licenseNumber")}</label>
                  <input
                    type="text"
                    value={formLicenseNumber}
                    onChange={(e) => setFormLicenseNumber(e.target.value)}
                    className="input w-full text-sm font-mono"
                  />
                </div>
              </div>
              <div>
                <label className="block text-xs font-semibold mb-1">{t("vettingStatus")}</label>
                <select
                  value={formVettingStatus}
                  onChange={(e) => setFormVettingStatus(e.target.value)}
                  className="input w-full text-sm font-semibold"
                >
                  <option value="pending">{t("statusPending")}</option>
                  <option value="in_review">{t("statusInReview")}</option>
                  <option value="approved">{t("statusApproved")}</option>
                  <option value="rejected">{t("statusRejected")}</option>
                </select>
              </div>
              <div className="flex items-center gap-2">
                <input
                  type="checkbox"
                  id="payoutsToggle"
                  checked={formPayouts}
                  onChange={(e) => setFormPayouts(e.target.checked)}
                />
                <label htmlFor="payoutsToggle" className="text-xs font-medium cursor-pointer">
                  {t("enablePayouts")}
                </label>
              </div>
              <div className="flex justify-end gap-2 pt-2">
                <button
                  type="button"
                  onClick={() => setEditTherapist(null)}
                  className="btn btn-secondary text-sm"
                >
                  {tCommon("cancel")}
                </button>
                <button
                  type="submit"
                  disabled={saving}
                  className="btn btn-primary text-sm"
                >
                  {saving ? tCommon("saving") : t("save")}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* View Detail Modal */}
      {viewTherapist && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4">
          <div className="card w-full max-w-lg p-6 bg-white relative">
            <button
              onClick={() => setViewTherapist(null)}
              className="absolute top-4 end-4 text-mist hover:text-ink"
            >
              <IconClose size={20} />
            </button>
            <h2 className="display text-xl font-bold mb-4">{t("therapistDetails")}</h2>
            <div className="space-y-3 text-sm">
              <div className="flex justify-between border-b border-line pb-2">
                <span className="text-mist">{t("idLabel")}:</span>
                <span className="font-mono text-xs">{viewTherapist.id}</span>
              </div>
              <div className="flex justify-between border-b border-line pb-2">
                <span className="text-mist">{t("name")}:</span>
                <span className="font-medium text-ink">{viewTherapist.name}</span>
              </div>
              <div className="flex justify-between border-b border-line pb-2">
                <span className="text-mist">{t("email")}:</span>
                <span>{viewTherapist.email}</span>
              </div>
              <div className="flex justify-between border-b border-line pb-2">
                <span className="text-mist">{t("rateLabel")}:</span>
                <span className="font-semibold">{formatPrice(viewTherapist.sessionPriceCents, viewTherapist.currency)}</span>
              </div>
              <div className="flex justify-between border-b border-line pb-2">
                <span className="text-mist">{t("timezone")}:</span>
                <span className="font-mono text-xs">{viewTherapist.timezone}</span>
              </div>
              <div className="flex justify-between border-b border-line pb-2">
                <span className="text-mist">{t("licenseColumn")}:</span>
                <span>{viewTherapist.licenseNumber ? `${viewTherapist.licenseNumber} (${viewTherapist.licenseCountry})` : "—"}</span>
              </div>
              <div className="flex justify-between border-b border-line pb-2">
                <span className="text-mist">{t("statusColumn")}:</span>
                <span className="font-semibold">{viewTherapist.vettingStatus}</span>
              </div>
              <div className="flex justify-between border-b border-line pb-2">
                <span className="text-mist">{t("payoutColumn")}:</span>
                <span>{viewTherapist.payoutsEnabled ? t("payoutActive") : t("payoutDisabled")}</span>
              </div>
              <div className="flex justify-between">
                <span className="text-mist">{t("bookingsColumn")}:</span>
                <span className="font-semibold">{viewTherapist.bookingsCount}</span>
              </div>
            </div>
            <div className="mt-6 flex justify-end">
              <button
                onClick={() => setViewTherapist(null)}
                className="btn btn-secondary text-sm"
              >
                {tCommon("close")}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
