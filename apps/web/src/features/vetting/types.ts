import type { OverallStatus, StepStatuses } from "./steps";

/** One row of `GET /api/v1/admin/therapists`. */
export type AdminTherapist = {
  id: string;
  name: string;
  email: string;
  headline: string | null;
  licenseCountry: string | null;
  licenseRegion: string | null;
  licenseNumber: string | null;
  vettingStatus: OverallStatus;
  vettingCredentials: StepStatuses["credentials"];
  vettingCulturalReview: StepStatuses["culturalReview"];
  vettingTrialSessions: StepStatuses["trialSessions"];
  payoutsEnabled: boolean;
};

/** A vetting document's description; the bytes are fetched separately. */
export type VettingDocument = {
  id: string;
  kind: DocumentKind;
  fileName: string;
  contentType: string;
  sizeBytes: number;
  sha256: string;
  createdAt: string;
};

export const DOCUMENT_KINDS = ["license", "identity", "qualification", "insurance", "other"] as const;
export type DocumentKind = (typeof DOCUMENT_KINDS)[number];

/** The upload limit the API enforces; mirrored for a friendlier error. */
export const MAX_DOCUMENT_BYTES = 5 * 1024 * 1024;
