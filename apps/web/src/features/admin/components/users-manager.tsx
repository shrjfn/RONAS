"use client";

import { dateFormatter } from "@/lib/dates";
import { useState, useCallback } from "react";
import { useTranslations, useLocale } from "next-intl";
import { enumLabel } from "@/features/admin/enum-labels";
import { apiFetch } from "@/lib/api";
import { EMPTY_PAGE, useLoader, type Page } from "@/lib/use-loader";
import { IconCheck, IconPlus } from "@/components/icons";
import { Field, Notice, StatusPill, TableMessageRow, TableShell, Toolbar, type Tone } from "./admin-ui";
import { Dialog } from "./dialog";

export type UserItem = {
  id: string;
  name: string;
  email: string;
  emailVerified: boolean;
  role: string;
  phone?: string | null;
  createdAt: string;
  bookingsCount: number;
  hasIntake: boolean;
  selectedTherapistId?: string | null;
};

const PAGE_SIZE = 20;

function roleTone(role: string): Tone {
  if (role === "super_admin") return "brand";
  if (role === "admin") return "info";
  return "neutral";
}

/** API refusals of a user change, mapped to Admin.users.errors keys. */
function errorKey(code: string | undefined): string {
  switch (code) {
    case "email_taken":
      return "emailTaken";
    case "invalid":
      return "invalid";
    case "not_found":
      return "notFound";
    case "protected_account":
      return "protected";
    case "has_upcoming_sessions":
      return "upcoming";
    case "forbidden":
      return "forbidden";
    case "beyond_grant":
      return "beyondGrant";
    case "network":
      return "network";
    default:
      return "generic";
  }
}

type Mode = { kind: "create" } | { kind: "view" | "edit" | "delete"; user: UserItem };

export function UsersManager() {
  const t = useTranslations("Admin.users");
  const tAdmin = useTranslations("Admin");
  const tCommon = useTranslations("Common");
  const locale = useLocale();
  const num = new Intl.NumberFormat(locale);

  const [query, setQuery] = useState("");
  const [roleFilter, setRoleFilter] = useState("");
  const [page, setPage] = useState(1);
  const [mode, setMode] = useState<Mode | null>(null);
  const [flash, setFlash] = useState<string | null>(null);

  const loadUsers = useCallback(async (): Promise<Page<UserItem>> => {
    try {
      const q = new URLSearchParams();
      q.set("page", page.toString());
      q.set("limit", String(PAGE_SIZE));
      if (query) q.set("query", query);
      if (roleFilter) q.set("role", roleFilter);

      const res = await apiFetch<{ ok: boolean; users: UserItem[]; total: number }>(`/api/v1/admin/users?${q.toString()}`);
      if (res.ok && Array.isArray(res.users)) {
        return { items: res.users, total: res.total ?? 0 };
      }
    } catch {
      // An unreadable page shows as empty.
    }
    return EMPTY_PAGE;
  }, [page, query, roleFilter]);
  const {
    data: { items: users, total },
    loading,
    reload: fetchUsers,
  } = useLoader(loadUsers, EMPTY_PAGE);

  const formatDate = (iso: string) => {
    try {
      return dateFormatter(locale, { dateStyle: "medium" }).format(new Date(iso));
    } catch {
      return iso;
    }
  };

  const done = (message: string) => {
    setMode(null);
    setFlash(message);
    fetchUsers();
  };

  const filtered = Boolean(query || roleFilter);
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
              <>
                {filtered && (
                  <button
                    type="button"
                    onClick={() => {
                      setQuery("");
                      setRoleFilter("");
                      setPage(1);
                    }}
                    className="btn btn-secondary inline-flex min-h-11 items-center justify-center px-3 text-sm"
                  >
                    {t("clearFilters")}
                  </button>
                )}
                <button type="button" onClick={() => fetchUsers()} className="btn btn-secondary inline-flex min-h-11 items-center justify-center px-3 text-sm">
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
                  {t("createUser")}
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
              <span className="sr-only">{t("roleColumn")}</span>
              <select
                value={roleFilter}
                onChange={(e) => {
                  setRoleFilter(e.target.value);
                  setPage(1);
                }}
                className="input h-11 w-auto"
              >
                <option value="">{t("allRoles")}</option>
                <option value="client">{t("roleClient")}</option>
                <option value="admin">{t("roleAdmin")}</option>
                <option value="super_admin">{t("roleSuperAdmin")}</option>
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
            <th scope="col">{t("userColumn")}</th>
            <th scope="col">{t("roleColumn")}</th>
            <th scope="col">{t("verifiedColumn")}</th>
            <th scope="col" className="text-end">
              {t("bookingsColumn")}
            </th>
            <th scope="col">{t("intakeColumn")}</th>
            <th scope="col">{t("joinedColumn")}</th>
            <th scope="col" className="text-end">
              {t("actionsColumn")}
            </th>
          </tr>
        </thead>
        <tbody>
          {loading && users.length === 0 ? (
            <TableMessageRow colSpan={7} loading title={tCommon("loading")} />
          ) : users.length === 0 ? (
            <TableMessageRow colSpan={7} title={t("noUsersFound")} body={filtered ? t("noUsersFiltered") : undefined} />
          ) : (
            users.map((u) => (
              <tr key={u.id}>
                <td>
                  <p className="font-medium text-ink">{u.name}</p>
                  <p className="text-xs text-mist" dir="ltr">
                    {u.email}
                  </p>
                  {u.phone && (
                    <p className="text-xs text-mist" dir="ltr">
                      {u.phone}
                    </p>
                  )}
                </td>
                <td>
                  <StatusPill tone={roleTone(u.role)} dot={false}>
                    {enumLabel(tAdmin, "role", u.role)}
                  </StatusPill>
                </td>
                <td>
                  {u.emailVerified ? (
                    <StatusPill tone="success">{t("verified")}</StatusPill>
                  ) : (
                    <StatusPill tone="neutral">{t("unverified")}</StatusPill>
                  )}
                </td>
                <td className="text-end font-medium tabular-nums text-ink">{num.format(u.bookingsCount)}</td>
                <td>
                  {u.hasIntake ? (
                    <span className="inline-flex items-center gap-1 text-xs font-medium text-brand-deep">
                      <IconCheck size={12} />
                      {t("intakeCompleted")}
                    </span>
                  ) : (
                    <span className="text-xs text-mist">{t("noIntake")}</span>
                  )}
                </td>
                <td className="whitespace-nowrap text-xs text-mist">{formatDate(u.createdAt)}</td>
                <td className="text-end">
                  <div className="inline-flex flex-wrap items-center justify-end gap-1">
                    <RowAction onClick={() => setMode({ kind: "view", user: u })}>{t("view")}</RowAction>
                    {u.role !== "super_admin" && (
                      <>
                        <RowAction
                          onClick={() => {
                            setFlash(null);
                            setMode({ kind: "edit", user: u });
                          }}
                        >
                          {t("edit")}
                        </RowAction>
                        <RowAction
                          tone="danger"
                          onClick={() => {
                            setFlash(null);
                            setMode({ kind: "delete", user: u });
                          }}
                        >
                          {t("delete")}
                        </RowAction>
                      </>
                    )}
                  </div>
                </td>
              </tr>
            ))
          )}
        </tbody>
      </TableShell>

      {mode?.kind === "view" && (
        <Dialog
          title={t("userDetails")}
          onClose={() => setMode(null)}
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
                    {mode.user.id}
                  </span>,
                ],
                [t("name"), mode.user.name],
                [
                  t("email"),
                  <span key="email" dir="ltr">
                    {mode.user.email}
                  </span>,
                ],
                [
                  t("phone"),
                  mode.user.phone ? (
                    <span key="phone" dir="ltr">
                      {mode.user.phone}
                    </span>
                  ) : (
                    "—"
                  ),
                ],
                [t("role"), enumLabel(tAdmin, "role", mode.user.role)],
                [t("verifiedColumn"), mode.user.emailVerified ? t("verified") : t("unverified")],
                [t("totalBookings"), num.format(mode.user.bookingsCount)],
                [t("hasIntake"), mode.user.hasIntake ? t("yes") : t("no")],
                [t("joinedColumn"), formatDate(mode.user.createdAt)],
              ] as [string, React.ReactNode][]
            ).map(([label, value]) => (
              <div key={label} className="flex flex-wrap justify-between gap-x-6 gap-y-1 py-2.5">
                <dt className="text-mist">{label}</dt>
                <dd className="font-medium text-ink">{value}</dd>
              </div>
            ))}
          </dl>
        </Dialog>
      )}

      {mode?.kind === "create" && (
        <UserFormDialog onClose={() => setMode(null)} onDone={() => done(t("createdNotice"))} />
      )}
      {mode?.kind === "edit" && (
        <UserFormDialog user={mode.user} onClose={() => setMode(null)} onDone={() => done(t("savedNotice"))} />
      )}
      {mode?.kind === "delete" && (
        <DeleteDialog user={mode.user} onClose={() => setMode(null)} onDone={() => done(t("deletedNotice"))} />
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
  tone?: "default" | "danger";
  children: React.ReactNode;
}) {
  const color = tone === "danger" ? "text-danger-ink" : "text-ink";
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

/** Create an account, or change one: the same fields, one dialog. */
function UserFormDialog({ user, onClose, onDone }: { user?: UserItem; onClose: () => void; onDone: () => void }) {
  const t = useTranslations("Admin.users");
  const tAdmin = useTranslations("Admin");
  const tCommon = useTranslations("Common");
  const editing = Boolean(user);

  const [name, setName] = useState(user?.name ?? "");
  const [email, setEmail] = useState(user?.email ?? "");
  const [password, setPassword] = useState("");
  const [role, setRole] = useState(user?.role ?? "client");
  const [phone, setPhone] = useState(user?.phone || "");
  const [verified, setVerified] = useState(user?.emailVerified ?? false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const formId = editing ? "edit-user" : "create-user";
  const emailError = error === "emailTaken" ? t("errors.emailTaken") : null;

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setError(null);
    try {
      const res = user
        ? await apiFetch<{ ok: boolean; error?: string }>(`/api/v1/admin/users/${user.id}`, {
            method: "PATCH",
            json: {
              name,
              email,
              phone: phone || null,
              role,
              emailVerified: verified,
            },
          })
        : await apiFetch<{ ok: boolean; error?: string }>("/api/v1/admin/users", {
            method: "POST",
            json: {
              name,
              email,
              password,
              role,
              phone: phone || undefined,
              emailVerified: verified,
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

  // A role this form does not offer (a therapist account) still shows as itself.
  const roles = ["client", "admin"];
  if (!roles.includes(role)) roles.unshift(role);

  return (
    <Dialog
      title={editing ? t("editUser") : t("createUser")}
      description={editing ? t("editIntro") : t("createIntro")}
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
      <form id={formId} onSubmit={submit} className="space-y-4">
        {error && error !== "emailTaken" && (
          <Notice tone="danger" role="alert">
            {t(`errors.${error}`)}
          </Notice>
        )}
        <Field id={`${formId}-name`} label={t("name")}>
          <input
            id={`${formId}-name`}
            required
            type="text"
            autoComplete="off"
            value={name}
            onChange={(e) => setName(e.target.value)}
            className="input"
          />
        </Field>
        <Field id={`${formId}-email`} label={t("email")} error={emailError}>
          <input
            id={`${formId}-email`}
            required
            type="email"
            dir="ltr"
            autoComplete="off"
            value={email}
            onChange={(e) => {
              setEmail(e.target.value);
              if (error === "emailTaken") setError(null);
            }}
            aria-invalid={emailError ? true : undefined}
            aria-describedby={emailError ? `${formId}-email-error` : undefined}
            className="input"
          />
        </Field>
        {!editing && (
          <Field id={`${formId}-password`} label={t("password")}>
            <input
              id={`${formId}-password`}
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
        <div className="grid gap-4 sm:grid-cols-2">
          <Field id={`${formId}-phone`} label={t("phone")}>
            <input
              id={`${formId}-phone`}
              type="tel"
              dir="ltr"
              autoComplete="off"
              value={phone}
              onChange={(e) => setPhone(e.target.value)}
              className="input"
            />
          </Field>
          <Field id={`${formId}-role`} label={t("role")}>
            <select id={`${formId}-role`} value={role} onChange={(e) => setRole(e.target.value)} className="input">
              {roles.map((r) => (
                <option key={r} value={r}>
                  {enumLabel(tAdmin, "role", r)}
                </option>
              ))}
            </select>
          </Field>
        </div>
        <label htmlFor={`${formId}-verified`} className="flex min-h-11 cursor-pointer items-center gap-3 text-sm text-ink">
          <input
            type="checkbox"
            id={`${formId}-verified`}
            checked={verified}
            onChange={(e) => setVerified(e.target.checked)}
            className="size-4 accent-brand"
          />
          {t("markVerified")}
        </label>
      </form>
    </Dialog>
  );
}

/** Erase an account: what goes and what stays, said plainly before it happens. */
function DeleteDialog({ user, onClose, onDone }: { user: UserItem; onClose: () => void; onDone: () => void }) {
  const t = useTranslations("Admin.users");
  const tCommon = useTranslations("Common");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async () => {
    setSaving(true);
    setError(null);
    try {
      const res = await apiFetch<{ ok: boolean; error?: string }>(`/api/v1/admin/users/${user.id}`, {
        method: "DELETE",
      });
      if (res.ok) onDone();
      else setError(errorKey(res.error));
    } catch {
      setError("network");
    } finally {
      setSaving(false);
    }
  };

  return (
    <Dialog
      title={t("eraseTitle")}
      description={t("eraseBody")}
      tone="danger"
      size="sm"
      onClose={onClose}
      footer={
        <>
          <button type="button" onClick={onClose} className="btn btn-secondary px-4 py-2 text-sm">
            {tCommon("cancel")}
          </button>
          <button type="button" onClick={submit} disabled={saving} className="btn btn-danger px-4 py-2 text-sm disabled:opacity-50">
            {saving ? tCommon("saving") : t("eraseAction")}
          </button>
        </>
      }
    >
      <div className="space-y-4">
        {error && (
          <Notice tone="danger" role="alert">
            {t(`errors.${error}`)}
          </Notice>
        )}
        <div className="rounded-card border border-line bg-canvas px-4 py-3 text-sm">
          <p className="font-semibold text-ink">{user.name}</p>
          <p className="text-xs text-mist" dir="ltr">
            {user.email}
          </p>
        </div>
      </div>
    </Dialog>
  );
}
