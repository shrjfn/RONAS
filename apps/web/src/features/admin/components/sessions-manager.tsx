"use client";

import { dateFormatter } from "@/lib/dates";
import { useState, useCallback } from "react";
import { useTranslations, useLocale } from "next-intl";
import { enumLabel } from "@/features/admin/enum-labels";
import { apiFetch } from "@/lib/api";
import { EMPTY_PAGE, useLoader, type Page } from "@/lib/use-loader";
import { IconCard, IconClose } from "@/components/icons";

export type SessionItem = {
  id: string;
  clientId: string;
  clientName: string;
  clientEmail: string;
  therapistId: string;
  therapistName: string;
  therapistEmail: string;
  startsAt: string;
  durationMin: number;
  format: string;
  status: string;
  priceCents: number;
  currency: string;
  paymentStatus: string;
  paymentProvider: string;
  payoutState: string;
  stripePaymentIntentId?: string | null;
  stripeCheckoutSessionId?: string | null;
  giftCreditCents: number;
  platformFeeCents: number;
  therapistPayoutCents: number;
  createdAt: string;
  videoRoomUrl?: string | null;
};

export function SessionsManager() {
  const t = useTranslations("Admin.sessions");
  const tAdmin = useTranslations("Admin");
  const tCommon = useTranslations("Common");
  const locale = useLocale();
  const minutes = new Intl.NumberFormat(locale, { style: "unit", unit: "minute", unitDisplay: "short" });

  const [query, setQuery] = useState("");
  const [statusFilter, setStatusFilter] = useState("");
  const [paymentStatusFilter, setPaymentStatusFilter] = useState("");
  const [providerFilter, setProviderFilter] = useState("");
  const [page, setPage] = useState(1);

  // Modal states
  const [viewSession, setViewSession] = useState<SessionItem | null>(null);
  const [editSession, setEditSession] = useState<SessionItem | null>(null);
  const [refundTarget, setRefundTarget] = useState<SessionItem | null>(null);
  const [refundReason, setRefundReason] = useState("");
  const [cancelTarget, setCancelTarget] = useState<SessionItem | null>(null);
  const [cancelReason, setCancelReason] = useState("");

  // Edit form states
  const [formStatus, setFormStatus] = useState("pending");
  const [formPaymentStatus, setFormPaymentStatus] = useState("unpaid");
  // The changes staff may make by hand (the API refuses any other): a session
  // that has ended can be marked completed, and a bank transfer that arrived
  // can be marked paid. Worked out when the dialog opens.
  const [editOptions, setEditOptions] = useState<{ status: string[]; payment: string[] }>({
    status: [],
    payment: [],
  });
  const [saving, setSaving] = useState(false);
  const [actionError, setActionError] = useState<string | null>(null);

  const loadSessions = useCallback(async (): Promise<Page<SessionItem>> => {
    try {
      const q = new URLSearchParams();
      q.set("page", page.toString());
      q.set("limit", "20");
      if (query) q.set("query", query);
      if (statusFilter) q.set("status", statusFilter);
      if (paymentStatusFilter) q.set("paymentStatus", paymentStatusFilter);
      if (providerFilter) q.set("paymentProvider", providerFilter);

      const res = await apiFetch<{ ok: boolean; sessions: SessionItem[]; total: number }>(
        `/api/v1/admin/sessions?${q.toString()}`
      );
      if (res.ok && Array.isArray(res.sessions)) {
        return { items: res.sessions, total: res.total ?? 0 };
      }
    } catch (err) {
      console.error("fetch sessions error:", err);
    }
    return EMPTY_PAGE;
  }, [page, query, statusFilter, paymentStatusFilter, providerFilter]);
  const {
    data: { items: sessions, total },
    loading,
    reload: fetchSessions,
  } = useLoader(loadSessions, EMPTY_PAGE);

  const errorText = (code: string | undefined) => {
    switch (code) {
      case "not_found":
        return t("errorNotFound");
      case "cancel_failed":
        return t("errorCancelFailed");
      case "gateway_unavailable":
        return t("errorGatewayUnavailable");
      case "refund_failed":
        return t("errorRefundRejected");
      case "refund_unrecorded":
        return t("errorRefundUnrecorded");
      case "invalid":
        return t("errorInvalid");
      case "invalid_transition":
        return t("errorInvalidTransition");
      default:
        return t("errorGeneric");
    }
  };

  const handleUpdate = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!editSession) return;
    setSaving(true);
    setActionError(null);
    try {
      const res = await apiFetch<{ ok: boolean; error?: string }>(
        `/api/v1/admin/sessions/${editSession.id}`,
        {
          method: "PATCH",
          json: {
            status: formStatus,
            paymentStatus: formPaymentStatus,
          },
        }
      );
      if (res.ok) {
        setEditSession(null);
        fetchSessions();
      } else {
        setActionError(errorText(res.error));
      }
    } catch {
      setActionError(t("errorNetwork"));
    } finally {
      setSaving(false);
    }
  };

  const handleCancel = async () => {
    if (!cancelTarget) return;
    setSaving(true);
    setActionError(null);
    try {
      const res = await apiFetch<{ ok: boolean; error?: string }>(
        `/api/v1/admin/sessions/${cancelTarget.id}/cancel`,
        {
          method: "POST",
          json: { reason: cancelReason },
        }
      );
      if (res.ok) {
        setCancelTarget(null);
        setCancelReason("");
        setActionError(null);
        fetchSessions();
      } else {
        setActionError(errorText(res.error));
      }
    } catch {
      setActionError(t("errorNetwork"));
    } finally {
      setSaving(false);
    }
  };

  const handleRefund = async () => {
    if (!refundTarget) return;
    setSaving(true);
    setActionError(null);
    try {
      const res = await apiFetch<{ ok: boolean; error?: string }>(
        `/api/v1/admin/sessions/${refundTarget.id}/refund`,
        {
          method: "POST",
          json: { reason: refundReason },
        }
      );
      if (res.ok) {
        setRefundTarget(null);
        setRefundReason("");
        setActionError(null);
        fetchSessions();
      } else {
        setActionError(errorText(res.error));
      }
    } catch {
      setActionError(t("errorNetwork"));
    } finally {
      setSaving(false);
    }
  };

  const formatPrice = (cents: number, cur: string) => {
    try {
      return new Intl.NumberFormat(locale, { style: "currency", currency: cur }).format(cents / 100);
    } catch {
      return `${cents / 100} ${cur}`;
    }
  };

  const formatDateTime = (iso: string) => {
    try {
      return dateFormatter(locale, { dateStyle: "short", timeStyle: "short" }).format(new Date(iso));
    } catch {
      return iso;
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
            className="input w-36 text-sm"
          >
            <option value="">{t("allStatuses")}</option>
            <option value="pending">{t("statusPending")}</option>
            <option value="confirmed">{t("statusConfirmed")}</option>
            <option value="completed">{t("statusCompleted")}</option>
            <option value="cancelled_by_client">{t("statusCancelledClient")}</option>
            <option value="cancelled_by_therapist">{t("statusCancelledTherapist")}</option>
            <option value="cancelled_by_admin">{t("statusCancelledAdmin")}</option>
          </select>
          <select
            value={paymentStatusFilter}
            onChange={(e) => setPaymentStatusFilter(e.target.value)}
            className="input w-36 text-sm"
          >
            <option value="">{t("allPaymentStatuses")}</option>
            <option value="unpaid">{t("paymentUnpaid")}</option>
            <option value="paid">{t("paymentPaid")}</option>
            <option value="covered">{t("paymentCovered")}</option>
            <option value="refunded">{t("paymentRefunded")}</option>
            <option value="disputed">{enumLabel(tAdmin, "paymentStatus", "disputed")}</option>
          </select>
          <select
            value={providerFilter}
            onChange={(e) => setProviderFilter(e.target.value)}
            className="input w-32 text-sm"
          >
            <option value="">{t("allGateways")}</option>
            <option value="stripe">{enumLabel(tAdmin, "paymentProvider", "stripe")}</option>
            <option value="paypal">{enumLabel(tAdmin, "paymentProvider", "paypal")}</option>
            <option value="manual">{enumLabel(tAdmin, "paymentProvider", "manual")}</option>
          </select>
          <button
            onClick={() => fetchSessions()}
            className="btn btn-secondary text-sm"
          >
            {tCommon("refresh")}
          </button>
        </div>
      </div>

      {/* Orders & Sessions Table */}
      <div className="card overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-start text-sm">
            <thead className="bg-canvas border-b border-line text-mist font-medium text-xs">
              <tr>
                <th className="p-3 text-start">{t("orderColumn")}</th>
                <th className="p-3 text-start">{t("clientColumn")}</th>
                <th className="p-3 text-start">{t("therapistColumn")}</th>
                <th className="p-3 text-start">{t("timeColumn")}</th>
                <th className="p-3 text-start">{t("statusColumn")}</th>
                <th className="p-3 text-start">{t("paymentColumn")}</th>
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
              ) : !sessions || sessions.length === 0 ? (
                <tr>
                  <td colSpan={7} className="p-8 text-center text-mist">
                    {t("noSessionsFound")}
                  </td>
                </tr>
              ) : (
                (sessions || []).map((s) => (
                  <tr key={s.id} className="hover:bg-brand-wash/50 transition-colors">
                    <td className="p-3">
                      <div className="font-mono text-xs text-ink">{s.id.slice(0, 8)}...</div>
                      <div className="text-xs text-mist">{formatDateTime(s.createdAt)}</div>
                    </td>
                    <td className="p-3">
                      <div className="font-medium text-ink">{s.clientName}</div>
                      <div className="text-xs text-mist">{s.clientEmail}</div>
                    </td>
                    <td className="p-3">
                      <div className="font-medium text-ink">{s.therapistName}</div>
                      <div className="text-xs text-mist">{s.therapistEmail}</div>
                    </td>
                    <td className="p-3">
                      <div className="font-medium text-ink">{formatDateTime(s.startsAt)}</div>
                      <div className="text-xs text-mist">
                        {minutes.format(s.durationMin)} ({enumLabel(tAdmin, "format", s.format)})
                      </div>
                    </td>
                    <td className="p-3">
                      <span
                        className={`inline-block px-2 py-0.5 rounded text-xs font-semibold border ${
                          s.status === "confirmed"
                            ? "bg-brand-wash text-success-ink border-line"
                            : s.status === "completed"
                            ? "bg-brand-tint text-ink border-line"
                            : s.status.startsWith("cancelled")
                            ? "bg-danger-wash text-danger-ink border-line"
                            : "bg-canvas text-warning-ink border-line"
                        }`}
                      >
                        {enumLabel(tAdmin, "bookingStatus", s.status)}
                      </span>
                    </td>
                    <td className="p-3">
                      <div className="font-semibold text-ink">
                        {formatPrice(s.priceCents, s.currency)}
                      </div>
                      <div className="flex items-center gap-1.5 text-xs text-mist">
                        <span
                          className={`font-medium ${
                            s.paymentStatus === "paid"
                              ? "text-success-ink"
                              : s.paymentStatus === "refunded" || s.paymentStatus === "disputed"
                              ? "text-danger-ink"
                              : "text-warning-ink"
                          }`}
                        >
                          {enumLabel(tAdmin, "paymentStatus", s.paymentStatus)}
                        </span>
                        <span>•</span>
                        <span>{enumLabel(tAdmin, "paymentProvider", s.paymentProvider)}</span>
                      </div>
                    </td>
                    <td className="p-3 text-end">
                      <div className="inline-flex items-center gap-2">
                        <button
                          onClick={() => setViewSession(s)}
                          className="text-xs font-semibold text-brand-deep hover:underline"
                        >
                          {t("view")}
                        </button>
                        <button
                          onClick={() => {
                            const ended = Date.parse(s.startsAt) + s.durationMin * 60_000 <= Date.now();
                            setEditSession(s);
                            setFormStatus(s.status);
                            setFormPaymentStatus(s.paymentStatus);
                            setEditOptions({
                              status: s.status === "confirmed" && ended ? [s.status, "completed"] : [s.status],
                              payment:
                                s.paymentStatus === "unpaid" &&
                                s.paymentProvider === "manual" &&
                                (s.status === "confirmed" || s.status === "completed")
                                  ? [s.paymentStatus, "paid"]
                                  : [s.paymentStatus],
                            });
                            setActionError(null);
                          }}
                          className="text-xs font-semibold text-ink hover:underline"
                        >
                          {t("edit")}
                        </button>
                        {s.paymentStatus === "paid" && (
                          <button
                            onClick={() => {
                              setRefundTarget(s);
                              setRefundReason("");
                              setActionError(null);
                            }}
                            className="text-xs font-bold text-danger-ink hover:underline flex items-center gap-1"
                          >
                            <IconCard size={12} />
                            {t("refundAction")}
                          </button>
                        )}
                        {!s.status.startsWith("cancelled") && (
                          <button
                            onClick={() => {
                              setCancelTarget(s);
                              setCancelReason("");
                              setActionError(null);
                            }}
                            className="text-xs font-semibold text-mist hover:text-ink hover:underline"
                          >
                            {t("cancelAction")}
                          </button>
                        )}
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
              disabled={sessions.length < 20}
              onClick={() => setPage((p) => p + 1)}
              className="btn btn-secondary text-xs px-2.5 py-1"
            >
              {t("nextPage")}
            </button>
          </div>
        </div>
      </div>

      {/* View Detail Modal */}
      {viewSession && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4">
          <div className="card w-full max-w-lg p-6 bg-white relative">
            <button
              onClick={() => setViewSession(null)}
              className="absolute top-4 end-4 text-mist hover:text-ink"
            >
              <IconClose size={20} />
            </button>
            <h2 className="display text-xl font-bold mb-4">{t("sessionDetails")}</h2>
            <div className="space-y-3 text-sm">
              <div className="flex justify-between border-b border-line pb-2">
                <span className="text-mist">{t("orderColumn")}:</span>
                <span className="font-mono text-xs">{viewSession.id}</span>
              </div>
              <div className="flex justify-between border-b border-line pb-2">
                <span className="text-mist">{t("clientColumn")}:</span>
                <span className="font-medium">{viewSession.clientName} ({viewSession.clientEmail})</span>
              </div>
              <div className="flex justify-between border-b border-line pb-2">
                <span className="text-mist">{t("therapistColumn")}:</span>
                <span className="font-medium">{viewSession.therapistName} ({viewSession.therapistEmail})</span>
              </div>
              <div className="flex justify-between border-b border-line pb-2">
                <span className="text-mist">{t("timeColumn")}:</span>
                <span>{formatDateTime(viewSession.startsAt)} ({minutes.format(viewSession.durationMin)})</span>
              </div>
              <div className="flex justify-between border-b border-line pb-2">
                <span className="text-mist">{t("priceLabel")}:</span>
                <span className="font-semibold">{formatPrice(viewSession.priceCents, viewSession.currency)}</span>
              </div>
              <div className="flex justify-between border-b border-line pb-2">
                <span className="text-mist">{t("feeBreakdown")}:</span>
                <span className="text-xs">
                  Platform: {formatPrice(viewSession.platformFeeCents, viewSession.currency)} | Payout: {formatPrice(viewSession.therapistPayoutCents, viewSession.currency)}
                </span>
              </div>
              {viewSession.stripePaymentIntentId && (
                <div className="flex justify-between border-b border-line pb-2">
                  <span className="text-mist">Stripe Intent:</span>
                  <span className="font-mono text-xs">{viewSession.stripePaymentIntentId}</span>
                </div>
              )}
              {viewSession.videoRoomUrl && (
                <div className="flex justify-between border-b border-line pb-2">
                  <span className="text-mist">Video Room:</span>
                  <a
                    href={viewSession.videoRoomUrl}
                    target="_blank"
                    rel="noreferrer"
                    className="text-xs text-brand-deep hover:underline"
                  >
                    Open Daily Room
                  </a>
                </div>
              )}
            </div>
            <div className="mt-6 flex justify-end">
              <button
                onClick={() => setViewSession(null)}
                className="btn btn-secondary text-sm"
              >
                {tCommon("close")}
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Edit Modal */}
      {editSession && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4">
          <div className="card w-full max-w-md p-6 bg-white relative">
            <button
              onClick={() => setEditSession(null)}
              className="absolute top-4 end-4 text-mist hover:text-ink"
            >
              <IconClose size={20} />
            </button>
            <h2 className="display text-xl font-bold mb-4">{t("editSession")}</h2>
            {actionError && (
              <div className="p-3 mb-4 rounded border border-danger bg-danger-wash text-danger-ink text-xs">
                {actionError}
              </div>
            )}
            <form onSubmit={handleUpdate} className="space-y-4">
              <div>
                <label className="block text-xs font-semibold mb-1">{t("statusColumn")}</label>
                <select
                  value={formStatus}
                  onChange={(e) => setFormStatus(e.target.value)}
                  className="input w-full text-sm font-semibold"
                >
                  {editOptions.status.map((v) => (
                    <option key={v} value={v}>
                      {enumLabel(tAdmin, "bookingStatus", v)}
                    </option>
                  ))}
                </select>
              </div>
              <div>
                <label className="block text-xs font-semibold mb-1">{t("paymentStatusLabel")}</label>
                <select
                  value={formPaymentStatus}
                  onChange={(e) => setFormPaymentStatus(e.target.value)}
                  className="input w-full text-sm font-semibold"
                >
                  {editOptions.payment.map((v) => (
                    <option key={v} value={v}>
                      {enumLabel(tAdmin, "paymentStatus", v)}
                    </option>
                  ))}
                </select>
                {editOptions.status.length + editOptions.payment.length === 2 && (
                  <p className="mt-2 text-xs text-mist">{t("editNothing")}</p>
                )}
              </div>
              <div className="flex justify-end gap-2 pt-2">
                <button
                  type="button"
                  onClick={() => setEditSession(null)}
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

      {/* Stripe Return / Refund Confirmation Modal */}
      {refundTarget && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4">
          <div className="card w-full max-w-md p-6 bg-white relative">
            <button
              onClick={() => {
                setRefundTarget(null);
                setActionError(null);
              }}
              className="absolute top-4 end-4 text-mist hover:text-ink"
            >
              <IconClose size={20} />
            </button>
            <h2 className="display text-xl font-bold text-danger-ink mb-2">
              {t("refundStripeTitle")}
            </h2>
            {actionError && (
              <div className="p-3 mb-4 rounded border border-danger bg-danger-wash text-danger-ink text-xs">
                {actionError}
              </div>
            )}
            <p className="text-xs text-ink/80 mb-4">
              {t("refundStripeWarning", {
                amount: formatPrice(refundTarget.priceCents, refundTarget.currency),
                client: refundTarget.clientName,
              })}
            </p>
            <div className="p-3 mb-4 rounded border border-line bg-canvas text-xs font-mono text-mist">
              PaymentIntent: {refundTarget.stripePaymentIntentId || "—"}
            </div>
            <div className="mb-4">
              <label className="block text-xs font-semibold mb-1">{t("refundReason")}</label>
              <input
                type="text"
                placeholder={t("refundReasonPlaceholder")}
                value={refundReason}
                onChange={(e) => setRefundReason(e.target.value)}
                className="input w-full text-sm"
              />
            </div>
            <div className="flex justify-end gap-2">
              <button
                type="button"
                onClick={() => {
                  setRefundTarget(null);
                  setActionError(null);
                }}
                className="btn btn-secondary text-sm"
              >
                {tCommon("cancel")}
              </button>
              <button
                type="button"
                disabled={saving}
                onClick={handleRefund}
                className="btn btn-danger text-sm"
              >
                {saving ? t("processingRefund") : t("confirmRefundAction")}
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Cancel Confirmation Modal */}
      {cancelTarget && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4">
          <div className="card w-full max-w-sm p-6 bg-white text-center relative">
            <button
              onClick={() => {
                setCancelTarget(null);
                setActionError(null);
              }}
              className="absolute top-4 end-4 text-mist hover:text-ink"
            >
              <IconClose size={20} />
            </button>
            <h3 className="display text-lg font-bold text-ink mb-2">
              {t("cancelSessionTitle")}
            </h3>
            {actionError && (
              <div className="p-3 mb-4 rounded border border-danger bg-danger-wash text-danger-ink text-xs text-start">
                {actionError}
              </div>
            )}
            <p className="text-xs text-mist mb-4">
              {t("cancelSessionBody")}
            </p>
            <input
              type="text"
              placeholder={t("cancelReasonPlaceholder")}
              value={cancelReason}
              onChange={(e) => setCancelReason(e.target.value)}
              className="input w-full text-sm mb-4"
            />
            <div className="flex justify-center gap-3">
              <button
                onClick={() => {
                  setCancelTarget(null);
                  setActionError(null);
                }}
                className="btn btn-secondary text-sm"
              >
                {tCommon("cancel")}
              </button>
              <button
                onClick={handleCancel}
                disabled={saving}
                className="btn btn-primary text-sm"
              >
                {saving ? tCommon("saving") : t("confirmCancelAction")}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
