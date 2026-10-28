"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { useRouter } from "@/i18n/navigation";
import { apiFetch, refreshSession } from "@/lib/api";

/**
 * TOTP enrolment: password → otpauth URI → verify a code to activate → backup
 * codes, shown once. The otpauth URI is shown as a link plus the raw secret for
 * manual entry into any authenticator app.
 */
export function TwoFactorSetup({ enabled }: { enabled: boolean }) {
  const t = useTranslations("Security");
  const router = useRouter();
  const [password, setPassword] = useState("");
  const [totpUri, setTotpUri] = useState<string | null>(null);
  const [secret, setSecret] = useState<string | null>(null);
  // set once the code is confirmed; the backup codes are shown a single time
  const [activated, setActivated] = useState(false);
  const [backupCodes, setBackupCodes] = useState<string[]>([]);
  const [code, setCode] = useState("");
  const [error, setError] = useState(false);
  const [pending, setPending] = useState(false);

  if (enabled && !activated) {
    return (
      <div className="rounded-2xl border border-line bg-surface p-5">
        <p className="text-sm font-medium text-brand">{t("enabledNotice")}</p>
      </div>
    );
  }

  async function start(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setError(false);
    setPending(true);
    const res = await apiFetch<{ totpUri: string; secret: string }>(
      "/api/v1/auth/two-factor/setup",
      { method: "POST", json: { password } }
    );
    setPending(false);
    if (!res.ok) {
      setError(true);
      return;
    }
    setTotpUri(res.totpUri);
    setSecret(res.secret);
  }

  async function verify(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setError(false);
    setPending(true);
    const res = await apiFetch<{ backupCodes: string[] }>("/api/v1/auth/two-factor/enable", {
      method: "POST",
      json: { code },
    });
    if (!res.ok) {
      setPending(false);
      setError(true);
      return;
    }
    // The access token carries the two-factor claim, so trade up to a fresh
    // one before anything that needs it (the therapist panel) loads.
    await refreshSession();
    setPending(false);
    setBackupCodes(res.backupCodes);
    setActivated(true);
  }

  if (activated) {
    return (
      <div className="space-y-5">
        <div className="rounded-2xl border border-line bg-surface p-5">
          <p className="text-sm font-medium text-brand">{t("enabledNotice")}</p>
        </div>
        <div className="rounded-2xl border border-line bg-surface p-5">
          <h2 className="text-sm font-semibold uppercase tracking-wide text-mist">
            {t("backupHeading")}
          </h2>
          <p className="mt-2 text-sm text-mist">{t("backupBody")}</p>
          <ul className="mt-3 grid grid-cols-2 gap-2 font-mono text-sm" dir="ltr">
            {backupCodes.map((c) => (
              <li key={c} className="rounded-lg bg-canvas px-3 py-1.5">
                {c}
              </li>
            ))}
          </ul>
        </div>
        <button
          type="button"
          onClick={() => {
            router.push("/dashboard");
            router.refresh();
          }}
          className="rounded-full bg-brand px-6 py-2.5 text-sm font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98]"
        >
          {t("backToDashboard")}
        </button>
      </div>
    );
  }

  if (!totpUri) {
    return (
      <form onSubmit={start} className="rounded-2xl border border-line bg-surface p-5">
        <p className="text-sm text-mist">{t("setupIntro")}</p>
        <label className="mt-4 block text-sm">
          <span className="font-medium">{t("passwordLabel")}</span>
          <input
            type="password"
            required
            dir="ltr"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            className="mt-1.5 w-full rounded-xl border border-line bg-canvas px-3.5 py-2.5"
          />
        </label>
        {error && (
          <p role="alert" className="mt-3 text-sm font-medium text-red-700">
            {t("genericError")}
          </p>
        )}
        <button
          type="submit"
          disabled={pending || !password}
          className="mt-4 rounded-full bg-brand px-6 py-2.5 text-sm font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98] disabled:opacity-50"
        >
          {t("startSetup")}
        </button>
      </form>
    );
  }

  return (
    <div className="space-y-5">
      <div className="rounded-2xl border border-line bg-surface p-5">
        <h2 className="text-sm font-semibold uppercase tracking-wide text-mist">
          {t("step1Heading")}
        </h2>
        <p className="mt-2 text-sm text-mist">{t("step1Body")}</p>
        <a
          href={totpUri}
          className="mt-3 inline-block rounded-full border border-line px-5 py-2 text-sm font-medium transition hover:bg-canvas"
        >
          {t("openAuthenticator")}
        </a>
        {secret && (
          <p className="mt-3 break-all rounded-xl bg-canvas p-3 font-mono text-sm" dir="ltr">
            {secret}
          </p>
        )}
      </div>

      <form onSubmit={verify} className="rounded-2xl border border-line bg-surface p-5">
        <h2 className="text-sm font-semibold uppercase tracking-wide text-mist">
          {t("step2Heading")}
        </h2>
        <label className="mt-3 block text-sm">
          <span className="font-medium">{t("codeLabel")}</span>
          <input
            value={code}
            onChange={(e) => setCode(e.target.value)}
            inputMode="numeric"
            autoComplete="one-time-code"
            pattern="[0-9]{6}"
            required
            dir="ltr"
            className="mt-1.5 w-full rounded-xl border border-line bg-canvas px-3.5 py-2.5 text-center text-lg tracking-widest"
          />
        </label>
        {error && (
          <p role="alert" className="mt-3 text-sm font-medium text-red-700">
            {t("invalidCode")}
          </p>
        )}
        <button
          type="submit"
          disabled={pending || code.length < 6}
          className="mt-4 rounded-full bg-brand px-6 py-2.5 text-sm font-semibold text-on-brand transition hover:bg-brand-deep active:scale-[0.98] disabled:opacity-50"
        >
          {t("activate")}
        </button>
      </form>
    </div>
  );
}
