import type { Instrumentation } from "next";

/**
 * One structured line per server-side render or route error (audit F-43), on
 * stderr, where the container logs collect it. It carries the route pattern
 * (`/[locale]/book`), never the requested path or query (a reset or feed
 * token can ride in one), and the error digest the error page shows the
 * visitor, so a report can be matched to a line. The error message and stack
 * are left out: they can quote data.
 */
export const onRequestError: Instrumentation.onRequestError = (error, request, context) => {
  const digest =
    typeof error === "object" && error !== null && "digest" in error
      ? String((error as { digest?: unknown }).digest ?? "")
      : "";
  console.error(
    JSON.stringify({
      level: "error",
      msg: "request_error",
      time: new Date().toISOString(),
      method: request.method,
      route: context.routePath,
      routeType: context.routeType,
      renderSource: context.renderSource ?? null,
      digest: digest || null,
      name: error instanceof Error ? error.name : typeof error,
    }),
  );
};
