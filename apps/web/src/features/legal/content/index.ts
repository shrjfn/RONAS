import type { Locale } from "@/i18n/routing";
import { en } from "./en";
import { fa } from "./fa";
import { CLINICAL_LEAD, OPEN_DECISIONS, OPERATOR } from "./operator";
import type { LegalDoc, LegalSlug } from "./types";

export type { LegalDoc, LegalSection, LegalSlug } from "./types";
export { LEGAL_REVIEWED } from "./operator";

const DOCS: Record<Locale, Record<LegalSlug, LegalDoc>> = { en, fa };

/** Every {placeholder} the texts may use, and its value (null until set). */
export const FILLS: Record<string, string | null> = {
  operator: OPERATOR.legalName,
  address: OPERATOR.address,
  email: OPERATOR.email,
  register: OPERATOR.register,
  vatId: OPERATOR.vatId,
  representative: OPERATOR.representative,
  dpo: OPERATOR.dpo,
  hosting: OPERATOR.hosting,
  supportEmail: OPERATOR.supportEmail,
  clinicalLeadName: CLINICAL_LEAD.name,
  clinicalLeadCredentials: CLINICAL_LEAD.credentials,
  ...OPEN_DECISIONS,
};

export function legalDoc(locale: Locale, slug: LegalSlug): LegalDoc {
  return DOCS[locale][slug];
}

/** A piece of text: plain, or a placeholder that is not set yet. */
export type Piece = { text: string; missing?: boolean };

/** Splits text on {placeholders}, filling those that are set. */
export function fill(text: string): Piece[] {
  const out: Piece[] = [];
  for (const part of text.split(/(\{[a-zA-Z]+\})/)) {
    if (!part) continue;
    const key = /^\{([a-zA-Z]+)\}$/.exec(part)?.[1];
    if (key === undefined) {
      out.push({ text: part });
    } else if (FILLS[key]) {
      out.push({ text: FILLS[key] as string });
    } else {
      out.push({ text: key, missing: true });
    }
  }
  return out;
}
