import { getTranslations } from "next-intl/server";

/**
 * Renders a static export from public/docs inside the admin shell, so the
 * sidebar stays alongside while reading. `section` deep-links to an anchor
 * in the document; it is validated by the route before it gets here.
 */
export async function DocViewer({
  title,
  src,
  section,
}: {
  title: string;
  src: string;
  section?: string;
}) {
  const t = await getTranslations("Admin");

  return (
    <section className="flex min-h-full flex-col">
      <div className="flex flex-wrap items-baseline justify-between gap-3">
        <h1 className="display text-3xl font-semibold">{title}</h1>
        <a
          href={src}
          target="_blank"
          rel="noopener"
          className="text-sm font-medium text-brand hover:underline"
        >
          {t("openInNewTab")}
        </a>
      </div>
      <iframe
        src={section ? `${src}#${section}` : src}
        title={title}
        className="mt-5 h-[calc(100dvh-180px)] min-h-[480px] w-full flex-1 rounded-2xl ring-1 ring-line"
      />
    </section>
  );
}
