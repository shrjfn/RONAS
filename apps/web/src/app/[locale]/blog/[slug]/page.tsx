import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { getTranslations, setRequestLocale } from "next-intl/server";
import { Link } from "@/i18n/navigation";
import type { Locale } from "@/i18n/routing";
import { routing } from "@/i18n/routing";
import { SiteHeader } from "@/components/site-header";
import { SiteFooter } from "@/components/site-footer";
import { getSessionUser } from "@/lib/session";
import { RevealSection } from "@/components/motion/reveal-section";
import { IconArrow } from "@/components/icons";
import { AuthorByline, AuthorCard } from "@/features/blog/components/author-byline";
import { PostBody } from "@/features/blog/components/post-body";
import { PostCard } from "@/features/blog/components/post-card";
import { PostCover } from "@/features/blog/components/post-cover";
import { PostMeta } from "@/features/blog/components/post-meta";
import { ReadingProgress } from "@/features/blog/components/reading-progress";
import { getPost, listSlugs, relatedPosts } from "@/features/blog/queries";

type ArticleProps = { params: Promise<{ locale: Locale; slug: string }> };

export function generateStaticParams() {
  return routing.locales.flatMap((locale) =>
    listSlugs().map((slug) => ({ locale, slug }))
  );
}

export async function generateMetadata({ params }: ArticleProps): Promise<Metadata> {
  const { locale, slug } = await params;
  const post = getPost(slug, locale);
  if (!post) return {};

  return {
    title: `${post.title} — RONAS`,
    description: post.excerpt,
    alternates: {
      canonical: `/${locale}/blog/${slug}`,
      languages: Object.fromEntries(routing.locales.map((l) => [l, `/${l}/blog/${slug}`])),
    },
    openGraph: {
      type: "article",
      title: post.title,
      description: post.excerpt,
      publishedTime: post.publishedAt,
      locale,
    },
  };
}

export default async function ArticlePage({ params }: ArticleProps) {
  const { locale, slug } = await params;
  setRequestLocale(locale);

  const post = getPost(slug, locale);
  if (!post) notFound();

  const t = await getTranslations("Blog");
  const tLanding = await getTranslations("Landing");
  const [related, user] = await Promise.all([
    relatedPosts(slug, locale),
    getSessionUser(),
  ]);

  return (
    <>
      <ReadingProgress />
      <SiteHeader locale={locale} variant="solid" user={user} />

      <main className="pt-20 lg:pt-24">
        <article>
          {/* Header: type only, on the cream ground. The cover follows it rather
              than sitting behind it, so the headline never fights the artwork. */}
          <header className="bg-canvas pb-10 pt-14 sm:pt-16">
            <div className="mx-auto w-full max-w-3xl px-5 sm:px-6">
              <Link
                href="/blog"
                className="inline-flex items-center gap-2 text-sm font-medium text-mist transition-colors hover:text-ink"
              >
                <IconArrow direction="start" size={16} className="rtl:-scale-x-100" />
                {t("backToIndex")}
              </Link>

              <p className="mt-8">
                <Link
                  href={{ pathname: "/blog", query: { category: post.category } }}
                  className="eyebrow transition-colors hover:text-ink"
                >
                  {t(`categories.${post.category}`)}
                </Link>
              </p>

              <h1 className="display mt-3 text-balance text-[2.25rem] leading-[1.15] sm:text-5xl">
                {post.title}
              </h1>

              <p className="mt-6 text-lg leading-relaxed text-mist">{post.excerpt}</p>

              <div className="mt-8 flex flex-wrap items-center justify-between gap-4 border-t border-line pt-6">
                <AuthorByline author={post.author} />
                <PostMeta
                  publishedAt={post.publishedAt}
                  readingMinutes={post.readingMinutes}
                  locale={locale}
                />
              </div>
            </div>
          </header>

          <div className="bg-canvas">
            <div className="mx-auto w-full max-w-4xl px-5 sm:px-6">
              <PostCover
                motif={post.cover.motif}
                tone={post.cover.tone}
                className="h-48 w-full rounded-card sm:h-64"
              />
            </div>
          </div>

          <div className="bg-canvas pb-20 pt-14 sm:pb-24">
            <div className="mx-auto w-full max-w-3xl px-5 sm:px-6">
              <PostBody body={post.body} />

              {/*
                Every article carries the same standing note. RONAS is not a
                crisis service and reading is not treatment — on a mental health
                site that has to be said on the page itself, not only in the
                footer.
              */}
              <aside className="mt-14 rounded-card border border-line bg-surface p-6 sm:p-7">
                <p className="text-sm font-semibold text-ink">{t("disclaimerTitle")}</p>
                <p className="mt-2 text-sm leading-relaxed text-mist">{t("disclaimerBody")}</p>
                <p className="mt-3 text-sm leading-relaxed text-mist">
                  {tLanding("crisisNotice")}
                </p>
              </aside>

              <div className="mt-10">
                <AuthorCard author={post.author} />
              </div>
            </div>
          </div>
        </article>

        {related.length > 0 ? (
          <section className="bg-surface py-20 sm:py-24">
            <div className="mx-auto w-full max-w-6xl px-5 sm:px-6">
              <RevealSection className="mb-10">
                <span className="eyebrow">{t("relatedEyebrow")}</span>
                <h2 className="display mt-3 text-3xl">{t("relatedHeading")}</h2>
              </RevealSection>

              <div className="grid gap-6 sm:grid-cols-2 lg:grid-cols-3">
                {related.map((item, i) => (
                  <RevealSection key={item.slug} className="h-full" delay={i * 0.06}>
                    <PostCard post={item} locale={locale} />
                  </RevealSection>
                ))}
              </div>
            </div>
          </section>
        ) : null}

        <section className="bg-band py-20 sm:py-24">
          <div className="mx-auto w-full max-w-3xl px-5 text-center sm:px-6">
            <RevealSection>
              <h2 className="display section-title text-balance text-white">{t("ctaHeading")}</h2>
              <p className="mx-auto mt-4 max-w-lg leading-relaxed text-white/70">{t("ctaLede")}</p>
              <div className="mt-9 flex flex-col justify-center gap-4 sm:flex-row">
                <Link href="/onboarding" className="btn btn-light px-10 py-4 text-base">
                  {t("ctaAction")}
                </Link>
                <Link href="/blog" className="btn btn-outline-band px-10 py-4 text-base">
                  {t("moreArticles")}
                </Link>
              </div>
            </RevealSection>
          </div>
        </section>
      </main>

      <SiteFooter locale={locale} />
    </>
  );
}
