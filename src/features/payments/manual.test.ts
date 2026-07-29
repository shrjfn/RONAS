import { afterEach, describe, expect, it } from "vitest";
import {
  mailtoHref,
  manualPaymentChannels,
  normalizeWhatsAppNumber,
  paymentReference,
  whatsappHref,
} from "./manual";

describe("paymentReference", () => {
  it("is stable and kind-tagged for a given id", () => {
    const id = "9f3c1b2a-4d5e-6f70-8192-a3b4c5d6e7f8";
    expect(paymentReference("session", id)).toBe("RNS-S-9F3C1B");
    // a package is its own kind: it is paid for once, for four sessions
    expect(paymentReference("package", id)).toBe("RNS-PK-9F3C1B");
    expect(paymentReference("plan", id)).toBe("RNS-P-9F3C1B");
    expect(paymentReference("general", id)).toBe("RNS-G-9F3C1B");
    expect(paymentReference("session", id)).toBe(paymentReference("session", id));
  });

  it("keeps a fixed shape for short or punctuated ids", () => {
    expect(paymentReference("plan", "ab-1")).toBe("RNS-P-AB1000");
    expect(paymentReference("plan", "")).toBe("RNS-P-000000");
  });
});

describe("normalizeWhatsAppNumber", () => {
  it("accepts the international forms and strips formatting", () => {
    expect(normalizeWhatsAppNumber("+44 7700 900123")).toBe("447700900123");
    expect(normalizeWhatsAppNumber("0044-7700-900123")).toBe("447700900123");
    expect(normalizeWhatsAppNumber(" 447700900123 ")).toBe("447700900123");
  });

  it("rejects anything outside E.164 length rather than guessing", () => {
    expect(normalizeWhatsAppNumber("12345")).toBeNull();
    expect(normalizeWhatsAppNumber("1234567890123456")).toBeNull();
    expect(normalizeWhatsAppNumber("not a number")).toBeNull();
  });
});

describe("manualPaymentChannels", () => {
  const original = { ...process.env };
  afterEach(() => {
    process.env.MANUAL_PAYMENT_EMAIL = original.MANUAL_PAYMENT_EMAIL;
    process.env.MANUAL_PAYMENT_WHATSAPP = original.MANUAL_PAYMENT_WHATSAPP;
    process.env.MANUAL_PAYMENT_DETAILS = original.MANUAL_PAYMENT_DETAILS;
  });

  // Both buttons always render, so an unset channel falls back to a placeholder
  // rather than disappearing; only `details` (free text, no button) goes null.
  it("degrades unset or malformed contact channels to the placeholders", () => {
    delete process.env.MANUAL_PAYMENT_EMAIL;
    delete process.env.MANUAL_PAYMENT_DETAILS;
    process.env.MANUAL_PAYMENT_WHATSAPP = "  ";
    expect(manualPaymentChannels()).toEqual({
      email: "pay@ronas.care",
      whatsapp: "447700900123",
      details: null,
    });

    process.env.MANUAL_PAYMENT_EMAIL = "pay-at-ronas";
    expect(manualPaymentChannels().email).toBe("pay@ronas.care");
  });

  it("reads a configured pair", () => {
    process.env.MANUAL_PAYMENT_EMAIL = " pay@ronas.care ";
    process.env.MANUAL_PAYMENT_WHATSAPP = "+44 7700 900123";
    process.env.MANUAL_PAYMENT_DETAILS = "IBAN DE00 0000";
    expect(manualPaymentChannels()).toEqual({
      email: "pay@ronas.care",
      whatsapp: "447700900123",
      details: "IBAN DE00 0000",
    });
  });
});

describe("message links", () => {
  it("encodes spaces and newlines the way mail clients expect", () => {
    const href = mailtoHref({
      email: "pay@ronas.care",
      subject: "Manual payment RNS-S-9F3C1B",
      body: "Reference: RNS-S-9F3C1B\nAmount: $80",
    });
    expect(href.startsWith("mailto:pay@ronas.care?")).toBe(true);
    expect(href).toContain("subject=Manual%20payment%20RNS-S-9F3C1B");
    expect(href).toContain("%0A");
    expect(href).not.toContain("+");
  });

  it("keeps a literal plus in the body", () => {
    expect(mailtoHref({ email: "a@b.co", subject: "s", body: "+44" })).toContain("body=%2B44");
  });

  it("builds a wa.me draft", () => {
    const href = whatsappHref({ phone: "447700900123", text: "Reference: RNS-P-9F3C1B" });
    expect(href).toBe("https://wa.me/447700900123?text=Reference%3A%20RNS-P-9F3C1B");
  });
});
