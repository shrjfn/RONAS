import { beforeEach, describe, expect, it, vi } from "vitest";

/**
 * account/actions.ts and account/queries.ts are server modules: the session
 * store, db client, and Next request APIs are mocked so the suite runs with
 * no database, no network, and no env secrets. Exercised: the zod boundaries
 * (E.164 phone, IANA timezone, the fixed intake vocabularies), the role
 * guards, and the exact values written to the user/profile rows.
 */

const h = vi.hoisted(() => {
  const getSession = vi.fn();
  const findClientProfile = vi.fn();
  const updateWhere = vi.fn();
  // Bare vi.fn() (implementation via mockReturnValue) keeps the parameter
  // type as any[], so mock.calls[0][0] stays inspectable under strict TS.
  const updateSet = vi.fn();
  updateSet.mockReturnValue({ where: updateWhere });
  const update = vi.fn();
  update.mockReturnValue({ set: updateSet });
  const selectLimit = vi.fn();
  const selectWhere = vi.fn();
  selectWhere.mockReturnValue({ limit: selectLimit });
  const selectFrom = vi.fn();
  selectFrom.mockReturnValue({ where: selectWhere });
  const select = vi.fn();
  select.mockReturnValue({ from: selectFrom });
  const revalidatePath = vi.fn();
  const getClientProfile = vi.fn();
  const getTherapistProfile = vi.fn();
  return {
    getSession,
    findClientProfile,
    update,
    updateSet,
    updateWhere,
    select,
    selectLimit,
    revalidatePath,
    getClientProfile,
    getTherapistProfile,
  };
});

// No vitest config maps the `@/*` tsconfig alias, so the specifiers below are
// registered as raw ids (factories are mandatory) and the schema/constants
// mocks simply re-export the real, resolvable relative modules.
vi.mock("server-only", () => ({}));
vi.mock("next/headers", () => ({ headers: async () => new Headers() }));
vi.mock("next/cache", () => ({ revalidatePath: h.revalidatePath }));
vi.mock("@/lib/auth", () => ({ auth: { api: { getSession: h.getSession } } }));
vi.mock("@/db/schema", () => import("../../db/schema"));
vi.mock("@/features/onboarding/constants", () => import("../onboarding/constants"));
vi.mock("@/features/onboarding/queries", () => ({
  getClientProfile: h.getClientProfile,
  getTherapistProfile: h.getTherapistProfile,
}));
vi.mock("@/db", () => ({
  db: {
    query: { clientProfiles: { findFirst: h.findClientProfile } },
    update: h.update,
    select: h.select,
  },
}));

import { clientProfiles, user } from "../../db/schema";
import {
  updateClientPreferences,
  updateClientProfile,
  type ClientPreferencesInput,
  type ClientProfileInput,
} from "./actions";
import { getAccountContext, getAccountDetails } from "./queries";

const CLIENT_SESSION = { user: { id: "user_1", role: "client", email: "c@example.com" } };
const PROFILE_ROW = { id: "cp_1", userId: "user_1" };

const asProfileInput = (v: unknown) => v as ClientProfileInput;
const asPrefsInput = (v: unknown) => v as ClientPreferencesInput;

function profileInput(over: Partial<ClientProfileInput> = {}): ClientProfileInput {
  return {
    name: "Sahar",
    phone: "+15551234567",
    concerns: ["anxiety", "migration"],
    preferredDialect: "farsi",
    budgetTier: "standard",
    ...over,
  };
}

function prefsInput(over: Partial<ClientPreferencesInput> = {}): ClientPreferencesInput {
  return {
    timezone: "Asia/Tehran",
    preferredLocale: "fa",
    shareProgressWithTherapist: false,
    ...over,
  };
}

beforeEach(() => {
  vi.clearAllMocks();
  h.getSession.mockResolvedValue(CLIENT_SESSION);
  h.findClientProfile.mockResolvedValue(PROFILE_ROW);
  h.updateWhere.mockResolvedValue(undefined);
});

describe("updateClientProfile — guards", () => {
  it("rejects a signed-out caller before validating or reading anything", async () => {
    h.getSession.mockResolvedValue(null);
    const res = await updateClientProfile(profileInput());
    expect(res).toEqual({ ok: false, error: "unauthorized" });
    expect(h.findClientProfile).not.toHaveBeenCalled();
    expect(h.update).not.toHaveBeenCalled();
  });

  it.each(["therapist", "admin"])("rejects a %s session — clients only", async (role) => {
    h.getSession.mockResolvedValue({ user: { id: "user_x", role } });
    const res = await updateClientProfile(profileInput());
    expect(res).toEqual({ ok: false, error: "unauthorized" });
    expect(h.update).not.toHaveBeenCalled();
  });

  it("fails with no_profile when the intake row does not exist yet", async () => {
    h.findClientProfile.mockResolvedValue(undefined);
    const res = await updateClientProfile(profileInput());
    expect(res).toEqual({ ok: false, error: "no_profile" });
    expect(h.update).not.toHaveBeenCalled();
  });
});

describe("updateClientProfile — validation boundary", () => {
  it.each([
    ["empty name", { name: "" }],
    ["whitespace-only name", { name: "   " }],
    ["name over 80 chars", { name: "x".repeat(81) }],
    ["national-format phone", { phone: "05551234567" }],
    ["phone with a leading zero after +", { phone: "+05551234567" }],
    ["phone under 8 digits", { phone: "+1234567" }],
    ["phone over 15 digits", { phone: "+1234567890123456" }],
    ["phone with spaces", { phone: "+1 555 123 4567" }],
    ["empty concerns", { concerns: [] }],
    ["unknown concern", { concerns: ["anxiety", "insomnia"] }],
    ["unknown dialect", { preferredDialect: "german" }],
    ["unknown budget tier", { budgetTier: "premium" }],
  ])("rejects %s before any db read or write", async (_label, over) => {
    const res = await updateClientProfile(asProfileInput({ ...profileInput(), ...over }));
    expect(res).toEqual({ ok: false, error: "invalid" });
    expect(h.findClientProfile).not.toHaveBeenCalled();
    expect(h.update).not.toHaveBeenCalled();
  });

  it("accepts boundary values: 80-char name, 8- and 15-digit E.164 phones", async () => {
    for (const over of [
      { name: "x".repeat(80) },
      { phone: "+12345678" },
      { phone: "+123456789012345" },
    ]) {
      h.update.mockClear();
      const res = await updateClientProfile(profileInput(over));
      expect(res).toEqual({ ok: true });
    }
  });

  it("accepts the full concerns vocabulary at once", async () => {
    const res = await updateClientProfile(
      profileInput({
        concerns: [
          "anxiety",
          "depression",
          "relationships",
          "family",
          "migration",
          "identity",
          "grief",
          "stress",
        ],
      })
    );
    expect(res).toEqual({ ok: true });
  });

  // BUG (src/features/account/actions.ts:48): the concerns array is bounded by
  // .min(1).max(CONCERNS.length) but never checked for uniqueness, so a
  // hand-crafted payload like ["anxiety","anxiety"] passes validation and
  // stores duplicated intake answers (which downstream matching then
  // over-weights). Expected correct behavior: reject or dedupe repeated
  // concern keys, e.g. .refine((v) => new Set(v).size === v.length).
  it.fails("rejects duplicated concern keys", async () => {
    const res = await updateClientProfile(profileInput({ concerns: ["anxiety", "anxiety"] }));
    expect(res).toEqual({ ok: false, error: "invalid" });
  });
});

describe("updateClientProfile — writes", () => {
  it("updates the user row then the profile row with exactly the parsed values", async () => {
    const res = await updateClientProfile(profileInput({ name: "  Sahar  " }));
    expect(res).toEqual({ ok: true });
    expect(h.update).toHaveBeenCalledTimes(2);
    expect(h.update.mock.calls[0][0]).toBe(user);
    expect(h.update.mock.calls[1][0]).toBe(clientProfiles);

    const userSet = h.updateSet.mock.calls[0][0];
    expect(userSet.name).toBe("Sahar"); // trimmed at the boundary
    expect(userSet.phone).toBe("+15551234567");
    expect(userSet.updatedAt).toBeInstanceOf(Date);

    const profileSet = h.updateSet.mock.calls[1][0];
    expect(profileSet.concerns).toEqual(["anxiety", "migration"]);
    expect(profileSet.preferredDialect).toBe("farsi");
    expect(profileSet.budgetTier).toBe("standard");
    expect(profileSet.updatedAt).toBeInstanceOf(Date);
    expect(h.updateWhere).toHaveBeenCalledTimes(2);
  });

  it("clears the phone (stopping SMS reminders) when the field is emptied", async () => {
    await updateClientProfile(profileInput({ phone: "" }));
    expect(h.updateSet.mock.calls[0][0].phone).toBeNull();
  });

  it("treats an omitted phone as cleared via the schema default", async () => {
    const { phone, ...rest } = profileInput();
    void phone;
    await updateClientProfile(rest);
    expect(h.updateSet.mock.calls[0][0].phone).toBeNull();
  });

  it("revalidates the dashboard and profile pages", async () => {
    await updateClientProfile(profileInput());
    expect(h.revalidatePath).toHaveBeenCalledWith("/dashboard");
    expect(h.revalidatePath).toHaveBeenCalledWith("/dashboard/profile");
  });
});

describe("updateClientPreferences — timezone boundary", () => {
  it.each(["America/Los_Angeles", "Europe/London", "Asia/Dubai", "Asia/Tehran", "UTC"])(
    "accepts the resolvable IANA zone %s",
    async (timezone) => {
      const res = await updateClientPreferences(prefsInput({ timezone }));
      expect(res).toEqual({ ok: true });
      expect(h.updateSet.mock.calls[0][0].timezone).toBe(timezone);
    }
  );

  it.each([
    ["a made-up zone", "Not/AZone"],
    ["an empty string", ""],
    ["a zone name over 64 chars", `America/${"x".repeat(60)}`],
  ])("rejects %s — a bad zone would render sessions at the wrong hour", async (_label, timezone) => {
    const res = await updateClientPreferences(asPrefsInput(prefsInput({ timezone })));
    expect(res).toEqual({ ok: false, error: "invalid" });
    expect(h.update).not.toHaveBeenCalled();
  });
});

describe("updateClientPreferences — other fields and writes", () => {
  it.each([
    ["unsupported locale", { preferredLocale: "de" }],
    ["stringly-typed sharing flag", { shareProgressWithTherapist: "true" }],
    ["numeric sharing flag", { shareProgressWithTherapist: 1 }],
  ])("rejects %s", async (_label, over) => {
    const res = await updateClientPreferences(asPrefsInput({ ...prefsInput(), ...over }));
    expect(res).toEqual({ ok: false, error: "invalid" });
    expect(h.update).not.toHaveBeenCalled();
  });

  it("rejects non-client sessions and missing profiles like the profile action", async () => {
    h.getSession.mockResolvedValue({ user: { id: "t", role: "therapist" } });
    expect(await updateClientPreferences(prefsInput())).toEqual({
      ok: false,
      error: "unauthorized",
    });
    h.getSession.mockResolvedValue(CLIENT_SESSION);
    h.findClientProfile.mockResolvedValue(undefined);
    expect(await updateClientPreferences(prefsInput())).toEqual({ ok: false, error: "no_profile" });
    expect(h.update).not.toHaveBeenCalled();
  });

  it("writes only the profile row, with the exact preference values", async () => {
    const res = await updateClientPreferences(
      prefsInput({ timezone: "Europe/London", preferredLocale: "en", shareProgressWithTherapist: true })
    );
    expect(res).toEqual({ ok: true });
    expect(h.update).toHaveBeenCalledTimes(1);
    expect(h.update).toHaveBeenCalledWith(clientProfiles);
    const set = h.updateSet.mock.calls[0][0];
    expect(set.timezone).toBe("Europe/London");
    expect(set.preferredLocale).toBe("en");
    expect(set.shareProgressWithTherapist).toBe(true);
    expect(set.updatedAt).toBeInstanceOf(Date);
    expect(h.revalidatePath).toHaveBeenCalledWith("/dashboard");
    expect(h.revalidatePath).toHaveBeenCalledWith("/dashboard/settings");
    expect(h.revalidatePath).toHaveBeenCalledWith("/progress");
  });
});

describe("getAccountContext — role branching", () => {
  it("returns null when signed out", async () => {
    h.getSession.mockResolvedValue(null);
    expect(await getAccountContext()).toBeNull();
    expect(h.getClientProfile).not.toHaveBeenCalled();
    expect(h.getTherapistProfile).not.toHaveBeenCalled();
  });

  it("resolves a therapist with a practice profile", async () => {
    const session = { user: { id: "user_t", role: "therapist" } };
    const profile = { id: "tp_1", userId: "user_t" };
    h.getSession.mockResolvedValue(session);
    h.getTherapistProfile.mockResolvedValue(profile);
    expect(await getAccountContext()).toEqual({ user: session.user, role: "therapist", profile });
    expect(h.getTherapistProfile).toHaveBeenCalledWith("user_t");
    expect(h.getClientProfile).not.toHaveBeenCalled();
  });

  it("marks a therapist without a profile row as still onboarding", async () => {
    const session = { user: { id: "user_t", role: "therapist" } };
    h.getSession.mockResolvedValue(session);
    h.getTherapistProfile.mockResolvedValue(null);
    expect(await getAccountContext()).toEqual({
      user: session.user,
      role: "onboarding",
      profile: null,
    });
  });

  it("resolves a client with an intake profile", async () => {
    h.getSession.mockResolvedValue(CLIENT_SESSION);
    h.getClientProfile.mockResolvedValue(PROFILE_ROW);
    expect(await getAccountContext()).toEqual({
      user: CLIENT_SESSION.user,
      role: "client",
      profile: PROFILE_ROW,
    });
    expect(h.getClientProfile).toHaveBeenCalledWith("user_1");
    expect(h.getTherapistProfile).not.toHaveBeenCalled();
  });

  it("marks a client without an intake row as still onboarding", async () => {
    h.getSession.mockResolvedValue(CLIENT_SESSION);
    h.getClientProfile.mockResolvedValue(null);
    expect(await getAccountContext()).toEqual({
      user: CLIENT_SESSION.user,
      role: "onboarding",
      profile: null,
    });
  });
});

describe("getAccountDetails", () => {
  it("returns the single account row when it exists", async () => {
    const row = {
      name: "Sahar",
      email: "c@example.com",
      emailVerified: true,
      phone: "+15551234567",
      image: null,
      twoFactorEnabled: false,
      createdAt: new Date("2026-01-01T00:00:00Z"),
    };
    h.selectLimit.mockResolvedValue([row]);
    expect(await getAccountDetails("user_1")).toEqual(row);
    expect(h.select).toHaveBeenCalledTimes(1);
  });

  it("returns null (not undefined) for an unknown user", async () => {
    h.selectLimit.mockResolvedValue([]);
    expect(await getAccountDetails("user_missing")).toBeNull();
  });
});
