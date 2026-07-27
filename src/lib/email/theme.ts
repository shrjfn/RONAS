import type { Locale } from "./types";

/**
 * Email-safe mirror of the First Light tokens in `globals.css`.
 *
 * Values are duplicated rather than imported because email HTML has no access
 * to CSS custom properties in the clients that matter (Outlook, Gmail webmail
 * strips `:root`), so every colour has to be inlined literally.
 */

export const light = {
  canvas: "#fafaf8",
  surface: "#ffffff",
  ink: "#203621",
  mist: "#6b816b",
  faint: "#8b9d8b",
  line: "#e4ede4",
  brand: "#6b9b6b",
  brandDeep: "#578257",
  brandWash: "#f3f7f3",
  onBrand: "#ffffff",
  warnInk: "#8a6f1e",
  warnWash: "#fbf7ea",
  warnLine: "#e8dcae",
  urgentInk: "#8c3a2e",
  urgentWash: "#fbf1ef",
  urgentLine: "#eccfc9",
} as const;

/**
 * The moss band that closes every page on the site, and now every message.
 * It is dark in both schemes by design, so it needs no dark-mode override —
 * these are the only colours in the file that stay put.
 */
export const band = {
  ground: "#111d12",
  ink: "#ffffff",
  muted: "#9fae9f",
  faint: "#7e8d7e",
  rule: "#2a3b2c",
  link: "#b8d4b4",
} as const;

export const dark = {
  canvas: "#0b140c",
  surface: "#172618",
  ink: "#e8efe7",
  mist: "#9db09c",
  faint: "#7d8f7c",
  line: "#253a26",
  brand: "#8dbb8d",
  brandDeep: "#a8cfa8",
  brandWash: "#182a19",
  onBrand: "#0c160c",
  warnInk: "#e2ce82",
  warnWash: "#221d10",
  warnLine: "#3d3520",
  urgentInk: "#eab5aa",
  urgentWash: "#241512",
  urgentLine: "#43241e",
} as const;

/**
 * Persian never gets a webfont here: Gmail and Outlook drop @font-face, so a
 * Vazirmatn request would silently fall back anyway. Tahoma is the reliable
 * Persian face across Windows and macOS mail clients.
 */
/*
  Single quotes are not a style choice: these stacks are interpolated into
  `style="…"` attributes, so a double quote would close the attribute and drop
  every declaration after it.
*/
const FA_STACK = `Vazirmatn, Tahoma, 'Iranian Sans', Arial, sans-serif`;
const EN_BODY = `-apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, Helvetica, Arial, sans-serif`;
const EN_DISPLAY = `Georgia, 'Times New Roman', Times, serif`;

export function fonts(locale: Locale) {
  return locale === "fa"
    ? { body: FA_STACK, display: FA_STACK }
    : { body: EN_BODY, display: EN_DISPLAY };
}

export function direction(locale: Locale) {
  const rtl = locale === "fa";
  return {
    dir: rtl ? ("rtl" as const) : ("ltr" as const),
    /**
     * Email clients have no support for CSS logical properties, so the app's
     * `ms-*`/`me-*` rule cannot apply inside a message body. Direction is
     * resolved here, once, and templates stay direction-agnostic.
     */
    align: rtl ? ("right" as const) : ("left" as const),
    startPad: rtl ? "padding-right" : "padding-left",
  };
}
