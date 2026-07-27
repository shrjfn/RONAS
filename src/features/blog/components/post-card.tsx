import { useTranslations } from "next-intl";
import { Link } from "@/i18n/navigation";
import { IconArrow } from "@/components/icons";
import type { Locale } from "@/i18n/routing";
import type { ResolvedPost } from "../queries";
import { PostCover } from "./post-cover";
import { PostMeta } from "./post-meta";

/*
  Two shapes for the same card. `feature` is used once, at the top of the index,
  and turns horizontal from `lg` up; `default` is the grid card. Both wrap the
  whole tile in a single link so there is one tab stop per post and the entire
  surface is clickable.
*/
export function PostCard({
  post,
  locale,
  variant = "default",
}: {
  post: ResolvedPost;
  locale: Locale;
  variant?: "default" | "feature";
}) {
  const t = useTranslations("Blog");
  const feature = variant === "feature";

  return (
    <article className="card card-hover group h-full">
      <Link
        href={`/blog/${post.slug}`}
        className={`flex h-full overflow-hidden rounded-card ${
          feature ? "flex-col lg:flex-row" : "flex-col"
        }`}
      >
        <div className={`overflow-hidden ${feature ? "lg:w-[46%] lg:shrink-0" : ""}`}>
          <PostCover
            motif={post.cover.motif}
            tone={post.cover.tone}
            className={`w-full transition-transform duration-700 ease-out motion-safe:group-hover:scale-105 ${
              feature ? "h-52 sm:h-64 lg:h-full lg:min-h-[21rem]" : "h-44"
            }`}
          />
        </div>

        <div className={`flex flex-1 flex-col ${feature ? "p-8 sm:p-10" : "p-7"}`}>
          <div className="flex flex-wrap items-center gap-3">
            <span className="eyebrow text-[0.7rem]">{t(`categories.${post.category}`)}</span>
            {feature ? <span className="badge-gold">{t("latest")}</span> : null}
          </div>

          <h3
            className={`display mt-3 text-balance transition-colors duration-300 group-hover:text-brand-deep ${
              feature ? "text-3xl sm:text-4xl" : "text-2xl"
            }`}
          >
            {post.title}
          </h3>

          <p
            className={`mt-3 flex-1 leading-relaxed text-mist ${
              feature ? "text-base" : "text-sm"
            }`}
          >
            {post.excerpt}
          </p>

          <div className="mt-6 flex flex-wrap items-center justify-between gap-3 border-t border-line pt-4">
            <PostMeta
              publishedAt={post.publishedAt}
              readingMinutes={post.readingMinutes}
              locale={locale}
            />
            <span
              aria-hidden
              className="flex items-center gap-1.5 text-sm font-medium text-brand-deep"
            >
              {t("readMore")}
              <IconArrow
                direction="end"
                size={15}
                className="rtl:-scale-x-100 transition-opacity duration-300 opacity-60 group-hover:opacity-100"
              />
            </span>
          </div>
        </div>
      </Link>
    </article>
  );
}
