/**
 * The one door to the Go API.
 *
 * Browser: relative `/api/...` URLs with `credentials: "include"`, so the
 * HttpOnly JWT cookies stay on the nginx origin. The access token the API
 * returns is kept in module memory for this tab and sent as `Authorization:
 * Bearer`; the refresh token never leaves its HttpOnly cookie.
 *
 * Server (components, route handlers): the incoming request's `Cookie` header
 * is forwarded to `API_INTERNAL_URL`.
 *
 * Every call resolves to `{ ok: true, ... }` or `{ ok: false, error, status }`;
 * it does not throw on an API error, so callers branch on `error` the way they
 * branched on server-action results.
 */

export type ApiFailure = {
  ok: false;
  /** machine code from the API (`unauthorized`, `slot_taken`, ...) or `network` / `bad_response` */
  error: string;
  status: number;
  /** present on `gift_rejected` */
  reason?: string;
};

export type ApiSuccess<T> = { ok: true } & T;
export type ApiResult<T = object> = ApiSuccess<T> | ApiFailure;

export type ApiInit = {
  method?: "GET" | "POST" | "PUT" | "PATCH" | "DELETE";
  /** JSON request body */
  json?: unknown;
  /** multipart body (a file upload); the browser sets its Content-Type */
  form?: FormData;
  /** `fa` or `en`. Defaults to the page language in the browser. */
  locale?: string;
  /** Overrides the in-memory access token (the two-factor challenge token). */
  token?: string;
  signal?: AbortSignal;
};

const API_PREFIX = "/api/v1";
const REFRESH_PATH = `${API_PREFIX}/auth/refresh`;
const isBrowser = typeof window !== "undefined";

/** The tab's access token. Never persisted, never set on the server. */
let accessToken: string | null = null;
let refreshing: Promise<boolean> | null = null;

export function setAccessToken(token: string | null) {
  if (isBrowser) accessToken = token;
}

export function getAccessToken(): string | null {
  return accessToken;
}

function normalizeLocale(value: string | null | undefined): "fa" | "en" {
  return value === "en" ? "en" : "fa";
}

function browserLocale(): "fa" | "en" {
  return normalizeLocale(document.documentElement.lang);
}

async function serverContext(): Promise<{ base: string; cookie: string | null; locale: string | null }> {
  const base = (process.env.API_INTERNAL_URL ?? "http://127.0.0.1:8090").replace(/\/$/, "");
  try {
    const { headers } = await import("next/headers");
    const h = await headers();
    return { base, cookie: h.get("cookie"), locale: h.get("x-next-intl-locale") };
  } catch {
    // outside a request (build time): no cookie to forward
    return { base, cookie: null, locale: null };
  }
}

async function send(path: string, init: ApiInit): Promise<Response> {
  const headers: Record<string, string> = { Accept: "application/json" };
  let url = path;
  const request: RequestInit = { method: init.method ?? "GET", signal: init.signal };

  if (init.json !== undefined) {
    headers["Content-Type"] = "application/json";
    request.body = JSON.stringify(init.json);
  } else if (init.form !== undefined) {
    request.body = init.form;
  }

  if (isBrowser) {
    headers["X-Locale"] = normalizeLocale(init.locale ?? browserLocale());
    const token = init.token ?? accessToken;
    if (token) headers.Authorization = `Bearer ${token}`;
    request.credentials = "include";
  } else {
    const ctx = await serverContext();
    url = `${ctx.base}${path}`;
    headers["X-Locale"] = normalizeLocale(init.locale ?? ctx.locale);
    if (init.token) headers.Authorization = `Bearer ${init.token}`;
    else if (ctx.cookie) headers.Cookie = ctx.cookie;
    request.cache = "no-store";
  }

  request.headers = headers;
  return fetch(url, request);
}

async function parse<T>(res: Response): Promise<ApiResult<T>> {
  let body: unknown = null;
  try {
    body = await res.json();
  } catch {
    // an empty or non-JSON body (a proxy error page, a 204)
  }
  const record = (body && typeof body === "object" ? body : {}) as Record<string, unknown>;
  if (res.ok && record.ok !== false) {
    return { ...record, ok: true } as ApiSuccess<T>;
  }
  return {
    ...record,
    ok: false,
    error: typeof record.error === "string" ? record.error : res.ok ? "bad_response" : "unknown",
    status: res.status,
  } as ApiFailure;
}

/** Trade the refresh cookie for a new access token. One call at a time per tab. */
export function refreshSession(): Promise<boolean> {
  if (!isBrowser) return Promise.resolve(false);
  refreshing ??= (async () => {
    try {
      const res = await send(REFRESH_PATH, { method: "POST", token: "" });
      const out = await parse<{ accessToken?: string }>(res);
      if (out.ok && typeof out.accessToken === "string") {
        accessToken = out.accessToken;
        return true;
      }
      accessToken = null;
      return false;
    } catch {
      return false;
    } finally {
      refreshing = null;
    }
  })();
  return refreshing;
}

const NO_RETRY = [REFRESH_PATH, `${API_PREFIX}/auth/sign-in`, `${API_PREFIX}/auth/sign-up`, `${API_PREFIX}/auth/sign-out`];

export async function apiFetch<T = object>(path: string, init: ApiInit = {}): Promise<ApiResult<T>> {
  try {
    let res = await send(path, init);

    // An expired access token: refresh once, then repeat the call.
    if (
      isBrowser &&
      res.status === 401 &&
      init.token === undefined &&
      !NO_RETRY.some((p) => path.startsWith(p)) &&
      (await refreshSession())
    ) {
      res = await send(path, init);
    }

    const out = await parse<T>(res);

    if (isBrowser) {
      if (out.ok) {
        const token = (out as { accessToken?: unknown }).accessToken;
        if (typeof token === "string") accessToken = token;
        if (path.startsWith(`${API_PREFIX}/auth/sign-out`)) accessToken = null;
      } else if (out.status === 401 && path.startsWith(`${API_PREFIX}/auth/sign-out`)) {
        accessToken = null;
      }
    }
    return out;
  } catch {
    return { ok: false, error: "network", status: 0 };
  }
}

/**
 * A file from the API (a vetting document), as a Blob, refreshing an expired
 * access token once like apiFetch. A JSON error answer becomes an ApiFailure.
 */
export async function apiBlob(path: string): Promise<ApiResult<{ blob: Blob; fileName: string | null }>> {
  try {
    let res = await send(path, {});
    if (isBrowser && res.status === 401 && (await refreshSession())) {
      res = await send(path, {});
    }
    if (!res.ok) return parse(res) as Promise<ApiFailure>;
    const disposition = res.headers.get("Content-Disposition") ?? "";
    const star = /filename\*=UTF-8''([^;]+)/i.exec(disposition)?.[1];
    const plain = /filename="?([^";]+)"?/i.exec(disposition)?.[1];
    const fileName = star ? decodeURIComponent(star) : (plain ?? null);
    return { ok: true, blob: await res.blob(), fileName };
  } catch {
    return { ok: false, error: "network", status: 0 };
  }
}

/** Query string from defined values only. */
export function withQuery(path: string, query: Record<string, string | number | undefined | null>): string {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(query)) {
    if (value !== undefined && value !== null) params.set(key, String(value));
  }
  const qs = params.toString();
  return qs ? `${path}?${qs}` : path;
}

/** Where a checkout response sends the browser. Returns false when there was no URL. */
export function goToCheckout(res: { checkoutUrl?: string; url?: string }): boolean {
  const target = res.checkoutUrl ?? res.url;
  if (!target) return false;
  window.location.assign(target);
  return true;
}
