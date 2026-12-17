"use client";

import { dateFormatter } from "@/lib/dates";
import { useState, useCallback } from "react";
import { useTranslations, useLocale } from "next-intl";
import { useSearchParams } from "next/navigation";
import { apiFetch } from "@/lib/api";
import { useLoader } from "@/lib/use-loader";
import { IconCheck, IconClose, IconDoc, IconKey } from "@/components/icons";
import { ReviewDocuments } from "@/features/vetting/components/review-documents";
import { Notice, Panel, StatePanel, StatusPill, type Tone } from "./admin-ui";
import { Dialog } from "./dialog";
import { OverrideReason, overrideError, reasonValid } from "./override-reason";
import { useAdminGrant } from "../use-admin-grant";

/** API refusals of a vetting decision that a reviewer can act on. */
const STEP_ERRORS: Record<string, string> = {
  documents_required: "errorDocumentsRequired",
  second_reviewer_required: "errorSecondReviewer",
  step_locked: "errorStepLocked",
};

type QueueTherapist = {
  id: string;
  name: string;
  email: string;
  headline?: string | null;
  licenseCountry?: string | null;
  licenseNumber?: string | null;
  vettingStatus: string;
  vettingCredentials: string;
  vettingCulturalReview: string;
  vettingTrialSessions: string;
  payoutsEnabled: boolean;
};

type StatusLog = {
  id: string;
  fromStatus: string;
  toStatus: string;
  stage: string;
  outcome?: string | null;
  note?: string | null;
  reviewerName: string;
  createdAt: string;
};

type Step = "credentials" | "culturalReview" | "trialSessions";
const STEPS: Step[] = ["credentials", "culturalReview", "trialSessions"];
const OUTCOMES = ["pending", "passed", "failed"] as const;

function isAwaiting(status: string): boolean {
  return status === "pending" || status === "in_review";
}

export function statusTone(status: string): Tone {
  if (status === "approved" || status === "passed") return "success";
  if (status === "rejected" || status === "failed") return "danger";
  if (status === "in_review") return "info";
  return "warning";
}

function stepOf(th: QueueTherapist, step: Step): string {
  if (step === "credentials") return th.vettingCredentials;
  if (step === "culturalReview") return th.vettingCulturalReview;
  return th.vettingTrialSessions;
}

const NO_QUEUE: QueueTherapist[] = [];
const NO_HISTORY: StatusLog[] = [];

export function TherapistStatusPipeline() {
  const tAdmin = useTranslations("Admin");
  const tTherapists = useTranslations("Admin.therapists");
  const tOverride = useTranslations("Admin.override");
  const tCommon = useTranslations("Common");
  const locale = useLocale();
  const searchParams = useSearchParams();
  const queryId = searchParams.get("id");
  const { canOverride } = useAdminGrant();

  // The reviewer's pick (or the ?id= link). Until they pick, the first
  // therapist awaiting review is shown; acting on one pins it.
  const [chosenId, setSelectedId] = useState<string | null>(queryId);
  const [note, setNote] = useState("");
  const [updating, setUpdating] = useState(false);
  const [actionError, setActionError] = useState<string | null>(null);
  const [overriding, setOverriding] = useState(false);
  const [filing, setFiling] = useState(false);
  const [docsVersion, setDocsVersion] = useState(0);
  const [flash, setFlash] = useState<string | null>(null);
  const [search, setSearch] = useState("");

  const loadQueue = useCallback(async (): Promise<QueueTherapist[]> => {
    try {
      const res = await apiFetch<{ therapists: QueueTherapist[] }>("/api/v1/admin/therapists/queue");
      if (res.ok && Array.isArray(res.therapists)) return res.therapists;
    } catch {
      // An unreadable queue shows as empty.
    }
    return NO_QUEUE;
  }, []);
  const { data: queue, loading, reload: fetchQueue } = useLoader(loadQueue, NO_QUEUE);
  const selectedId = chosenId ?? (queue.find((th) => isAwaiting(th.vettingStatus)) ?? queue[0])?.id ?? null;

  const loadHistory = useCallback(async (): Promise<StatusLog[]> => {
    if (!selectedId) return NO_HISTORY;
    try {
      const res = await apiFetch<{ history: StatusLog[] }>(`/api/v1/admin/therapists/${selectedId}/status-history`);
      if (res.ok && Array.isArray(res.history)) return res.history;
    } catch {
      // An unreadable history shows as empty.
    }
    return NO_HISTORY;
  }, [selectedId]);
  const { data: history, reload: fetchHistory } = useLoader(loadHistory, NO_HISTORY);

  const selected = queue.find((th) => th.id === selectedId) ?? null;

  const handleSetStep = async (step: string, outcome: string) => {
    if (!selectedId) return;
    setSelectedId(selectedId);
    setUpdating(true);
    setActionError(null);
    setFlash(null);
    try {
      const res = await apiFetch(`/api/v1/admin/therapists/${selectedId}/vetting`, {
        method: "POST",
        json: { step, outcome },
      });
      if (res.ok) {
        fetchQueue();
        fetchHistory();
      } else {
        setActionError(tTherapists(STEP_ERRORS[res.error] ?? "errorAction"));
      }
    } catch {
      setActionError(tTherapists("errorAction"));
    } finally {
      setUpdating(false);
    }
  };

  const handleAddNote = async () => {
    if (!selectedId || !note.trim()) return;
    setSelectedId(selectedId);
    setUpdating(true);
    setActionError(null);
    try {
      const res = await apiFetch(`/api/v1/admin/therapists/${selectedId}/status`, {
        method: "POST",
        json: { note: note.trim() },
      });
      if (res.ok) {
        setNote("");
        fetchHistory();
      } else {
        setActionError(tTherapists("errorAction"));
      }
    } catch {
      setActionError(tTherapists("errorAction"));
    } finally {
      setUpdating(false);
    }
  };

  const historyLabel = (h: StatusLog) => {
    if ((STEPS as string[]).includes(h.stage)) {
      return `${tAdmin(`step.${h.stage}`)}: ${h.outcome ? tAdmin(`stepStatus.${h.outcome}`) : ""}`;
    }
    if (h.stage === "note") return tTherapists("historyNote");
    if (h.stage === "licence_changed") return tTherapists("historyLicenceChanged");
    if (h.stage === "override") return tOverride("historyLabel");
    return h.stage;
  };

  const formatDate = (iso: string) => {
    try {
      return dateFormatter(locale, { dateStyle: "medium", timeStyle: "short" }).format(new Date(iso));
    } catch {
      return iso;
    }
  };

  // Only open decisions are "awaiting review" (audit F-30); approved and
  // rejected profiles are listed apart, so they can still be opened.
  const q = search.trim().toLowerCase();
  const matches = (th: QueueTherapist) =>
    !q || th.name.toLowerCase().includes(q) || th.email.toLowerCase().includes(q) || (th.licenseNumber ?? "").toLowerCase().includes(q);
  const awaiting = queue.filter((th) => isAwaiting(th.vettingStatus) && matches(th));
  const decided = queue.filter((th) => !isAwaiting(th.vettingStatus) && matches(th));

  const rosterItem = (th: QueueTherapist) => {
    const active = th.id === selectedId;
    const passed = STEPS.filter((s) => stepOf(th, s) === "passed").length;
    return (
      <li key={th.id}>
        <button
          type="button"
          onClick={() => {
            setSelectedId(th.id);
            setActionError(null);
            setFlash(null);
          }}
          aria-current={active ? "true" : undefined}
          className={`relative w-full rounded-btn border px-4 py-3 text-start transition-colors ${
            active ? "border-brand bg-brand-wash" : "border-transparent hover:bg-canvas"
          }`}
        >
          {active && <span aria-hidden className="absolute inset-y-3 start-0 w-0.5 rounded-full bg-brand" />}
          <div className="flex items-start justify-between gap-2">
            <div className="min-w-0">
              <p className="truncate text-sm font-semibold text-ink">{th.name}</p>
              <p className="truncate text-xs text-mist" dir="ltr">
                {th.email}
              </p>
            </div>
            <StatusPill tone={statusTone(th.vettingStatus)}>{tAdmin(`status.${th.vettingStatus}`)}</StatusPill>
          </div>
          <div className="mt-2 flex items-center gap-1" aria-label={tOverride("stepsDone", { count: passed })}>
            {STEPS.map((s) => (
              <span
                key={s}
                aria-hidden
                className={`h-1 flex-1 rounded-full ${
                  stepOf(th, s) === "passed" ? "bg-brand" : stepOf(th, s) === "failed" ? "bg-danger" : "bg-line"
                }`}
              />
            ))}
          </div>
        </button>
      </li>
    );
  };

  return (
    <div className="grid grid-cols-1 gap-6 lg:grid-cols-[20rem_minmax(0,1fr)]">
      {/* Roster */}
      <aside className="card flex flex-col self-start lg:sticky lg:top-24 lg:max-h-[calc(100dvh-8rem)]">
        <div className="border-b border-line p-4">
          <label className="block">
            <span className="sr-only">{tOverride("searchRoster")}</span>
            <input
              type="search"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder={tOverride("searchRoster")}
              className="input h-11"
            />
          </label>
        </div>
        <div className="min-h-0 flex-1 overflow-y-auto p-2">
          <h2 className="px-2 pb-1 pt-2 text-xs font-semibold text-mist">
            {tTherapists("queueHeading")} · {new Intl.NumberFormat(locale).format(awaiting.length)}
          </h2>
          {loading && queue.length === 0 ? (
            <div className="space-y-2 p-2" role="status" aria-label={tCommon("loading")}>
              {[0, 1, 2].map((i) => (
                <span key={i} className="skeleton block h-14" />
              ))}
            </div>
          ) : awaiting.length === 0 ? (
            <p className="px-2 py-4 text-sm text-mist">{tTherapists("queueEmpty")}</p>
          ) : (
            <ul className="space-y-1">{awaiting.map(rosterItem)}</ul>
          )}
          {decided.length > 0 && (
            <>
              <h2 className="px-2 pb-1 pt-4 text-xs font-semibold text-mist">
                {tTherapists("decidedHeading")} · {new Intl.NumberFormat(locale).format(decided.length)}
              </h2>
              <ul className="space-y-1">{decided.map(rosterItem)}</ul>
            </>
          )}
        </div>
      </aside>

      {/* Detail */}
      <div className="min-w-0 space-y-6">
        {selected ? (
          <>
            <section className="card p-6">
              <div className="flex flex-wrap items-start justify-between gap-4">
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-3">
                    <h2 className="display text-2xl font-semibold text-ink">{selected.name}</h2>
                    <StatusPill tone={statusTone(selected.vettingStatus)}>
                      {tAdmin(`status.${selected.vettingStatus}`)}
                    </StatusPill>
                  </div>
                  <p className="mt-1 text-sm text-mist" dir="ltr">
                    {selected.email}
                  </p>
                  {selected.headline && <p className="mt-2 text-sm text-ink">{selected.headline}</p>}
                  {selected.licenseNumber && (
                    <p className="mt-2 text-xs text-mist">
                      {tAdmin("license")}:{" "}
                      <span className="font-mono" dir="ltr">
                        {selected.licenseNumber}
                      </span>{" "}
                      {selected.licenseCountry && `· ${selected.licenseCountry}`}
                    </p>
                  )}
                </div>
                {canOverride && (
                  <div className="flex flex-wrap gap-2">
                    <button
                      type="button"
                      onClick={() => {
                        setSelectedId(selected.id);
                        setFiling(true);
                      }}
                      className="btn btn-secondary inline-flex items-center gap-2 px-4 py-2 text-sm"
                    >
                      <IconDoc size={16} />
                      {tOverride("fileDocument")}
                    </button>
                    <button
                      type="button"
                      onClick={() => {
                        setSelectedId(selected.id);
                        setOverriding(true);
                      }}
                      className="btn btn-primary inline-flex items-center gap-2 px-4 py-2 text-sm"
                    >
                      <IconKey size={16} />
                      {tOverride("overrideReview")}
                    </button>
                  </div>
                )}
              </div>

              {flash && (
                <div className="mt-4" role="status">
                  <Notice tone="success">{flash}</Notice>
                </div>
              )}

              {/* Steps */}
              <h3 className="mt-8 text-sm font-semibold text-ink">{tTherapists("stepsHeading")}</h3>
              {/* Columns follow the detail pane's own width, not the window's. */}
              <div className="@container mt-3">
              <ol className="grid gap-3 @2xl:grid-cols-3">
                {STEPS.map((step, i) => {
                  const status = stepOf(selected, step);
                  return (
                    <li key={step} className="flex flex-col rounded-card border border-line bg-canvas p-4">
                      <div className="flex items-start justify-between gap-2">
                        <span className="flex items-center gap-2 text-sm font-semibold text-ink">
                          <span
                            aria-hidden
                            className={`flex size-6 items-center justify-center rounded-full text-xs ${
                              status === "passed" ? "bg-brand text-on-brand" : "border border-line-strong text-mist"
                            }`}
                          >
                            {status === "passed" ? <IconCheck size={12} /> : new Intl.NumberFormat(locale).format(i + 1)}
                          </span>
                          {tAdmin(`step.${step}`)}
                        </span>
                        <StatusPill tone={statusTone(status)}>{tAdmin(`stepStatus.${status}`)}</StatusPill>
                      </div>
                      <div className="mt-4 flex gap-2">
                        <button
                          type="button"
                          disabled={updating || status === "passed"}
                          onClick={() => handleSetStep(step, "passed")}
                          className="btn btn-secondary flex min-h-11 flex-1 items-center justify-center gap-1 py-1.5 text-xs text-success-ink disabled:opacity-50"
                        >
                          <IconCheck size={12} /> {tAdmin("pass")}
                        </button>
                        <button
                          type="button"
                          disabled={updating || status === "failed"}
                          onClick={() => handleSetStep(step, "failed")}
                          className="btn btn-secondary flex min-h-11 flex-1 items-center justify-center gap-1 py-1.5 text-xs text-danger-ink disabled:opacity-50"
                        >
                          <IconClose size={12} /> {tAdmin("fail")}
                        </button>
                      </div>
                    </li>
                  );
                })}
              </ol>
              </div>
              <p className="mt-3 text-xs text-mist">{tTherapists("statusDerivedNote")}</p>

              {actionError && (
                <div className="mt-4">
                  <Notice tone="danger" role="alert">
                    {actionError}
                    {canOverride && <span className="mt-1 block text-mist">{tOverride("stepErrorHint")}</span>}
                  </Notice>
                </div>
              )}
            </section>

            <Panel title={tTherapists("documentsHeading")}>
              <ReviewDocuments key={`${selected.id}-${docsVersion}`} therapistId={selected.id} />
            </Panel>

            <Panel title={tTherapists("addStatusNote")}>
              <label htmlFor="vetting-note" className="sr-only">
                {tTherapists("addStatusNote")}
              </label>
              <textarea
                id="vetting-note"
                rows={3}
                placeholder={tTherapists("notePlaceholder")}
                value={note}
                onChange={(e) => setNote(e.target.value)}
                className="input"
              />
              <div className="mt-3 flex justify-end">
                <button
                  type="button"
                  disabled={updating || !note.trim()}
                  onClick={handleAddNote}
                  className="btn btn-secondary px-4 py-2 text-sm disabled:opacity-50"
                >
                  {tTherapists("addNote")}
                </button>
              </div>
            </Panel>

            <Panel title={tTherapists("statusTimeline")}>
              {history.length === 0 ? (
                <p className="text-sm text-mist">{tTherapists("noHistory")}</p>
              ) : (
                <ol className="space-y-5">
                  {history.map((h) => {
                    const override = h.stage === "override";
                    return (
                      <li key={h.id} className={`border-s-2 ps-4 ${override ? "border-warning-ink" : "border-brand"}`}>
                        <div className="flex flex-wrap items-center justify-between gap-2">
                          <span className="flex flex-wrap items-center gap-2 text-sm font-semibold text-ink">
                            {override && <StatusPill tone="warning">{tOverride("badge")}</StatusPill>}
                            {historyLabel(h)}
                            {h.fromStatus !== h.toStatus && (
                              <span className="font-normal text-mist">
                                {tAdmin(`status.${h.fromStatus}`)} → {tAdmin(`status.${h.toStatus}`)}
                              </span>
                            )}
                          </span>
                          <time dateTime={h.createdAt} className="text-xs text-mist">
                            {formatDate(h.createdAt)}
                          </time>
                        </div>
                        <p className="mt-0.5 text-xs text-mist">{tTherapists("byReviewer", { name: h.reviewerName })}</p>
                        {h.note && <p className="mt-1 text-sm text-ink">{h.note}</p>}
                      </li>
                    );
                  })}
                </ol>
              )}
            </Panel>
          </>
        ) : (
          <StatePanel title={tTherapists("selectTherapistPrompt")} />
        )}
      </div>

      {overriding && selected && (
        <VettingOverrideDialog
          therapist={selected}
          onClose={() => setOverriding(false)}
          onDone={() => {
            setOverriding(false);
            setActionError(null);
            setFlash(tOverride("vettingDone"));
            fetchQueue();
            fetchHistory();
          }}
        />
      )}
      {filing && selected && (
        <FileDocumentDialog
          therapistId={selected.id}
          onClose={() => setFiling(false)}
          onDone={() => {
            setFiling(false);
            setFlash(tOverride("documentDone"));
            setDocsVersion((v) => v + 1);
          }}
        />
      )}
    </div>
  );
}

function VettingOverrideDialog({
  therapist,
  onClose,
  onDone,
}: {
  therapist: QueueTherapist;
  onClose: () => void;
  onDone: () => void;
}) {
  const t = useTranslations("Admin.override");
  const tAdmin = useTranslations("Admin");
  const tCommon = useTranslations("Common");
  const [steps, setSteps] = useState<Record<Step, string>>({
    credentials: therapist.vettingCredentials,
    culturalReview: therapist.vettingCulturalReview,
    trialSessions: therapist.vettingTrialSessions,
  });
  const [reason, setReason] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const preset = (outcome: "passed" | "failed" | "pending") =>
    setSteps({ credentials: outcome, culturalReview: outcome, trialSessions: outcome });

  const submit = async (event: React.FormEvent) => {
    event.preventDefault();
    if (!reasonValid(reason)) {
      setError(t("errors.reason"));
      return;
    }
    setBusy(true);
    setError(null);
    try {
      const res = await apiFetch(`/api/v1/admin/therapists/${therapist.id}/override`, {
        method: "POST",
        json: { ...steps, reason: reason.trim() },
      });
      if (res.ok) onDone();
      else setError(t(`errors.${overrideError(res.error)}`));
    } catch {
      setError(t("errors.generic"));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog
      title={t("vettingTitle", { name: therapist.name })}
      description={t("vettingIntro")}
      size="lg"
      tone="danger"
      onClose={onClose}
      footer={
        <>
          <button type="button" onClick={onClose} className="btn btn-secondary px-4 py-2 text-sm">
            {tCommon("cancel")}
          </button>
          <button type="submit" form="vetting-override" disabled={busy || !reasonValid(reason)} className="btn btn-primary px-4 py-2 text-sm disabled:opacity-50">
            {busy ? tCommon("saving") : t("apply")}
          </button>
        </>
      }
    >
      <form id="vetting-override" onSubmit={submit} className="space-y-5">
        {error && (
          <Notice tone="danger" role="alert">
            {error}
          </Notice>
        )}
        <div className="flex flex-wrap gap-2">
          <span className="text-sm text-mist">{t("quickSet")}</span>
          <button type="button" onClick={() => preset("passed")} className="btn btn-secondary min-h-11 px-3 py-1 text-xs">
            {t("approveAll")}
          </button>
          <button type="button" onClick={() => preset("failed")} className="btn btn-secondary min-h-11 px-3 py-1 text-xs">
            {t("rejectAll")}
          </button>
          <button type="button" onClick={() => preset("pending")} className="btn btn-secondary min-h-11 px-3 py-1 text-xs">
            {t("resetAll")}
          </button>
        </div>
        <div className="grid gap-4 sm:grid-cols-3">
          {STEPS.map((step) => (
            <div key={step}>
              <label htmlFor={`ov-${step}`} className="block text-sm font-semibold text-ink">
                {tAdmin(`step.${step}`)}
              </label>
              <select
                id={`ov-${step}`}
                value={steps[step]}
                onChange={(e) => setSteps((s) => ({ ...s, [step]: e.target.value }))}
                className="input mt-1.5"
              >
                {OUTCOMES.map((o) => (
                  <option key={o} value={o}>
                    {tAdmin(`stepStatus.${o}`)}
                  </option>
                ))}
              </select>
            </div>
          ))}
        </div>
        <OverrideReason id="vetting-override-reason" value={reason} onChange={setReason} />
      </form>
    </Dialog>
  );
}

function FileDocumentDialog({
  therapistId,
  onClose,
  onDone,
}: {
  therapistId: string;
  onClose: () => void;
  onDone: () => void;
}) {
  const t = useTranslations("Admin.override");
  const tDocs = useTranslations("Vetting.documents");
  const tCommon = useTranslations("Common");
  const [kind, setKind] = useState("license");
  const [file, setFile] = useState<File | null>(null);
  const [reason, setReason] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async (event: React.FormEvent) => {
    event.preventDefault();
    if (!file) return;
    if (!reasonValid(reason)) {
      setError(t("errors.reason"));
      return;
    }
    setBusy(true);
    setError(null);
    const form = new FormData();
    form.set("kind", kind);
    form.set("reason", reason.trim());
    form.set("file", file);
    try {
      const res = await apiFetch(`/api/v1/admin/therapists/${therapistId}/documents`, { method: "POST", form });
      if (res.ok) onDone();
      else setError(t(`errors.${overrideError(res.error)}`));
    } catch {
      setError(t("errors.generic"));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog
      title={t("fileTitle")}
      description={t("fileIntro")}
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
            form="file-document"
            disabled={busy || !file || !reasonValid(reason)}
            className="btn btn-primary px-4 py-2 text-sm disabled:opacity-50"
          >
            {busy ? tDocs("uploading") : tDocs("upload")}
          </button>
        </>
      }
    >
      <form id="file-document" onSubmit={submit} className="space-y-5">
        {error && (
          <Notice tone="danger" role="alert">
            {error}
          </Notice>
        )}
        <div className="grid gap-4 sm:grid-cols-2">
          <div>
            <label htmlFor="file-kind" className="block text-sm font-semibold text-ink">
              {tDocs("kindLabel")}
            </label>
            <select id="file-kind" value={kind} onChange={(e) => setKind(e.target.value)} className="input mt-1.5">
              {["license", "identity", "qualification", "insurance", "other"].map((k) => (
                <option key={k} value={k}>
                  {tDocs(`kind.${k}`)}
                </option>
              ))}
            </select>
          </div>
          <div>
            <label htmlFor="file-input" className="block text-sm font-semibold text-ink">
              {tDocs("fileLabel")}
            </label>
            <input
              id="file-input"
              type="file"
              accept="application/pdf,image/jpeg,image/png"
              onChange={(e) => setFile(e.target.files?.[0] ?? null)}
              aria-describedby="file-hint"
              className="input mt-1.5"
            />
            <p id="file-hint" className="mt-1.5 text-xs text-mist">
              {tDocs("hint")}
            </p>
          </div>
        </div>
        <OverrideReason id="file-reason" value={reason} onChange={setReason} />
      </form>
    </Dialog>
  );
}
