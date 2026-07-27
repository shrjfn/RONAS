// Report categories. Keys are stable identifiers stored in the DB; display
// strings live in the next-intl catalogs under Support.categories.*.

export const REPORT_CATEGORIES = [
  "technical",
  "billing",
  "session",
  "therapist",
  "privacy",
  "other",
] as const;
export type ReportCategory = (typeof REPORT_CATEGORIES)[number];

export const REPORT_STATUSES = ["open", "in_review", "resolved"] as const;
export type ReportStatus = (typeof REPORT_STATUSES)[number];

/** Per-client submission cap over the trailing window, to keep the queue sane. */
export const MAX_REPORTS_PER_DAY = 5;
