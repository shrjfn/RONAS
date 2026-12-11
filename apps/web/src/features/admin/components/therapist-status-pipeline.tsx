"use client";

import { dateFormatter } from "@/lib/dates";
import { useState, useEffect, useCallback } from "react";
import { useTranslations, useLocale } from "next-intl";
import { useSearchParams } from "next/navigation";
import { apiFetch } from "@/lib/api";
import { IconCheck, IconClose } from "@/components/icons";
import { ReviewDocuments } from "@/features/vetting/components/review-documents";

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

function isAwaiting(status: string): boolean {
  return status === "pending" || status === "in_review";
}

const STAGES = [
  { key: "credentials" },
  { key: "culturalReview" },
  { key: "trialSessions" },
];

export function TherapistStatusPipeline() {
  const tAdmin = useTranslations("Admin");
  const tTherapists = useTranslations("Admin.therapists");
  const tCommon = useTranslations("Common");
  const locale = useLocale();
  const searchParams = useSearchParams();
  const queryId = searchParams.get("id");

  const [queue, setQueue] = useState<QueueTherapist[]>([]);
  const [selectedId, setSelectedId] = useState<string | null>(queryId);
  const [loading, setLoading] = useState(true);
  const [history, setHistory] = useState<StatusLog[]>([]);
  const [note, setNote] = useState("");
  const [updating, setUpdating] = useState(false);
  const [actionError, setActionError] = useState<string | null>(null);

  const fetchQueue = useCallback(async () => {
    setLoading(true);
    try {
      const res = await apiFetch<{ ok: boolean; therapists: QueueTherapist[] }>("/api/v1/admin/therapists/queue");
      if (res.ok && Array.isArray(res.therapists)) {
        setQueue(res.therapists);
        if (!selectedId && res.therapists.length > 0) {
          const first = res.therapists.find((th) => isAwaiting(th.vettingStatus)) ?? res.therapists[0];
          setSelectedId(first.id);
        }
      } else {
        setQueue([]);
      }
    } catch (err) {
      console.error("fetch queue error:", err);
      setQueue([]);
    } finally {
      setLoading(false);
    }
  }, [selectedId]);

  const fetchHistory = useCallback(async (id: string) => {
    try {
      const res = await apiFetch<{ ok: boolean; history: StatusLog[] }>(`/api/v1/admin/therapists/${id}/status-history`);
      if (res.ok && Array.isArray(res.history)) {
        setHistory(res.history);
      } else {
        setHistory([]);
      }
    } catch {
      setHistory([]);
    }
  }, []);

  useEffect(() => {
    fetchQueue();
  }, [fetchQueue]);

  useEffect(() => {
    if (selectedId) {
      fetchHistory(selectedId);
    }
  }, [selectedId, fetchHistory]);

  const selectedTherapist = (queue || []).find((tItem) => tItem.id === selectedId) || null;

  const handleSetStep = async (step: string, outcome: string) => {
    if (!selectedId) return;
    setUpdating(true);
    setActionError(null);
    try {
      const res = await apiFetch<{ ok: boolean; error?: string }>(`/api/v1/admin/therapists/${selectedId}/vetting`, {
        method: "POST",
        json: { step, outcome },
      });
      if (res.ok) {
        fetchQueue();
        fetchHistory(selectedId);
      } else {
        setActionError(tTherapists(STEP_ERRORS[res.error] ?? "errorAction"));
      }
    } finally {
      setUpdating(false);
    }
  };

  const handleAddNote = async () => {
    if (!selectedId || !note.trim()) return;
    setUpdating(true);
    setActionError(null);
    try {
      const res = await apiFetch<{ ok: boolean; error?: string }>(`/api/v1/admin/therapists/${selectedId}/status`, {
        method: "POST",
        json: { note: note.trim() },
      });
      if (res.ok) {
        setNote("");
        fetchHistory(selectedId);
      } else {
        setActionError(tTherapists("errorAction"));
      }
    } finally {
      setUpdating(false);
    }
  };

  const historyLabel = (h: StatusLog) => {
    if (STAGES.some((s) => s.key === h.stage)) {
      return `${tAdmin(`step.${h.stage}`)}: ${h.outcome ? tAdmin(`stepStatus.${h.outcome}`) : ""}`;
    }
    return h.stage === "note"
      ? tTherapists("historyNote")
      : h.stage === "licence_changed"
        ? tTherapists("historyLicenceChanged")
        : h.stage;
  };

  const formatDate = (iso: string) => {
    try {
      return dateFormatter(locale, { dateStyle: "short", timeStyle: "short" }).format(new Date(iso));
    } catch {
      return iso;
    }
  };

  // Only open decisions are "awaiting review" (audit F-30); approved and
  // rejected profiles are listed apart, so they can still be opened.
  const awaiting = queue.filter((th) => isAwaiting(th.vettingStatus));
  const decided = queue.filter((th) => !isAwaiting(th.vettingStatus));

  const rosterItem = (tItem: QueueTherapist) => {
    const active = tItem.id === selectedId;
    return (
      <button
        key={tItem.id}
        onClick={() => setSelectedId(tItem.id)}
        className={`card w-full text-start p-4 transition-all ${
          active
            ? "border-brand-deep ring-2 ring-brand-deep/20 bg-brand-wash"
            : "hover:bg-canvas"
        }`}
      >
        <div className="flex justify-between items-start gap-2">
          <div>
            <div className="font-semibold text-ink text-sm">{tItem.name}</div>
            <div className="text-xs text-mist">{tItem.email}</div>
          </div>
          <span
            className={`text-xs px-2 py-0.5 rounded font-semibold border ${
              tItem.vettingStatus === "approved"
                ? "bg-brand-wash text-success-ink border-line"
                : tItem.vettingStatus === "rejected"
                ? "bg-danger-wash text-danger-ink border-line"
                : "bg-canvas text-warning-ink border-line"
            }`}
          >
            {tAdmin(`status.${tItem.vettingStatus}`)}
          </span>
        </div>
        {tItem.licenseNumber && (
          <div className="mt-2 text-xs font-mono text-mist">
            {tItem.licenseNumber} ({tItem.licenseCountry || "—"})
          </div>
        )}
      </button>
    );
  };

  return (
    <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
      {/* Left Roster Column */}
      <div className="lg:col-span-1 space-y-3">
        <h2 className="display text-lg font-bold text-ink mb-2">
          {tTherapists("queueHeading")} ({awaiting.length})
        </h2>
        {loading ? (
          <div className="card p-6 text-center text-sm text-mist">{tCommon("loading")}</div>
        ) : awaiting.length === 0 ? (
          <div className="card p-6 text-center text-sm text-mist">{tTherapists("queueEmpty")}</div>
        ) : (
          <div className="space-y-2">{awaiting.map(rosterItem)}</div>
        )}
        {!loading && decided.length > 0 && (
          <>
            <h2 className="display mt-6 text-lg font-bold text-ink mb-2">
              {tTherapists("decidedHeading")} ({decided.length})
            </h2>
            <div className="space-y-2">{decided.map(rosterItem)}</div>
          </>
        )}
      </div>

      {/* Right Detail & Action Column */}
      <div className="lg:col-span-2 space-y-6">
        {selectedTherapist ? (
          <>
            {/* Header Card */}
            <div className="card p-6">
              <div className="flex flex-wrap justify-between items-start gap-4">
                <div>
                  <h2 className="display text-2xl font-bold text-ink">{selectedTherapist.name}</h2>
                  <p className="text-sm text-mist">{selectedTherapist.email}</p>
                  {selectedTherapist.headline && (
                    <p className="text-sm text-ink/80 mt-1">{selectedTherapist.headline}</p>
                  )}
                </div>
                <div className="text-end">
                  <span
                    className={`inline-block px-3 py-1 rounded text-sm font-bold ${
                      selectedTherapist.vettingStatus === "approved"
                        ? "bg-emerald-100 text-emerald-800"
                        : selectedTherapist.vettingStatus === "rejected"
                        ? "bg-rose-100 text-rose-800"
                        : "bg-amber-100 text-amber-800"
                    }`}
                  >
                    {selectedTherapist.vettingStatus.toUpperCase()}
                  </span>
                </div>
              </div>

              {/* Vetting documents */}
              <div className="mt-6 border-t border-line pt-6">
                <h3 className="text-xs font-semibold text-mist uppercase tracking-wider mb-4">
                  {tTherapists("documentsHeading")}
                </h3>
                <ReviewDocuments key={selectedTherapist.id} therapistId={selectedTherapist.id} />
              </div>

              {/* Step Review Pipeline */}
              <div className="mt-6 border-t border-line pt-6">
                <h3 className="text-xs font-semibold text-mist uppercase tracking-wider mb-4">
                  {tTherapists("stepsHeading")}
                </h3>
                <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
                  {STAGES.map((s) => {
                    const status =
                      s.key === "credentials"
                        ? selectedTherapist.vettingCredentials
                        : s.key === "culturalReview"
                        ? selectedTherapist.vettingCulturalReview
                        : selectedTherapist.vettingTrialSessions;

                    return (
                      <div key={s.key} className="p-4 rounded-xl border border-line bg-canvas space-y-3">
                        <div className="flex justify-between items-center">
                          <span className="text-xs font-semibold text-ink">{tAdmin(`step.${s.key}`)}</span>
                          <span
                            className={`text-xs px-2 py-0.5 rounded font-medium border ${
                              status === "passed"
                                ? "bg-brand-wash text-success-ink border-line"
                                : status === "failed"
                                ? "bg-danger-wash text-danger-ink border-line"
                                : "bg-surface text-warning-ink border-line"
                            }`}
                          >
                            {tAdmin(`stepStatus.${status}`)}
                          </span>
                        </div>
                        <div className="flex gap-2">
                          <button
                            disabled={updating || status === "passed"}
                            onClick={() => handleSetStep(s.key, "passed")}
                            className="btn btn-secondary flex-1 text-xs py-1.5 flex items-center justify-center gap-1 text-success-ink"
                          >
                            <IconCheck size={12} /> {tAdmin("pass")}
                          </button>
                          <button
                            disabled={updating || status === "failed"}
                            onClick={() => handleSetStep(s.key, "failed")}
                            className="btn btn-secondary flex-1 text-xs py-1.5 flex items-center justify-center gap-1 text-danger-ink"
                          >
                            <IconClose size={12} /> {tAdmin("fail")}
                          </button>
                        </div>
                      </div>
                    );
                  })}
                </div>
              </div>

              {actionError && (
                <p role="alert" className="mt-4 text-sm font-medium text-danger-ink">
                  {actionError}
                </p>
              )}

              {/* Status Transition & Admin Note */}
              <div className="mt-6 border-t border-line pt-6 space-y-4">
                <h3 className="text-xs font-semibold text-mist uppercase tracking-wider">
                  {tTherapists("addStatusNote")}
                </h3>
                <textarea
                  rows={2}
                  placeholder={tTherapists("notePlaceholder")}
                  value={note}
                  onChange={(e) => setNote(e.target.value)}
                  className="input w-full text-sm"
                />
                <p className="text-xs text-mist">{tTherapists("statusDerivedNote")}</p>
                <div className="flex flex-wrap gap-2">
                  <button
                    disabled={updating || !note.trim()}
                    onClick={handleAddNote}
                    className="btn btn-secondary text-xs disabled:opacity-50"
                  >
                    {tTherapists("addNote")}
                  </button>
                </div>
              </div>
            </div>

            {/* Audit History Timeline */}
            <div className="card p-6">
              <h3 className="display text-base font-bold text-ink mb-4">
                {tTherapists("statusTimeline")}
              </h3>
              {!history || history.length === 0 ? (
                <p className="text-xs text-mist">{tTherapists("noHistory")}</p>
              ) : (
                <div className="space-y-4">
                  {(history || []).map((h) => (
                    <div key={h.id} className="border-s-2 border-brand-deep ps-4 space-y-1">
                      <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
                        <span className="font-semibold text-ink">
                          {historyLabel(h)}
                          {h.fromStatus !== h.toStatus && ` · ${h.fromStatus} → ${h.toStatus}`}
                        </span>
                        <span className="text-mist">{formatDate(h.createdAt)}</span>
                      </div>
                      <p className="text-xs text-mist">{tTherapists("byReviewer", { name: h.reviewerName })}</p>
                      {h.note && <p className="text-xs text-ink/80">{h.note}</p>}
                    </div>
                  ))}
                </div>
              )}
            </div>
          </>
        ) : (
          <div className="card p-12 text-center text-mist text-sm">
            {tTherapists("selectTherapistPrompt")}
          </div>
        )}
      </div>
    </div>
  );
}
