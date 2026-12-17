"use client";

import { useRef, useState } from "react";
import { useTranslations } from "next-intl";
import { IconDoc, IconMail, IconPeople, IconChart, IconShield } from "@/components/icons";
import type { IconComponent } from "../nav";
import { DocFrame } from "./doc-frame";

type DocTab = "architecture" | "product" | "rules" | "interactive";
const TABS: { key: DocTab; label: "tabArchitecture" | "tabProduct" | "tabRules" | "tabInteractive" }[] = [
  { key: "architecture", label: "tabArchitecture" },
  { key: "product", label: "tabProduct" },
  { key: "rules", label: "tabRules" },
  { key: "interactive", label: "tabInteractive" },
];

type CardKey =
  | "apiContract"
  | "roadmap"
  | "progress"
  | "migrations"
  | "prd"
  | "businessPlan"
  | "designReport"
  | "rules"
  | "skills";

/** Source documents in the repository, listed by where they live. */
const CARDS: Record<Exclude<DocTab, "interactive">, { key: CardKey; icon: IconComponent; path: string; source?: boolean }[]> = {
  architecture: [
    { key: "apiContract", icon: IconDoc, path: "docs/refactor/API_CONTRACT.md" },
    { key: "roadmap", icon: IconChart, path: "docs/refactor/ROADMAP.md" },
    { key: "progress", icon: IconShield, path: "docs/refactor/PROGRESS.md" },
    { key: "migrations", icon: IconDoc, path: "apps/api/internal/migrations/" },
  ],
  product: [
    { key: "prd", icon: IconPeople, path: "prd.md" },
    { key: "businessPlan", icon: IconChart, path: "Online therapy.pdf", source: true },
    { key: "designReport", icon: IconDoc, path: "docs/product-design-report.md" },
  ],
  rules: [
    { key: "rules", icon: IconShield, path: "RULES.md" },
    { key: "skills", icon: IconDoc, path: "SKILLS.md" },
  ],
};

type EmbedKey = "userJourneys" | "productDiagram" | "emails" | "implementationReport";
/** The living documents served from public/docs; the email browser is an app and takes the viewport. */
const EMBEDS: { key: EmbedKey; icon: IconComponent; src: string; fill?: boolean }[] = [
  { key: "userJourneys", icon: IconPeople, src: "/docs/user-journeys.html" },
  { key: "productDiagram", icon: IconChart, src: "/docs/product-diagram.html" },
  { key: "emails", icon: IconMail, src: "/docs/emails/index.html", fill: true },
  { key: "implementationReport", icon: IconDoc, src: "/docs/implementation-report.html" },
];

export function DocsHub() {
  const t = useTranslations("Admin.docs");
  const tAdmin = useTranslations("Admin");
  const [activeTab, setActiveTab] = useState<DocTab>("architecture");
  const [selectedEmbed, setSelectedEmbed] = useState<EmbedKey>("userJourneys");
  const tabRefs = useRef<(HTMLButtonElement | null)[]>([]);

  // Arrow keys move between tabs (WAI-ARIA tabs pattern); the list follows the
  // reading direction, so the "next" key flips under RTL.
  const onTabKey = (event: React.KeyboardEvent, index: number) => {
    const rtl = getComputedStyle(event.currentTarget).direction === "rtl";
    const forward = rtl ? "ArrowLeft" : "ArrowRight";
    const backward = rtl ? "ArrowRight" : "ArrowLeft";
    let next = -1;
    if (event.key === forward) next = (index + 1) % TABS.length;
    else if (event.key === backward) next = (index - 1 + TABS.length) % TABS.length;
    else if (event.key === "Home") next = 0;
    else if (event.key === "End") next = TABS.length - 1;
    if (next < 0) return;
    event.preventDefault();
    setActiveTab(TABS[next].key);
    tabRefs.current[next]?.focus();
  };

  const embed = EMBEDS.find((e) => e.key === selectedEmbed) ?? EMBEDS[0];

  return (
    <div className="space-y-6">
      <div role="tablist" aria-label={t("tabsLabel")} className="flex flex-wrap gap-2 border-b border-line pb-4">
        {TABS.map((tab, i) => {
          const active = tab.key === activeTab;
          return (
            <button
              key={tab.key}
              ref={(el) => {
                tabRefs.current[i] = el;
              }}
              type="button"
              role="tab"
              id={`docs-tab-${tab.key}`}
              aria-selected={active}
              aria-controls={`docs-panel-${tab.key}`}
              tabIndex={active ? 0 : -1}
              onClick={() => setActiveTab(tab.key)}
              onKeyDown={(e) => onTabKey(e, i)}
              className={`inline-flex min-h-11 items-center rounded-full border px-4 text-sm font-semibold transition-colors ${
                active ? "border-brand bg-brand-tint text-ink" : "border-line bg-surface text-mist hover:text-ink"
              }`}
            >
              {t(tab.label)}
            </button>
          );
        })}
      </div>

      <div
        role="tabpanel"
        id={`docs-panel-${activeTab}`}
        aria-labelledby={`docs-tab-${activeTab}`}
        tabIndex={0}
        className="focus-visible:outline-offset-4"
      >
        {activeTab === "interactive" ? (
          <div className="space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div role="group" aria-label={t("embedsLabel")} className="flex flex-wrap gap-2">
                {EMBEDS.map(({ key, icon: Icon }) => {
                  const active = key === selectedEmbed;
                  return (
                    <button
                      key={key}
                      type="button"
                      aria-pressed={active}
                      onClick={() => setSelectedEmbed(key)}
                      className={`btn inline-flex min-h-11 items-center gap-2 px-4 text-sm ${
                        active ? "btn-primary" : "btn-secondary"
                      }`}
                    >
                      <Icon size={16} />
                      {t(key)}
                    </button>
                  );
                })}
              </div>
              <a
                href={embed.src}
                target="_blank"
                rel="noopener"
                className="inline-flex min-h-11 items-center text-sm font-semibold text-brand-deep hover:underline"
              >
                {tAdmin("openInNewTab")}
              </a>
            </div>
            <div className="card overflow-hidden">
              <DocFrame key={embed.src} src={embed.src} title={t(embed.key)} fill={embed.fill} />
            </div>
          </div>
        ) : (
          <ul className={`grid gap-4 ${CARDS[activeTab].length > 1 ? "md:grid-cols-2" : ""}`}>
            {CARDS[activeTab].map(({ key, icon: Icon, path, source }, i, all) => (
              <li
                key={key}
                className={`card flex flex-col p-6 ${all.length % 2 === 1 && i === all.length - 1 && all.length > 1 ? "md:col-span-2" : ""}`}
              >
                <div className="flex items-start gap-3">
                  <span className="icon-tile size-10 shrink-0">
                    <Icon size={20} />
                  </span>
                  <div className="min-w-0">
                    <h3 className="display text-lg font-semibold text-ink">{t(`cards.${key}.title`)}</h3>
                    <p className="mt-1 text-sm leading-relaxed text-mist">{t(`cards.${key}.body`)}</p>
                  </div>
                </div>
                <p className="mt-4 flex flex-wrap items-center gap-2 border-t border-line pt-3 text-xs text-mist">
                  <span className="font-semibold">{t(source ? "sourceLabel" : "locationLabel")}</span>
                  <code className="rounded-btn bg-canvas px-2 py-1 font-mono text-ink" dir="ltr">
                    {path}
                  </code>
                </p>
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  );
}
