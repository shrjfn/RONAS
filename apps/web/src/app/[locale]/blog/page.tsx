import type { Metadata } from "next";
import { getTranslations, setRequestLocale } from "next-intl/server";
import { Link } from "@/i18n/navigation";
import type { Locale } from "@/i18n/routing";
import { routing } from "@/i18n/routing";
import { SiteHeader } from "@/components/site-header";
import { SiteFooter } from "@/components/site-footer";
import { getSessionUser } from "@/lib/session";
import { RevealSection } from "@/components/motion/reveal-section";
import { CategoryFilter } from "@/features/blog/components/category-filter";
import { PostCard } from "@/features/blog/components/post-card";
import { isCategory, listPosts } from "@/features/blog/queries";

type BlogPageProps = {
  params: Promise<{ locale: Locale }>;
  searchParams: Promise<{ category?: string }>;
};

export function generateStaticParams() {
  return routing.locales.map((locale) => ({ locale }));
}

export async function generateMetadata({ params }: BlogPageProps): Promise<Metadata> {
  const { locale } = await params;
  const t = await getTranslations({ locale, namespace: "Blog" });

  return {
    title: `${t("title")} — RONAS`,
    description: t("lede"),
    alternates: {
      canonical: `/${locale}/blog`,
      languages: Object.fromEntries(routing.locales.map((l) => [l, `/${l}/blog`])),
    },
  };
}

export default async function BlogIndexPage({ params, searchParams }: BlogPageProps) {
  const { locale } = await params;
  setRequestLocale(locale);

  // An unknown ?category= falls back to the unfiltered list rather than 404ing —
  // a stale link from a shared URL should still show the reader something.
  const { category } = await searchParams;
  const active = isCategory(category) ? category : undefined;

  const t = await getTranslations("Blog");
  const [posts, user] = await Promise.all([
    listPosts(locale, active),
    getSessionUser(),
  ]);
  const [featured, ...rest] = posts;

  return (
    <>
      <SiteHeader locale={locale} variant="solid" user={user} />

      <main className="pt-20 lg:pt-24">
        {/*
          No photograph here. The landing page owns the one full-bleed hero on
          the site; an index of articles opens on the cream ground with type
          alone, which is also what makes the drawn covers below read as covers.
        */}
        <section className="bg-canvas pb-14 pt-16 sm:pt-20">
          <div className="mx-auto w-full max-w-3xl px-5 text-center sm:px-6">
            <RevealSection>
              <span className="eyebrow">{t("eyebrow")}</span>
              <h1 className="display section-title mt-3 text-balance">
                {t("headingStart")} <span className="accent">{t("headingAccent")}</span>
              </h1>
              <p className="mx-auto mt-5 max-w-xl leading-relaxed text-mist">{t("lede")}</p>
            </RevealSection>
          </div>
        </section>

        <section className="bg-canvas pb-24 sm:pb-28">
          <div className="mx-auto w-full max-w-6xl px-5 sm:px-6">
            <RevealSection className="mb-12">
              <CategoryFilter active={active} />
            </RevealSection>

            {posts.length === 0 ? (
              <p className="py-16 text-center text-mist">{t("empty")}</p>
            ) : (
              <>
                <RevealSection className="mb-8">
                  <PostCard post={featured} locale={locale} variant="feature" />
                </RevealSection>

                {rest.length > 0 ? (
                  <div className="grid gap-6 sm:grid-cols-2 lg:grid-cols-3">
                    {rest.map((post, i) => (
                      <RevealSection key={post.slug} className="h-full" delay={i * 0.06}>
                        <PostCard post={post} locale={locale} />
                      </RevealSection>
                    ))}
                  </div>
                ) : null}
              </>
            )}
          </div>
        </section>

        {/* The close: the same moss band the landing page uses, so the journal
            hands the reader back to the product rather than dead-ending. */}
        <section className="bg-band py-20 sm:py-24">
          <div className="mx-auto w-full max-w-3xl px-5 text-center sm:px-6">
            <RevealSection>
              <h2 className="display section-title text-balance text-white">
                {t("ctaHeading")}
              </h2>
              <p className="mx-auto mt-4 max-w-lg leading-relaxed text-white/70">
                {t("ctaLede")}
              </p>
              <div className="mt-9 flex flex-col justify-center gap-4 sm:flex-row">
                <Link href="/onboarding" className="btn btn-light px-10 py-4 text-base">
                  {t("ctaAction")}
                </Link>
                <Link href="/#how" className="btn btn-outline-band px-10 py-4 text-base">
                  {t("ctaSecondary")}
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
