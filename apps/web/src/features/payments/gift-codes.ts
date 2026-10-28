/**
 * Gift code display helpers. Codes are issued, priced and redeemed by the API;
 * the browser only formats what the admin typed or the API returned. A code is
 * a bearer credential: never log it.
 */

export const GIFT_CODE_GROUP_SIZE = 4;
export const GIFT_CODE_GROUPS = 3;
export const GIFT_CODE_LENGTH = GIFT_CODE_GROUP_SIZE * GIFT_CODE_GROUPS;

const PERSIAN_DIGITS = "۰۱۲۳۴۵۶۷۸۹";
const ARABIC_DIGITS = "٠١٢٣٤٥٦٧٨٩";

/**
 * Canonical form of whatever the client typed: Persian/Arabic-Indic digits
 * folded to ASCII, letters upper-cased, separators and spaces dropped. This
 * is the form stored in the database, so lookups are exact-match.
 */
export function normalizeGiftCode(raw: string): string {
  let out = "";
  for (const char of raw) {
    const fa = PERSIAN_DIGITS.indexOf(char);
    const ar = ARABIC_DIGITS.indexOf(char);
    const ascii = fa >= 0 ? String(fa) : ar >= 0 ? String(ar) : char.toUpperCase();
    if (ascii >= "A" && ascii <= "Z") out += ascii;
    else if (ascii >= "0" && ascii <= "9") out += ascii;
  }
  return out;
}

/** Display form, grouped in fours ("ABCD-EFGH-JKMN"). Always rendered LTR. */
export function formatGiftCode(code: string): string {
  const normalized = normalizeGiftCode(code);
  const groups: string[] = [];
  for (let i = 0; i < normalized.length; i += GIFT_CODE_GROUP_SIZE) {
    groups.push(normalized.slice(i, i + GIFT_CODE_GROUP_SIZE));
  }
  return groups.join("-");
}
