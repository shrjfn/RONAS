"use client";

import { dateFormatter } from "@/lib/dates";
import { useState, useCallback } from "react";
import { useTranslations, useLocale } from "next-intl";
import { apiFetch } from "@/lib/api";
import { EMPTY_PAGE, useLoader, type Page } from "@/lib/use-loader";
import { Field, Notice, StatusPill, TableMessageRow, TableShell, Toolbar } from "./admin-ui";
import { Dialog } from "./dialog";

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

const PAGE_SIZE = 20;
const NO_THERAPISTS: TherapistOption[] = [];

export function AssignmentsManager() {
  const t = useTranslations("Admin.assignments");
  const tCommon = useTranslations("Common");
  const locale = useLocale();
  const num = new Intl.NumberFormat(locale);

  const [query, setQuery] = useState("");
  const [unassignedOnly, setUnassignedOnly] = useState(false);
  const [page, setPage] = useState(1);
  const [assignTarget, setAssignTarget] = useState<AssignmentItem | null>(null);
  const [flash, setFlash] = useState<string | null>(null);

  const loadTherapists = useCallback(async (): Promise<TherapistOption[]> => {
    try {
      const res = await apiFetch<{ ok: boolean; therapists: { id: string; name: string }[] }>(
        "/api/v1/admin/therapists?limit=100",
      );
      if (res.ok && Array.isArray(res.therapists)) return res.therapists;
    } catch {
      // An unreadable list leaves the picker empty.
    }
    return NO_THERAPISTS;
  }, []);
  const { data: therapists } = useLoader(loadTherapists, NO_THERAPISTS);

  const loadAssignments = useCallback(async (): Promise<Page<AssignmentItem>> => {
    try {
      const q = new URLSearchParams();
      q.set("page", page.toString());
      q.set("limit", String(PAGE_SIZE));
      if (query) q.set("query", query);
      if (unassignedOnly) q.set("unassigned", "true");

      const res = await apiFetch<{ ok: boolean; assignments: AssignmentItem[]; total: number }>(
        `/api/v1/admin/assignments?${q.toString()}`,
      );
      if (res.ok && Array.isArray(res.assignments)) {
        return { items: res.assignments, total: res.total ?? 0 };
      }
    } catch {
      // An unreadable page shows as empty.
    }
    return EMPTY_PAGE;
  }, [page, query, unassignedOnly]);
  const {
    data: { items: assignments, total },
    loading,
    reload: fetchAssignments,
  } = useLoader(loadAssignments, EMPTY_PAGE);

  const dayFmt = dateFormatter(locale, { dateStyle: "medium" });
  const formatDate = (iso?: string | null) => {
    if (!iso) return "—";
    try {
      return dayFmt.format(new Date(iso));
    } catch {
      return iso;
    }
  };

  const filtered = Boolean(query || unassignedOnly);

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
              <button
                type="button"
                onClick={() => fetchAssignments()}
                className="btn btn-secondary min-h-11 px-4 text-sm"
              >
                {tCommon("refresh")}
              </button>
            }
          >
            <label className="block w-full sm:w-72">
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
            <label className="inline-flex min-h-11 cursor-pointer items-center gap-2 text-sm text-ink">
              <input
                type="checkbox"
                checked={unassignedOnly}
                onChange={(e) => {
                  setUnassignedOnly(e.target.checked);
                  setPage(1);
                }}
                className="size-4 accent-brand"
              />
              {t("unassignedOnly")}
            </label>
          </Toolbar>
        }
        footer={
          <div className="flex flex-wrap items-center justify-between gap-3 text-sm text-mist">
            <span>{t("totalCount", { count: total })}</span>
            <div className="flex items-center gap-2">
              <button
                type="button"
                disabled={page <= 1}
                onClick={() => setPage((p) => p - 1)}
                className="btn btn-secondary min-h-11 px-4 text-sm disabled:opacity-50"
              >
                {t("prevPage")}
              </button>
              <button
                type="button"
                disabled={assignments.length < PAGE_SIZE}
                onClick={() => setPage((p) => p + 1)}
                className="btn btn-secondary min-h-11 px-4 text-sm disabled:opacity-50"
              >
                {t("nextPage")}
              </button>
            </div>
          </div>
        }
      >
        <thead>
          <tr>
            <th scope="col">{t("clientColumn")}</th>
            <th scope="col">{t("assignedTherapistColumn")}</th>
            <th scope="col">{t("totalSessionsColumn")}</th>
            <th scope="col">{t("lastSessionColumn")}</th>
            <th scope="col" className="text-end">
              {t("actionsColumn")}
            </th>
          </tr>
        </thead>
        <tbody>
          {loading && assignments.length === 0 ? (
            <TableMessageRow colSpan={5} loading title={tCommon("loading")} />
          ) : assignments.length === 0 ? (
            <TableMessageRow
              colSpan={5}
              title={t("noAssignmentsFound")}
              body={filtered ? t("noAssignmentsFiltered") : undefined}
            />
          ) : (
            assignments.map((a) => (
              <tr key={a.clientId}>
                <td>
                  <p className="font-medium text-ink">{a.clientName}</p>
                  <p className="text-xs text-mist" dir="ltr">
                    {a.clientEmail}
                  </p>
                </td>
                <td>
                  {a.therapistName ? (
                    <>
                      <p className="font-medium text-ink">{a.therapistName}</p>
                      {a.therapistEmail && (
                        <p className="text-xs text-mist" dir="ltr">
                          {a.therapistEmail}
                        </p>
                      )}
                    </>
                  ) : (
                    <StatusPill tone="warning">{t("unassignedBadge")}</StatusPill>
                  )}
                </td>
                <td className="font-semibold tabular-nums text-ink">{num.format(a.totalSessions)}</td>
                <td className="whitespace-nowrap text-mist">{formatDate(a.lastSessionDate)}</td>
                <td className="text-end">
                  <button
                    type="button"
                    onClick={() => {
                      setFlash(null);
                      setAssignTarget(a);
                    }}
                    className="btn btn-secondary min-h-11 px-4 text-sm"
                  >
                    {a.selectedTherapistId ? t("reassign") : t("assign")}
                  </button>
                </td>
              </tr>
            ))
          )}
        </tbody>
      </TableShell>

      {assignTarget && (
        <AssignDialog
          target={assignTarget}
          therapists={therapists}
          onClose={() => setAssignTarget(null)}
          onDone={() => {
            setAssignTarget(null);
            setFlash(t("assignedNotice", { client: assignTarget.clientName }));
            fetchAssignments();
          }}
        />
      )}
    </div>
  );
}

function AssignDialog({
  target,
  therapists,
  onClose,
  onDone,
}: {
  target: AssignmentItem;
  therapists: TherapistOption[];
  onClose: () => void;
  onDone: () => void;
}) {
  const t = useTranslations("Admin.assignments");
  const tCommon = useTranslations("Common");
  const [pickedTherapistId, setPickedTherapistId] = useState(target.selectedTherapistId || "");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const errorText = (code: string | undefined) => {
    switch (code) {
      case "not_found":
        return t("errorNotFound");
      case "forbidden":
        return t("errorForbidden");
      case "invalid":
        return t("errorInvalid");
      default:
        return t("errorGeneric");
    }
  };

  const submit = async (event: React.FormEvent) => {
    event.preventDefault();
    if (!pickedTherapistId) return;
    setSaving(true);
    setError(null);
    try {
      const res = await apiFetch<{ ok: boolean; error?: string }>("/api/v1/admin/assignments", {
        method: "POST",
        json: {
          clientId: target.clientId,
          therapistId: pickedTherapistId,
        },
      });
      if (res.ok) onDone();
      else setError(errorText(res.error));
    } catch {
      setError(t("errorNetwork"));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Dialog
      title={t("assignTherapistTitle")}
      description={t("assignTherapistHelp", { client: target.clientName })}
      size="sm"
      onClose={onClose}
      footer={
        <>
          <button type="button" onClick={onClose} className="btn btn-secondary min-h-11 px-4 text-sm">
            {tCommon("cancel")}
          </button>
          <button
            type="submit"
            form="assign-therapist"
            disabled={saving || !pickedTherapistId}
            className="btn btn-primary min-h-11 px-4 text-sm disabled:opacity-50"
          >
            {saving ? tCommon("saving") : t("confirmAssign")}
          </button>
        </>
      }
    >
      <form id="assign-therapist" onSubmit={submit} className="space-y-4">
        {error && (
          <Notice tone="danger" role="alert">
            {error}
          </Notice>
        )}
        <Field id="assign-therapist-select" label={t("selectTherapist")} help={t("assignApprovedOnly")}>
          <select
            id="assign-therapist-select"
            value={pickedTherapistId}
            onChange={(e) => setPickedTherapistId(e.target.value)}
            aria-describedby="assign-therapist-select-help"
            className="input h-11"
          >
            <option value="">{t("selectTherapistPlaceholder")}</option>
            {therapists.map((tp) => (
              <option key={tp.id} value={tp.id}>
                {tp.name}
              </option>
            ))}
          </select>
        </Field>
      </form>
    </Dialog>
  );
}
