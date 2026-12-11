import { ScopedMessages } from "@/i18n/scoped-messages";
import { PRIVATE_METADATA } from "@/lib/metadata";

export const metadata = PRIVATE_METADATA;

/** Ships this route's client messages (see `i18n/client-messages.ts`). */
export default function Layout({ children }: Readonly<{ children: React.ReactNode }>) {
  return <ScopedMessages route="availability">{children}</ScopedMessages>;
}
