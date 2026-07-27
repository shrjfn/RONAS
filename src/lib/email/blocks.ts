import type { Block } from "./types";

/** Terse constructors so template files read as copy, not as data structures. */

export const h = (text: string): Block => ({ kind: "heading", text });

export const p = (text: string): Block => ({ kind: "text", text });

export const btn = (label: string, href: string, variant: "primary" | "quiet" = "primary"): Block => ({
  kind: "button",
  label,
  href,
  variant,
});

export const details = (rows: { label: string; value: string }[]): Block => ({
  kind: "details",
  rows,
});

export const callout = (text: string, tone: "info" | "warn" | "urgent" = "info"): Block => ({
  kind: "callout",
  text,
  tone,
});

export const code = (value: string, caption?: string): Block => ({ kind: "code", value, caption });

export const divider = (): Block => ({ kind: "divider" });

export const note = (text: string): Block => ({ kind: "note", text });
