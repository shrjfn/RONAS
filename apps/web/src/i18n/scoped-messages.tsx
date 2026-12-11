import { NextIntlClientProvider } from "next-intl";
import { getMessages } from "next-intl/server";
import { namespacesFor, pickMessages, type ScopedRoute } from "./client-messages";

/**
 * Gives the client components below it the messages their route uses: the
 * public set plus the route's own namespaces (see `client-messages.ts`).
 * Locale, time zone, and formats still come from the request config.
 */
export async function ScopedMessages({
  route,
  children,
}: Readonly<{ route: ScopedRoute | "public"; children: React.ReactNode }>) {
  const messages = await getMessages();
  return (
    <NextIntlClientProvider messages={pickMessages(messages, namespacesFor(route))}>
      {children}
    </NextIntlClientProvider>
  );
}
