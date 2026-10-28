"use client";

import { useState, useTransition } from "react";
import { useTranslations } from "next-intl";
import { useRouter } from "@/i18n/navigation";
import { apiFetch } from "@/lib/api";

const TRACKS = ["anxiety", "depression", "relationships", "migration"] as const;

/** Facilitator form for opening a new group (approved therapists only). */
export function CreateGroupForm() {
  const t = useTranslations("Groups");
  const router = useRouter();
  const [open, setOpen] = useState(false);
  const [track, setTrack] = useState<(typeof TRACKS)[number]>("anxiety");
  const [title, setTitle] = useState("");
  const [titleFa, setTitleFa] = useState("");
  const [description, setDescription] = useState("");
  const [descriptionFa, setDescriptionFa] = useState("");
  const [capacity, setCapacity] = useState(8);
  const [priceUsd, setPriceUsd] = useState(0);
  const [curriculumText, setCurriculumText] = useState("");
  const [error, setError] = useState(false);
  const [pending, startTransition] = useTransition();

  if (!open) {
    return (
      <button
        type="button"
        onClick={() => setOpen(true)}
        className="rounded-full bg-brand px-6 py-2 text-sm font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98]"
      >
        {t("createGroup")}
      </button>
    );
  }

  const input = "w-full rounded-xl border border-line bg-canvas px-3 py-2 text-sm outline-none focus:border-brand";

  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        startTransition(async () => {
          setError(false);
          // One curriculum week per line; "English | فارسی" splits the locales.
          const curriculum = curriculumText
            .split("\n")
            .map((line) => line.trim())
            .filter(Boolean)
            .slice(0, 16)
            .map((line) => {
              const [en, fa] = line.split("|").map((s) => s.trim());
              return { title: en, titleFa: fa || null };
            });
          const res = await apiFetch("/api/v1/groups", {
            method: "POST",
            json: {
              track,
              title,
              titleFa: titleFa || undefined,
              description: description || undefined,
              descriptionFa: descriptionFa || undefined,
              capacity,
              priceCents: Math.round(priceUsd * 100),
              curriculum,
            },
          });
          if (res.ok) {
            router.refresh();
            setOpen(false);
            setTitle("");
            setTitleFa("");
            setDescription("");
            setDescriptionFa("");
          } else {
            setError(true);
          }
        });
      }}
      className="w-full space-y-3 rounded-2xl border border-line bg-surface p-5 text-start"
    >
      <h2 className="text-sm font-semibold uppercase tracking-wide text-mist">{t("createGroup")}</h2>
      <label className="block text-sm">
        <span className="mb-1 block text-mist">{t("trackLabel")}</span>
        <select value={track} onChange={(e) => setTrack(e.target.value as typeof track)} className={input}>
          {TRACKS.map((k) => (
            <option key={k} value={k}>
              {t(`track_${k}`)}
            </option>
          ))}
        </select>
      </label>
      <label className="block text-sm">
        <span className="mb-1 block text-mist">{t("titleLabel")}</span>
        <input required minLength={3} maxLength={120} value={title} onChange={(e) => setTitle(e.target.value)} className={input} />
      </label>
      <label className="block text-sm">
        <span className="mb-1 block text-mist">{t("titleFaLabel")}</span>
        <input dir="rtl" maxLength={120} value={titleFa} onChange={(e) => setTitleFa(e.target.value)} className={input} />
      </label>
      <label className="block text-sm">
        <span className="mb-1 block text-mist">{t("descriptionLabel")}</span>
        <textarea rows={2} maxLength={1000} value={description} onChange={(e) => setDescription(e.target.value)} className={input} />
      </label>
      <label className="block text-sm">
        <span className="mb-1 block text-mist">{t("descriptionFaLabel")}</span>
        <textarea dir="rtl" rows={2} maxLength={1000} value={descriptionFa} onChange={(e) => setDescriptionFa(e.target.value)} className={input} />
      </label>
      <label className="block text-sm">
        <span className="mb-1 block text-mist">{t("capacityLabel")}</span>
        <input
          type="number"
          min={2}
          max={12}
          value={capacity}
          onChange={(e) => setCapacity(Number(e.target.value))}
          className={input}
        />
      </label>
      <label className="block text-sm">
        <span className="mb-1 block text-mist">{t("priceLabel")}</span>
        <input
          type="number"
          min={0}
          max={500}
          step={1}
          value={priceUsd}
          onChange={(e) => setPriceUsd(Number(e.target.value))}
          className={input}
        />
      </label>
      <label className="block text-sm">
        <span className="mb-1 block text-mist">{t("curriculumLabel")}</span>
        <textarea
          rows={4}
          value={curriculumText}
          onChange={(e) => setCurriculumText(e.target.value)}
          placeholder={t("curriculumPlaceholder")}
          className={input}
        />
      </label>
      {error && (
        <p role="alert" className="text-sm text-red-700">
          {t("actionError")}
        </p>
      )}
      <div className="flex gap-3">
        <button
          type="submit"
          disabled={pending}
          className="rounded-full bg-brand px-6 py-2 text-sm font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98] disabled:opacity-50"
        >
          {t("createGroupSubmit")}
        </button>
        <button
          type="button"
          onClick={() => setOpen(false)}
          className="rounded-full border border-line px-6 py-2 text-sm font-medium transition hover:bg-canvas"
        >
          {t("cancel")}
        </button>
      </div>
    </form>
  );
}
