"use client";

import { useTranslations } from "next-intl";
import type { GatewayId, Gateways } from "../types";

/** The gateway to start with: the admin default when it is enabled, else the first enabled one. */
export function initialGateway(gateways: Gateways): GatewayId | null {
  if (gateways.default && gateways.enabled.includes(gateways.default)) return gateways.default;
  return gateways.enabled[0] ?? null;
}

/**
 * Lets the person choose how to pay. Every enabled gateway is offered, not only
 * Stripe. With a single gateway there is nothing to choose, so nothing renders;
 * the caller still sends that gateway. With none enabled (local dev) the API
 * confirms without a charge and the caller sends no gateway at all.
 */
export function GatewayPicker({
  gateways,
  value,
  onChange,
  disabled = false,
  className = "mt-8",
}: {
  gateways: Gateways;
  value: GatewayId | null;
  onChange: (next: GatewayId) => void;
  disabled?: boolean;
  /** spacing above the legend; defaults to a section gap */
  className?: string;
}) {
  const t = useTranslations("Payments");

  if (gateways.enabled.length < 2) return null;

  return (
    <fieldset className={className}>
      <legend className="text-sm font-semibold">{t("gatewayLegend")}</legend>
      <div className="mt-3 flex flex-wrap gap-2">
        {gateways.enabled.map((id) => (
          <button
            key={id}
            type="button"
            aria-pressed={value === id}
            disabled={disabled}
            onClick={() => onChange(id)}
            className={`rounded-full px-4 py-2 text-sm font-medium ring-1 transition active:scale-[0.98] disabled:opacity-50 ${
              value === id
                ? "bg-brand text-on-brand ring-brand"
                : "bg-surface ring-line hover:bg-canvas"
            }`}
          >
            {t(`gateway.${id}`)}
          </button>
        ))}
      </div>
    </fieldset>
  );
}
