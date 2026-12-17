"use client";

import { dateFormatter } from "@/lib/dates";
import { useState, useCallback, useMemo } from "react";
import { useTranslations, useLocale } from "next-intl";
import { enumLabel } from "@/features/admin/enum-labels";
import { apiFetch } from "@/lib/api";
import { useLoader } from "@/lib/use-loader";
import { IconClock, IconClose, IconPlus } from "@/components/icons";
import { Notice, Panel, StatePanel, StatusPill, Toolbar, type Tone } from "./admin-ui";
import { Dialog } from "./dialog";

const NO_EVENTS: CalendarEvent[] = [];
const NO_THERAPISTS: TherapistOption[] = [];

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

/** The weekly hours a new edit starts from: Monday to Friday, 09:00 to 17:00. */
const DEFAULT_WINDOWS: AvailabilityWindow[] = [1, 2, 3, 4, 5].map((weekday) => ({
  weekday,
  startMinute: 540,
  endMinute: 1020,
}));

/** Half-hour steps across the day, 00:00 to 24:00. */
const MINUTE_STEPS = Array.from({ length: 49 }, (_, i) => i * 30);

function eventTone(status: string): Tone {
  if (status === "confirmed") return "success";
  if (status === "completed") return "brand";
  if (status.startsWith("cancelled")) return "danger";
  if (status === "pending") return "warning";
  return "neutral";
}

/** The viewer's own zone; events are shown in it. Read only in the browser. */
const browserZone = () => Intl.DateTimeFormat().resolvedOptions().timeZone;

export function CalendarManager() {
  const t = useTranslations("Admin.calendar");
  const tAdmin = useTranslations("Admin");
  const tCommon = useTranslations("Common");
  const locale = useLocale();
  const [range, setRange] = useState<RangeKey>("upcoming30");
  const [statusFilter, setStatusFilter] = useState<StatusFilter>("active");
  const [selectedTherapistId, setSelectedTherapistId] = useState<string>("");
  const [editingHours, setEditingHours] = useState(false);
  const [flash, setFlash] = useState<string | null>(null);

  const loadTherapists = useCallback(async (): Promise<TherapistOption[]> => {
    try {
      const res = await apiFetch<{ ok: boolean; therapists: { id: string; name: string }[] }>(
        "/api/v1/admin/therapists?limit=100",
      );
      if (res.ok && Array.isArray(res.therapists)) return res.therapists;
    } catch {
      // An unreadable list leaves only "All therapists".
    }
    return NO_THERAPISTS;
  }, []);
  const { data: therapists } = useLoader(loadTherapists, NO_THERAPISTS);

  const loadEvents = useCallback(async (): Promise<CalendarEvent[]> => {
    try {
      const q = new URLSearchParams();
      if (selectedTherapistId) q.set("therapistId", selectedTherapistId);
      const { start, end } = rangeFor(range);
      q.set("start", start.toISOString().replace(/\.\d{3}Z$/, "Z"));
      q.set("end", end.toISOString().replace(/\.\d{3}Z$/, "Z"));
      q.set("status", statusFilter);

      const res = await apiFetch<{ ok: boolean; events: CalendarEvent[] }>(
        `/api/v1/admin/calendar/events?${q.toString()}`,
      );
      if (res.ok && Array.isArray(res.events)) return res.events;
    } catch {
      // An unreadable range shows as empty.
    }
    return NO_EVENTS;
  }, [selectedTherapistId, range, statusFilter]);
  const { data: events, loading, reload: fetchEvents } = useLoader(loadEvents, NO_EVENTS);

  const dayFmt = useMemo(() => dateFormatter(locale, { dateStyle: "full" }), [locale]);
  const timeFmt = useMemo(() => dateFormatter(locale, { timeStyle: "short" }), [locale]);
  const fullFmt = useMemo(() => dateFormatter(locale, { dateStyle: "medium", timeStyle: "short" }), [locale]);

  // Group the agenda under one heading per day, in the order the API sent it.
  const days = useMemo(() => {
    const groups: { label: string; items: CalendarEvent[] }[] = [];
    for (const ev of events) {
      let label: string;
      try {
        label = dayFmt.format(new Date(ev.startsAt));
      } catch {
        label = ev.startsAt;
      }
      const last = groups.at(-1);
      if (last && last.label === label) last.items.push(ev);
      else groups.push({ label, items: [ev] });
    }
    return groups;
  }, [events, dayFmt]);

  const span = (ev: CalendarEvent) => {
    try {
      const start = new Date(ev.startsAt);
      const end = new Date(ev.endsAt);
      const sameDay = dayFmt.format(start) === dayFmt.format(end);
      return { start: timeFmt.format(start), end: sameDay ? timeFmt.format(end) : fullFmt.format(end) };
    } catch {
      return { start: ev.startsAt, end: ev.endsAt };
    }
  };

  const selectedName = therapists.find((tp) => tp.id === selectedTherapistId)?.name ?? "";
  // Only once the first answer is in, so the server render and the browser agree.
  const zone = loading && events.length === 0 ? null : browserZone();

  return (
    <div className="space-y-6">
      {flash && (
        <div role="status">
          <Notice tone="success">{flash}</Notice>
        </div>
      )}

      <Toolbar
        end={
          selectedTherapistId && (
            <button
              type="button"
              onClick={() => {
                setFlash(null);
                setEditingHours(true);
              }}
              className="btn btn-primary inline-flex min-h-11 items-center gap-2 px-4 text-sm"
            >
              <IconClock size={16} />
              {t("editWorkingHours")}
            </button>
          )
        }
      >
        <label className="block w-full sm:w-64">
          <span className="sr-only">{t("therapistLabel")}</span>
          <select
            value={selectedTherapistId}
            onChange={(e) => setSelectedTherapistId(e.target.value)}
            className="input h-11"
          >
            <option value="">{t("allTherapists")}</option>
            {therapists.map((tp) => (
              <option key={tp.id} value={tp.id}>
                {tp.name}
              </option>
            ))}
          </select>
        </label>
        <label className="block">
          <span className="sr-only">{t("rangeLabel")}</span>
          <select
            value={range}
            onChange={(e) => setRange(e.target.value as RangeKey)}
            className="input h-11 w-auto"
          >
            {RANGES.map((r) => (
              <option key={r} value={r}>
                {t(`range.${r}`)}
              </option>
            ))}
          </select>
        </label>
        <label className="block">
          <span className="sr-only">{t("statusLabel")}</span>
          <select
            value={statusFilter}
            onChange={(e) => setStatusFilter(e.target.value as StatusFilter)}
            className="input h-11 w-auto"
          >
            {STATUS_FILTERS.map((s) => (
              <option key={s} value={s}>
                {t(`statusFilter.${s}`)}
              </option>
            ))}
          </select>
        </label>
      </Toolbar>

      <Panel
        id="calendar-agenda"
        title={t(`range.${range}`)}
        description={zone ? t("timesInZone", { zone }) : undefined}
        padded={false}
        actions={
          <>
            {!loading && (
              <StatusPill tone="neutral" dot={false}>
                {t("eventCount", { count: events.length })}
              </StatusPill>
            )}
            <button
              type="button"
              onClick={() => fetchEvents()}
              className="btn btn-secondary min-h-11 px-4 text-sm"
            >
              {tCommon("refresh")}
            </button>
          </>
        }
      >
        {loading && events.length === 0 ? (
          <div className="space-y-3 px-5 py-5 sm:px-6">
            <span className="sr-only" role="status">
              {tCommon("loading")}
            </span>
            {[0, 1, 2].map((i) => (
              <div key={i} aria-hidden className="flex items-center gap-4">
                <span className="skeleton h-4 w-24" />
                <span className="skeleton h-4 w-1/3 opacity-70" />
                <span className="skeleton ms-auto h-4 w-20 opacity-50" />
              </div>
            ))}
          </div>
        ) : events.length === 0 ? (
          <div className="px-5 py-5 sm:px-6">
            <StatePanel title={t("noEventsFound")} body={t("noEventsBody")} />
          </div>
        ) : (
          <div aria-busy={loading || undefined}>
            {days.map((day, i) => (
              <section key={`${i}-${day.label}`} className="border-t border-line first:border-t-0">
                <h3 className="bg-canvas px-5 py-2 text-xs font-semibold text-mist sm:px-6">{day.label}</h3>
                <ul className="divide-y divide-line">
                  {day.items.map((ev) => {
                    const when = span(ev);
                    const booking = ev.type === "booking";
                    return (
                      <li
                        key={ev.id}
                        className="flex flex-wrap items-center gap-x-5 gap-y-2 px-5 py-3 sm:px-6"
                      >
                        <p className="w-36 shrink-0 text-sm font-semibold tabular-nums text-ink">
                          {when.start}
                          <span className="font-normal text-mist"> – {when.end}</span>
                        </p>
                        <div className="flex min-w-0 flex-1 flex-wrap items-center gap-2">
                          <StatusPill tone={booking ? "brand" : "neutral"} dot={false}>
                            {enumLabel(tAdmin, "calendarType", ev.type)}
                          </StatusPill>
                          <span className="min-w-0 truncate text-sm font-medium text-ink">
                            {booking
                              ? ev.clientName || t("sessionUntitled")
                              : ev.note || enumLabel(tAdmin, "calendarType", ev.type)}
                          </span>
                        </div>
                        <StatusPill tone={eventTone(ev.status)}>
                          {enumLabel(tAdmin, "calendarStatus", ev.status)}
                        </StatusPill>
                      </li>
                    );
                  })}
                </ul>
              </section>
            ))}
          </div>
        )}
      </Panel>

      {editingHours && selectedTherapistId && (
        <WorkingHoursDialog
          therapistId={selectedTherapistId}
          therapistName={selectedName}
          onClose={() => setEditingHours(false)}
          onSaved={() => {
            setEditingHours(false);
            setFlash(t("savedNotice"));
            fetchEvents();
          }}
        />
      )}
    </div>
  );
}

/** Weekly working hours for one therapist, in the therapist's own time zone. */
function WorkingHoursDialog({
  therapistId,
  therapistName,
  onClose,
  onSaved,
}: {
  therapistId: string;
  therapistName: string;
  onClose: () => void;
  onSaved: () => void;
}) {
  const t = useTranslations("Admin.calendar");
  const tCommon = useTranslations("Common");
  const locale = useLocale();
  const [windows, setWindows] = useState<AvailabilityWindow[]>(DEFAULT_WINDOWS);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // Weekday names in the active locale; 2024-01-07 was a Sunday (weekday 0).
  const weekdays = useMemo(() => {
    const fmt = dateFormatter(locale, { weekday: "long", timeZone: "UTC" });
    return Array.from({ length: 7 }, (_, d) => fmt.format(new Date(Date.UTC(2024, 0, 7 + d))));
  }, [locale]);
  // A clock label for minutes past midnight, with the locale's digits.
  const clock = useMemo(() => {
    const two = new Intl.NumberFormat(locale, { minimumIntegerDigits: 2, useGrouping: false });
    return (minutes: number) => `${two.format(Math.floor(minutes / 60))}:${two.format(minutes % 60)}`;
  }, [locale]);

  const invalid = windows.some((w) => w.endMinute <= w.startMinute);

  const updateWindow = (idx: number, field: keyof AvailabilityWindow, val: number) => {
    setWindows((ws) => ws.map((w, i) => (i === idx ? { ...w, [field]: val } : w)));
  };

  const save = async () => {
    setSaving(true);
    setError(null);
    try {
      const res = await apiFetch<{ ok: boolean }>(`/api/v1/admin/calendar/therapists/${therapistId}/availability`, {
        method: "PUT",
        json: { windows },
      });
      if (res.ok) onSaved();
      else setError(t("errorSave"));
    } catch {
      setError(t("errorNetwork"));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Dialog
      title={t("editWorkingHours")}
      description={therapistName ? t("workingHoursFor", { name: therapistName }) : t("workingHoursHelp")}
      size="lg"
      onClose={onClose}
      footer={
        <>
          <button type="button" onClick={onClose} className="btn btn-secondary min-h-11 px-4 text-sm">
            {tCommon("cancel")}
          </button>
          <button
            type="button"
            disabled={saving || invalid}
            onClick={save}
            className="btn btn-primary min-h-11 px-4 text-sm disabled:opacity-50"
          >
            {saving ? tCommon("saving") : t("save")}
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
        <Notice tone="info">
          <p>{t("workingHoursZone")}</p>
          <p className="mt-1">{t("workingHoursReplace")}</p>
        </Notice>

        {windows.length === 0 ? (
          <StatePanel title={t("noWindows")} body={t("noWindowsBody")} />
        ) : (
          <ul className="divide-y divide-line rounded-card border border-line">
            {windows.map((w, idx) => {
              const bad = w.endMinute <= w.startMinute;
              const base = `hours-${idx}`;
              return (
                <li key={idx} className="px-3 py-3 sm:px-4">
                  <div className="flex flex-wrap items-center gap-2">
                    <label className="block min-w-0 flex-1 sm:flex-none">
                      <span className="sr-only">{t("weekdayLabel")}</span>
                      <select
                        value={w.weekday}
                        onChange={(e) => updateWindow(idx, "weekday", Number(e.target.value))}
                        className="input h-11 sm:w-40"
                      >
                        {weekdays.map((name, d) => (
                          <option key={d} value={d}>
                            {name}
                          </option>
                        ))}
                      </select>
                    </label>
                    <div className="flex items-center gap-2">
                      <label className="block">
                        <span className="sr-only">{t("startLabel")}</span>
                        <select
                          value={w.startMinute}
                          onChange={(e) => updateWindow(idx, "startMinute", Number(e.target.value))}
                          className="input h-11 w-auto tabular-nums"
                          aria-invalid={bad || undefined}
                          aria-describedby={bad ? `${base}-error` : undefined}
                        >
                          {MINUTE_STEPS.map((m) => (
                            <option key={m} value={m}>
                              {clock(m)}
                            </option>
                          ))}
                        </select>
                      </label>
                      <span className="text-sm text-mist">{t("until")}</span>
                      <label className="block">
                        <span className="sr-only">{t("endLabel")}</span>
                        <select
                          value={w.endMinute}
                          onChange={(e) => updateWindow(idx, "endMinute", Number(e.target.value))}
                          className="input h-11 w-auto tabular-nums"
                          aria-invalid={bad || undefined}
                          aria-describedby={bad ? `${base}-error` : undefined}
                        >
                          {MINUTE_STEPS.map((m) => (
                            <option key={m} value={m}>
                              {clock(m)}
                            </option>
                          ))}
                        </select>
                      </label>
                    </div>
                    <button
                      type="button"
                      onClick={() => setWindows((ws) => ws.filter((_, i) => i !== idx))}
                      aria-label={t("removeWindow", { day: weekdays[w.weekday] ?? "" })}
                      className="ms-auto inline-flex size-11 items-center justify-center rounded-btn text-mist transition-colors hover:bg-danger-wash hover:text-danger-ink"
                    >
                      <IconClose size={18} />
                    </button>
                  </div>
                  {bad && (
                    <p id={`${base}-error`} role="alert" className="mt-1.5 text-xs font-medium text-danger-ink">
                      {t("errorWindowOrder")}
                    </p>
                  )}
                </li>
              );
            })}
          </ul>
        )}

        <button
          type="button"
          onClick={() =>
            setWindows((ws) => [...ws, { weekday: 1, startMinute: 9 * 60, endMinute: 17 * 60 }])
          }
          className="btn btn-secondary inline-flex min-h-11 items-center gap-2 px-4 text-sm"
        >
          <IconPlus size={16} />
          {t("addWindow")}
        </button>
      </div>
    </Dialog>
  );
}
