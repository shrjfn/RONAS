/**
 * Who runs RONAS. Every field is required by law (GDPR Art. 13, and the
 * imprint rules where the operator is established) and must come from the
 * operator, not from code. Until a field is set, the pages show a visible
 * placeholder instead of inventing one.
 */
export const OPERATOR = {
  legalName: null as string | null,
  address: null as string | null,
  email: null as string | null,
  /** company register and number, if any */
  register: null as string | null,
  /** VAT id, if any */
  vatId: null as string | null,
  /** the person responsible for the content, where the law asks for one */
  representative: null as string | null,
  /** data-protection officer contact, if one is appointed */
  dpo: null as string | null,
  /** the hosting provider and region of the servers */
  hosting: null as string | null,
  /** where clients and therapists write for help and complaints */
  supportEmail: null as string | null,
};

/**
 * The named clinician responsible for clinical governance (audit G-14, G-21).
 * Published on the contact page; set only with that person's agreement.
 */
export const CLINICAL_LEAD = {
  name: null as string | null,
  /** profession, licence, and where it is held */
  credentials: null as string | null,
};

/**
 * Set to true only when counsel has approved the texts below for the current
 * consent version (`consent.Version` in the API). Until then every legal page
 * carries a draft banner.
 */
export const LEGAL_REVIEWED = false;

/**
 * Decisions the legal texts depend on that are not facts in the code. Each
 * stays a visible placeholder until the operator or counsel sets it.
 */
export const OPEN_DECISIONS = {
  hostingRegion: null as string | null,
  logRetention: null as string | null,
  /** the single cancellation and refund policy (audit G-11) */
  refundPolicy: null as string | null,
  /** liability, governing law, and venue: counsel to write */
  liabilityAndLaw: null as string | null,
  /** the support answer time the team commits to, e.g. "two working days" */
  supportResponseTime: null as string | null,
};
