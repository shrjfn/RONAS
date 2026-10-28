/**
 * The booking vocabulary shared by the server page and the client flow: how a
 * session is paid for, and how it is held. Kept out of the client component so
 * the server can narrow `?plan=&format=` from the URL without importing across
 * the client boundary.
 */

export const FORMATS = ["video", "audio", "chat"] as const;
export type SessionFormat = (typeof FORMATS)[number];

export const CHOICES = ["single", "package", "monthly"] as const;
export type Choice = (typeof CHOICES)[number];

export function isChoice(value: unknown): value is Choice {
  return CHOICES.includes(value as Choice);
}

export function isFormat(value: unknown): value is SessionFormat {
  return FORMATS.includes(value as SessionFormat);
}
