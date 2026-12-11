"use client";

import { dateFormatter } from "@/lib/dates";
import { useState, useEffect, useCallback } from "react";
import { useTranslations, useLocale } from "next-intl";
import { enumLabel } from "@/features/admin/enum-labels";
import { apiFetch } from "@/lib/api";
import { IconUser, IconCheck, IconClose } from "@/components/icons";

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

export function UsersManager() {
  const t = useTranslations("Admin.users");
  const tAdmin = useTranslations("Admin");
  const tCommon = useTranslations("Common");
  const locale = useLocale();

  const [users, setUsers] = useState<UserItem[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [query, setQuery] = useState("");
  const [roleFilter, setRoleFilter] = useState("");
  const [page, setPage] = useState(1);

  // Modal states
  const [showCreateModal, setShowCreateModal] = useState(false);
  const [editUser, setEditUser] = useState<UserItem | null>(null);
  const [viewUser, setViewUser] = useState<UserItem | null>(null);
  const [deleteConfirmId, setDeleteConfirmId] = useState<string | null>(null);

  // Form states
  const [formName, setFormName] = useState("");
  const [formEmail, setFormEmail] = useState("");
  const [formPassword, setFormPassword] = useState("");
  const [formRole, setFormRole] = useState("client");
  const [formPhone, setFormPhone] = useState("");
  const [formVerified, setFormVerified] = useState(false);
  const [saving, setSaving] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const fetchUsers = useCallback(async () => {
    setLoading(true);
    try {
      const q = new URLSearchParams();
      q.set("page", page.toString());
      q.set("limit", "20");
      if (query) q.set("query", query);
      if (roleFilter) q.set("role", roleFilter);

      const res = await apiFetch<{ ok: boolean; users: UserItem[]; total: number }>(`/api/v1/admin/users?${q.toString()}`);
      if (res.ok && Array.isArray(res.users)) {
        setUsers(res.users);
        setTotal(res.total ?? 0);
      } else {
        setUsers([]);
        setTotal(0);
      }
    } catch (err) {
      console.error("fetch users error:", err);
      setUsers([]);
      setTotal(0);
    } finally {
      setLoading(false);
    }
  }, [page, query, roleFilter]);

  useEffect(() => {
    fetchUsers();
  }, [fetchUsers]);

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setErrorMsg(null);
    try {
      const res = await apiFetch<{ ok: boolean; error?: string }>("/api/v1/admin/users", {
        method: "POST",
        json: {
          name: formName,
          email: formEmail,
          password: formPassword,
          role: formRole,
          phone: formPhone || undefined,
          emailVerified: formVerified,
        },
      });
      if (res.ok) {
        setShowCreateModal(false);
        resetForm();
        fetchUsers();
      } else {
        setErrorMsg(res.error || "Failed to create user");
      }
    } catch {
      setErrorMsg("Network error");
    } finally {
      setSaving(false);
    }
  };

  const handleUpdate = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!editUser) return;
    setSaving(true);
    setErrorMsg(null);
    try {
      const res = await apiFetch<{ ok: boolean; error?: string }>(`/api/v1/admin/users/${editUser.id}`, {
        method: "PATCH",
        json: {
          name: formName,
          email: formEmail,
          phone: formPhone || null,
          role: formRole,
          emailVerified: formVerified,
        },
      });
      if (res.ok) {
        setEditUser(null);
        resetForm();
        fetchUsers();
      } else {
        setErrorMsg(res.error || "Failed to update user");
      }
    } catch {
      setErrorMsg("Network error");
    } finally {
      setSaving(false);
    }
  };

  const handleDelete = async (id: string) => {
    setSaving(true);
    try {
      const res = await apiFetch<{ ok: boolean; error?: string }>(`/api/v1/admin/users/${id}`, {
        method: "DELETE",
      });
      if (res.ok) {
        setDeleteConfirmId(null);
        fetchUsers();
      } else {
        alert(res.error || "Cannot delete user");
      }
    } catch {
      alert("Failed to delete user");
    } finally {
      setSaving(false);
    }
  };

  const openEdit = (u: UserItem) => {
    setEditUser(u);
    setFormName(u.name);
    setFormEmail(u.email);
    setFormRole(u.role);
    setFormPhone(u.phone || "");
    setFormVerified(u.emailVerified);
    setErrorMsg(null);
  };

  const resetForm = () => {
    setFormName("");
    setFormEmail("");
    setFormPassword("");
    setFormRole("client");
    setFormPhone("");
    setFormVerified(false);
    setErrorMsg(null);
  };

  const formatDate = (iso: string) => {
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
          <select
            value={roleFilter}
            onChange={(e) => setRoleFilter(e.target.value)}
            className="input w-36 text-sm"
          >
            <option value="">{t("allRoles")}</option>
            <option value="client">{t("roleClient")}</option>
            <option value="admin">{t("roleAdmin")}</option>
            <option value="super_admin">{t("roleSuperAdmin")}</option>
          </select>
          <button
            onClick={() => fetchUsers()}
            className="btn btn-secondary text-sm"
          >
            {tCommon("refresh")}
          </button>
        </div>

        <button
          onClick={() => {
            resetForm();
            setShowCreateModal(true);
          }}
          className="btn btn-primary text-sm flex items-center gap-2"
        >
          <IconUser size={16} />
          {t("createUser")}
        </button>
      </div>

      {/* Users Table */}
      <div className="card overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-start text-sm">
            <thead className="bg-canvas border-b border-line text-mist font-medium text-xs">
              <tr>
                <th className="p-3 text-start">{t("userColumn")}</th>
                <th className="p-3 text-start">{t("roleColumn")}</th>
                <th className="p-3 text-start">{t("verifiedColumn")}</th>
                <th className="p-3 text-start">{t("bookingsColumn")}</th>
                <th className="p-3 text-start">{t("intakeColumn")}</th>
                <th className="p-3 text-start">{t("joinedColumn")}</th>
                <th className="p-3 text-end">{t("actionsColumn")}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line">
              {loading ? (
                <tr>
                  <td colSpan={7} className="p-8 text-center text-mist">
                    {tCommon("loading")}
                  </td>
                </tr>
              ) : !users || users.length === 0 ? (
                <tr>
                  <td colSpan={7} className="p-8 text-center text-mist">
                    {t("noUsersFound")}
                  </td>
                </tr>
              ) : (
                (users || []).map((u) => (
                  <tr key={u.id} className="hover:bg-brand-wash/50 transition-colors">
                    <td className="p-3">
                      <div className="font-medium text-ink">{u.name}</div>
                      <div className="text-xs text-mist">{u.email}</div>
                      {u.phone && <div className="text-xs text-mist">{u.phone}</div>}
                    </td>
                    <td className="p-3">
                      <span
                        className={`inline-block px-2 py-0.5 rounded text-xs font-medium border ${
                          u.role === "super_admin"
                            ? "bg-brand-tint-deep text-ink border-line"
                            : u.role === "admin"
                            ? "bg-canvas text-warning-ink border-line"
                            : "bg-brand-wash text-success-ink border-line"
                        }`}
                      >
                        {enumLabel(tAdmin, "role", u.role)}
                      </span>
                    </td>
                    <td className="p-3">
                      {u.emailVerified ? (
                        <span className="inline-flex items-center gap-1 text-xs text-success-ink font-medium">
                          <IconCheck size={14} /> {t("verified")}
                        </span>
                      ) : (
                        <span className="text-xs text-mist">{t("unverified")}</span>
                      )}
                    </td>
                    <td className="p-3 font-medium text-ink">
                      {u.bookingsCount}
                    </td>
                    <td className="p-3">
                      {u.hasIntake ? (
                        <span className="text-xs font-medium text-brand-deep">
                          {t("intakeCompleted")}
                        </span>
                      ) : (
                        <span className="text-xs text-mist">{t("noIntake")}</span>
                      )}
                    </td>
                    <td className="p-3 text-xs text-mist">
                      {formatDate(u.createdAt)}
                    </td>
                    <td className="p-3 text-end">
                      <div className="inline-flex items-center gap-2">
                        <button
                          onClick={() => setViewUser(u)}
                          className="text-xs font-semibold text-brand-deep hover:underline"
                        >
                          {t("view")}
                        </button>
                        {u.role !== "super_admin" && (
                          <>
                            <button
                              onClick={() => openEdit(u)}
                              className="text-xs font-semibold text-ink hover:underline"
                            >
                              {t("edit")}
                            </button>
                            <button
                              onClick={() => setDeleteConfirmId(u.id)}
                              className="text-xs font-semibold text-danger-ink hover:underline"
                            >
                              {t("delete")}
                            </button>
                          </>
                        )}
                      </div>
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
              disabled={users.length < 20}
              onClick={() => setPage((p) => p + 1)}
              className="btn btn-secondary text-xs px-2.5 py-1"
            >
              {t("nextPage")}
            </button>
          </div>
        </div>
      </div>

      {/* Create Modal */}
      {showCreateModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4">
          <div className="card w-full max-w-md p-6 bg-white relative">
            <button
              onClick={() => setShowCreateModal(false)}
              className="absolute top-4 end-4 text-mist hover:text-ink"
            >
              <IconClose size={20} />
            </button>
            <h2 className="display text-xl font-bold mb-4">{t("createUser")}</h2>
            {errorMsg && (
              <div className="p-3 mb-4 rounded border border-danger bg-danger-wash text-danger-ink text-xs">
                {errorMsg}
              </div>
            )}
            <form onSubmit={handleCreate} className="space-y-4">
              <div>
                <label className="block text-xs font-semibold mb-1">{t("name")}</label>
                <input
                  required
                  type="text"
                  value={formName}
                  onChange={(e) => setFormName(e.target.value)}
                  className="input w-full text-sm"
                />
              </div>
              <div>
                <label className="block text-xs font-semibold mb-1">{t("email")}</label>
                <input
                  required
                  type="email"
                  value={formEmail}
                  onChange={(e) => setFormEmail(e.target.value)}
                  className="input w-full text-sm"
                />
              </div>
              <div>
                <label className="block text-xs font-semibold mb-1">{t("password")}</label>
                <input
                  required
                  type="password"
                  value={formPassword}
                  onChange={(e) => setFormPassword(e.target.value)}
                  className="input w-full text-sm"
                />
              </div>
              <div>
                <label className="block text-xs font-semibold mb-1">{t("phone")}</label>
                <input
                  type="tel"
                  value={formPhone}
                  onChange={(e) => setFormPhone(e.target.value)}
                  className="input w-full text-sm"
                />
              </div>
              <div>
                <label className="block text-xs font-semibold mb-1">{t("role")}</label>
                <select
                  value={formRole}
                  onChange={(e) => setFormRole(e.target.value)}
                  className="input w-full text-sm"
                >
                  <option value="client">{t("roleClient")}</option>
                  <option value="admin">{t("roleAdmin")}</option>
                </select>
              </div>
              <div className="flex items-center gap-2">
                <input
                  type="checkbox"
                  id="createVerified"
                  checked={formVerified}
                  onChange={(e) => setFormVerified(e.target.checked)}
                />
                <label htmlFor="createVerified" className="text-xs font-medium cursor-pointer">
                  {t("markVerified")}
                </label>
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
                  {saving ? tCommon("saving") : t("create")}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* Edit Modal */}
      {editUser && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4">
          <div className="card w-full max-w-md p-6 bg-white relative">
            <button
              onClick={() => setEditUser(null)}
              className="absolute top-4 end-4 text-mist hover:text-ink"
            >
              <IconClose size={20} />
            </button>
            <h2 className="display text-xl font-bold mb-4">{t("editUser")}</h2>
            {errorMsg && (
              <div className="p-3 mb-4 rounded border border-danger bg-danger-wash text-danger-ink text-xs">
                {errorMsg}
              </div>
            )}
            <form onSubmit={handleUpdate} className="space-y-4">
              <div>
                <label className="block text-xs font-semibold mb-1">{t("name")}</label>
                <input
                  required
                  type="text"
                  value={formName}
                  onChange={(e) => setFormName(e.target.value)}
                  className="input w-full text-sm"
                />
              </div>
              <div>
                <label className="block text-xs font-semibold mb-1">{t("email")}</label>
                <input
                  required
                  type="email"
                  value={formEmail}
                  onChange={(e) => setFormEmail(e.target.value)}
                  className="input w-full text-sm"
                />
              </div>
              <div>
                <label className="block text-xs font-semibold mb-1">{t("phone")}</label>
                <input
                  type="tel"
                  value={formPhone}
                  onChange={(e) => setFormPhone(e.target.value)}
                  className="input w-full text-sm"
                />
              </div>
              <div>
                <label className="block text-xs font-semibold mb-1">{t("role")}</label>
                <select
                  value={formRole}
                  onChange={(e) => setFormRole(e.target.value)}
                  className="input w-full text-sm"
                >
                  <option value="client">{t("roleClient")}</option>
                  <option value="admin">{t("roleAdmin")}</option>
                </select>
              </div>
              <div className="flex items-center gap-2">
                <input
                  type="checkbox"
                  id="editVerified"
                  checked={formVerified}
                  onChange={(e) => setFormVerified(e.target.checked)}
                />
                <label htmlFor="editVerified" className="text-xs font-medium cursor-pointer">
                  {t("markVerified")}
                </label>
              </div>
              <div className="flex justify-end gap-2 pt-2">
                <button
                  type="button"
                  onClick={() => setEditUser(null)}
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

      {/* View Detail Modal */}
      {viewUser && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4">
          <div className="card w-full max-w-lg p-6 bg-white relative">
            <button
              onClick={() => setViewUser(null)}
              className="absolute top-4 end-4 text-mist hover:text-ink"
            >
              <IconClose size={20} />
            </button>
            <h2 className="display text-xl font-bold mb-4">{t("userDetails")}</h2>
            <div className="space-y-3 text-sm">
              <div className="flex justify-between border-b border-line pb-2">
                <span className="text-mist">{t("idLabel")}:</span>
                <span className="font-mono text-xs">{viewUser.id}</span>
              </div>
              <div className="flex justify-between border-b border-line pb-2">
                <span className="text-mist">{t("name")}:</span>
                <span className="font-medium text-ink">{viewUser.name}</span>
              </div>
              <div className="flex justify-between border-b border-line pb-2">
                <span className="text-mist">{t("email")}:</span>
                <span>{viewUser.email}</span>
              </div>
              <div className="flex justify-between border-b border-line pb-2">
                <span className="text-mist">{t("phone")}:</span>
                <span>{viewUser.phone || "—"}</span>
              </div>
              <div className="flex justify-between border-b border-line pb-2">
                <span className="text-mist">{t("role")}:</span>
                <span className="font-semibold">{enumLabel(tAdmin, "role", viewUser.role)}</span>
              </div>
              <div className="flex justify-between border-b border-line pb-2">
                <span className="text-mist">{t("totalBookings")}:</span>
                <span className="font-semibold">{viewUser.bookingsCount}</span>
              </div>
              <div className="flex justify-between border-b border-line pb-2">
                <span className="text-mist">{t("hasIntake")}:</span>
                <span>{viewUser.hasIntake ? t("yes") : t("no")}</span>
              </div>
              <div className="flex justify-between">
                <span className="text-mist">{t("joinedColumn")}:</span>
                <span>{formatDate(viewUser.createdAt)}</span>
              </div>
            </div>
            <div className="mt-6 flex justify-end">
              <button
                onClick={() => setViewUser(null)}
                className="btn btn-secondary text-sm"
              >
                {tCommon("close")}
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Delete Confirmation Modal */}
      {deleteConfirmId && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4">
          <div className="card w-full max-w-sm p-6 bg-surface text-center">
            <h3 className="display text-lg font-bold text-danger-ink mb-2">
              {t("confirmDeleteTitle")}
            </h3>
            <p className="text-xs text-mist mb-6">
              {t("confirmDeleteBody")}
            </p>
            <div className="flex justify-center gap-3">
              <button
                onClick={() => setDeleteConfirmId(null)}
                className="btn btn-secondary text-sm"
              >
                {tCommon("cancel")}
              </button>
              <button
                onClick={() => handleDelete(deleteConfirmId)}
                disabled={saving}
                className="btn btn-danger text-sm"
              >
                {saving ? tCommon("saving") : t("confirmDeleteAction")}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
