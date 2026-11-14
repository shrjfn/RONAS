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
          <div className="card w-full max-w-2xl p-6 bg-white relative max-h-[90vh] overflow-y-auto">
            <button
              onClick={() => setShowCreateModal(false)}
              className="absolute top-4 end-4 text-mist hover:text-ink"
            >
              <IconClose size={20} />
            </button>
            <h2 className="display text-xl font-bold mb-4">{t("createRole")}</h2>
            {errorMsg && (
              <div className="p-3 mb-4 rounded bg-rose-50 text-rose-700 text-xs">
                {errorMsg}
              </div>
            )}
            <form onSubmit={handleCreate} className="space-y-4">
              <div>
                <label className="block text-xs font-semibold mb-1">{t("roleName")}</label>
                <input
                  required
                  type="text"
                  placeholder="e.g. support_agent"
                  value={formName}
                  onChange={(e) => setFormName(e.target.value)}
                  className="input w-full text-sm font-mono"
                />
              </div>
              <div>
                <label className="block text-xs font-semibold mb-1">{t("roleDescription")}</label>
                <input
                  type="text"
                  value={formDesc}
                  onChange={(e) => setFormDesc(e.target.value)}
                  className="input w-full text-sm"
                />
              </div>

              {/* Permission Matrix */}
              <div>
                <h3 className="text-xs font-semibold text-mist uppercase tracking-wider mb-2">
                  {t("permissionMatrix")}
                </h3>
                <div className="space-y-4 border border-line p-4 rounded-xl bg-canvas max-h-72 overflow-y-auto">
                  {modules.map((mod) => (
                    <div key={mod} className="space-y-2">
                      <h4 className="text-xs font-bold text-ink uppercase">{mod}</h4>
                      <div className="grid grid-cols-2 gap-2">
                        {permissions
                          .filter((p) => p.module === mod)
                          .map((p) => {
                            const checked = selectedPerms.includes(p.key);
                            return (
                              <label
                                key={p.key}
                                onClick={() => togglePermission(p.key)}
                                className={`flex items-center gap-2 p-2 rounded-lg border text-xs cursor-pointer transition-all ${
                                  checked
                                    ? "border-brand-deep bg-brand-deep/5 text-ink font-semibold"
                                    : "border-line bg-white text-mist"
                                }`}
                              >
                                <input
                                  type="checkbox"
                                  checked={checked}
                                  onChange={() => {}}
                                  className="sr-only"
                                />
                                <div
                                  className={`w-4 h-4 rounded border flex items-center justify-center ${
                                    checked ? "bg-brand-deep text-white border-brand-deep" : "border-line"
                                  }`}
                                >
                                  {checked && <IconCheck size={10} />}
                                </div>
                                <span>{p.name}</span>
                              </label>
                            );
                          })}
                      </div>
                    </div>
                  ))}
                </div>
              </div>

              <div className="flex justify-end gap-2 pt-2">
                <button
                  type="button"
                  onClick={() => setShowCreateModal(false)}
                  className="btn btn-secondary text-sm"
                >
                  {tCommon("cancel")}
                </button>
                <button
                  type="submit"
                  disabled={saving}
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
          <div className="card w-full max-w-2xl p-6 bg-white relative max-h-[90vh] overflow-y-auto">
            <button
              onClick={() => setEditRole(null)}
              className="absolute top-4 end-4 text-mist hover:text-ink"
            >
              <IconClose size={20} />
            </button>
            <h2 className="display text-xl font-bold mb-4">{t("configurePermissions")}: {editRole.name}</h2>
            {errorMsg && (
              <div className="p-3 mb-4 rounded bg-rose-50 text-rose-700 text-xs">
                {errorMsg}
              </div>
            )}
            <form onSubmit={handleUpdate} className="space-y-4">
              <div>
                <label className="block text-xs font-semibold mb-1">{t("roleDescription")}</label>
                <input
                  type="text"
                  value={formDesc}
                  onChange={(e) => setFormDesc(e.target.value)}
                  className="input w-full text-sm"
                />
              </div>

              {/* Permission Matrix */}
              <div>
                <h3 className="text-xs font-semibold text-mist uppercase tracking-wider mb-2">
                  {t("permissionMatrix")}
                </h3>
                <div className="space-y-4 border border-line p-4 rounded-xl bg-canvas max-h-72 overflow-y-auto">
                  {modules.map((mod) => (
                    <div key={mod} className="space-y-2">
                      <h4 className="text-xs font-bold text-ink uppercase">{mod}</h4>
                      <div className="grid grid-cols-2 gap-2">
                        {permissions
                          .filter((p) => p.module === mod)
                          .map((p) => {
                            const checked = selectedPerms.includes(p.key);
                            return (
                              <label
                                key={p.key}
                                onClick={() => togglePermission(p.key)}
                                className={`flex items-center gap-2 p-2 rounded-lg border text-xs cursor-pointer transition-all ${
                                  checked
                                    ? "border-brand-deep bg-brand-deep/5 text-ink font-semibold"
                                    : "border-line bg-white text-mist"
                                }`}
                              >
                                <input
                                  type="checkbox"
                                  checked={checked}
                                  onChange={() => {}}
                                  className="sr-only"
                                />
                                <div
                                  className={`w-4 h-4 rounded border flex items-center justify-center ${
                                    checked ? "bg-brand-deep text-white border-brand-deep" : "border-line"
                                  }`}
                                >
                                  {checked && <IconCheck size={10} />}
                                </div>
                                <span>{p.name}</span>
                              </label>
                            );
                          })}
                      </div>
                    </div>
                  ))}
                </div>
              </div>

              <div className="flex justify-end gap-2 pt-2">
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
