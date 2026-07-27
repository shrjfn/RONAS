import { getTranslations } from "next-intl/server";
import { DocFrame } from "./doc-frame";

/**
 * Renders a static export from public/docs inside the admin shell, so the
 * sidebar stays alongside while reading. The document flows as part of the
 * page rather than sitting in a scroll pane of its own. `section` deep-links
 * to an anchor in the document; it is validated by the route before it gets
 * here.
 */
export async function DocViewer({
  title,
  src,
  section,
  fill,
}: {
  title: string;
  src: string;
  section?: string;
  /** Set for documents that are an app in their own right — see DocFrame. */
  fill?: boolean;
}) {
  const t = await getTranslations("Admin");

  return (
    <section>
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
      <DocFrame src={src} title={title} section={section} fill={fill} />
    </section>
  );
}
