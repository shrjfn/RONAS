import { useTranslations } from "next-intl";
import { IconShield } from "@/components/icons";
import { EmergencyResources } from "@/features/safety/components/emergency-resources";

// Localized emergency-resources notice. Per product safety policy this must
// stay reachable from any surface that collects client input. It shows the
// emergency number and crisis lines for the visitor's country (audit F-01).
export function CrisisNotice({ className = "" }: { className?: string }) {
  const t = useTranslations("Onboarding");
  return (
    <div className={`space-y-3 ${className}`}>
      <aside className="flex gap-3 rounded-card border border-line bg-canvas p-4 text-sm leading-relaxed text-mist">
        <span className="icon-tile h-8 w-8 shrink-0">
          <IconShield size={16} />
        </span>
        <span>{t("crisisNotice")}</span>
      </aside>
      <EmergencyResources />
    </div>
  );
}
