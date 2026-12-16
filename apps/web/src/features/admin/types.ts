import type { GatewayId } from "@/features/payments/types";

/** The write-only settings. The API never returns a value, only whether one is set. */
export const SECRET_KEYS = [
  "gateways.stripe.secret_key",
  "gateways.stripe.webhook_secret",
  "gateways.paypal.client_secret",
  "gateways.paypal.webhook_id",
] as const;
export type SecretKey = (typeof SECRET_KEYS)[number];

export type SecretSource = "settings" | "env" | "";

/** `GET /api/v1/admin/settings` (roadmap section 8.1). */
export type AdminSettingsView = {
  settings: {
    "gateways.stripe.enabled": boolean;
    "gateways.paypal.enabled": boolean;
    "gateways.manual.enabled": boolean;
    "gateways.default": GatewayId;
    "gateways.paypal.client_id": string;
    "gateways.paypal.env": "sandbox" | "live";
    "payments.manual_email": string;
    "payments.manual_details": string;
  };
  secretSet: Record<SecretKey, boolean>;
  secretSource: Record<SecretKey, SecretSource>;
  /** PayPal-collected money the platform holds for therapists, per currency */
  owed: { currency: string; cents: number }[];
  /** Enabled gateways running on test or sandbox credentials (no real money) */
  testMode: GatewayId[];
};

/** `GET /api/v1/admin/overview` ? counts only, nothing personal or clinical. */
export type AdminOverview = {
  accounts: {
    clients: number;
    therapists: number;
    staff: number;
    newLast7Days: number;
    newLast30Days: number;
  };
  therapists: {
    pending: number;
    inReview: number;
    approved: number;
    rejected: number;
    /** pending + in review: the decisions still open */
    awaiting: number;
    /** approved therapists who have not connected payouts */
    payoutsNotSet: number;
  };
  bookings: {
    upcomingConfirmed: number;
    next7Days: number;
    completed30Days: number;
    cancelled30Days: number;
  };
  care: {
    threads: number;
    awaitingReply: number;
    openReports: number;
    crisisFlagged30d: number;
    openSafety: number;
  };
  billing: {
    activeGiftCodes: number;
    activeSubscriptions: number;
    payoutsOwed: number;
    /** refunded or disputed with the provider while the session stands, or a payout held */
    paymentIssues: number;
    /** upcoming sessions waiting for a bank transfer */
    awaitingTransfer: number;
  };
};

export type AdminPlanView = {
  id: string;
  key: string;
  type: "plan" | "package" | "session";
  name: string;
  nameFa: string;
  description: string;
  descriptionFa: string;
  priceCents: number;
  currency: string;
  interval: string | null;
  sessionsCount: number;
  discountBps: number;
  validityDays: number;
  active: boolean;
  stripeProductId: string | null;
  stripePriceId: string | null;
  stripeSyncedAt: string | null;
  createdAt: string;
  updatedAt: string;
};

export type AdminPricingView = {
  plans: AdminPlanView[];
  packages: AdminPlanView[];
  rates: AdminPlanView[];
  sessionPriceCents: number;
  currency: string;
  platformFeeBps: number;
  tierDiscounts: Record<string, number>;
  tierMaxPrices: Record<string, number>;
  stripeConfigured: boolean;
};

export type PublicPlan = {
  id: string;
  key: string;
  type: string;
  name: string;
  nameFa: string;
  description: string;
  descriptionFa: string;
  priceCents: number;
  currency: string;
  interval: string | null;
  sessionsCount: number;
  discountBps: number;
  validityDays: number;
  stripePriceId?: string;
  stripeProductId?: string;
};

export type PublicPricing = {
  plans: PublicPlan[];
  packages: PublicPlan[];
  sessionPriceCents: number;
  currency: string;
  tierDiscounts: Record<string, number>;
  tierMaxPrices: Record<string, number>;
};

