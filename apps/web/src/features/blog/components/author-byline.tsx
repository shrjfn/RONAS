import { useTranslations } from "next-intl";
import type { PostAuthor } from "../content/types";

/*
  Every article is by the RONAS editorial team, so the byline is the team's
  monogram and name. The author prop stays so a vetted clinician can be added
  later without touching the pages that render it.
*/
export function AuthorByline({
  size = "sm",
  className = "",
}: {
  author: PostAuthor;
  size?: "sm" | "lg";
  className?: string;
}) {
  const t = useTranslations("Blog.author");
  const large = size === "lg";

  return (
    <div className={`flex items-center gap-3.5 ${className}`}>
      <div
        aria-hidden
        className={`display flex shrink-0 items-center justify-center rounded-full border border-line bg-brand-tint text-brand-deep ${
          large ? "h-14 w-14 text-xl" : "h-10 w-10 text-base"
        }`}
      >
        {t("monogram")}
      </div>
      <div className="min-w-0">
        <p className={`font-medium text-ink ${large ? "text-base" : "text-sm"}`}>{t("name")}</p>
        <p className={`text-mist ${large ? "text-sm" : "text-xs"}`}>{t("title")}</p>
      </div>
    </div>
  );
}

/** The fuller card that closes an article, with the general-information note. */
export function AuthorCard({ author }: { author: PostAuthor }) {
  const t = useTranslations("Blog.author");
  const tBlog = useTranslations("Blog");

  return (
    <aside className="card p-7 sm:p-8">
      <p className="eyebrow">{tBlog("writtenBy")}</p>
      <AuthorByline author={author} size="lg" className="mt-4" />
      <p className="mt-5 text-sm leading-relaxed text-mist">{t("note")}</p>
    </aside>
  );
}
