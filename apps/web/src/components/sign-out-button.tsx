"use client";

import { useTranslations } from "next-intl";
import { apiFetch } from "@/lib/api";
import { useRouter } from "@/i18n/navigation";

export function SignOutButton() {
  const t = useTranslations("Auth");
  const router = useRouter();

  return (
    <button
      type="button"
      onClick={async () => {
        await apiFetch("/api/v1/auth/sign-out", { method: "POST", token: "" });
        router.push("/");
        router.refresh();
      }}
      className="rounded-full border border-line px-4 py-1.5 text-sm font-medium transition hover:bg-surface active:scale-[0.98]"
    >
      {t("signOut")}
    </button>
  );
}
