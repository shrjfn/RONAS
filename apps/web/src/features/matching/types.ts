export type MatchCandidate = {
  therapistId: string;
  name: string;
  nameFa: string | null;
  headline: string | null;
  headlineFa: string | null;
  bio: string | null;
  bioFa: string | null;
  specialties: string[];
  dialects: string[];
  /** keys of `APPROACHES`; older API responses may omit it */
  approaches?: string[];
  sessionPriceCents: number;
  currency: string;
  timezone: string;
  score: number;
  sharedConcerns: string[];
};

/** `GET /api/v1/matches`. */
export type MatchesResponse = {
  matches: MatchCandidate[];
  /** approved therapists outside the match who have open time; listed last */
  others?: MatchCandidate[];
  selectedTherapistId: string | null;
  introMode: "intro" | "full";
};
