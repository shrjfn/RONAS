"use client";

import { dateFormatter } from "@/lib/dates";
import { useState, useEffect, useCallback } from "react";
import { useTranslations, useLocale } from "next-intl";
import { apiFetch } from "@/lib/api";
import { IconClose } from "@/components/icons";

export type AssignmentItem = {
  clientId: string;
  userId: string;
  clientName: string;
  clientEmail: string;
  selectedTherapistId?: string | null;
  therapistName?: string | null;
  therapistEmail?: string | null;
  totalSessions: number;
  lastSessionDate?: string | null;
};

export type TherapistOption = {
  id: string;
  name: string;
};

export function AssignmentsManager() {
  const t = useTranslations("Admin.assignments");
  const tCommon = useTranslations("Common");
  const locale = useLocale();

  const [assignments, setAssignments] = useState<AssignmentItem[]>([]);
  const [therapists, setTherapists] = useState<TherapistOption[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [query, setQuery] = useState("");
  const [unassignedOnly, setUnassignedOnly] = useState(false);
  const [page, setPage] = useState(1);

  // Assign modal
  const [assignTarget, setAssignTarget] = useState<AssignmentItem | null>(null);
  const [pickedTherapistId, setPickedTherapistId] = useState("");
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    async function loadTherapists() {
      try {
        const res = await apiFetch<{ ok: boolean; therapists: { id: string; name: string }[] }>(
          "/api/v1/admin/therapists?limit=100"
        );
        if (res.ok && Array.isArray(res.therapists)) {
          setTherapists(res.therapists);
        } else {
          setTherapists([]);
        }
      } catch (err) {
        console.error("load therapists error:", err);
        setTherapists([]);
      }
    }
    loadTherapists();
  }, []);

  const fetchAssignments = useCallback(async () => {
    setLoading(true);
    try {
      const q = new URLSearchParams();
      q.set("page", page.toString());
      q.set("limit", "20");
      if (query) q.set("query", query);
      if (unassignedOnly) q.set("unassigned", "true");

      const res = await apiFetch<{ ok: boolean; assignments: AssignmentItem[]; total: number }>(
        `/api/v1/admin/assignments?${q.toString()}`
      );
      if (res.ok && Array.isArray(res.assignments)) {
        setAssignments(res.assignments);
        setTotal(res.total ?? 0);
      } else {
        setAssignments([]);
        setTotal(0);
      }
    } catch (err) {
      console.error("fetch assignments error:", err);
      setAssignments([]);
      setTotal(0);
    } finally {
      setLoading(false);
    }
  }, [page, query, unassignedOnly]);

  useEffect(() => {
    fetchAssignments();
  }, [fetchAssignments]);

  const handleAssign = async () => {
    if (!assignTarget || !pickedTherapistId) return;
    setSaving(true);
    try {
      const res = await apiFetch<{ ok: boolean; error?: string }>("/api/v1/admin/assignments", {
        method: "POST",
        json: {
          clientId: assignTarget.clientId,
          therapistId: pickedTherapistId,
        },
      });
      if (res.ok) {
        setAssignTarget(null);
        fetchAssignments();
      } else {
        alert(res.error || "Assignment failed");
      }
    } catch {
      alert("Network error");
    } finally {
      setSaving(false);
    }
  };

  const formatDate = (iso?: string | null) => {
    if (!iso) return "—";
    try {
      return dateFormatter(locale, { dateStyle: "medium" }).format(new Date(iso));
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
          <label className="flex items-center gap-2 text-sm text-ink cursor-pointer">
            <input
              type="checkbox"
              checked={unassignedOnly}
              onChange={(e) => setUnassignedOnly(e.target.checked)}
            />
            {t("unassignedOnly")}
          </label>
          <button onClick={() => fetchAssignments()} className="btn btn-secondary text-sm">
            {tCommon("refresh")}
          </button>
        </div>
      </div>

      {/* Assignments Table */}
      <div className="card overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-start text-sm">
            <thead className="bg-canvas border-b border-line text-mist font-medium text-xs">
              <tr>
                <th className="p-3 text-start">{t("clientColumn")}</th>
                <th className="p-3 text-start">{t("assignedTherapistColumn")}</th>
                <th className="p-3 text-start">{t("totalSessionsColumn")}</th>
                <th className="p-3 text-start">{t("lastSessionColumn")}</th>
                <th className="p-3 text-end">{t("actionsColumn")}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line">
              {loading ? (
                <tr>
                  <td colSpan={5} className="p-8 text-center text-mist">
                    {tCommon("loading")}
                  </td>
                </tr>
              ) : !assignments || assignments.length === 0 ? (
                <tr>
                  <td colSpan={5} className="p-8 text-center text-mist">
                    {t("noAssignmentsFound")}
                  </td>
                </tr>
              ) : (
                (assignments || []).map((a) => (
                  <tr key={a.clientId} className="hover:bg-brand-wash/50 transition-colors">
                    <td className="p-3">
                      <div className="font-semibold text-ink">{a.clientName}</div>
                      <div className="text-xs text-mist">{a.clientEmail}</div>
                    </td>
                    <td className="p-3">
                      {a.therapistName ? (
                        <div>
                          <div className="font-medium text-ink">{a.therapistName}</div>
                          <div className="text-xs text-mist">{a.therapistEmail}</div>
                        </div>
                      ) : (
                        <span className="text-xs font-semibold px-2 py-0.5 rounded bg-amber-100 text-amber-800">
                          {t("unassignedBadge")}
                        </span>
                      )}
                    </td>
                    <td className="p-3 font-semibold text-ink">{a.totalSessions}</td>
                    <td className="p-3 text-xs text-mist">{formatDate(a.lastSessionDate)}</td>
                    <td className="p-3 text-end">
                      <button
                        onClick={() => {
                          setAssignTarget(a);
                          setPickedTherapistId(a.selectedTherapistId || "");
                        }}
                        className="btn btn-secondary text-xs"
                      >
                        {a.selectedTherapistId ? t("reassign") : t("assign")}
                      </button>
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
              disabled={assignments.length < 20}
              onClick={() => setPage((p) => p + 1)}
              className="btn btn-secondary text-xs px-2.5 py-1"
            >
              {t("nextPage")}
            </button>
          </div>
        </div>
      </div>

      {/* Assign Modal */}
      {assignTarget && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4">
          <div className="card w-full max-w-md p-6 bg-white relative">
            <button
              onClick={() => setAssignTarget(null)}
              className="absolute top-4 end-4 text-mist hover:text-ink"
            >
              <IconClose size={20} />
            </button>
            <h2 className="display text-xl font-bold mb-2">{t("assignTherapistTitle")}</h2>
            <p className="text-xs text-mist mb-4">
              {t("assignTherapistHelp", { client: assignTarget.clientName })}
            </p>

            <div className="mb-4">
              <label className="block text-xs font-semibold mb-1">{t("selectTherapist")}</label>
              <select
                value={pickedTherapistId}
                onChange={(e) => setPickedTherapistId(e.target.value)}
                className="input w-full text-sm font-medium"
              >
                <option value="">{t("selectTherapistPlaceholder")}</option>
                {(therapists || []).map((tp) => (
                  <option key={tp.id} value={tp.id}>
                    {tp.name}
                  </option>
                ))}
              </select>
            </div>

            <div className="flex justify-end gap-2">
              <button
                type="button"
                onClick={() => setAssignTarget(null)}
                className="btn btn-secondary text-sm"
              >
                {tCommon("cancel")}
              </button>
              <button
                type="button"
                disabled={saving || !pickedTherapistId}
                onClick={handleAssign}
                className="btn btn-primary text-sm"
              >
                {saving ? tCommon("saving") : t("confirmAssign")}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
