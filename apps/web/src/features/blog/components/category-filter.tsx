import { useFormatter, useTranslations } from "next-intl";
import { Link } from "@/i18n/navigation";
import type { PostCategory } from "../content/types";
import { CATEGORIES, categoryCounts } from "../queries";

/*
  Filtering is a set of links carrying `?category=`, not client state. It costs
  nothing in JavaScript, every filtered view is a shareable URL that search
  engines can crawl, and it keeps working before hydration — which on an index
  page of static articles is the whole point.
*/
export function CategoryFilter({ active }: { active?: PostCategory }) {
  const t = useTranslations("Blog");
  const format = useFormatter();
  const counts = categoryCounts();
  const total = CATEGORIES.reduce((sum, key) => sum + counts[key], 0);

  const options: { key: PostCategory | null; label: string; count: number }[] = [
    { key: null, label: t("allPosts"), count: total },
    ...CATEGORIES.map((key) => ({ key, label: t(`categories.${key}`), count: counts[key] })),
  ];

  return (
    <nav aria-label={t("filterLabel")}>
      <ul className="flex flex-wrap items-center justify-center gap-2.5">
        {options.map(({ key, label, count }) => {
          const selected = key === (active ?? null);
          return (
            <li key={key ?? "all"}>
              <Link
                href={key ? { pathname: "/blog", query: { category: key } } : "/blog"}
                aria-current={selected ? "page" : undefined}
                className={`inline-flex items-center gap-2 rounded-btn border px-4 py-2 text-sm font-medium transition-colors duration-200 ${
                  selected
                    ? "border-brand bg-brand text-on-brand"
                    : "border-line bg-surface text-mist hover:border-line-strong hover:text-ink"
                }`}
              >
                {label}
                <span className={selected ? "text-white/70" : "text-mist/70"}>
                  {format.number(count)}
                </span>
              </Link>
            </li>
          );
        })}
      </ul>
    </nav>
  );
}
