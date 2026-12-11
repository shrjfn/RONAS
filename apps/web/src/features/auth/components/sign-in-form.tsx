"use client";

import { useId, useState } from "react";
import { useTranslations } from "next-intl";
import { apiFetch } from "@/lib/api";
import { setChallengeToken } from "@/lib/two-factor-challenge";
import { Link, useRouter } from "@/i18n/navigation";
import { landingFor } from "@/features/account/roles";
import type { SessionUser } from "@/features/account/types";
import { IconShield, IconUser } from "@/components/icons";

type SignInBody =
  | { twoFactorRequired: true; challengeToken: string }
  | { twoFactorRequired?: undefined; accessToken: string; user: Pick<SessionUser, "role"> };

/**
 * One sign-in for everyone. The form never asks who is signing in: the API
 * answers with the account's role, and that role alone decides the landing —
 * staff open the admin cockpit, clients and therapists open their dashboard.
 * When two-step verification is on, the choice is made after the code step.
 */
export function SignInForm() {
  const t = useTranslations("Auth");
  const router = useRouter();
  const errorId = useId();
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);
  const [reveal, setReveal] = useState(false);

  async function handleSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setError(null);
    setPending(true);
    const form = new FormData(e.currentTarget);
    const res = await apiFetch<SignInBody>("/api/v1/auth/sign-in", {
      method: "POST",
      json: { email: String(form.get("email")), password: String(form.get("password")) },
    });
    if (!res.ok) {
      setPending(false);
      setError(
        t(
          res.error === "unauthorized"
            ? "invalidCredentials"
            : res.error === "too_many"
              ? "tooManyAttempts"
              : "genericError",
        ),
      );
      return;
    }
    // Accounts with 2FA enabled must verify a TOTP code before the session
    // is fully signed in.
    if (res.twoFactorRequired) {
      setChallengeToken(res.challengeToken);
      router.push("/two-factor");
      return;
    }
    router.push(landingFor(res.user.role));
    router.refresh();
  }

  const field =
    "w-full rounded-card border border-line bg-surface px-3.5 py-2.5 outline-none transition focus:border-brand";

  return (
    <div className="w-full max-w-sm">
      <h1 className="display text-3xl font-bold">{t("signIn")}</h1>
      <p className="mt-3 text-sm text-mist">{t("signInLede")}</p>

      <form onSubmit={handleSubmit} className="mt-8 space-y-4">
        <label className="block text-sm">
          <span className="font-medium">{t("email")}</span>
          <input
            name="email"
            type="email"
            required
            dir="ltr"
            autoComplete="username"
            aria-invalid={error ? true : undefined}
            aria-describedby={error ? errorId : undefined}
            className={`${field} mt-1.5`}
          />
        </label>

        <div className="block text-sm">
          <div className="flex items-baseline justify-between gap-3">
            <label htmlFor="signin-password" className="font-medium">
              {t("password")}
            </label>
            <Link
              href="/forgot-password"
              className="text-xs font-semibold text-brand-deep underline-offset-4 hover:underline"
            >
              {t("forgotLink")}
            </Link>
          </div>
          {/* The value is always LTR, so the whole control is: the toggle then
              sits on the same physical edge in both locales. */}
          <div dir="ltr" className="relative mt-1.5">
            <input
              id="signin-password"
              name="password"
              type={reveal ? "text" : "password"}
              required
              autoComplete="current-password"
              aria-invalid={error ? true : undefined}
              aria-describedby={error ? errorId : undefined}
              className={`${field} pe-20`}
            />
            <button
              type="button"
              onClick={() => setReveal((v) => !v)}
              aria-controls="signin-password"
              className="absolute end-1.5 top-1/2 -translate-y-1/2 rounded-btn px-2.5 py-1.5 text-xs font-semibold text-brand-deep transition hover:bg-brand-wash"
            >
              {reveal ? t("hidePassword") : t("showPassword")}
            </button>
          </div>
        </div>

        {error && (
          <p id={errorId} role="alert" className="text-sm font-medium text-danger-ink">
            {error}
          </p>
        )}

        <button
          type="submit"
          disabled={pending}
          className="btn btn-primary w-full py-3 disabled:opacity-50"
        >
          {pending ? t("signingIn") : t("signIn")}
        </button>
        <p className="text-center text-xs text-mist">{t("twoFactorHint")}</p>
      </form>

      <div className="mt-10 border-t border-line pt-8">
        <p className="text-sm font-medium text-ink">{t("noAccount")}</p>
        <ul className="mt-3 grid gap-3">
          <li>
            <JoinLink
              href="/onboarding"
              title={t("joinClient")}
              body={t("joinClientBody")}
              icon={<IconUser size={18} />}
            />
          </li>
          <li>
            <JoinLink
              href="/onboarding/therapist"
              title={t("joinTherapist")}
              body={t("joinTherapistBody")}
              icon={<IconShield size={18} />}
            />
          </li>
        </ul>
      </div>
    </div>
  );
}

function JoinLink({
  href,
  title,
  body,
  icon,
}: {
  href: string;
  title: string;
  body: string;
  icon: React.ReactNode;
}) {
  return (
    <Link href={href} className="card card-hover group flex items-center gap-3.5 p-4">
      <span className="icon-tile h-10 w-10 shrink-0">{icon}</span>
      <span className="min-w-0">
        <span className="block text-sm font-semibold">{title}</span>
        <span className="mt-0.5 block text-sm text-mist">{body}</span>
      </span>
    </Link>
  );
}
