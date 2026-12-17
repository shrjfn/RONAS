/**
 * Every enum value an admin screen shows, by group (audit F-27). The values
 * mirror the API's CHECK constraints and model comments; each has a label at
 * `Admin.enum.<group>.<value>` in both catalogs (`enum-labels.test.ts`).
 */
export const ADMIN_ENUMS = {
  bookingStatus: [
    "pending",
    "confirmed",
    "completed",
    "cancelled_by_client",
    "cancelled_by_therapist",
    "cancelled_by_admin",
  ],
  paymentStatus: ["unpaid", "paid", "covered", "refunded", "disputed"],
  payoutState: ["none", "owed", "paid", "held"],
  paymentProvider: ["stripe", "paypal", "manual", "none"],
  format: ["video", "audio", "chat"],
  role: ["client", "therapist", "admin", "super_admin"],
  calendarType: ["booking", "time_off", "busy_block"],
  contractStatus: ["active", "paused", "archived"],
  voucherStatus: ["active", "exhausted", "voided"],
  calendarStatus: [
    "pending",
    "confirmed",
    "completed",
    "cancelled_by_client",
    "cancelled_by_therapist",
    "cancelled_by_admin",
    "blocked",
  ],
} as const;

export type AdminEnumGroup = keyof typeof ADMIN_ENUMS;

type Translator = ((key: string) => string) & { has: (key: string) => boolean };

/**
 * The label for an enum value, given `useTranslations("Admin")` or
 * `getTranslations("Admin")`. A value the catalog does not know yet shows as
 * is rather than as a broken key.
 */
export function enumLabel(t: Translator, group: AdminEnumGroup, value: string): string {
  const key = `enum.${group}.${value}`;
  return t.has(key) ? t(key) : value;
}
