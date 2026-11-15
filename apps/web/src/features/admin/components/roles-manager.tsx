"use client";

import { useState, useEffect, useCallback } from "react";
import { useTranslations } from "next-intl";
import { apiFetch } from "@/lib/api";
import { IconKey, IconClose, IconCheck } from "@/components/icons";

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
};

export function RolesManager() {
  const t = useTranslations("Admin.roles");
  const tCommon = useTranslations("Common");

  const [roles, setRoles] = useState<RoleItem[]>([]);
  const [permissions, setPermissions] = useState<PermissionItem[]>([]);
  const [loading, setLoading] = useState(true);

  // Modals
  const [showCreateModal, setShowCreateModal] = useState(false);
  const [editRole, setEditRole] = useState<RoleItem | null>(null);

  // Form states
  const [formName, setFormName] = useState("");
  const [formDesc, setFormDesc] = useState("");
  const [selectedPerms, setSelectedPerms] = useState<string[]>([]);
  const [saving, setSaving] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const fetchData = useCallback(async () => {
    setLoading(true);
    try {
      const [rRes, pRes] = await Promise.all([
        apiFetch<{ ok: boolean; roles: RoleItem[] }>("/api/v1/admin/roles"),
        apiFetch<{ ok: boolean; permissions: PermissionItem[] }>("/api/v1/admin/permissions"),
      ]);
      if (rRes.ok && Array.isArray(rRes.roles)) setRoles(rRes.roles);
      else setRoles([]);
      if (pRes.ok && Array.isArray(pRes.permissions)) setPermissions(pRes.permissions);
      else setPermissions([]);
    } catch (err) {
      console.error("fetch roles error:", err);
      setRoles([]);
      setPermissions([]);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    fetchData();
  }, [fetchData]);

  // Group permissions by module
  const modules = Array.from(new Set((permissions || []).map((p) => p.module)));

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setErrorMsg(null);
    try {
      const res = await apiFetch<{ ok: boolean; error?: string }>("/api/v1/admin/roles", {
        method: "POST",
        json: {
          name: formName,
          description: formDesc || undefined,
          permissions: selectedPerms,
        },
      });
      if (res.ok) {
        setShowCreateModal(false);
        resetForm();
        fetchData();
      } else {
        setErrorMsg(res.error || "Failed to create role");
      }
    } catch {
      setErrorMsg("Network error");
    } finally {
      setSaving(false);
    }
  };

  const handleUpdate = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!editRole) return;
    setSaving(true);
    setErrorMsg(null);
    try {
      const res = await apiFetch<{ ok: boolean; error?: string }>(`/api/v1/admin/roles/${editRole.id}`, {
        method: "PUT",
        json: {
          description: formDesc || undefined,
          permissions: selectedPerms,
        },
      });
      if (res.ok) {
        setEditRole(null);
        resetForm();
        fetchData();
      } else {
        setErrorMsg(res.error || "Failed to update role");
      }
    } catch {
      setErrorMsg("Network error");
    } finally {
      setSaving(false);
    }
  };

  const togglePermission = (key: string) => {
    if (selectedPerms.includes(key)) {
      setSelectedPerms(selectedPerms.filter((p) => p !== key));
    } else {
      setSelectedPerms([...selectedPerms, key]);
    }
  };

  const openEdit = (r: RoleItem) => {
    setEditRole(r);
    setFormName(r.name);
    setFormDesc(r.description || "");
    setSelectedPerms(r.permissions);
    setErrorMsg(null);
  };

  const selectAll = () => {
    setSelectedPerms(permissions.map((p) => p.key));
  };

  const deselectAll = () => {
    setSelectedPerms([]);
  };

  const resetForm = () => {
    setFormName("");
    setFormDesc("");
    setSelectedPerms([]);
    setErrorMsg(null);
  };

  return (
    <div className="space-y-6">
      {/* Top Bar */}
      <div className="flex flex-wrap items-center justify-between gap-4">
        <p className="text-xs text-mist max-w-xl leading-relaxed">
          {t("aclIntro")}
        </p>
        <button
          onClick={() => {
            resetForm();
            setShowCreateModal(true);
          }}
          className="btn btn-primary text-sm flex items-center gap-2"
        >
          <IconKey size={16} />
          {t("createRole")}
        </button>
      </div>

      {/* Roles Table */}
      <div className="card overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-start text-sm">
            <thead className="bg-canvas border-b border-line text-mist font-medium text-xs">
              <tr>
                <th className="p-3 text-start">{t("roleNameColumn")}</th>
                <th className="p-3 text-start">{t("descriptionColumn")}</th>
                <th className="p-3 text-start">{t("systemColumn")}</th>
                <th className="p-3 text-start">{t("permissionsCountColumn")}</th>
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
              ) : !roles || roles.length === 0 ? (
                <tr>
                  <td colSpan={5} className="p-8 text-center text-mist">
                    {t("noRolesFound")}
                  </td>
                </tr>
              ) : (
                (roles || []).map((r) => (
                  <tr key={r.id} className="hover:bg-brand-wash/50 transition-colors">
                    <td className="p-3 font-semibold text-ink">
                      {r.name}
                    </td>
                    <td className="p-3 text-xs text-mist">{r.description || "—"}</td>
                    <td className="p-3">
                      {r.isSystem ? (
                        <span className="text-xs font-semibold px-2 py-0.5 rounded bg-canvas border border-line text-ink">
                          {t("systemRole")}
                        </span>
                      ) : (
                        <span className="text-xs text-mist">{t("customRole")}</span>
                      )}
                    </td>
                    <td className="p-3 font-medium text-ink">
                      {r.permissions.length} / {permissions.length}
                    </td>
                    <td className="p-3 text-end">
                      <button
                        onClick={() => openEdit(r)}
                        className="text-xs font-semibold text-brand-deep hover:underline"
                      >
                        {t("configurePermissions")}
                      </button>
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </div>

      {/* Create Role Modal */}
      {showCreateModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4">
          <div className="card w-full max-w-2xl p-6 bg-surface border border-line relative max-h-[90vh] overflow-y-auto">
            <button
              onClick={() => setShowCreateModal(false)}
              className="absolute top-4 end-4 text-mist hover:text-ink"
            >
              <IconClose size={20} />
            </button>
            <h2 className="display text-xl font-bold">{t("createRole")}</h2>
            <p className="text-xs text-mist mt-1 mb-4">{t("createRoleIntro")}</p>
            {errorMsg && (
              <div className="p-3 mb-4 rounded border border-danger bg-danger-wash text-danger-ink text-xs">
                {errorMsg}
              </div>
            )}
            <form onSubmit={handleCreate} className="space-y-5">
              <div>
                <label className="block text-xs font-semibold mb-1">{t("roleName")}</label>
                <input
                  required
                  type="text"
                  placeholder={t("roleKeyPlaceholder")}
                  value={formName}
                  onChange={(e) => setFormName(e.target.value)}
                  className="input w-full text-sm font-mono"
                />
                <p className="mt-1 text-[11px] text-mist">{t("roleKeyHelp")}</p>
              </div>
              <div>
                <label className="block text-xs font-semibold mb-1">{t("roleDescription")}</label>
                <input
                  type="text"
                  placeholder={t("roleDescriptionPlaceholder")}
                  value={formDesc}
                  onChange={(e) => setFormDesc(e.target.value)}
                  className="input w-full text-sm"
                />
                <p className="mt-1 text-[11px] text-mist">{t("roleDescriptionHelp")}</p>
              </div>

              {/* Permission Matrix */}
              <div className="space-y-2">
                <div className="flex items-center justify-between">
                  <div>
                    <h3 className="text-xs font-bold uppercase tracking-wider text-ink">
                      {t("permissionMatrix")}
                    </h3>
                    <p className="text-[11px] text-mist mt-0.5">{t("permissionMatrixHelp")}</p>
                  </div>
                  <div className="flex items-center gap-2">
                    <span className="text-xs font-semibold text-brand-deep">
                      {t("permissionsCount", { count: selectedPerms.length })}
                    </span>
                    <button
                      type="button"
                      onClick={selectAll}
                      className="text-xs font-medium text-brand hover:underline"
                    >
                      {t("selectAll")}
                    </button>
                    <span className="text-mist text-xs">·</span>
                    <button
                      type="button"
                      onClick={deselectAll}
                      className="text-xs font-medium text-mist hover:text-ink hover:underline"
                    >
                      {t("deselectAll")}
                    </button>
                  </div>
                </div>

                <div className="space-y-4 border border-line p-4 rounded-card bg-canvas max-h-72 overflow-y-auto">
                  {modules.length === 0 ? (
                    <p className="text-xs text-mist text-center py-4">{t("noPermissionsAvailable")}</p>
                  ) : (
                    modules.map((mod) => (
                      <div key={mod} className="space-y-2">
                        <div className="flex items-center justify-between border-b border-line pb-1">
                          <h4 className="text-xs font-bold text-ink uppercase tracking-wider">{mod}</h4>
                          <span className="text-[10px] text-mist font-mono">
                            {permissions.filter((p) => p.module === mod && selectedPerms.includes(p.key)).length} / {permissions.filter((p) => p.module === mod).length}
                          </span>
                        </div>
                        <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
                          {permissions
                            .filter((p) => p.module === mod)
                            .map((p) => {
                              const checked = selectedPerms.includes(p.key);
                              return (
                                <label
                                  key={p.key}
                                  onClick={() => togglePermission(p.key)}
                                  className={`flex items-center gap-2.5 p-2 rounded-card border text-xs cursor-pointer transition-all ${
                                    checked
                                      ? "border-brand bg-brand-wash text-ink font-semibold"
                                      : "border-line bg-surface text-mist hover:text-ink"
                                  }`}
                                >
                                  <input
                                    type="checkbox"
                                    checked={checked}
                                    onChange={() => {}}
                                    className="sr-only"
                                  />
                                  <div
                                    className={`size-4 rounded border flex items-center justify-center shrink-0 ${
                                      checked ? "bg-brand text-on-brand border-brand" : "border-line bg-canvas"
                                    }`}
                                  >
                                    {checked && <IconCheck size={10} />}
                                  </div>
                                  <div className="min-w-0">
                                    <span className="block truncate">{p.name}</span>
                                    <span className="block text-[10px] text-mist font-mono truncate">{p.key}</span>
                                  </div>
                                </label>
                              );
                            })}
                        </div>
                      </div>
                    ))
                  )}
                </div>
              </div>

              <div className="flex justify-end gap-2 pt-2 border-t border-line">
                <button
                  type="button"
                  onClick={() => setShowCreateModal(false)}
                  className="btn btn-secondary text-sm"
                >
                  {tCommon("cancel")}
                </button>
                <button
                  type="submit"
                  disabled={saving || !formName.trim()}
                  className="btn btn-primary text-sm"
                >
                  {saving ? tCommon("saving") : t("createRole")}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* Edit Role Modal */}
      {editRole && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4">
          <div className="card w-full max-w-2xl p-6 bg-surface border border-line relative max-h-[90vh] overflow-y-auto">
            <button
              onClick={() => setEditRole(null)}
              className="absolute top-4 end-4 text-mist hover:text-ink"
            >
              <IconClose size={20} />
            </button>
            <h2 className="display text-xl font-bold">{t("configurePermissions")}: {editRole.name}</h2>
            <p className="text-xs text-mist mt-1 mb-4">{t("permissionMatrixHelp")}</p>
            {errorMsg && (
              <div className="p-3 mb-4 rounded border border-danger bg-danger-wash text-danger-ink text-xs">
                {errorMsg}
              </div>
            )}
            <form onSubmit={handleUpdate} className="space-y-5">
              <div>
                <label className="block text-xs font-semibold mb-1">{t("roleDescription")}</label>
                <input
                  type="text"
                  placeholder={t("roleDescriptionPlaceholder")}
                  value={formDesc}
                  onChange={(e) => setFormDesc(e.target.value)}
                  className="input w-full text-sm"
                />
                <p className="mt-1 text-[11px] text-mist">{t("roleDescriptionHelp")}</p>
              </div>

              {/* Permission Matrix */}
              <div className="space-y-2">
                <div className="flex items-center justify-between">
                  <h3 className="text-xs font-bold uppercase tracking-wider text-ink">
                    {t("permissionMatrix")}
                  </h3>
                  <div className="flex items-center gap-2">
                    <span className="text-xs font-semibold text-brand-deep">
                      {t("permissionsCount", { count: selectedPerms.length })}
                    </span>
                    <button
                      type="button"
                      onClick={selectAll}
                      className="text-xs font-medium text-brand hover:underline"
                    >
                      {t("selectAll")}
                    </button>
                    <span className="text-mist text-xs">·</span>
                    <button
                      type="button"
                      onClick={deselectAll}
                      className="text-xs font-medium text-mist hover:text-ink hover:underline"
                    >
                      {t("deselectAll")}
                    </button>
                  </div>
                </div>

                <div className="space-y-4 border border-line p-4 rounded-card bg-canvas max-h-72 overflow-y-auto">
                  {modules.length === 0 ? (
                    <p className="text-xs text-mist text-center py-4">{t("noPermissionsAvailable")}</p>
                  ) : (
                    modules.map((mod) => (
                      <div key={mod} className="space-y-2">
                        <div className="flex items-center justify-between border-b border-line pb-1">
                          <h4 className="text-xs font-bold text-ink uppercase tracking-wider">{mod}</h4>
                          <span className="text-[10px] text-mist font-mono">
                            {permissions.filter((p) => p.module === mod && selectedPerms.includes(p.key)).length} / {permissions.filter((p) => p.module === mod).length}
                          </span>
                        </div>
                        <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
                          {permissions
                            .filter((p) => p.module === mod)
                            .map((p) => {
                              const checked = selectedPerms.includes(p.key);
                              return (
                                <label
                                  key={p.key}
                                  onClick={() => togglePermission(p.key)}
                                  className={`flex items-center gap-2.5 p-2 rounded-card border text-xs cursor-pointer transition-all ${
                                    checked
                                      ? "border-brand bg-brand-wash text-ink font-semibold"
                                      : "border-line bg-surface text-mist hover:text-ink"
                                  }`}
                                >
                                  <input
                                    type="checkbox"
                                    checked={checked}
                                    onChange={() => {}}
                                    className="sr-only"
                                  />
                                  <div
                                    className={`size-4 rounded border flex items-center justify-center shrink-0 ${
                                      checked ? "bg-brand text-on-brand border-brand" : "border-line bg-canvas"
                                    }`}
                                  >
                                    {checked && <IconCheck size={10} />}
                                  </div>
                                  <div className="min-w-0">
                                    <span className="block truncate">{p.name}</span>
                                    <span className="block text-[10px] text-mist font-mono truncate">{p.key}</span>
                                  </div>
                                </label>
                              );
                            })}
                        </div>
                      </div>
                    ))
                  )}
                </div>
              </div>

              <div className="flex justify-end gap-2 pt-2 border-t border-line">
                <button
                  type="button"
                  onClick={() => setEditRole(null)}
                  className="btn btn-secondary text-sm"
                >
                  {tCommon("cancel")}
                </button>
                <button
                  type="submit"
                  disabled={saving}
                  className="btn btn-primary text-sm"
                >
                  {saving ? tCommon("saving") : t("save")}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}
    </div>
  );
}
