import { useTranslations } from "next-intl";
import { Link } from "@/i18n/navigation";

/** Shown when the API answers consent_required: where to give consent again. */
export function ConsentNeeded() {
  const t = useTranslations("Legal.data");
  return (
    <>
      {t("consentNeeded")}{" "}
      <Link href="/dashboard/settings#your-data" className="font-semibold underline underline-offset-4">
        {t("consentNeededLink")}
      </Link>
    </>
  );
}
