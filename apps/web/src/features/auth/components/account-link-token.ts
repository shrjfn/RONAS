/**
 * Reads the one-time token from a mailed link. The API puts it in the URL
 * fragment (`#token=...`), which the browser never sends to a server, so it
 * stays out of every access log.
 */
export function readLinkToken(): string {
  if (typeof window === "undefined") return "";
  return new URLSearchParams(window.location.hash.replace(/^#/, "")).get("token") ?? "";
}

/** Drops the token from the address bar once it has been used. */
export function clearLinkToken(): void {
  if (typeof window === "undefined") return;
  window.history.replaceState(null, "", window.location.pathname + window.location.search);
}
