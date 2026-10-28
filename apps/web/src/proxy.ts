import createMiddleware from "next-intl/middleware";
import { NextRequest } from "next/server";
import { routing } from "./i18n/routing";

const intl = createMiddleware(routing);

const ACCESS_COOKIE = "ronas_access";
const REFRESH_COOKIE = "ronas_refresh";
/** Keep a refresh result this long so a burst of requests carrying the same old cookie share it. */
const SHARE_MS = 10_000;

const inflight = new Map<string, Promise<string[] | null>>();

function apiBase(): string {
  return (process.env.API_INTERNAL_URL ?? "http://127.0.0.1:8090").replace(/\/$/, "");
}

/**
 * Trade the refresh cookie for new auth cookies. The API rotates refresh
 * tokens and treats a reused one as theft, so requests that arrive together
 * with the same old cookie must not each call it: they share one result.
 */
function refreshOnce(refreshToken: string, cookieHeader: string): Promise<string[] | null> {
  const existing = inflight.get(refreshToken);
  if (existing) return existing;
  const pending = (async () => {
    try {
      const res = await fetch(`${apiBase()}/api/v1/auth/refresh`, {
        method: "POST",
        headers: { Cookie: cookieHeader, Accept: "application/json" },
        cache: "no-store",
        signal: AbortSignal.timeout(5_000),
      });
      return res.ok ? res.headers.getSetCookie() : null;
    } catch {
      return null;
    }
  })();
  inflight.set(refreshToken, pending);
  void pending.finally(() => {
    setTimeout(() => inflight.delete(refreshToken), SHARE_MS);
  });
  return pending;
}

function isPrefetch(request: NextRequest): boolean {
  return (
    request.headers.has("next-router-prefetch") ||
    request.headers.get("purpose") === "prefetch" ||
    request.headers.get("sec-purpose")?.includes("prefetch") === true
  );
}

/** Apply `Set-Cookie` lines from the API to a request's `Cookie` header. */
function mergeCookies(cookieHeader: string, setCookies: string[]): string {
  const jar = new Map<string, string>();
  for (const part of cookieHeader.split(";")) {
    const eq = part.indexOf("=");
    if (eq > 0) jar.set(part.slice(0, eq).trim(), part.slice(eq + 1).trim());
  }
  for (const line of setCookies) {
    const pair = line.split(";")[0] ?? "";
    const eq = pair.indexOf("=");
    if (eq <= 0) continue;
    const name = pair.slice(0, eq).trim();
    const value = pair.slice(eq + 1).trim();
    if (value === "") jar.delete(name);
    else jar.set(name, value);
  }
  return [...jar].map(([k, v]) => `${k}=${v}`).join("; ");
}

type CookieInit = {
  name: string;
  value: string;
  path?: string;
  maxAge?: number;
  expires?: Date;
  httpOnly?: boolean;
  secure?: boolean;
  sameSite?: "lax" | "strict" | "none";
};

/** Read one `Set-Cookie` line from the API into cookie options. */
function parseSetCookie(line: string): CookieInit | null {
  const [pair, ...attrs] = line.split(";");
  const eq = (pair ?? "").indexOf("=");
  if (eq <= 0) return null;
  const cookie: CookieInit = {
    name: pair!.slice(0, eq).trim(),
    value: pair!.slice(eq + 1).trim(),
  };
  for (const raw of attrs) {
    const i = raw.indexOf("=");
    const key = (i < 0 ? raw : raw.slice(0, i)).trim().toLowerCase();
    const val = i < 0 ? "" : raw.slice(i + 1).trim();
    if (key === "path") cookie.path = val;
    else if (key === "max-age") cookie.maxAge = Number(val);
    else if (key === "expires") cookie.expires = new Date(val);
    else if (key === "httponly") cookie.httpOnly = true;
    else if (key === "secure") cookie.secure = true;
    else if (key === "samesite") {
      const s = val.toLowerCase();
      if (s === "lax" || s === "strict" || s === "none") cookie.sameSite = s;
    }
  }
  return cookie;
}

/**
 * Locale routing, plus session upkeep. The access cookie lives 15 minutes and
 * the browser drops it when it expires, while the refresh cookie lasts far
 * longer. A page request that arrives with only the refresh cookie would be
 * rendered signed out, so it is refreshed here: the new cookies go to the
 * browser, and to the render of this very request.
 */
export default async function proxy(request: NextRequest) {
  const refreshToken = request.cookies.get(REFRESH_COOKIE)?.value;
  const needsRefresh =
    Boolean(refreshToken) && !request.cookies.has(ACCESS_COOKIE) && !isPrefetch(request);

  let setCookies: string[] = [];
  let forwarded = request;
  if (needsRefresh && refreshToken) {
    const cookieHeader = request.headers.get("cookie") ?? "";
    const fresh = await refreshOnce(refreshToken, cookieHeader);
    if (fresh && fresh.length > 0) {
      setCookies = fresh;
      const headers = new Headers(request.headers);
      headers.set("cookie", mergeCookies(cookieHeader, fresh));
      forwarded = new NextRequest(request, { headers });
    }
  }

  const response = intl(forwarded);
  // `headers.append` is dropped by the middleware runtime once cookies were
  // set through `response.cookies`, so go through the cookie jar instead.
  for (const line of setCookies) {
    const parsed = parseSetCookie(line);
    if (parsed) response.cookies.set(parsed);
  }
  return response;
}

export const config = {
  // all paths except api routes, next internals, and static files
  matcher: ["/((?!api|_next|_vercel|.*\\..*).*)"],
};
