import { headers } from "next/headers";
import { desc } from "drizzle-orm";
import { getLocale } from "next-intl/server";
import { auth } from "@/lib/auth";
import { hasAdminAccess } from "@/lib/admin-access";
import { redirect } from "@/i18n/navigation";
import { db } from "@/db";
import { giftCodes, therapistProfiles } from "@/db/schema";
import { GiftCodeAdmin } from "@/features/payments/components/gift-code-admin";

export default async function AdminGiftCodesPage() {
  const locale = await getLocale();
  const session = await auth.api.getSession({ headers: await headers() });
  if (!hasAdminAccess(session)) {
    redirect({ href: "/dashboard", locale });
    return null;
  }

  // Newest first — a code is usually looked up right after it was issued.
  const codes = await db
    .select()
    .from(giftCodes)
    .orderBy(desc(giftCodes.createdAt))
    .limit(50);

  // Offer the currencies therapists are actually priced in; a gift can only
  // pay for a session in its own currency.
  const priced = await db
    .select({ currency: therapistProfiles.currency })
    .from(therapistProfiles);
  const currencies = [...new Set(priced.map((row) => row.currency))].sort();

  return (
    <GiftCodeAdmin
      codes={codes}
      currencies={currencies.length > 0 ? currencies : ["USD"]}
    />
  );
}
