import { getLocale } from "next-intl/server";
import { apiFetch } from "@/lib/api";
import { redirect } from "@/i18n/navigation";
import {
  GiftCodeAdmin,
  type GiftCodeRow,
} from "@/features/payments/components/gift-code-admin";

export default async function AdminGiftCodesPage() {
  const locale = await getLocale();
  // Newest first, with the currencies therapists are actually priced in; a
  // gift can only pay for a session in its own currency. The API refuses a
  // non-admin, and the admin layout has already sent them away.
  const res = await apiFetch<{ codes: GiftCodeRow[]; currencies: string[] }>(
    "/api/v1/admin/gift-codes"
  );
  if (!res.ok) {
    redirect({ href: "/dashboard", locale });
    return null;
  }

  return (
    <GiftCodeAdmin
      codes={res.codes}
      currencies={res.currencies.length > 0 ? res.currencies : ["USD"]}
    />
  );
}
