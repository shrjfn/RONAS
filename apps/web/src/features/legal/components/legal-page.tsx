import { getTranslations } from "next-intl/server";
import type { Locale } from "@/i18n/routing";
import { SiteHeader } from "@/components/site-header";
import { SiteFooter } from "@/components/site-footer";
import { getSessionUser } from "@/lib/session";
import { LEGAL_REVIEWED, fill, legalDoc, type LegalSlug } from "../content";

/** Text with its {placeholders}: an unset one shows as a marked gap. */
async function Filled({ text }: { text: string }) {
  const t = await getTranslations("Legal.page");
  return (
    <>
      {fill(text).map((p, i) =>
        p.missing ? (
          <mark key={i} className="rounded bg-gold-soft px-1 text-gold-ink">
            {t("missing")}
          </mark>
        ) : (
          <span key={i}>{p.text}</span>
        ),
      )}
    </>
  );
}

export async function LegalPage({ locale, slug }: { locale: Locale; slug: LegalSlug }) {
  const t = await getTranslations("Legal.page");
  const doc = legalDoc(locale, slug);
  const user = await getSessionUser();

  return (
    <>
      <SiteHeader locale={locale} variant="solid" user={user} />
      <main className="mx-auto max-w-3xl px-5 pb-20 pt-28 sm:px-8 lg:pt-32">
        {!LEGAL_REVIEWED && slug !== "contact" && (
          <p role="note" className="mb-8 rounded-card border border-line bg-gold-soft p-4 text-sm text-gold-ink">
            {t("draft")}
          </p>
        )}
        <h1 className="display text-4xl font-bold">{doc.title}</h1>
        <p className="mt-4 text-lg text-mist">{doc.lede}</p>
        <div className="mt-10 space-y-10">
          {doc.sections.map((s) => (
            <section key={s.heading} className="space-y-3 leading-relaxed">
              <h2 className="text-xl font-semibold">{s.heading}</h2>
              {s.body?.map((b, i) => (
                <p key={i}>
                  <Filled text={b} />
                </p>
              ))}
              {s.items && (
                <ul className="list-disc space-y-2 ps-5">
                  {s.items.map((item, i) => (
                    <li key={i}>
                      <Filled text={item} />
                    </li>
                  ))}
                </ul>
              )}
              {s.table && (
                <div className="overflow-x-auto rounded-card border border-line">
                  <table className="w-full text-start text-sm">
                    <thead className="bg-surface">
                      <tr>
                        {s.table.head.map((h) => (
                          <th key={h} scope="col" className="px-3 py-2 text-start font-semibold">
                            {h}
                          </th>
                        ))}
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-line">
                      {s.table.rows.map((row) => (
                        <tr key={row[0]}>
                          {row.map((cell, i) => (
                            <td key={i} className="px-3 py-2 align-top">
                              <Filled text={cell} />
                            </td>
                          ))}
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </section>
          ))}
        </div>
      </main>
      <SiteFooter locale={locale} />
    </>
  );
}
