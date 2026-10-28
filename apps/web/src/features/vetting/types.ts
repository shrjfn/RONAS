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
