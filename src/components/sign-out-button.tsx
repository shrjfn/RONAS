"use client";

import { useTranslations } from "next-intl";
import { authClient } from "@/lib/auth-client";
import { useRouter } from "@/i18n/navigation";

export function SignOutButton() {
  const t = useTranslations("Auth");
  const router = useRouter();

  return (
    <button
      type="button"
      onClick={async () => {
        await authClient.signOut();
        router.push("/");
        router.refresh();
      }}
      className="rounded-full border border-line px-4 py-1.5 text-sm font-medium transition hover:bg-surface active:scale-[0.98]"
    >
      {t("signOut")}
    </button>
  );
}
