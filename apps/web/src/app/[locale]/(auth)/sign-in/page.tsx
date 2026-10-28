import { getLocale } from "next-intl/server";
import { getAccountContext } from "@/lib/session";
import { redirect } from "@/i18n/navigation";
import { landingFor } from "@/features/account/roles";
import { SignInForm } from "@/features/auth/components/sign-in-form";

/**
 * The one sign-in. Someone who already holds a working session has no use for
 * the form, so they go straight to the home their role decides. The check uses
 * the same read the dashboard shell makes, so the two can never bounce a
 * visitor between them.
 */
export default async function SignInPage() {
  const locale = await getLocale();
  const account = await getAccountContext();
  if (account) {
    redirect({ href: landingFor(account.user.role), locale });
    return null;
  }
  return <SignInForm />;
}
