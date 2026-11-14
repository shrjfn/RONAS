"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { IconDoc, IconMail, IconPeople, IconChart, IconShield } from "@/components/icons";

type DocTab = "architecture" | "product" | "rules" | "interactive";

export function DocsHub() {
  const t = useTranslations("Admin.docs");
  const [activeTab, setActiveTab] = useState<DocTab>("architecture");
  const [selectedEmbed, setSelectedEmbed] = useState<string | null>(null);

  return (
    <div className="space-y-6">
      {/* Category Tabs */}
      <div className="flex flex-wrap items-center gap-2 border-b border-line pb-4">
        <button
          onClick={() => {
            setActiveTab("architecture");
            setSelectedEmbed(null);
          }}
          className={`px-4 py-2 rounded-lg text-sm font-semibold transition-all ${
            activeTab === "architecture"
              ? "bg-brand-deep text-white shadow-sm"
              : "text-mist hover:text-ink hover:bg-brand-wash"
          }`}
        >
          {t("tabArchitecture")}
        </button>
        <button
          onClick={() => {
            setActiveTab("product");
            setSelectedEmbed(null);
          }}
          className={`px-4 py-2 rounded-lg text-sm font-semibold transition-all ${
            activeTab === "product"
              ? "bg-brand-deep text-white shadow-sm"
              : "text-mist hover:text-ink hover:bg-brand-wash"
          }`}
        >
          {t("tabProduct")}
        </button>
        <button
          onClick={() => {
            setActiveTab("rules");
            setSelectedEmbed(null);
          }}
          className={`px-4 py-2 rounded-lg text-sm font-semibold transition-all ${
            activeTab === "rules"
              ? "bg-brand-deep text-white shadow-sm"
              : "text-mist hover:text-ink hover:bg-brand-wash"
          }`}
        >
          {t("tabRules")}
        </button>
        <button
          onClick={() => {
            setActiveTab("interactive");
            setSelectedEmbed("/docs/user-journeys.html");
          }}
          className={`px-4 py-2 rounded-lg text-sm font-semibold transition-all ${
            activeTab === "interactive"
              ? "bg-brand-deep text-white shadow-sm"
              : "text-mist hover:text-ink hover:bg-brand-wash"
          }`}
        >
          {t("tabInteractive")}
        </button>
      </div>

      {/* Tab: Architecture */}
      {activeTab === "architecture" && (
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          <div className="card p-6 space-y-3">
            <div className="flex items-center gap-2 text-brand-deep font-semibold">
              <IconDoc size={20} />
              <h3 className="display text-lg font-bold text-ink">API Contract & Specifications</h3>
            </div>
            <p className="text-xs text-mist leading-relaxed">
              Complete catalog of Go + PostgreSQL REST endpoints, request/response validation schemas,
              authentication gates, and error sentinels.
            </p>
            <div className="p-3 border border-line bg-canvas rounded-lg text-xs font-mono text-ink">
              Location: <code>docs/refactor/API_CONTRACT.md</code>
            </div>
          </div>

          <div className="card p-6 space-y-3">
            <div className="flex items-center gap-2 text-brand-deep font-semibold">
              <IconChart size={20} />
              <h3 className="display text-lg font-bold text-ink">Refactor Roadmap & Parity Rules</h3>
            </div>
            <p className="text-xs text-mist leading-relaxed">
              Architectural decisions, PostgreSQL 16 schema invariants, and parity rules between the legacy app
              and the modular monolith.
            </p>
            <div className="p-3 border border-line bg-canvas rounded-lg text-xs font-mono text-ink">
              Location: <code>docs/refactor/ROADMAP.md</code>
            </div>
          </div>

          <div className="card p-6 space-y-3">
            <div className="flex items-center gap-2 text-brand-deep font-semibold">
              <IconShield size={20} />
              <h3 className="display text-lg font-bold text-ink">Audit & Progress History</h3>
            </div>
            <p className="text-xs text-mist leading-relaxed">
              History of refactor phases, verified smoke tests, Docker edge verification, and database migrations.
            </p>
            <div className="p-3 border border-line bg-canvas rounded-lg text-xs font-mono text-ink">
              Location: <code>docs/refactor/PROGRESS.md</code>
            </div>
          </div>

          <div className="card p-6 space-y-3">
            <div className="flex items-center gap-2 text-brand-deep font-semibold">
              <IconDoc size={20} />
              <h3 className="display text-lg font-bold text-ink">Database Migrations (00001 - 00004)</h3>
            </div>
            <p className="text-xs text-mist leading-relaxed">
              PostgreSQL schema migration history with advisory locking, constraint idempotency, and GORM models.
            </p>
            <div className="p-3 border border-line bg-canvas rounded-lg text-xs font-mono text-ink">
              Location: <code>apps/api/internal/migrations/</code>
            </div>
          </div>
        </div>
      )}

      {/* Tab: Product */}
      {activeTab === "product" && (
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          <div className="card p-6 space-y-3">
            <div className="flex items-center gap-2 text-brand-deep font-semibold">
              <IconPeople size={20} />
              <h3 className="display text-lg font-bold text-ink">Product Requirements Document (PRD)</h3>
            </div>
            <p className="text-xs text-mist leading-relaxed">
              Clinical matching criteria, Persian timezone scheduling, Daily.co E2EE sessions, sliding scale pricing,
              and diaspora user requirements.
            </p>
            <div className="p-3 border border-line bg-canvas rounded-lg text-xs font-mono text-ink">
              Location: <code>prd.md</code>
            </div>
          </div>

          <div className="card p-6 space-y-3">
            <div className="flex items-center gap-2 text-brand-deep font-semibold">
              <IconChart size={20} />
              <h3 className="display text-lg font-bold text-ink">Business Plan & Unit Economics</h3>
            </div>
            <p className="text-xs text-mist leading-relaxed">
              Business model for online therapy in the Persian diaspora, therapist payout share (75%), platform fee (25%),
              and Care monthly subscriptions.
            </p>
            <div className="p-3 border border-line bg-canvas rounded-lg text-xs font-mono text-ink">
              Source: <code>Online therapy.pdf</code>
            </div>
          </div>

          <div className="card p-6 space-y-3 md:col-span-2">
            <div className="flex items-center gap-2 text-brand-deep font-semibold">
              <IconDoc size={20} />
              <h3 className="display text-lg font-bold text-ink">Product Design & Ethics Report</h3>
            </div>
            <p className="text-xs text-mist leading-relaxed">
              Privacy-first clinical architecture, GDPR compliance, zero client PII analytics, client-therapist AES-256 encryption,
              and fail-open crisis detection.
            </p>
            <div className="p-3 border border-line bg-canvas rounded-lg text-xs font-mono text-ink">
              Location: <code>docs/product-design-report.md</code>
            </div>
          </div>
        </div>
      )}

      {/* Tab: Rules */}
      {activeTab === "rules" && (
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          <div className="card p-6 space-y-3">
            <div className="flex items-center gap-2 text-rose-600 font-semibold">
              <IconShield size={20} />
              <h3 className="display text-lg font-bold text-ink">Design Invariants & Hard Rules</h3>
            </div>
            <p className="text-xs text-mist leading-relaxed">
              Non-negotiable UI and security rules: Vazirmatn typography, CSS logical properties (no ml/mr),
              tokenized Daily video rooms, and super admin immutability.
            </p>
            <div className="p-3 border border-line bg-canvas rounded-lg text-xs font-mono text-ink">
              Location: <code>RULES.md</code>
            </div>
          </div>

          <div className="card p-6 space-y-3">
            <div className="flex items-center gap-2 text-brand-deep font-semibold">
              <IconDoc size={20} />
              <h3 className="display text-lg font-bold text-ink">Screen Building Skills</h3>
            </div>
            <p className="text-xs text-mist leading-relaxed">
              Engineering guidelines for App Router screens, next-intl parity tests, Tailwind v4 design tokens,
              and server/client component boundaries.
            </p>
            <div className="p-3 border border-line bg-canvas rounded-lg text-xs font-mono text-ink">
              Location: <code>SKILLS.md</code>
            </div>
          </div>
        </div>
      )}

      {/* Tab: Interactive Tools */}
      {activeTab === "interactive" && (
        <div className="space-y-4">
          <div className="flex flex-wrap gap-2">
            <button
              onClick={() => setSelectedEmbed("/docs/user-journeys.html")}
              className={`btn text-xs ${
                selectedEmbed === "/docs/user-journeys.html" ? "btn-primary" : "btn-secondary"
              }`}
            >
              <IconPeople size={14} /> {t("userJourneys")}
            </button>
            <button
              onClick={() => setSelectedEmbed("/docs/product-diagram.html")}
              className={`btn text-xs ${
                selectedEmbed === "/docs/product-diagram.html" ? "btn-primary" : "btn-secondary"
              }`}
            >
              <IconChart size={14} /> {t("productDiagram")}
            </button>
            <button
              onClick={() => setSelectedEmbed("/docs/emails/index.html")}
              className={`btn text-xs ${
                selectedEmbed === "/docs/emails/index.html" ? "btn-primary" : "btn-secondary"
              }`}
            >
              <IconMail size={14} /> {t("emails")}
            </button>
            <button
              onClick={() => setSelectedEmbed("/docs/implementation-report.html")}
              className={`btn text-xs ${
                selectedEmbed === "/docs/implementation-report.html" ? "btn-primary" : "btn-secondary"
              }`}
            >
              <IconDoc size={14} /> {t("implementationReport")}
            </button>
          </div>

          {selectedEmbed && (
            <div className="card overflow-hidden h-[750px] border border-line">
              <iframe
                src={selectedEmbed}
                className="w-full h-full border-0 bg-white"
                title="Documentation Viewer"
              />
            </div>
          )}
        </div>
      )}
    </div>
  );
}
