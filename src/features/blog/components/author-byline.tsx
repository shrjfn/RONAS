import Image from "next/image";
import { useTranslations } from "next-intl";
import { AUTHORS, type PostAuthor } from "../content/types";

/*
  Authors are the therapists already on the landing page, so their names and
  titles are read from `Landing.therapists.people.*` rather than duplicated into
  the blog catalogue — a name should be translated in exactly one place.
*/
export function AuthorByline({
  author,
  size = "sm",
  className = "",
}: {
  author: PostAuthor;
  size?: "sm" | "lg";
  className?: string;
}) {
  const t = useTranslations("Landing.therapists.people");
  const { messageKey, portrait } = AUTHORS[author];
  const large = size === "lg";

  return (
    <div className={`flex items-center gap-3.5 ${className}`}>
      <div
        className={`relative shrink-0 overflow-hidden rounded-full border border-line ${
          large ? "h-14 w-14" : "h-10 w-10"
        }`}
      >
        <Image
          src={portrait}
          alt={t(`${messageKey}.imageAlt`)}
          fill
          sizes={large ? "56px" : "40px"}
          className="object-cover object-top"
        />
      </div>
      <div className="min-w-0">
        <p className={`font-medium text-ink ${large ? "text-base" : "text-sm"}`}>
          {t(`${messageKey}.name`)}
        </p>
        <p className={`text-mist ${large ? "text-sm" : "text-xs"}`}>{t(`${messageKey}.title`)}</p>
      </div>
    </div>
  );
}

/** The fuller card that closes an article. */
export function AuthorCard({ author }: { author: PostAuthor }) {
  const t = useTranslations("Landing.therapists.people");
  const tBlog = useTranslations("Blog");
  const { messageKey } = AUTHORS[author];

  return (
    <aside className="card p-7 sm:p-8">
      <p className="eyebrow">{tBlog("writtenBy")}</p>
      <AuthorByline author={author} size="lg" className="mt-4" />
      <p className="mt-5 text-sm leading-relaxed text-mist">
        {t(`${messageKey}.focus`)} · {t(`${messageKey}.location`)} · {t(`${messageKey}.languages`)}
      </p>
      <p className="pull-quote mt-4 text-base leading-relaxed text-ink">
        {t(`${messageKey}.quote`)}
      </p>
    </aside>
  );
}
