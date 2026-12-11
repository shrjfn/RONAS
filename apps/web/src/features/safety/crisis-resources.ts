/**
 * Emergency numbers and crisis lines by country (audit F-01).
 *
 * CLINICAL SIGN-OFF REQUIRED: every number here must be checked by the
 * clinical lead before launch and re-checked on a schedule. The list covers
 * the diaspora's main countries; anywhere else gets the fallback, which points
 * to the local emergency number and an international directory.
 *
 * Service names are proper names and stay untranslated; what each line offers
 * is a message key under `Safety.resources.notes`.
 */

export type CrisisLine = {
  name: string;
  /** shown as written */
  display: string;
  /** dialled: digits only, with a leading + for international form */
  tel: string;
  /** a note key: what the line offers */
  note: "free247" | "callOrText";
};

export type CountryResources = {
  /** ISO 3166-1 alpha-2 */
  code: string;
  emergency: string;
  lines: CrisisLine[];
};

export const COUNTRY_RESOURCES: CountryResources[] = [
  {
    code: "DE",
    emergency: "112",
    lines: [
      { name: "TelefonSeelsorge", display: "0800 111 0 111", tel: "08001110111", note: "free247" },
      { name: "TelefonSeelsorge", display: "0800 111 0 222", tel: "08001110222", note: "free247" },
    ],
  },
  {
    code: "GB",
    emergency: "999",
    lines: [{ name: "Samaritans", display: "116 123", tel: "116123", note: "free247" }],
  },
  {
    code: "US",
    emergency: "911",
    lines: [{ name: "988 Suicide & Crisis Lifeline", display: "988", tel: "988", note: "callOrText" }],
  },
  {
    code: "CA",
    emergency: "911",
    lines: [{ name: "9-8-8 Suicide Crisis Helpline", display: "988", tel: "988", note: "callOrText" }],
  },
  {
    code: "NL",
    emergency: "112",
    lines: [{ name: "113 Zelfmoordpreventie", display: "0800 0113", tel: "08000113", note: "free247" }],
  },
  {
    code: "SE",
    emergency: "112",
    lines: [{ name: "Mind Självmordslinjen", display: "90101", tel: "90101", note: "free247" }],
  },
  {
    code: "FR",
    emergency: "112",
    lines: [{ name: "3114", display: "3114", tel: "3114", note: "free247" }],
  },
  {
    code: "AT",
    emergency: "112",
    lines: [{ name: "TelefonSeelsorge", display: "142", tel: "142", note: "free247" }],
  },
  {
    code: "AU",
    emergency: "000",
    lines: [{ name: "Lifeline", display: "13 11 14", tel: "131114", note: "free247" }],
  },
];

/** The international directory shown when no country matches. */
export const HELPLINE_DIRECTORY = "https://findahelpline.com";

const ZONE_COUNTRY: Record<string, string> = {
  "Europe/Berlin": "DE",
  "Europe/Busingen": "DE",
  "Europe/London": "GB",
  "Europe/Belfast": "GB",
  "Europe/Amsterdam": "NL",
  "Europe/Stockholm": "SE",
  "Europe/Paris": "FR",
  "Europe/Vienna": "AT",
};

/** The country a time zone most likely means, or null when it is not one we list. */
export function countryForZone(zone: string | undefined | null): string | null {
  if (!zone) return null;
  if (ZONE_COUNTRY[zone]) return ZONE_COUNTRY[zone];
  if (zone.startsWith("Australia/")) return "AU";
  const usZones = ["America/New_York", "America/Chicago", "America/Denver", "America/Phoenix", "America/Los_Angeles",
    "America/Anchorage", "Pacific/Honolulu", "America/Detroit", "America/Boise", "America/Indiana/Indianapolis",
    "America/Kentucky/Louisville"];
  if (usZones.includes(zone)) return "US";
  const caZones = ["America/Toronto", "America/Vancouver", "America/Edmonton", "America/Winnipeg", "America/Halifax",
    "America/St_Johns", "America/Regina", "America/Montreal", "America/Moncton", "America/Whitehorse"];
  if (caZones.includes(zone)) return "CA";
  return null;
}

export function resourcesFor(code: string | null): CountryResources | null {
  return COUNTRY_RESOURCES.find((c) => c.code === code) ?? null;
}
