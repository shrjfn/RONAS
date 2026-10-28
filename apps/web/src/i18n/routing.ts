import { defineRouting } from "next-intl/routing";

export const routing = defineRouting({
  locales: ["fa", "en"],
  defaultLocale: "fa",
  localeDetection: false,
});

export type Locale = (typeof routing.locales)[number];
