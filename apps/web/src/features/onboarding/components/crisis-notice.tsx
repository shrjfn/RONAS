import { useTranslations } from "next-intl";
import { IconShield } from "@/components/icons";

// Localized emergency-resources notice. Per product safety policy this must
// stay reachable from any surface that collects client input.
export function CrisisNotice({ className = "" }: { className?: string }) {
  const t = useTranslations("Onboarding");
  return (
    <aside
      className={`flex gap-3 rounded-card border border-line bg-canvas p-4 text-sm leading-relaxed text-mist ${className}`}
    >
      <span className="icon-tile h-8 w-8 shrink-0">
        <IconShield size={16} />
      </span>
      <span>{t("crisisNotice")}</span>
    </aside>
  );
}
