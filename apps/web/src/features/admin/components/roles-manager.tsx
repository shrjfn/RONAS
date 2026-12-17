"use client";

import { Fragment, useCallback, useMemo, useState } from "react";
import { useLocale, useTranslations } from "next-intl";
import { apiFetch } from "@/lib/api";
import { useLoader } from "@/lib/use-loader";
import { IconCheck, IconKey, IconMinus, IconPlus } from "@/components/icons";
import { Dialog } from "./dialog";
import { Field, Notice, StatePanel, StatusPill, Toolbar } from "./admin-ui";

export type PermissionItem = {
  key: string;
  name: string;
  module: string;
  description?: string | null;
};

export type RoleItem = {
  id: string;
  name: string;
  description?: string | null;
  isSystem: boolean;
  permissions: string[];
  members: number;
};

type RolesData = { roles: RoleItem[]; permissions: PermissionItem[]; mine: string[]; failed: boolean };
const EMPTY: RolesData = { roles: [], permissions: [], mine: [], failed: false };

/** API refusals a person can act on, mapped to Admin.acl.errors keys. */
const ERRORS: Record<string, string> = {
  invalid: "invalid",
  beyond_grant: "beyondGrant",
  system_role: "systemRole",
  role_in_use: "roleInUse",
  forbidden: "forbidden",
  not_found: "notFound",
};

const ROLE_KEY = /^[a-z][a-z0-9_]{1,39}$/;

/**
 * Roles and the permission matrix. Rows are permissions grouped by module,
 * columns are roles; a cell grants one permission to one role. Changes are
 * drafted in place and saved together, so a reviewer sees every pending change
 * before it lands. The built-in admin role is read-only except to the super
 * admin (an override, logged); the super admin column always holds everything.
 */
const SEEDED_ADMIN_DESCRIPTION = "Full administrator with access to operational modules";

export function RolesManager() {
  const t = useTranslations("Admin.acl");
  const tCommon = useTranslations("Common");
  const num = new Intl.NumberFormat(useLocale());

  const load = useCallback(async (): Promise<RolesData> => {
    try {
      const [r, p, m] = await Promise.all([
        apiFetch<{ roles: RoleItem[] }>("/api/v1/admin/roles"),
        apiFetch<{ permissions: PermissionItem[] }>("/api/v1/admin/permissions"),
        apiFetch<{ permissions: string[] }>("/api/v1/admin/me/permissions"),
      ]);
      if (!r.ok || !p.ok) return { ...EMPTY, failed: true };
      return {
        roles: (r.roles ?? []).map((role) => ({ ...role, permissions: role.permissions ?? [], members: role.members ?? 0 })),
        permissions: p.permissions ?? [],
        mine: m.ok ? (m.permissions ?? []) : [],
        failed: false,
      };
    } catch {
      return { ...EMPTY, failed: true };
    }
  }, []);
  const { data, loading, reload } = useLoader(load, EMPTY);
  const { roles, permissions, mine, failed } = data;
  const canOverride = mine.includes("override");

  // Draft grants per role id; a role absent from the map is unchanged.
  const [draft, setDraft] = useState<Record<string, string[]>>({});
  const [query, setQuery] = useState("");
  const [saving, setSaving] = useState(false);
  const [saveErrors, setSaveErrors] = useState<Record<string, string>>({});
  const [notice, setNotice] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  const [editing, setEditing] = useState<RoleItem | null>(null);
  const [deleting, setDeleting] = useState<RoleItem | null>(null);

  const label = useCallback(
    (p: PermissionItem) => {
      const [mod, action] = p.key.split(":");
      const path = `perm.${mod}.${action}`;
      return t.has(path) ? t(path) : p.name;
    },
    [t],
  );
  const help = useCallback(
    (p: PermissionItem) => {
      const [mod, action] = p.key.split(":");
      const path = `permHelp.${mod}.${action}`;
      return t.has(path) ? t(path) : (p.description ?? "");
    },
    [t],
  );
  const moduleLabel = useCallback((mod: string) => (t.has(`module.${mod}`) ? t(`module.${mod}`) : mod), [t]);

  const modules = useMemo(() => {
    const q = query.trim().toLowerCase();
    const groups = new Map<string, PermissionItem[]>();
    for (const p of permissions) {
      const hay = `${label(p)} ${help(p)} ${p.key} ${moduleLabel(p.module)}`.toLowerCase();
      if (q && !hay.includes(q)) continue;
      groups.set(p.module, [...(groups.get(p.module) ?? []), p]);
    }
    return Array.from(groups.entries());
  }, [permissions, query, label, help, moduleLabel]);

  // Custom roles first in name order, then the built-in one.
  const columns = useMemo(
    () => [...roles].sort((a, b) => Number(a.isSystem) - Number(b.isSystem) || a.name.localeCompare(b.name)),
    [roles],
  );

  const grantsOf = (role: RoleItem) => draft[role.id] ?? role.permissions;
  const editable = (role: RoleItem) => !role.isSystem || canOverride;
  // The built-in role's stored description is the English text migration
  // 00004 seeded; show it in the reader's language until someone edits it.
  const roleDescription = (role: RoleItem) =>
    role.isSystem && (!role.description || role.description === SEEDED_ADMIN_DESCRIPTION)
      ? t("builtInDescription")
      : role.description || t("noDescription");
  const changedRoles = columns.filter((role) => {
    const next = draft[role.id];
    if (!next) return false;
    const before = new Set(role.permissions);
    return next.length !== before.size || next.some((k) => !before.has(k));
  });
  const changeCount = changedRoles.reduce((sum, role) => {
    const before = new Set(role.permissions);
    const after = new Set(grantsOf(role));
    let n = 0;
    for (const k of after) if (!before.has(k)) n++;
    for (const k of before) if (!after.has(k)) n++;
    return sum + n;
  }, 0);

  const setGrants = (role: RoleItem, keys: string[]) => {
    setNotice(null);
    setDraft((d) => ({ ...d, [role.id]: Array.from(new Set(keys)).sort() }));
  };
  const toggle = (role: RoleItem, key: string) => {
    const current = grantsOf(role);
    setGrants(role, current.includes(key) ? current.filter((k) => k !== key) : [...current, key]);
  };
  const toggleModule = (role: RoleItem, keys: string[]) => {
    const current = grantsOf(role);
    const all = keys.every((k) => current.includes(k));
    setGrants(role, all ? current.filter((k) => !keys.includes(k)) : [...current, ...keys]);
  };

  const discard = () => {
    setDraft({});
    setSaveErrors({});
  };

  const save = async () => {
    setSaving(true);
    setSaveErrors({});
    const errors: Record<string, string> = {};
    for (const role of changedRoles) {
      try {
        const res = await apiFetch(`/api/v1/admin/roles/${role.id}`, {
          method: "PUT",
          json: { permissions: grantsOf(role) },
        });
        if (!res.ok) errors[role.id] = ERRORS[res.error ?? ""] ?? "generic";
      } catch {
        errors[role.id] = "network";
      }
    }
    setSaving(false);
    setSaveErrors(errors);
    if (Object.keys(errors).length === 0) {
      setDraft({});
      setNotice(t("saved"));
    } else {
      // Keep the draft only for the roles that failed.
      setDraft((d) => Object.fromEntries(Object.entries(d).filter(([id]) => errors[id])));
    }
    reload();
  };

  if (failed) {
    return (
      <StatePanel tone="error" title={t("loadErrorTitle")} body={t("loadErrorBody")}>
        <button type="button" onClick={reload} className="btn btn-secondary px-5 py-2 text-sm">
          {tCommon("refresh")}
        </button>
      </StatePanel>
    );
  }

  const columnCount = columns.length + 2;

  return (
    <div className="space-y-8">
      {canOverride && (
        <Notice tone="info" title={t("superAdminTitle")}>
          {t("superAdminBody")}
        </Notice>
      )}

      {/* Role cards */}
      <section aria-labelledby="roles-heading" className="space-y-4">
        <Toolbar
          end={
            <button type="button" onClick={() => setCreating(true)} className="btn btn-primary flex items-center gap-2 px-4 py-2 text-sm">
              <IconPlus size={16} />
              {t("newRole")}
            </button>
          }
        >
          <div>
            <h2 id="roles-heading" className="display text-xl font-semibold text-ink">
              {t("rolesHeading")}
            </h2>
            <p className="mt-1 text-sm text-mist">{t("rolesIntro")}</p>
          </div>
        </Toolbar>

        {loading && roles.length === 0 ? (
          <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3" role="status" aria-label={tCommon("loading")}>
            {[0, 1, 2].map((i) => (
              <div key={i} className="card space-y-3 p-5">
                <span className="skeleton block h-5 w-1/2" />
                <span className="skeleton block h-4 w-3/4 opacity-70" />
              </div>
            ))}
          </div>
        ) : (
          <ul className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
            <li className="card flex flex-col p-5">
              <div className="flex items-start justify-between gap-3">
                <p className="font-mono text-sm font-semibold text-ink" dir="ltr">
                  super_admin
                </p>
                <StatusPill tone="brand">{t("protected")}</StatusPill>
              </div>
              <p className="mt-2 flex-1 text-sm text-mist">{t("superAdminRole")}</p>
              <p className="mt-4 text-xs text-mist">{t("allPermissions")}</p>
            </li>
            {columns.map((role) => (
              <li key={role.id} className="card flex flex-col p-5">
                <div className="flex items-start justify-between gap-3">
                  <p className="min-w-0 truncate font-mono text-sm font-semibold text-ink" dir="ltr">
                    {role.name}
                  </p>
                  <StatusPill tone={role.isSystem ? "neutral" : "success"}>
                    {role.isSystem ? t("builtIn") : t("custom")}
                  </StatusPill>
                </div>
                <p className="mt-2 flex-1 text-sm text-mist">
                  {roleDescription(role)}
                </p>
                <div className="mt-4 flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-mist">
                  <span>
                    {t("grantCount", { count: num.format(grantsOf(role).length), total: num.format(permissions.length) })}
                  </span>
                  <span>{t("memberCount", { count: role.members })}</span>
                </div>
                {(editable(role) || !role.isSystem) && (
                  <div className="mt-4 flex flex-wrap gap-2 border-t border-line pt-3">
                    {editable(role) && (
                      <button
                        type="button"
                        onClick={() => setEditing(role)}
                        className="btn btn-secondary min-h-11 px-3 py-1.5 text-xs"
                      >
                        {t("editDetails")}
                      </button>
                    )}
                    {!role.isSystem && (
                      <button
                        type="button"
                        onClick={() => setDeleting(role)}
                        disabled={role.members > 0}
                        title={role.members > 0 ? t("deleteBlocked") : undefined}
                        className="btn btn-secondary min-h-11 px-3 py-1.5 text-xs text-danger-ink disabled:cursor-not-allowed disabled:opacity-50"
                      >
                        {t("delete")}
                      </button>
                    )}
                  </div>
                )}
              </li>
            ))}
          </ul>
        )}
      </section>

      {/* Permission matrix */}
      <section aria-labelledby="matrix-heading" className="space-y-4">
        <Toolbar
          end={
            <label className="relative block w-full sm:w-72">
              <span className="sr-only">{t("search")}</span>
              <input
                type="search"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder={t("searchPlaceholder")}
                className="input h-11"
              />
            </label>
          }
        >
          <div>
            <h2 id="matrix-heading" className="display text-xl font-semibold text-ink">
              {t("matrixHeading")}
            </h2>
            <p className="mt-1 max-w-2xl text-sm text-mist">{t("matrixIntro")}</p>
          </div>
        </Toolbar>

        {notice && (
          <div role="status">
            <Notice tone="success">{notice}</Notice>
          </div>
        )}
        {Object.keys(saveErrors).length > 0 && (
          <Notice tone="danger" role="alert" title={t("saveFailedTitle")}>
            <ul className="list-inside list-disc">
              {Object.entries(saveErrors).map(([id, code]) => (
                <li key={id}>
                  <span className="font-mono" dir="ltr">
                    {roles.find((r) => r.id === id)?.name}
                  </span>
                  {": "}
                  {t(`errors.${code}`)}
                </li>
              ))}
            </ul>
          </Notice>
        )}

        <div className="card overflow-hidden">
          <div className="max-h-[70vh] overflow-auto">
            <table className="admin-table">
              <caption className="sr-only">{t("matrixHeading")}</caption>
              <thead>
                <tr>
                  <th scope="col" className="sticky start-0 z-20 min-w-64 bg-canvas">
                    {t("permissionColumn")}
                  </th>
                  {columns.map((role) => (
                    <th key={role.id} scope="col" className="min-w-28 text-center">
                      <span className="block font-mono text-xs text-ink" dir="ltr">
                        {role.name}
                      </span>
                      <span className="mt-0.5 block text-xs font-normal">
                        {role.isSystem ? (canOverride ? t("builtInEditable") : t("readOnly")) : t("custom")}
                      </span>
                    </th>
                  ))}
                  <th scope="col" className="min-w-28 text-center">
                    <span className="block font-mono text-xs text-ink" dir="ltr">
                      super_admin
                    </span>
                    <span className="mt-0.5 block text-xs font-normal">{t("readOnly")}</span>
                  </th>
                </tr>
              </thead>
              <tbody>
                {loading && permissions.length === 0 ? (
                  <tr>
                    <td colSpan={columnCount}>
                      <span role="status" className="text-sm text-mist">
                        {tCommon("loading")}
                      </span>
                    </td>
                  </tr>
                ) : modules.length === 0 ? (
                  <tr>
                    <td colSpan={columnCount} className="py-12 text-center">
                      <p className="font-semibold text-ink">{query ? t("noMatch") : t("noPermissions")}</p>
                    </td>
                  </tr>
                ) : (
                  modules.map(([mod, perms]) => {
                    const keys = perms.map((p) => p.key);
                    return (
                      <Fragment key={mod}>
                        <tr className="bg-canvas hover:bg-canvas">
                          <th scope="rowgroup" className="sticky start-0 z-10 bg-canvas py-2 text-start">
                            <span className="text-xs font-semibold text-ink">{moduleLabel(mod)}</span>
                          </th>
                          {columns.map((role) => {
                            const granted = keys.filter((k) => grantsOf(role).includes(k)).length;
                            const state = granted === 0 ? "none" : granted === keys.length ? "all" : "some";
                            return (
                              <td key={role.id} className="py-1 text-center">
                                <MatrixBox
                                  state={state}
                                  disabled={!editable(role)}
                                  label={t("toggleModule", { module: moduleLabel(mod), role: role.name })}
                                  onToggle={() => toggleModule(role, keys)}
                                />
                              </td>
                            );
                          })}
                          <td className="py-1 text-center">
                            <MatrixBox state="all" disabled label={t("superAdminHas", { permission: moduleLabel(mod) })} />
                          </td>
                        </tr>
                        {perms.map((p) => (
                          <tr key={p.key}>
                            <th scope="row" className="sticky start-0 z-10 bg-surface text-start font-normal">
                              <span className="block text-sm font-medium text-ink">{label(p)}</span>
                              {help(p) && <span className="mt-0.5 block max-w-sm text-xs text-mist">{help(p)}</span>}
                              <span className="mt-0.5 block font-mono text-xs text-mist" dir="ltr">
                                {p.key}
                              </span>
                            </th>
                            {columns.map((role) => {
                              const on = grantsOf(role).includes(p.key);
                              const was = role.permissions.includes(p.key);
                              return (
                                <td key={role.id} className={`text-center ${on !== was ? "bg-warning-wash" : ""}`}>
                                  <MatrixBox
                                    state={on ? "all" : "none"}
                                    disabled={!editable(role)}
                                    label={t("toggle", { permission: label(p), role: role.name })}
                                    onToggle={() => toggle(role, p.key)}
                                  />
                                </td>
                              );
                            })}
                            <td className="text-center">
                              <MatrixBox state="all" disabled label={t("superAdminHas", { permission: label(p) })} />
                            </td>
                          </tr>
                        ))}
                      </Fragment>
                    );
                  })
                )}
              </tbody>
            </table>
          </div>

          <div
            className={`flex flex-wrap items-center justify-between gap-3 border-t border-line px-4 py-3 sm:px-5 ${
              changeCount > 0 ? "bg-warning-wash" : "bg-canvas"
            }`}
          >
            <p className="text-sm text-ink" aria-live="polite">
              {changeCount > 0
                ? t("pending", { changes: changeCount, roles: changedRoles.length })
                : t("noPending")}
            </p>
            <div className="flex gap-2">
              <button
                type="button"
                onClick={discard}
                disabled={changeCount === 0 || saving}
                className="btn btn-secondary px-4 py-2 text-sm disabled:opacity-50"
              >
                {t("discard")}
              </button>
              <button
                type="button"
                onClick={save}
                disabled={changeCount === 0 || saving}
                className="btn btn-primary px-4 py-2 text-sm disabled:opacity-50"
              >
                {saving ? tCommon("saving") : t("saveChanges")}
              </button>
            </div>
          </div>
        </div>
      </section>

      {creating && (
        <CreateRoleDialog
          roles={roles}
          onClose={() => setCreating(false)}
          onCreated={() => {
            setCreating(false);
            setNotice(t("created"));
            reload();
          }}
        />
      )}
      {editing && (
        <EditRoleDialog
          role={editing}
          onClose={() => setEditing(null)}
          onSaved={() => {
            setEditing(null);
            setNotice(t("saved"));
            reload();
          }}
        />
      )}
      {deleting && (
        <DeleteRoleDialog
          role={deleting}
          onClose={() => setDeleting(null)}
          onDeleted={() => {
            setDeleting(null);
            setDraft((d) => Object.fromEntries(Object.entries(d).filter(([id]) => id !== deleting.id)));
            setNotice(t("deleted"));
            reload();
          }}
        />
      )}
    </div>
  );
}

/** One matrix cell: a checkbox button with a 44px target. */
function MatrixBox({
  state,
  disabled = false,
  label,
  onToggle,
}: {
  state: "none" | "some" | "all";
  disabled?: boolean;
  label: string;
  onToggle?: () => void;
}) {
  const checked = state === "all" ? true : state === "some" ? "mixed" : false;
  return (
    <button
      type="button"
      role="checkbox"
      aria-checked={checked}
      aria-label={label}
      disabled={disabled}
      onClick={onToggle}
      className="group inline-flex size-11 items-center justify-center rounded-btn disabled:cursor-not-allowed"
    >
      <span
        aria-hidden
        className={`flex size-5 items-center justify-center rounded border transition-colors ${
          state === "none"
            ? "border-line-strong bg-surface group-hover:border-brand"
            : disabled
              ? "border-brand-tint-deep bg-brand-tint-deep text-ink"
              : "border-brand bg-brand text-on-brand"
        }`}
      >
        {state === "all" && <IconCheck size={12} />}
        {state === "some" && <IconMinus size={12} />}
      </span>
    </button>
  );
}

function errorText(t: ReturnType<typeof useTranslations>, code: string | undefined) {
  return t(`errors.${ERRORS[code ?? ""] ?? "generic"}`);
}

function CreateRoleDialog({
  roles,
  onClose,
  onCreated,
}: {
  roles: RoleItem[];
  onClose: () => void;
  onCreated: () => void;
}) {
  const t = useTranslations("Admin.acl");
  const tCommon = useTranslations("Common");
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [from, setFrom] = useState("");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const nameError = name && !ROLE_KEY.test(name) ? t("nameRule") : null;

  const submit = async (event: React.FormEvent) => {
    event.preventDefault();
    if (!ROLE_KEY.test(name)) {
      setError(t("nameRule"));
      return;
    }
    setSaving(true);
    setError(null);
    try {
      const res = await apiFetch("/api/v1/admin/roles", {
        method: "POST",
        json: {
          name,
          description: description.trim() || undefined,
          permissions: roles.find((r) => r.id === from)?.permissions ?? [],
        },
      });
      if (res.ok) onCreated();
      else setError(errorText(t, res.error));
    } catch {
      setError(t("errors.network"));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Dialog
      title={t("newRole")}
      description={t("newRoleIntro")}
      onClose={onClose}
      footer={
        <>
          <button type="button" onClick={onClose} className="btn btn-secondary px-4 py-2 text-sm">
            {tCommon("cancel")}
          </button>
          <button type="submit" form="create-role" disabled={saving || !name} className="btn btn-primary px-4 py-2 text-sm disabled:opacity-50">
            {saving ? tCommon("saving") : t("create")}
          </button>
        </>
      }
    >
      <form id="create-role" onSubmit={submit} className="space-y-4">
        {error && (
          <Notice tone="danger" role="alert">
            {error}
          </Notice>
        )}
        <Field id="role-name" label={t("name")} help={t("nameHelp")} error={nameError}>
          <input
            id="role-name"
            required
            dir="ltr"
            value={name}
            onChange={(e) => setName(e.target.value.toLowerCase())}
            placeholder={t("namePlaceholder")}
            aria-invalid={nameError ? true : undefined}
            aria-describedby={nameError ? "role-name-error" : "role-name-help"}
            className="input font-mono"
          />
        </Field>
        <Field id="role-description" label={t("description")} help={t("descriptionHelp")}>
          <input
            id="role-description"
            value={description}
            maxLength={200}
            onChange={(e) => setDescription(e.target.value)}
            aria-describedby="role-description-help"
            className="input"
          />
        </Field>
        <Field id="role-from" label={t("startFrom")} help={t("startFromHelp")}>
          <select id="role-from" value={from} onChange={(e) => setFrom(e.target.value)} aria-describedby="role-from-help" className="input">
            <option value="">{t("startEmpty")}</option>
            {roles.map((r) => (
              <option key={r.id} value={r.id}>
                {r.name}
              </option>
            ))}
          </select>
        </Field>
      </form>
    </Dialog>
  );
}

function EditRoleDialog({ role, onClose, onSaved }: { role: RoleItem; onClose: () => void; onSaved: () => void }) {
  const t = useTranslations("Admin.acl");
  const tCommon = useTranslations("Common");
  const [description, setDescription] = useState(role.description ?? "");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async (event: React.FormEvent) => {
    event.preventDefault();
    setSaving(true);
    setError(null);
    try {
      const res = await apiFetch(`/api/v1/admin/roles/${role.id}`, {
        method: "PUT",
        json: { description: description.trim() },
      });
      if (res.ok) onSaved();
      else setError(errorText(t, res.error));
    } catch {
      setError(t("errors.network"));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Dialog
      title={t("editTitle", { role: role.name })}
      description={role.isSystem ? t("editSystemNote") : undefined}
      onClose={onClose}
      footer={
        <>
          <button type="button" onClick={onClose} className="btn btn-secondary px-4 py-2 text-sm">
            {tCommon("cancel")}
          </button>
          <button type="submit" form="edit-role" disabled={saving} className="btn btn-primary px-4 py-2 text-sm disabled:opacity-50">
            {saving ? tCommon("saving") : tCommon("save")}
          </button>
        </>
      }
    >
      <form id="edit-role" onSubmit={submit} className="space-y-4">
        {error && (
          <Notice tone="danger" role="alert">
            {error}
          </Notice>
        )}
        <Field id="edit-role-description" label={t("description")} help={t("descriptionHelp")}>
          <input
            id="edit-role-description"
            value={description}
            maxLength={200}
            onChange={(e) => setDescription(e.target.value)}
            aria-describedby="edit-role-description-help"
            className="input"
          />
        </Field>
      </form>
    </Dialog>
  );
}

function DeleteRoleDialog({ role, onClose, onDeleted }: { role: RoleItem; onClose: () => void; onDeleted: () => void }) {
  const t = useTranslations("Admin.acl");
  const tCommon = useTranslations("Common");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const confirm = async () => {
    setBusy(true);
    setError(null);
    try {
      const res = await apiFetch(`/api/v1/admin/roles/${role.id}`, { method: "DELETE" });
      if (res.ok) onDeleted();
      else setError(errorText(t, res.error));
    } catch {
      setError(t("errors.network"));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog
      title={t("deleteTitle", { role: role.name })}
      description={t("deleteBody")}
      tone="danger"
      size="sm"
      onClose={onClose}
      footer={
        <>
          <button type="button" onClick={onClose} className="btn btn-secondary px-4 py-2 text-sm">
            {tCommon("cancel")}
          </button>
          <button type="button" onClick={confirm} disabled={busy} className="btn btn-danger px-4 py-2 text-sm disabled:opacity-50">
            {busy ? tCommon("saving") : t("deleteConfirm")}
          </button>
        </>
      }
    >
      {error ? (
        <Notice tone="danger" role="alert">
          {error}
        </Notice>
      ) : (
        <p className="flex items-start gap-2 text-sm text-mist">
          <IconKey size={16} className="mt-0.5 shrink-0" />
          {t("deleteNote")}
        </p>
      )}
    </Dialog>
  );
}
