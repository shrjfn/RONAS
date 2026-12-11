export type LegalSection = {
  heading: string;
  /** paragraphs, in order */
  body?: string[];
  /** a bullet list after the paragraphs */
  items?: string[];
  /** a table of rows after the list */
  table?: { head: string[]; rows: string[][] };
};

export type LegalDoc = {
  title: string;
  lede: string;
  sections: LegalSection[];
};

export type LegalSlug = "privacy" | "terms" | "imprint" | "contact";
