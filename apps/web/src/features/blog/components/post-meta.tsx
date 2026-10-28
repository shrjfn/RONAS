import { useFormatter, useTranslations } from "next-intl";
import type { Locale } from "@/i18n/routing";
import { formatPostDate } from "../queries";

/**
 * Date · reading time, with a hairline dot between them. Both values are
 * localised: Persian gets the Jalali calendar and Persian digits from ICU.
 */
export function PostMeta({
  publishedAt,
  readingMinutes,
  locale,
  className = "",
}: {
  publishedAt: string;
  readingMinutes: number;
  locale: Locale;
  className?: string;
}) {
  const t = useTranslations("Blog");
  const format = useFormatter();

  return (
    <p className={`flex flex-wrap items-center gap-x-2.5 gap-y-1 text-xs text-mist ${className}`}>
      <time dateTime={publishedAt}>{formatPostDate(publishedAt, locale)}</time>
      <span aria-hidden className="h-1 w-1 shrink-0 rounded-full bg-line-strong" />
      <span>{t("readingTime", { minutes: format.number(readingMinutes) })}</span>
    </p>
  );
}
