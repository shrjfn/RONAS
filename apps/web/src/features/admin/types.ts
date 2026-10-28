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
    "payments.manual_whatsapp": string;
    "payments.manual_details": string;
  };
  secretSet: Record<SecretKey, boolean>;
  secretSource: Record<SecretKey, SecretSource>;
  /** PayPal-collected money the platform holds for therapists, per currency */
  owed: { currency: string; cents: number }[];
};
