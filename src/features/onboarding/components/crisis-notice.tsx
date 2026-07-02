import { useTranslations } from "next-intl";

// Localized emergency-resources notice. Per product safety policy this must
// stay reachable from any surface that collects client input.
export function CrisisNotice({ className = "" }: { className?: string }) {
  const t = useTranslations("Onboarding");
  return (
    <aside
      className={`rounded-xl border border-line bg-surface p-4 text-sm text-mist ${className}`}
    >
      {t("crisisNotice")}
    </aside>
  );
}
