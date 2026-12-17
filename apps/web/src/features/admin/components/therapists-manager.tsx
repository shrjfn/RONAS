"use client";

import { useState, useCallback } from "react";
import { useTranslations, useLocale } from "next-intl";
import { CountrySelect } from "@/features/onboarding/components/country-select";
import { Link } from "@/i18n/navigation";
import { apiFetch } from "@/lib/api";
import { EMPTY_PAGE, useLoader, type Page } from "@/lib/use-loader";
import { IconCheck, IconPlus } from "@/components/icons";
import { CONCERNS, DIALECTS } from "@/features/onboarding/constants";
import { Field, Notice, StatusPill, TableMessageRow, TableShell, Toolbar, type Tone } from "./admin-ui";
import { Dialog } from "./dialog";
import type { PublicPricing } from "../types";

export type TherapistItem = {
  id: string;
  userId: string;
  name: string;
  nameFa?: string | null;
  email: string;
  headline?: string | null;
  headlineFa?: string | null;
  bio?: string | null;
  bioFa?: string | null;
  specialties?: string[] | null;
  dialects?: string[] | null;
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

const PAGE_SIZE = 20;
const CURRENCIES = [
  ["USD", "USD ($)"],
  ["EUR", "EUR (€)"],
  ["GBP", "GBP (£)"],
  ["CAD", "CAD ($)"],
] as const;

type RateDefaults = { price: number; currency: string };
const DEFAULT_RATE: RateDefaults = { price: 50, currency: "USD" };

function vettingTone(status: string): Tone {
  if (status === "approved") return "success";
  if (status === "rejected") return "danger";
  if (status === "in_review") return "info";
  return "warning";
}

/** API refusals of a therapist change, mapped to Admin.therapists.errors keys. */
function errorKey(code: string | undefined): string {
  switch (code) {
    case "email_taken":
      return "emailTaken";
    case "invalid":
      return "invalid";
    case "not_found":
      return "notFound";
    case "forbidden":
      return "forbidden";
    case "network":
      return "network";
    default:
      return "generic";
  }
}

type Mode = { kind: "create" } | { kind: "view" | "edit"; therapist: TherapistItem };

export function TherapistsManager() {
  const t = useTranslations("Admin.therapists");
  const tAdmin = useTranslations("Admin");
  const tCommon = useTranslations("Common");
  const locale = useLocale();
  const num = new Intl.NumberFormat(locale);

  const [query, setQuery] = useState("");
  const [statusFilter, setStatusFilter] = useState("");
  const [page, setPage] = useState(1);
  const [mode, setMode] = useState<Mode | null>(null);
  const [flash, setFlash] = useState<string | null>(null);

  const loadTherapists = useCallback(async (): Promise<Page<TherapistItem>> => {
    try {
      const q = new URLSearchParams();
      q.set("page", page.toString());
      q.set("limit", String(PAGE_SIZE));
      if (query) q.set("query", query);
      if (statusFilter) q.set("status", statusFilter);

      const res = await apiFetch<{ ok: boolean; therapists: TherapistItem[]; total: number }>(
        `/api/v1/admin/therapists?${q.toString()}`,
      );
      if (res.ok && Array.isArray(res.therapists)) {
        return { items: res.therapists, total: res.total ?? 0 };
      }
    } catch {
      // An unreadable page shows as empty.
    }
    return EMPTY_PAGE;
  }, [page, query, statusFilter]);
  const {
    data: { items: therapists, total },
    loading,
    reload: fetchTherapists,
  } = useLoader(loadTherapists, EMPTY_PAGE);

  // A new therapist starts at the platform's session price.
  const loadRate = useCallback(async (): Promise<RateDefaults> => {
    const res = await apiFetch<PublicPricing>("/api/v1/pricing");
    if (res.ok && res.sessionPriceCents > 0) {
      return { price: res.sessionPriceCents / 100, currency: res.currency || DEFAULT_RATE.currency };
    }
    return DEFAULT_RATE;
  }, []);
  const { data: rateDefaults } = useLoader(loadRate, DEFAULT_RATE);

  const formatPrice = (cents: number, cur: string) => {
    try {
      return new Intl.NumberFormat(locale, { style: "currency", currency: cur }).format(cents / 100);
    } catch {
      return `${cents / 100} ${cur}`;
    }
  };
  const statusLabel = (status: string) => (tAdmin.has(`status.${status}`) ? tAdmin(`status.${status}`) : status);

  const done = (message: string) => {
    setMode(null);
    setFlash(message);
    fetchTherapists();
  };

  const filtered = Boolean(query || statusFilter);
  const pages = Math.max(1, Math.ceil(total / PAGE_SIZE));
  const rowActionClass =
    "inline-flex min-h-11 items-center gap-1 rounded-btn px-2.5 text-xs font-semibold transition-colors hover:bg-canvas";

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
              <>
                {filtered && (
                  <button
                    type="button"
                    onClick={() => {
                      setQuery("");
                      setStatusFilter("");
                      setPage(1);
                    }}
                    className="btn btn-secondary inline-flex min-h-11 items-center justify-center px-3 text-sm"
                  >
                    {t("clearFilters")}
                  </button>
                )}
                <button type="button" onClick={() => fetchTherapists()} className="btn btn-secondary inline-flex min-h-11 items-center justify-center px-3 text-sm">
                  {tCommon("refresh")}
                </button>
                <button
                  type="button"
                  onClick={() => {
                    setFlash(null);
                    setMode({ kind: "create" });
                  }}
                  className="btn btn-primary inline-flex min-h-11 items-center justify-center gap-2 px-4 text-sm"
                >
                  <IconPlus size={16} />
                  {t("onboardTherapist")}
                </button>
              </>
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
                <option value="pending">{t("statusPending")}</option>
                <option value="in_review">{t("statusInReview")}</option>
                <option value="approved">{t("statusApproved")}</option>
                <option value="rejected">{t("statusRejected")}</option>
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
                className="btn btn-secondary inline-flex min-h-11 items-center justify-center px-3 text-sm disabled:opacity-50"
              >
                {t("prevPage")}
              </button>
              <button
                type="button"
                disabled={page >= pages}
                onClick={() => setPage((p) => p + 1)}
                className="btn btn-secondary inline-flex min-h-11 items-center justify-center px-3 text-sm disabled:opacity-50"
              >
                {t("nextPage")}
              </button>
            </div>
          </div>
        }
      >
        <thead>
          <tr>
            <th scope="col">{t("therapistColumn")}</th>
            <th scope="col">{t("licenseColumn")}</th>
            <th scope="col" className="text-end">
              {t("rateColumn")}
            </th>
            <th scope="col">{t("statusColumn")}</th>
            <th scope="col">{t("payoutColumn")}</th>
            <th scope="col" className="text-end">
              {t("bookingsColumn")}
            </th>
            <th scope="col" className="text-end">
              {t("actionsColumn")}
            </th>
          </tr>
        </thead>
        <tbody>
          {loading && therapists.length === 0 ? (
            <TableMessageRow colSpan={7} loading title={tCommon("loading")} />
          ) : therapists.length === 0 ? (
            <TableMessageRow
              colSpan={7}
              title={t("noTherapistsFound")}
              body={filtered ? t("noTherapistsFiltered") : undefined}
            />
          ) : (
            therapists.map((tItem) => (
              <tr key={tItem.id}>
                <td className="max-w-xs">
                  <p className="font-medium text-ink">
                    {tItem.name}
                    {tItem.nameFa && <span className="ms-2 font-normal text-mist">({tItem.nameFa})</span>}
                  </p>
                  <p className="text-xs text-mist" dir="ltr">
                    {tItem.email}
                  </p>
                  {tItem.headline && <p className="mt-0.5 line-clamp-1 text-xs text-mist">{tItem.headline}</p>}
                </td>
                <td>
                  <p className="font-mono text-xs text-ink" dir="ltr">
                    {tItem.licenseNumber || "—"}
                  </p>
                  <p className="text-xs text-mist">{tItem.licenseCountry || "—"}</p>
                </td>
                <td className="whitespace-nowrap text-end font-semibold tabular-nums text-ink">
                  {formatPrice(tItem.sessionPriceCents, tItem.currency)}
                </td>
                <td>
                  <StatusPill tone={vettingTone(tItem.vettingStatus)}>{statusLabel(tItem.vettingStatus)}</StatusPill>
                </td>
                <td>
                  {tItem.payoutsEnabled ? (
                    <StatusPill tone="success" dot={false}>
                      {t("payoutActive")}
                    </StatusPill>
                  ) : (
                    <StatusPill tone="neutral" dot={false}>
                      {t("payoutDisabled")}
                    </StatusPill>
                  )}
                </td>
                <td className="text-end font-medium tabular-nums text-ink">{num.format(tItem.bookingsCount)}</td>
                <td className="text-end">
                  <div className="inline-flex flex-wrap items-center justify-end gap-1">
                    <button
                      type="button"
                      onClick={() => setMode({ kind: "view", therapist: tItem })}
                      className={`${rowActionClass} text-ink`}
                    >
                      {t("view")}
                    </button>
                    <button
                      type="button"
                      onClick={() => {
                        setFlash(null);
                        setMode({ kind: "edit", therapist: tItem });
                      }}
                      className={`${rowActionClass} text-ink`}
                    >
                      {t("edit")}
                    </button>
                    <Link href={`/admin/therapists/status?id=${tItem.id}`} className={`${rowActionClass} text-brand-deep`}>
                      {t("vettingAction")}
                    </Link>
                  </div>
                </td>
              </tr>
            ))
          )}
        </tbody>
      </TableShell>

      {mode?.kind === "view" && (
        <Dialog
          title={t("therapistDetails")}
          onClose={() => setMode(null)}
          size="lg"
          footer={
            <button type="button" onClick={() => setMode(null)} className="btn btn-secondary px-4 py-2 text-sm">
              {tCommon("close")}
            </button>
          }
        >
          <dl className="divide-y divide-line text-sm">
            {(
              [
                [
                  t("idLabel"),
                  <span key="id" className="font-mono text-xs" dir="ltr">
                    {mode.therapist.id}
                  </span>,
                ],
                [t("name"), mode.therapist.name],
                ...(mode.therapist.nameFa ? [[t("nameFa"), mode.therapist.nameFa]] : []),
                [
                  t("email"),
                  <span key="email" dir="ltr">
                    {mode.therapist.email}
                  </span>,
                ],
                [t("rateLabel"), formatPrice(mode.therapist.sessionPriceCents, mode.therapist.currency)],
                [
                  t("timezone"),
                  <span key="tz" className="font-mono text-xs" dir="ltr">
                    {mode.therapist.timezone}
                  </span>,
                ],
                [
                  t("licenseColumn"),
                  mode.therapist.licenseNumber ? (
                    <span key="licence" dir="ltr">
                      {mode.therapist.licenseNumber} ({mode.therapist.licenseCountry})
                    </span>
                  ) : (
                    "—"
                  ),
                ],
                [
                  t("statusColumn"),
                  <StatusPill key="status" tone={vettingTone(mode.therapist.vettingStatus)}>
                    {statusLabel(mode.therapist.vettingStatus)}
                  </StatusPill>,
                ],
                [t("payoutColumn"), mode.therapist.payoutsEnabled ? t("payoutActive") : t("payoutDisabled")],
                [t("bookingsColumn"), num.format(mode.therapist.bookingsCount)],
              ] as [string, React.ReactNode][]
            ).map(([label, value]) => (
              <div key={label} className="flex flex-wrap items-center justify-between gap-x-6 gap-y-1 py-2.5">
                <dt className="text-mist">{label}</dt>
                <dd className="font-medium text-ink">{value}</dd>
              </div>
            ))}
          </dl>
        </Dialog>
      )}

      {mode?.kind === "create" && (
        <TherapistFormDialog
          defaults={rateDefaults}
          onClose={() => setMode(null)}
          onDone={() => done(t("createdNotice"))}
        />
      )}
      {mode?.kind === "edit" && (
        <TherapistFormDialog
          therapist={mode.therapist}
          defaults={rateDefaults}
          onClose={() => setMode(null)}
          onDone={() => done(t("savedNotice"))}
        />
      )}
    </div>
  );
}

/** A titled group of fields inside the therapist form. */
function FormSection({
  id,
  title,
  description,
  children,
}: {
  id: string;
  title: string;
  description?: string;
  children: React.ReactNode;
}) {
  return (
    <section aria-labelledby={`${id}-heading`} className="space-y-4 border-t border-line pt-5 first:border-t-0 first:pt-0">
      <div>
        <h3 id={`${id}-heading`} className="text-sm font-semibold text-ink">
          {title}
        </h3>
        {description && <p className="mt-1 text-xs text-mist">{description}</p>}
      </div>
      {children}
    </section>
  );
}

/** A row of on/off chips for a multi-choice field. */
function ChipGroup({
  legend,
  options,
  selected,
  onToggle,
  label,
}: {
  legend: string;
  options: readonly string[];
  selected: string[];
  onToggle: (key: string) => void;
  label: (key: string) => string;
}) {
  return (
    <fieldset>
      <legend className="text-sm font-semibold text-ink">{legend}</legend>
      <div className="mt-2 flex flex-wrap gap-2">
        {options.map((key) => {
          const active = selected.includes(key);
          return (
            <button
              key={key}
              type="button"
              aria-pressed={active}
              onClick={() => onToggle(key)}
              className={`inline-flex min-h-11 items-center gap-1.5 rounded-full border px-3.5 text-sm transition-colors ${
                active
                  ? "border-brand bg-brand-wash font-semibold text-brand-deep"
                  : "border-line bg-surface text-mist hover:border-line-strong hover:text-ink"
              }`}
            >
              {active && <IconCheck size={12} />}
              {label(key)}
            </button>
          );
        })}
      </div>
    </fieldset>
  );
}

/** Onboard a therapist, or change one's profile: the same sections, one dialog. */
function TherapistFormDialog({
  therapist,
  defaults,
  onClose,
  onDone,
}: {
  therapist?: TherapistItem;
  defaults: RateDefaults;
  onClose: () => void;
  onDone: () => void;
}) {
  const t = useTranslations("Admin.therapists");
  const tCommon = useTranslations("Common");
  const tOnboarding = useTranslations("Onboarding");
  const editing = Boolean(therapist);
  const formId = editing ? "edit-therapist" : "create-therapist";

  const [name, setName] = useState(therapist?.name ?? "");
  const [nameFa, setNameFa] = useState(therapist?.nameFa || "");
  const [email, setEmail] = useState(therapist?.email ?? "");
  const [password, setPassword] = useState("");
  const [headline, setHeadline] = useState(therapist?.headline || "");
  const [headlineFa, setHeadlineFa] = useState(therapist?.headlineFa || "");
  const [bio, setBio] = useState(therapist?.bio || "");
  const [bioFa, setBioFa] = useState(therapist?.bioFa || "");
  const [specialties, setSpecialties] = useState<string[]>(
    therapist && Array.isArray(therapist.specialties) ? therapist.specialties : [],
  );
  const [dialects, setDialects] = useState<string[]>(
    therapist && Array.isArray(therapist.dialects) && therapist.dialects.length > 0 ? therapist.dialects : ["farsi"],
  );
  const [price, setPrice] = useState(therapist ? therapist.sessionPriceCents / 100 : defaults.price);
  const [currency, setCurrency] = useState(therapist ? therapist.currency || "USD" : defaults.currency);
  const [timezone, setTimezone] = useState(therapist?.timezone ?? "UTC");
  const [licenseCountry, setLicenseCountry] = useState(therapist?.licenseCountry || "");
  const [licenseRegion, setLicenseRegion] = useState(therapist?.licenseRegion || "");
  const [licenseNumber, setLicenseNumber] = useState(therapist?.licenseNumber || "");
  const [cancelHours, setCancelHours] = useState(therapist?.cancellationWindowHours ?? 24);
  const [payouts, setPayouts] = useState(therapist?.payoutsEnabled ?? false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const toggle = (set: React.Dispatch<React.SetStateAction<string[]>>) => (key: string) =>
    set((prev) => (prev.includes(key) ? prev.filter((k) => k !== key) : [...prev, key]));

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setError(null);
    try {
      const res = therapist
        ? await apiFetch<{ ok: boolean; error?: string }>(`/api/v1/admin/therapists/${therapist.id}`, {
            method: "PATCH",
            json: {
              nameFa: nameFa || null,
              headline: headline || null,
              headlineFa: headlineFa || null,
              bio: bio || null,
              bioFa: bioFa || null,
              specialties,
              dialects,
              sessionPriceCents: Math.round(price * 100),
              currency,
              timezone,
              licenseCountry: licenseCountry || null,
              licenseRegion: licenseRegion || null,
              licenseNumber: licenseNumber || null,
              cancellationWindowHours: cancelHours,
              payoutsEnabled: payouts,
            },
          })
        : await apiFetch<{ ok: boolean; error?: string }>("/api/v1/admin/therapists", {
            method: "POST",
            json: {
              name,
              nameFa: nameFa || undefined,
              email,
              password,
              headline: headline || undefined,
              headlineFa: headlineFa || undefined,
              bio: bio || undefined,
              bioFa: bioFa || undefined,
              specialties,
              dialects,
              sessionPriceCents: Math.round(price * 100),
              currency,
              timezone,
              licenseCountry: licenseCountry || undefined,
              licenseRegion: licenseRegion || undefined,
              licenseNumber: licenseNumber || undefined,
              cancellationWindowHours: cancelHours,
              payoutsEnabled: payouts,
            },
          });
      if (res.ok) onDone();
      else setError(errorKey(res.error));
    } catch {
      setError("network");
    } finally {
      setSaving(false);
    }
  };

  const emailError = error === "emailTaken" ? t("errors.emailTaken") : null;
  // A stored currency this list does not offer still shows as itself.
  const currencies: (readonly [string, string])[] = CURRENCIES.some(([code]) => code === currency)
    ? [...CURRENCIES]
    : [[currency, currency], ...CURRENCIES];
  const id = (field: string) => `${formId}-${field}`;

  return (
    <Dialog
      title={editing ? t("editTherapist") : t("onboardTherapist")}
      description={editing ? t("editIntro") : t("createIntro")}
      size="xl"
      onClose={onClose}
      footer={
        <>
          <button type="button" onClick={onClose} className="btn btn-secondary px-4 py-2 text-sm">
            {tCommon("cancel")}
          </button>
          <button type="submit" form={formId} disabled={saving} className="btn btn-primary px-4 py-2 text-sm disabled:opacity-50">
            {saving ? tCommon("saving") : editing ? t("save") : t("create")}
          </button>
        </>
      }
    >
      <form id={formId} onSubmit={submit} className="space-y-6">
        {error && error !== "emailTaken" && (
          <Notice tone="danger" role="alert">
            {t(`errors.${error}`)}
          </Notice>
        )}

        <FormSection id={id("account")} title={t("sectionAccount")}>
          <div className="grid gap-4 sm:grid-cols-2">
            <Field id={id("name")} label={t("name")}>
              <input
                id={id("name")}
                required={!editing}
                disabled={editing}
                type="text"
                dir="ltr"
                autoComplete="off"
                value={name}
                onChange={(e) => setName(e.target.value)}
                className="input"
              />
            </Field>
            <Field id={id("nameFa")} label={t("nameFa")}>
              <input
                id={id("nameFa")}
                type="text"
                dir="rtl"
                autoComplete="off"
                value={nameFa}
                onChange={(e) => setNameFa(e.target.value)}
                className="input"
              />
            </Field>
            <Field id={id("email")} label={t("email")} error={emailError}>
              <input
                id={id("email")}
                required={!editing}
                disabled={editing}
                type="email"
                dir="ltr"
                autoComplete="off"
                value={email}
                onChange={(e) => {
                  setEmail(e.target.value);
                  if (error === "emailTaken") setError(null);
                }}
                aria-invalid={emailError ? true : undefined}
                aria-describedby={emailError ? `${id("email")}-error` : undefined}
                className="input"
              />
            </Field>
            {!editing && (
              <Field id={id("password")} label={t("password")}>
                <input
                  id={id("password")}
                  required
                  type="password"
                  dir="ltr"
                  autoComplete="new-password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  className="input"
                />
              </Field>
            )}
          </div>
        </FormSection>

        <FormSection id={id("profile")} title={t("sectionProfile")} description={t("sectionProfileHelp")}>
          <div className="grid gap-4 sm:grid-cols-2">
            <Field id={id("headline")} label={t("headline")}>
              <input
                id={id("headline")}
                type="text"
                dir="ltr"
                value={headline}
                onChange={(e) => setHeadline(e.target.value)}
                className="input"
              />
            </Field>
            <Field id={id("headlineFa")} label={t("headlineFa")}>
              <input
                id={id("headlineFa")}
                type="text"
                dir="rtl"
                value={headlineFa}
                onChange={(e) => setHeadlineFa(e.target.value)}
                className="input"
              />
            </Field>
            <Field id={id("bio")} label={t("bio")}>
              <textarea
                id={id("bio")}
                rows={4}
                dir="ltr"
                value={bio}
                onChange={(e) => setBio(e.target.value)}
                className="input"
              />
            </Field>
            <Field id={id("bioFa")} label={t("bioFa")}>
              <textarea
                id={id("bioFa")}
                rows={4}
                dir="rtl"
                value={bioFa}
                onChange={(e) => setBioFa(e.target.value)}
                className="input"
              />
            </Field>
          </div>
        </FormSection>

        <FormSection id={id("focus")} title={t("sectionFocus")}>
          <ChipGroup
            legend={t("specialties")}
            options={CONCERNS}
            selected={specialties}
            onToggle={toggle(setSpecialties)}
            label={(key) => tOnboarding(`concerns.${key}`)}
          />
          <ChipGroup
            legend={t("dialects")}
            options={DIALECTS}
            selected={dialects}
            onToggle={toggle(setDialects)}
            label={(key) => tOnboarding(`dialects.${key}`)}
          />
        </FormSection>

        <FormSection id={id("licence")} title={t("licenseSchedulingHeading")}>
          {editing && <Notice tone="info">{t("licenceResetNotice")}</Notice>}
          <div className="grid gap-4 sm:grid-cols-3">
            <Field id={id("licenseCountry")} label={t("licenseCountry")}>
              <CountrySelect
                id={id("licenseCountry")}
                name="licenseCountry"
                placeholder={t("chooseCountry")}
                value={licenseCountry}
                onChange={setLicenseCountry}
                className="input"
              />
            </Field>
            <Field id={id("licenseRegion")} label={t("licenseRegion")}>
              <input
                id={id("licenseRegion")}
                type="text"
                placeholder={t("licenseRegionPlaceholder")}
                value={licenseRegion}
                onChange={(e) => setLicenseRegion(e.target.value)}
                className="input"
              />
            </Field>
            <Field id={id("licenseNumber")} label={t("licenseNumber")}>
              <input
                id={id("licenseNumber")}
                type="text"
                dir="ltr"
                value={licenseNumber}
                onChange={(e) => setLicenseNumber(e.target.value)}
                className="input font-mono"
              />
            </Field>
          </div>
          <div className="grid gap-4 sm:grid-cols-2">
            <Field id={id("timezone")} label={t("timezone")} help={t("timezoneHelp")}>
              <input
                id={id("timezone")}
                type="text"
                dir="ltr"
                value={timezone}
                onChange={(e) => setTimezone(e.target.value)}
                aria-describedby={`${id("timezone")}-help`}
                className="input font-mono"
              />
            </Field>
            <Field id={id("cancelHours")} label={t("cancellationWindowHours")}>
              <input
                id={id("cancelHours")}
                type="number"
                min="0"
                max="168"
                value={cancelHours}
                onChange={(e) => setCancelHours(Number(e.target.value))}
                className="input"
              />
            </Field>
          </div>
        </FormSection>

        <FormSection id={id("rate")} title={t("sectionRate")}>
          <div className="grid gap-4 sm:grid-cols-2">
            <Field id={id("price")} label={t("rateLabel")} help={t("rateHelp")}>
              <input
                id={id("price")}
                type="number"
                min="10"
                step="5"
                value={price}
                onChange={(e) => setPrice(Number(e.target.value))}
                aria-describedby={`${id("price")}-help`}
                className="input"
              />
            </Field>
            <Field id={id("currency")} label={t("currency")}>
              <select id={id("currency")} value={currency} onChange={(e) => setCurrency(e.target.value)} className="input">
                {currencies.map(([code, label]) => (
                  <option key={code} value={code}>
                    {label}
                  </option>
                ))}
              </select>
            </Field>
          </div>
          <label htmlFor={id("payouts")} className="flex min-h-11 cursor-pointer items-center gap-3 text-sm text-ink">
            <input
              type="checkbox"
              id={id("payouts")}
              checked={payouts}
              onChange={(e) => setPayouts(e.target.checked)}
              className="size-4 accent-brand"
            />
            {t("enablePayouts")}
          </label>
        </FormSection>
      </form>
    </Dialog>
  );
}
