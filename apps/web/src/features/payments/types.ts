/** Shapes the payment endpoints return. Money is integer minor units. */

export const GATEWAY_IDS = ["stripe", "paypal", "manual"] as const;
export type GatewayId = (typeof GATEWAY_IDS)[number];

export type ManualChannels = {
  email: string;
  details: string | null;
};

/** `GET /api/v1/billing/gateways`, and `gateways` on `GET /api/v1/billing`. */
export type Gateways = {
  enabled: GatewayId[];
  default: GatewayId | null;
  manual?: ManualChannels;
};

export type SubscriptionRow = {
  id: string;
  plan: string;
  status: string;
  sessionsPerPeriod: number;
  priceCents: number;
  currency: string;
  currentPeriodStart: string;
  currentPeriodEnd: string;
};

export type PackageCredit = {
  id: string;
  sessionsTotal: number;
  used: number;
  remaining: number;
  sessionPriceCents: number;
  currency: string;
  expiresAt: string;
};

export type SessionModelState = {
  subscriptionRemaining: number;
  packageRemaining: number;
  creditSource: "subscription" | "package" | null;
  singlePriceCents: number;
  packageUnitPriceCents: number;
  packageTotalCents: number;
  sessionsPerPackage: number;
  packageValidityDays?: number;
  subscriptionPriceCents: number;
  sessionsPerPeriod?: number;
  currency: string;
  deliveredSessions: number;
  planReady: boolean;
  autoRenewOptIn: boolean;
  hasSubscription: boolean;
};

/** `GET /api/v1/billing`. */
export type Billing = {
  subscription: SubscriptionRow | null;
  credits: { used: number; remaining: number } | null;
  packages: { packages: PackageCredit[]; remaining: number; next: PackageCredit | null };
  autoRenew: { optedIn: boolean; activatedAt: string | null };
  model: SessionModelState | null;
  gateways: Gateways;
};

export type GiftPreview = {
  code: string;
  creditCents: number;
  chargeCents: number;
  currency: string;
};

/** The gateway a person can pick when a checkout is needed. Never `dev`. */
export function isGatewayId(value: string): value is GatewayId {
  return (GATEWAY_IDS as readonly string[]).includes(value);
}

/** GET /api/v1/billing/manual-payment and GET /api/v1/bookings/{id}/manual-payment. */
export type ManualQuote = {
  kind: "general" | "plan" | "session" | "package";
  reference: string;
  /** null for a general quote with no amount */
  amountCents: number | null;
  currency: string;
  itemKey: "itemGeneral" | "itemPlan" | "itemSession" | "itemPackage";
  email: string;
  /** the bank details clients pay to; null when the operator has not set them */
  details: string | null;
  /** an email draft carrying the reference, for questions */
  mailto: string;
  /** RFC3339 UTC: when a bank transfer for a session must arrive (session quotes only) */
  payBy?: string;
};
