"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { useRouter } from "@/i18n/navigation";
import { authClient } from "@/lib/auth-client";

/**
 * TOTP enrolment: password → totpURI + backup codes → verify a code to
 * activate. The otpauth URI is shown as a link plus the raw secret for
 * manual entry into any authenticator app.
 */
export function TwoFactorSetup({ enabled }: { enabled: boolean }) {
  const t = useTranslations("Security");
  const router = useRouter();
  const [password, setPassword] = useState("");
  const [totpUri, setTotpUri] = useState<string | null>(null);
  const [backupCodes, setBackupCodes] = useState<string[]>([]);
  const [code, setCode] = useState("");
  const [error, setError] = useState(false);
  const [pending, setPending] = useState(false);

  if (enabled) {
    return (
      <div className="rounded-2xl border border-line bg-surface p-5">
        <p className="text-sm font-medium text-brand">{t("enabledNotice")}</p>
      </div>
    );
  }

  const secret = totpUri ? new URL(totpUri).searchParams.get("secret") : null;

  async function start(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setError(false);
    setPending(true);
    const { data, error } = await authClient.twoFactor.enable({ password });
    setPending(false);
    if (error || !data) {
      setError(true);
      return;
    }
    setTotpUri(data.totpURI);
    setBackupCodes(data.backupCodes ?? []);
  }

  async function verify(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setError(false);
    setPending(true);
    const { error } = await authClient.twoFactor.verifyTotp({ code });
    setPending(false);
    if (error) {
      setError(true);
      return;
    }
    router.refresh();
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

      {backupCodes.length > 0 && (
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
      )}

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
