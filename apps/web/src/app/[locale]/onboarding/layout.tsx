import { ScopedMessages } from "@/i18n/scoped-messages";

/** Ships this route's client messages (see `i18n/client-messages.ts`). */
export default function Layout({ children }: Readonly<{ children: React.ReactNode }>) {
  return <ScopedMessages route="onboarding">{children}</ScopedMessages>;
}
