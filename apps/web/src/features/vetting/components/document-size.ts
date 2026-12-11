/** A file size for people, in the page's language. */
export function formatSize(bytes: number, locale: string): string {
  const fmt = new Intl.NumberFormat(locale, { maximumFractionDigits: 1 });
  if (bytes < 1024 * 1024) return `${fmt.format(Math.max(1, Math.round(bytes / 1024)))} KB`;
  return `${fmt.format(bytes / (1024 * 1024))} MB`;
}
