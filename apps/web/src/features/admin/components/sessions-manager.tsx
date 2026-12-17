"use client";

import { dateFormatter } from "@/lib/dates";
import { useState, useCallback } from "react";
import { useTranslations, useLocale } from "next-intl";
import { ADMIN_ENUMS, enumLabel } from "@/features/admin/enum-labels";
import { apiFetch } from "@/lib/api";
import { EMPTY_PAGE, useLoader, type Page } from "@/lib/use-loader";
import { IconKey } from "@/components/icons";
import { Notice, StatusPill, TableMessageRow, TableShell, Toolbar, type Tone } from "./admin-ui";
import { Dialog } from "./dialog";
import { OverrideReason, overrideError, reasonValid } from "./override-reason";
import { useAdminGrant } from "../use-admin-grant";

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

const PAGE_SIZE = 20;

export function bookingTone(status: string): Tone {
  if (status === "confirmed") return "success";
  if (status === "completed") return "brand";
  if (status.startsWith("cancelled")) return "danger";
  return "warning";
}

export function paymentTone(status: string): Tone {
  if (status === "paid" || status === "covered") return "success";
  if (status === "refunded" || status === "disputed") return "danger";
  return "warning";
}

type Mode = { kind: "view" | "edit" | "override" | "refund" | "cancel"; session: SessionItem };

export function SessionsManager() {
  const t = useTranslations("Admin.sessions");
  const tAdmin = useTranslations("Admin");
  const tCommon = useTranslations("Common");
  const locale = useLocale();
  const { canOverride } = useAdminGrant();
  const num = new Intl.NumberFormat(locale);

  const [query, setQuery] = useState("");
  const [statusFilter, setStatusFilter] = useState("");
  const [paymentStatusFilter, setPaymentStatusFilter] = useState("");
  const [providerFilter, setProviderFilter] = useState("");
  const [page, setPage] = useState(1);
  const [mode, setMode] = useState<Mode | null>(null);
  const [flash, setFlash] = useState<string | null>(null);

  const loadSessions = useCallback(async (): Promise<Page<SessionItem>> => {
    try {
      const q = new URLSearchParams();
      q.set("page", page.toString());
      q.set("limit", String(PAGE_SIZE));
      if (query) q.set("query", query);
      if (statusFilter) q.set("status", statusFilter);
      if (paymentStatusFilter) q.set("paymentStatus", paymentStatusFilter);
      if (providerFilter) q.set("paymentProvider", providerFilter);
      const res = await apiFetch<{ sessions: SessionItem[]; total: number }>(`/api/v1/admin/sessions?${q.toString()}`);
      if (res.ok && Array.isArray(res.sessions)) return { items: res.sessions, total: res.total ?? 0 };
    } catch {
      // An unreadable page shows as empty.
    }
    return EMPTY_PAGE;
  }, [page, query, statusFilter, paymentStatusFilter, providerFilter]);
  const {
    data: { items: sessions, total },
    loading,
    reload,
  } = useLoader(loadSessions, EMPTY_PAGE);

  const formatPrice = (cents: number, cur: string) => {
    try {
      return new Intl.NumberFormat(locale, { style: "currency", currency: cur }).format(cents / 100);
    } catch {
      return `${cents / 100} ${cur}`;
    }
  };
  const formatDateTime = (iso: string) => {
    try {
      return dateFormatter(locale, { dateStyle: "medium", timeStyle: "short" }).format(new Date(iso));
    } catch {
      return iso;
    }
  };

  const done = (message: string) => {
    setMode(null);
    setFlash(message);
    reload();
  };

  const filtered = Boolean(query || statusFilter || paymentStatusFilter || providerFilter);
  const pages = Math.max(1, Math.ceil(total / PAGE_SIZE));

  return (
    <div className="space-y-6">
      {flash && (
        <div role="status">
          <Notice tone="success">{flash}</Notice>
        </div>
      )}

      <TableShell
        caption={t("title")}
        toolbar={
          <Toolbar
            end={
              filtered && (
                <button
                  type="button"
                  onClick={() => {
                    setQuery("");
                    setStatusFilter("");
                    setPaymentStatusFilter("");
                    setProviderFilter("");
                    setPage(1);
                  }}
                  className="btn btn-secondary px-3 py-2 text-sm"
                >
                  {t("clearFilters")}
                </button>
              )
            }
          >
            <label className="block w-full sm:w-64">
              <span className="sr-only">{t("searchPlaceholder")}</span>
              <input
                type="search"
                placeholder={t("searchPlaceholder")}
                value={query}
                onChange={(e) => {
                  setQuery(e.target.value);
                  setPage(1);
                }}
                className="input h-11"
              />
            </label>
            <label className="block">
              <span className="sr-only">{t("statusColumn")}</span>
              <select
                value={statusFilter}
                onChange={(e) => {
                  setStatusFilter(e.target.value);
                  setPage(1);
                }}
                className="input h-11 w-auto"
              >
                <option value="">{t("allStatuses")}</option>
                {ADMIN_ENUMS.bookingStatus.map((v) => (
                  <option key={v} value={v}>
                    {enumLabel(tAdmin, "bookingStatus", v)}
                  </option>
                ))}
              </select>
            </label>
            <label className="block">
              <span className="sr-only">{t("paymentStatusLabel")}</span>
              <select
                value={paymentStatusFilter}
                onChange={(e) => {
                  setPaymentStatusFilter(e.target.value);
                  setPage(1);
                }}
                className="input h-11 w-auto"
              >
                <option value="">{t("allPaymentStatuses")}</option>
                {ADMIN_ENUMS.paymentStatus.map((v) => (
                  <option key={v} value={v}>
                    {enumLabel(tAdmin, "paymentStatus", v)}
                  </option>
                ))}
              </select>
            </label>
            <label className="block">
              <span className="sr-only">{t("gatewayLabel")}</span>
              <select
                value={providerFilter}
                onChange={(e) => {
                  setProviderFilter(e.target.value);
                  setPage(1);
                }}
                className="input h-11 w-auto"
              >
                <option value="">{t("allGateways")}</option>
                {(["stripe", "paypal", "manual"] as const).map((v) => (
                  <option key={v} value={v}>
                    {enumLabel(tAdmin, "paymentProvider", v)}
                  </option>
                ))}
              </select>
            </label>
          </Toolbar>
        }
        footer={
          <div className="flex flex-wrap items-center justify-between gap-3 text-sm text-mist">
            <span>{t("totalCount", { count: total })}</span>
            <div className="flex items-center gap-2">
              <span>{t("pageOf", { page: num.format(page), pages: num.format(pages) })}</span>
              <button
                type="button"
                disabled={page <= 1}
                onClick={() => setPage((p) => p - 1)}
                className="btn btn-secondary px-3 py-1.5 text-sm disabled:opacity-50"
              >
                {t("prevPage")}
              </button>
              <button
                type="button"
                disabled={page >= pages}
                onClick={() => setPage((p) => p + 1)}
                className="btn btn-secondary px-3 py-1.5 text-sm disabled:opacity-50"
              >
                {t("nextPage")}
              </button>
            </div>
          </div>
        }
      >
        <thead>
          <tr>
            <th scope="col">{t("timeColumn")}</th>
            <th scope="col">{t("clientColumn")}</th>
            <th scope="col">{t("therapistColumn")}</th>
            <th scope="col">{t("statusColumn")}</th>
            <th scope="col">{t("paymentColumn")}</th>
            <th scope="col" className="text-end">
              {t("actionsColumn")}
            </th>
          </tr>
        </thead>
        <tbody>
          {loading && sessions.length === 0 ? (
            <TableMessageRow colSpan={6} loading title={tCommon("loading")} />
          ) : sessions.length === 0 ? (
            <TableMessageRow colSpan={6} title={t("noSessionsFound")} body={filtered ? t("noSessionsFiltered") : undefined} />
          ) : (
            sessions.map((s) => (
              <tr key={s.id}>
                <td>
                  <p className="font-medium text-ink">{formatDateTime(s.startsAt)}</p>
                  <p className="text-xs text-mist">
                    {t("durationFormat", { minutes: num.format(s.durationMin), format: enumLabel(tAdmin, "format", s.format) })}
                  </p>
                </td>
                <td>
                  <p className="font-medium text-ink">{s.clientName}</p>
                  <p className="text-xs text-mist" dir="ltr">
                    {s.clientEmail}
                  </p>
                </td>
                <td>
                  <p className="font-medium text-ink">{s.therapistName}</p>
                  <p className="text-xs text-mist" dir="ltr">
                    {s.therapistEmail}
                  </p>
                </td>
                <td>
                  <StatusPill tone={bookingTone(s.status)}>{enumLabel(tAdmin, "bookingStatus", s.status)}</StatusPill>
                </td>
                <td>
                  <p className="font-semibold tabular-nums text-ink">{formatPrice(s.priceCents, s.currency)}</p>
                  <p className="mt-1 flex flex-wrap items-center gap-1.5">
                    <StatusPill tone={paymentTone(s.paymentStatus)} dot={false}>
                      {enumLabel(tAdmin, "paymentStatus", s.paymentStatus)}
                    </StatusPill>
                    <span className="text-xs text-mist">{enumLabel(tAdmin, "paymentProvider", s.paymentProvider)}</span>
                  </p>
                </td>
                <td className="text-end">
                  <div className="inline-flex flex-wrap items-center justify-end gap-1">
                    <RowAction onClick={() => setMode({ kind: "view", session: s })}>{t("view")}</RowAction>
                    <RowAction onClick={() => setMode({ kind: "edit", session: s })}>{t("edit")}</RowAction>
                    {s.paymentStatus === "paid" && (
                      <RowAction tone="danger" onClick={() => setMode({ kind: "refund", session: s })}>
                        {t("refundAction")}
                      </RowAction>
                    )}
                    {!s.status.startsWith("cancelled") && (
                      <RowAction onClick={() => setMode({ kind: "cancel", session: s })}>{t("cancelAction")}</RowAction>
                    )}
                    {canOverride && (
                      <RowAction tone="override" onClick={() => setMode({ kind: "override", session: s })}>
                        <IconKey size={14} />
                        <span className="sr-only sm:not-sr-only">{t("override")}</span>
                      </RowAction>
                    )}
                  </div>
                </td>
              </tr>
            ))
          )}
        </tbody>
      </TableShell>

      {mode?.kind === "view" && (
        <Dialog title={t("sessionDetails")} onClose={() => setMode(null)} size="lg"
          footer={
            <button type="button" onClick={() => setMode(null)} className="btn btn-secondary px-4 py-2 text-sm">
              {tCommon("close")}
            </button>
          }
        >
          <dl className="divide-y divide-line text-sm">
            {[
              [t("orderColumn"), <span key="id" className="font-mono text-xs" dir="ltr">{mode.session.id}</span>],
              [t("clientColumn"), `${mode.session.clientName} · ${mode.session.clientEmail}`],
              [t("therapistColumn"), `${mode.session.therapistName} · ${mode.session.therapistEmail}`],
              [t("timeColumn"), formatDateTime(mode.session.startsAt)],
              [t("statusColumn"), enumLabel(tAdmin, "bookingStatus", mode.session.status)],
              [t("priceLabel"), formatPrice(mode.session.priceCents, mode.session.currency)],
              [t("platformFee"), formatPrice(mode.session.platformFeeCents, mode.session.currency)],
              [t("therapistShare"), formatPrice(mode.session.therapistPayoutCents, mode.session.currency)],
              [t("paymentStatusLabel"), enumLabel(tAdmin, "paymentStatus", mode.session.paymentStatus)],
              [t("payoutLabel"), enumLabel(tAdmin, "payoutState", mode.session.payoutState)],
              [t("gatewayLabel"), enumLabel(tAdmin, "paymentProvider", mode.session.paymentProvider)],
              ...(mode.session.stripePaymentIntentId
                ? [[t("paymentReference"), <span key="pi" className="font-mono text-xs" dir="ltr">{mode.session.stripePaymentIntentId}</span>]]
                : []),
            ].map(([label, value], i) => (
              <div key={i} className="flex flex-wrap justify-between gap-x-6 gap-y-1 py-2.5">
                <dt className="text-mist">{label}</dt>
                <dd className="font-medium text-ink">{value}</dd>
              </div>
            ))}
          </dl>
        </Dialog>
      )}

      {mode?.kind === "edit" && (
        <EditDialog session={mode.session} onClose={() => setMode(null)} onDone={() => done(t("savedNotice"))} />
      )}
      {mode?.kind === "override" && (
        <OverrideDialog session={mode.session} onClose={() => setMode(null)} onDone={() => done(t("overrideNotice"))} />
      )}
      {mode?.kind === "refund" && (
        <ReasonActionDialog
          session={mode.session}
          path="refund"
          title={t("refundStripeTitle")}
          body={t("refundStripeWarning", {
            amount: formatPrice(mode.session.priceCents, mode.session.currency),
            client: mode.session.clientName,
          })}
          label={t("refundReason")}
          placeholder={t("refundReasonPlaceholder")}
          confirm={t("confirmRefundAction")}
          busyLabel={t("processingRefund")}
          danger
          onClose={() => setMode(null)}
          onDone={() => done(t("refundNotice"))}
        />
      )}
      {mode?.kind === "cancel" && (
        <ReasonActionDialog
          session={mode.session}
          path="cancel"
          title={t("cancelSessionTitle")}
          body={t("cancelSessionBody")}
          label={t("cancelReason")}
          placeholder={t("cancelReasonPlaceholder")}
          confirm={t("confirmCancelAction")}
          busyLabel={tCommon("saving")}
          onClose={() => setMode(null)}
          onDone={() => done(t("cancelNotice"))}
        />
      )}
    </div>
  );
}

function RowAction({
  onClick,
  tone = "default",
  children,
}: {
  onClick: () => void;
  tone?: "default" | "danger" | "override";
  children: React.ReactNode;
}) {
  const color = { default: "text-ink", danger: "text-danger-ink", override: "text-brand-deep" }[tone];
  return (
    <button
      type="button"
      onClick={onClick}
      className={`inline-flex min-h-11 items-center gap-1 rounded-btn px-2.5 text-xs font-semibold transition-colors hover:bg-canvas ${color}`}
    >
      {children}
    </button>
  );
}

function useErrorText() {
  const t = useTranslations("Admin.sessions");
  return (code: string | undefined) => {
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
}

/** The changes any staff member may make by hand (D-02), worked out when it opens. */
function EditDialog({ session, onClose, onDone }: { session: SessionItem; onClose: () => void; onDone: () => void }) {
  const t = useTranslations("Admin.sessions");
  const tAdmin = useTranslations("Admin");
  const tCommon = useTranslations("Common");
  const errorText = useErrorText();
  const [now] = useState(() => Date.now());
  const ended = Date.parse(session.startsAt) + session.durationMin * 60_000 <= now;
  const upcoming = Date.parse(session.startsAt) > now && (session.status === "pending" || session.status === "confirmed");
  const options = {
    status: session.status === "confirmed" && ended ? [session.status, "completed"] : [session.status],
    payment:
      session.paymentStatus === "unpaid" &&
      session.paymentProvider === "manual" &&
      (session.status === "confirmed" || session.status === "completed")
        ? [session.paymentStatus, "paid"]
        : [session.paymentStatus],
    format: upcoming ? [...ADMIN_ENUMS.format] : [session.format],
  };
  const nothing = options.status.length + options.payment.length + options.format.length === 3;
  const [status, setStatus] = useState(session.status);
  const [payment, setPayment] = useState(session.paymentStatus);
  const [format, setFormat] = useState(session.format);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async (event: React.FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const res = await apiFetch(`/api/v1/admin/sessions/${session.id}`, {
        method: "PATCH",
        json: { status, paymentStatus: payment, format },
      });
      if (res.ok) onDone();
      else setError(errorText(res.error));
    } catch {
      setError(t("errorNetwork"));
    } finally {
      setBusy(false);
    }
  };

  const select = (id: string, label: string, value: string, set: (v: string) => void, values: string[], group: "bookingStatus" | "paymentStatus" | "format") => (
    <div>
      <label htmlFor={id} className="block text-sm font-semibold text-ink">
        {label}
      </label>
      <select id={id} value={value} disabled={values.length < 2} onChange={(e) => set(e.target.value)} className="input mt-1.5">
        {values.map((v) => (
          <option key={v} value={v}>
            {enumLabel(tAdmin, group, v)}
          </option>
        ))}
      </select>
    </div>
  );

  return (
    <Dialog
      title={t("editSession")}
      description={t("editIntro")}
      onClose={onClose}
      footer={
        <>
          <button type="button" onClick={onClose} className="btn btn-secondary px-4 py-2 text-sm">
            {tCommon("cancel")}
          </button>
          <button type="submit" form="edit-session" disabled={busy || nothing} className="btn btn-primary px-4 py-2 text-sm disabled:opacity-50">
            {busy ? tCommon("saving") : t("save")}
          </button>
        </>
      }
    >
      <form id="edit-session" onSubmit={submit} className="space-y-4">
        {error && (
          <Notice tone="danger" role="alert">
            {error}
          </Notice>
        )}
        {select("edit-status", t("statusColumn"), status, setStatus, options.status, "bookingStatus")}
        {select("edit-payment", t("paymentStatusLabel"), payment, setPayment, options.payment, "paymentStatus")}
        {select("edit-format", t("formatLabel"), format, setFormat, options.format, "format")}
        {nothing && <Notice tone="info">{t("editNothing")}</Notice>}
      </form>
    </Dialog>
  );
}

/** The super admin's override: any stored state, with a reason, logged. */
function OverrideDialog({ session, onClose, onDone }: { session: SessionItem; onClose: () => void; onDone: () => void }) {
  const t = useTranslations("Admin.sessions");
  const tOverride = useTranslations("Admin.override");
  const tAdmin = useTranslations("Admin");
  const tCommon = useTranslations("Common");
  const [values, setValues] = useState({
    status: session.status,
    paymentStatus: session.paymentStatus,
    payoutState: session.payoutState,
    format: session.format,
  });
  const [reason, setReason] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const changed =
    values.status !== session.status ||
    values.paymentStatus !== session.paymentStatus ||
    values.payoutState !== session.payoutState ||
    values.format !== session.format;

  const submit = async (event: React.FormEvent) => {
    event.preventDefault();
    if (!reasonValid(reason)) {
      setError(tOverride("errors.reason"));
      return;
    }
    setBusy(true);
    setError(null);
    try {
      const res = await apiFetch(`/api/v1/admin/sessions/${session.id}/override`, {
        method: "POST",
        json: { ...values, reason: reason.trim() },
      });
      if (res.ok) onDone();
      else setError(tOverride(`errors.${overrideError(res.error)}`));
    } catch {
      setError(tOverride("errors.generic"));
    } finally {
      setBusy(false);
    }
  };

  const fields = [
    { key: "status", label: t("statusColumn"), group: "bookingStatus" },
    { key: "paymentStatus", label: t("paymentStatusLabel"), group: "paymentStatus" },
    { key: "payoutState", label: t("payoutLabel"), group: "payoutState" },
    { key: "format", label: t("formatLabel"), group: "format" },
  ] as const;

  return (
    <Dialog
      title={tOverride("sessionTitle")}
      description={tOverride("sessionIntro")}
      size="lg"
      tone="danger"
      onClose={onClose}
      footer={
        <>
          <button type="button" onClick={onClose} className="btn btn-secondary px-4 py-2 text-sm">
            {tCommon("cancel")}
          </button>
          <button
            type="submit"
            form="session-override"
            disabled={busy || !changed || !reasonValid(reason)}
            className="btn btn-primary px-4 py-2 text-sm disabled:opacity-50"
          >
            {busy ? tCommon("saving") : tOverride("apply")}
          </button>
        </>
      }
    >
      <form id="session-override" onSubmit={submit} className="space-y-5">
        {error && (
          <Notice tone="danger" role="alert">
            {error}
          </Notice>
        )}
        <div className="grid gap-4 sm:grid-cols-2">
          {fields.map((f) => (
            <div key={f.key}>
              <label htmlFor={`ov-${f.key}`} className="block text-sm font-semibold text-ink">
                {f.label}
              </label>
              <select
                id={`ov-${f.key}`}
                value={values[f.key]}
                onChange={(e) => setValues((v) => ({ ...v, [f.key]: e.target.value }))}
                className="input mt-1.5"
              >
                {ADMIN_ENUMS[f.group].map((v) => (
                  <option key={v} value={v}>
                    {enumLabel(tAdmin, f.group, v)}
                  </option>
                ))}
              </select>
            </div>
          ))}
        </div>
        <Notice tone="info">{tOverride("sessionSideEffects")}</Notice>
        <OverrideReason id="session-override-reason" value={reason} onChange={setReason} />
      </form>
    </Dialog>
  );
}

/** Refund or cancel: one optional reason, one confirmation. */
function ReasonActionDialog({
  session,
  path,
  title,
  body,
  label,
  placeholder,
  confirm,
  busyLabel,
  danger = false,
  onClose,
  onDone,
}: {
  session: SessionItem;
  path: "refund" | "cancel";
  title: string;
  body: string;
  label: string;
  placeholder: string;
  confirm: string;
  busyLabel: string;
  danger?: boolean;
  onClose: () => void;
  onDone: () => void;
}) {
  const t = useTranslations("Admin.sessions");
  const tCommon = useTranslations("Common");
  const errorText = useErrorText();
  const [reason, setReason] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async () => {
    setBusy(true);
    setError(null);
    try {
      const res = await apiFetch(`/api/v1/admin/sessions/${session.id}/${path}`, { method: "POST", json: { reason } });
      if (res.ok) onDone();
      else setError(errorText(res.error));
    } catch {
      setError(t("errorNetwork"));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog
      title={title}
      description={body}
      tone={danger ? "danger" : "default"}
      onClose={onClose}
      footer={
        <>
          <button type="button" onClick={onClose} className="btn btn-secondary px-4 py-2 text-sm">
            {tCommon("cancel")}
          </button>
          <button
            type="button"
            onClick={submit}
            disabled={busy}
            className={`btn px-4 py-2 text-sm disabled:opacity-50 ${danger ? "btn-danger" : "btn-primary"}`}
          >
            {busy ? busyLabel : confirm}
          </button>
        </>
      }
    >
      <div className="space-y-4">
        {error && (
          <Notice tone="danger" role="alert">
            {error}
          </Notice>
        )}
        <div>
          <label htmlFor={`${path}-reason`} className="block text-sm font-semibold text-ink">
            {label}
          </label>
          <input
            id={`${path}-reason`}
            type="text"
            placeholder={placeholder}
            value={reason}
            maxLength={500}
            onChange={(e) => setReason(e.target.value)}
            className="input mt-1.5"
          />
        </div>
      </div>
    </Dialog>
  );
}
