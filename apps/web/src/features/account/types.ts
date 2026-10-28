import type { BudgetTier, Concern, Dialect } from "@/features/onboarding/constants";

/** `GET /api/v1/auth/session` user, also `user` on `GET /api/v1/me`. */
export type SessionUser = {
  id: string;
  name: string;
  email: string;
  role: "client" | "therapist" | "admin" | "super_admin";
  image?: string | null;
  twoFactorEnabled: boolean;
};

/** Client profile as `GET /api/v1/me` returns it (no note, no ciphertext). */
export type ClientProfile = {
  id: string;
  concerns: Concern[];
  preferredDialect: Dialect;
  budgetTier: BudgetTier;
  timezone: string;
  preferredLocale: "fa" | "en";
  intakeCrisisFlagged: boolean;
  introOfferAnsweredAt: string | null;
  introSessionOptIn: boolean;
  shareProgressWithTherapist: boolean;
  autoRenewOptIn: boolean;
  autoSubscriptionActivatedAt: string | null;
  selectedTherapistId: string | null;
};

/** `GET /api/v1/me/intake`: the client profile plus the owner's decrypted note. */
export type ClientIntake = ClientProfile & { note: string | null };

/** The owner's therapist profile (no Stripe account id). */
export type TherapistProfile = {
  id: string;
  headline: string | null;
  bio: string | null;
  nameFa: string | null;
  headlineFa: string | null;
  bioFa: string | null;
  specialties: Concern[];
  dialects: Dialect[];
  licenseCountry: string | null;
  licenseRegion: string | null;
  licenseNumber: string | null;
  sessionPriceCents: number;
  currency: string;
  timezone: string;
  payoutsEnabled: boolean;
  vettingStatus: "pending" | "in_review" | "approved" | "rejected";
  vettingCredentials: "pending" | "passed" | "failed";
  vettingCulturalReview: "pending" | "passed" | "failed";
  vettingTrialSessions: "pending" | "passed" | "failed";
  cancellationWindowHours: number;
};

/** Account fields the session user does not carry. */
export type AccountDetails = {
  name: string;
  email: string;
  emailVerified: boolean;
  phone: string | null;
  image: string | null;
  twoFactorEnabled: boolean;
  createdAt: string;
};

export type AccountContext =
  | { user: SessionUser; account: AccountDetails; role: "client"; profile: ClientProfile }
  | { user: SessionUser; account: AccountDetails; role: "therapist"; profile: TherapistProfile }
  /** signed in, but the intake or practice profile does not exist yet */
  | { user: SessionUser; account: AccountDetails; role: "onboarding"; profile: null }
  /** staff: no profile, nothing to onboard — they live in the admin area */
  | { user: SessionUser; account: AccountDetails; role: "admin"; profile: null };
