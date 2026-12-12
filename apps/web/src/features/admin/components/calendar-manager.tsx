"use client";

import { dateFormatter } from "@/lib/dates";
import { useState, useEffect, useCallback, useMemo } from "react";
import { useTranslations, useLocale } from "next-intl";
import { enumLabel } from "@/features/admin/enum-labels";
import { Link } from "@/i18n/navigation";
import { apiFetch } from "@/lib/api";
import { IconClock, IconSliders, IconClose, IconPlus } from "@/components/icons";

export type CalendarEvent = {
  id: string;
  type: string;
  therapistId: string;
  title: string;
  startsAt: string;
  endsAt: string;
  status: string;
  clientName?: string | null;
  note?: string | null;
};

/** Range presets (audit F-41): the API takes start/end, up to a year. */
const RANGES = ["upcoming30", "upcoming90", "past30", "past90", "past365"] as const;
type RangeKey = (typeof RANGES)[number];
const STATUS_FILTERS = ["active", "cancelled", "all"] as const;
type StatusFilter = (typeof STATUS_FILTERS)[number];

function rangeFor(key: RangeKey, now = new Date()): { start: Date; end: Date } {
  const day = 24 * 60 * 60 * 1000;
  const days = Number(key.replace(/\D/g, ""));
  // "Upcoming" starts at local midnight so today's earlier sessions stay listed.
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate());
  return key.startsWith("upcoming")
    ? { start: today, end: new Date(today.getTime() + days * day) }
    : { start: new Date(now.getTime() - days * day), end: now };
}

export type TherapistOption = {
  id: string;
  name: string;
};

export type AvailabilityWindow = {
  weekday: number;
  startMinute: number;
  endMinute: number;
};

export function CalendarManager() {
  const t = useTranslations("Admin.calendar");
  const tAdmin = useTranslations("Admin");
  const tCommon = useTranslations("Common");
  const locale = useLocale();
  const [range, setRange] = useState<RangeKey>("upcoming30");
  const [statusFilter, setStatusFilter] = useState<StatusFilter>("active");
  // Weekday names in the active locale; 2024-01-07 was a Sunday (weekday 0).
  const weekdays = useMemo(() => {
    const fmt = dateFormatter(locale, { weekday: "long", timeZone: "UTC" });
    return Array.from({ length: 7 }, (_, d) => fmt.format(new Date(Date.UTC(2024, 0, 7 + d))));
  }, [locale]);

  const [therapists, setTherapists] = useState<TherapistOption[]>([]);
  const [selectedTherapistId, setSelectedTherapistId] = useState<string>("");
  const [events, setEvents] = useState<CalendarEvent[]>([]);
  const [loading, setLoading] = useState(true);

  // Availability modal
  const [showAvailabilityModal, setShowAvailabilityModal] = useState(false);
  const [windows, setWindows] = useState<AvailabilityWindow[]>([]);
  const [savingWindows, setSavingWindows] = useState(false);

  // Load therapists for dropdown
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

  const fetchEvents = useCallback(async () => {
    setLoading(true);
    try {
      const q = new URLSearchParams();
      if (selectedTherapistId) q.set("therapistId", selectedTherapistId);
      const { start, end } = rangeFor(range);
      q.set("start", start.toISOString().replace(/\.\d{3}Z$/, "Z"));
      q.set("end", end.toISOString().replace(/\.\d{3}Z$/, "Z"));
      q.set("status", statusFilter);

      const res = await apiFetch<{ ok: boolean; events: CalendarEvent[] }>(
        `/api/v1/admin/calendar/events?${q.toString()}`
      );
      if (res.ok && Array.isArray(res.events)) {
        setEvents(res.events);
      } else {
        setEvents([]);
      }
    } catch (err) {
      console.error("fetch events error:", err);
      setEvents([]);
    } finally {
      setLoading(false);
    }
  }, [selectedTherapistId, range, statusFilter]);

  useEffect(() => {
    fetchEvents();
  }, [fetchEvents]);

  const handleSaveAvailability = async () => {
    if (!selectedTherapistId) return;
    setSavingWindows(true);
    try {
      const res = await apiFetch<{ ok: boolean }>(
        `/api/v1/admin/calendar/therapists/${selectedTherapistId}/availability`,
        {
          method: "PUT",
          json: { windows },
        }
      );
      if (res.ok) {
        setShowAvailabilityModal(false);
        fetchEvents();
      } else {
        alert("Failed to save availability");
      }
    } catch {
      alert("Network error");
    } finally {
      setSavingWindows(false);
    }
  };

  const addWindow = () => {
    setWindows([...windows, { weekday: 1, startMinute: 9 * 60, endMinute: 17 * 60 }]);
  };

  const removeWindow = (idx: number) => {
    setWindows(windows.filter((_, i) => i !== idx));
  };

  const updateWindow = (idx: number, field: keyof AvailabilityWindow, val: number) => {
    const updated = [...windows];
    updated[idx] = { ...updated[idx], [field]: val };
    setWindows(updated);
  };

  const formatDateTime = (iso: string) => {
    try {
      return dateFormatter(locale, {
        dateStyle: "medium",
        timeStyle: "short",
      }).format(new Date(iso));
    } catch {
      return iso;
    }
  };

  return (
    <div className="space-y-6">
      {/* Controls Bar */}
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div className="flex flex-wrap items-center gap-3">
          <select
            value={selectedTherapistId}
            onChange={(e) => setSelectedTherapistId(e.target.value)}
            className="input w-64 text-sm"
          >
            <option value="">{t("allTherapists")}</option>
            {(therapists || []).map((tp) => (
              <option key={tp.id} value={tp.id}>
                {tp.name}
              </option>
            ))}
          </select>
          <select
            value={range}
            onChange={(e) => setRange(e.target.value as RangeKey)}
            aria-label={t("rangeLabel")}
            className="input w-48 text-sm"
          >
            {RANGES.map((r) => (
              <option key={r} value={r}>
                {t(`range.${r}`)}
              </option>
            ))}
          </select>
          <select
            value={statusFilter}
            onChange={(e) => setStatusFilter(e.target.value as StatusFilter)}
            aria-label={t("statusLabel")}
            className="input w-44 text-sm"
          >
            {STATUS_FILTERS.map((s) => (
              <option key={s} value={s}>
                {t(`statusFilter.${s}`)}
              </option>
            ))}
          </select>
          <button onClick={() => fetchEvents()} className="btn btn-secondary text-sm">
            {tCommon("refresh")}
          </button>
        </div>

        <div className="flex items-center gap-3">
          <Link
            href="/admin/calendar/assignments"
            className="btn btn-secondary text-sm flex items-center gap-2"
          >
            <IconSliders size={16} />
            {t("manageAssignments")}
          </Link>
          {selectedTherapistId && (
            <button
              onClick={() => {
                setWindows([
                  { weekday: 1, startMinute: 540, endMinute: 1020 },
                  { weekday: 2, startMinute: 540, endMinute: 1020 },
                  { weekday: 3, startMinute: 540, endMinute: 1020 },
                  { weekday: 4, startMinute: 540, endMinute: 1020 },
                  { weekday: 5, startMinute: 540, endMinute: 1020 },
                ]);
                setShowAvailabilityModal(true);
              }}
              className="btn btn-primary text-sm flex items-center gap-2"
            >
              <IconClock size={16} />
              {t("editWorkingHours")}
            </button>
          )}
        </div>
      </div>

      {/* Calendar Agenda Card */}
      <div className="card p-6">
        <h2 className="display text-lg font-bold text-ink mb-4">
          {t(`range.${range}`)} ({(events || []).length})
        </h2>
        {loading ? (
          <div className="p-8 text-center text-sm text-mist">{tCommon("loading")}</div>
        ) : !events || events.length === 0 ? (
          <div className="p-8 text-center text-sm text-mist">{t("noEventsFound")}</div>
        ) : (
          <div className="space-y-3">
            {(events || []).map((ev) => (
              <div
                key={ev.id}
                className={`p-4 rounded-xl border flex flex-wrap items-center justify-between gap-4 transition-all ${
                  ev.type === "booking"
                    ? "border-brand bg-brand-wash/40"
                    : "border-line bg-canvas"
                }`}
              >
                <div>
                  <div className="flex items-center gap-2">
                    <span
                      className={`text-xs px-2 py-0.5 rounded font-bold uppercase border ${
                        ev.type === "booking"
                          ? "bg-brand-wash text-success-ink border-line"
                          : "bg-surface text-warning-ink border-line"
                      }`}
                    >
                      {enumLabel(tAdmin, "calendarType", ev.type)}
                    </span>
                    <span className="font-semibold text-ink text-sm">
                      {ev.type === "booking"
                        ? ev.clientName || t("sessionUntitled")
                        : ev.note || enumLabel(tAdmin, "calendarType", ev.type)}
                    </span>
                  </div>
                  <div className="mt-1 text-xs text-mist">
                    {formatDateTime(ev.startsAt)} — {formatDateTime(ev.endsAt)}
                  </div>
                </div>

                <div className="text-end">
                  <span className="text-xs font-semibold px-2 py-1 rounded bg-surface border border-line text-ink">
                    {enumLabel(tAdmin, "calendarStatus", ev.status)}
                  </span>
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      {/* Working Hours / Availability Modal */}
      {showAvailabilityModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4">
          <div className="card w-full max-w-lg p-6 bg-white relative max-h-[90vh] overflow-y-auto">
            <button
              onClick={() => setShowAvailabilityModal(false)}
              className="absolute top-4 end-4 text-mist hover:text-ink"
            >
              <IconClose size={20} />
            </button>
            <h2 className="display text-xl font-bold mb-4">{t("editWorkingHours")}</h2>
            <p className="text-xs text-mist mb-4">{t("workingHoursHelp")}</p>

            <div className="space-y-3 mb-4">
              {windows.map((w, idx) => (
                <div key={idx} className="flex items-center gap-2 p-2 border border-line rounded">
                  <select
                    value={w.weekday}
                    onChange={(e) => updateWindow(idx, "weekday", Number(e.target.value))}
                    className="input text-xs w-24"
                  >
                    {weekdays.map((name, d) => (
                      <option key={d} value={d}>
                        {name}
                      </option>
                    ))}
                  </select>
                  <input
                    type="number"
                    min="0"
                    max="1440"
                    step="30"
                    value={w.startMinute}
                    onChange={(e) => updateWindow(idx, "startMinute", Number(e.target.value))}
                    className="input text-xs w-24"
                    title="Start Minute from Midnight"
                  />
                  <span className="text-xs text-mist">to</span>
                  <input
                    type="number"
                    min="0"
                    max="1440"
                    step="30"
                    value={w.endMinute}
                    onChange={(e) => updateWindow(idx, "endMinute", Number(e.target.value))}
                    className="input text-xs w-24"
                    title="End Minute from Midnight"
                  />
                  <button
                    onClick={() => removeWindow(idx)}
                    className="text-xs text-danger-ink hover:underline ms-auto"
                  >
                    Remove
                  </button>
                </div>
              ))}
            </div>

            <button
              onClick={addWindow}
              className="btn btn-secondary text-xs flex items-center gap-1 mb-6"
            >
              <IconPlus size={14} /> {t("addWindow")}
            </button>

            <div className="flex justify-end gap-2">
              <button
                type="button"
                onClick={() => setShowAvailabilityModal(false)}
                className="btn btn-secondary text-sm"
              >
                {tCommon("cancel")}
              </button>
              <button
                type="button"
                disabled={savingWindows}
                onClick={handleSaveAvailability}
                className="btn btn-primary text-sm"
              >
                {savingWindows ? tCommon("saving") : t("save")}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
