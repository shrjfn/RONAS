import { beforeEach, describe, expect, it, vi } from "vitest";

/**
 * progress/actions.ts and progress/queries.ts are server modules: session
 * store, db client, crypto, and the audit log are mocked so the suite runs
 * with no database, no network, and no env secrets. Exercised: the zod
 * boundaries, the client-only guards, that mood notes and goal titles are
 * ALWAYS stored encrypted (never plaintext — sensitive health data), and the
 * consent + audit-log rules around the therapist-facing shared view.
 */

const h = vi.hoisted(() => {
  const getSession = vi.fn();
  const findClient = vi.fn();
  const findGoal = vi.fn();
  const findGoals = vi.fn();
  const findMoods = vi.fn();
  const insertValues = vi.fn();
  // Bare vi.fn() (implementation via mockReturnValue) keeps the parameter
  // type as any[], so mock.calls[0][0] stays inspectable under strict TS.
  const insert = vi.fn();
  insert.mockReturnValue({ values: insertValues });
  const updateWhere = vi.fn();
  const updateSet = vi.fn();
  updateSet.mockReturnValue({ where: updateWhere });
  const update = vi.fn();
  update.mockReturnValue({ set: updateSet });
  const selectWhere = vi.fn();
  const innerJoin = vi.fn();
  innerJoin.mockReturnValue({ where: selectWhere });
  const selectFrom = vi.fn();
  selectFrom.mockReturnValue({ innerJoin });
  const select = vi.fn();
  select.mockReturnValue({ from: selectFrom });
  const revalidatePath = vi.fn();
  const recordAccess = vi.fn();
  // Reversible stand-in cipher that provably does NOT contain the plaintext.
  const encrypt = vi.fn((plaintext: string) => `enc:${Buffer.from(plaintext, "utf8").toString("base64")}`);
  const decrypt = vi.fn((stored: string) => Buffer.from(stored.slice(4), "base64").toString("utf8"));
  return {
    getSession,
    findClient,
    findGoal,
    findGoals,
    findMoods,
    insert,
    insertValues,
    update,
    updateSet,
    updateWhere,
    select,
    selectWhere,
    revalidatePath,
    recordAccess,
    encrypt,
    decrypt,
  };
});

// No vitest config maps the `@/*` tsconfig alias, so the specifiers below are
// registered as raw ids (factories are mandatory) and the schema mock simply
// re-exports the real, resolvable relative module.
vi.mock("server-only", () => ({}));
vi.mock("next/headers", () => ({ headers: async () => new Headers() }));
vi.mock("next/cache", () => ({ revalidatePath: h.revalidatePath }));
vi.mock("@/lib/auth", () => ({ auth: { api: { getSession: h.getSession } } }));
vi.mock("@/db/schema", () => import("../../db/schema"));
vi.mock("@/lib/crypto", () => ({ encrypt: h.encrypt, decrypt: h.decrypt }));
vi.mock("@/lib/audit", () => ({ recordAccess: h.recordAccess }));
vi.mock("@/db", () => ({
  db: {
    query: {
      clientProfiles: { findFirst: h.findClient },
      goals: { findFirst: h.findGoal, findMany: h.findGoals },
      moodEntries: { findMany: h.findMoods },
    },
    insert: h.insert,
    update: h.update,
    select: h.select,
  },
}));

import { clientProfiles, goals, moodEntries } from "../../db/schema";
import { addGoal, checkInMood, setProgressSharing, toggleGoal } from "./actions";
import { getGoals, getMoodEntries, getSharedProgress, getTherapistClients } from "./queries";

const CLIENT_SESSION = { user: { id: "user_1", role: "client" } };
const CLIENT = { id: "cl_1", userId: "user_1" };
const GOAL_ID = "9b2f7d3c-5a41-4e8e-9c6d-2f8a1b3c4d5e";

const enc = (s: string) => `enc:${Buffer.from(s, "utf8").toString("base64")}`;

beforeEach(() => {
  vi.clearAllMocks();
  h.getSession.mockResolvedValue(CLIENT_SESSION);
  h.findClient.mockResolvedValue(CLIENT);
  h.insertValues.mockResolvedValue(undefined);
  h.updateWhere.mockResolvedValue(undefined);
  h.findMoods.mockResolvedValue([]);
  h.findGoals.mockResolvedValue([]);
  h.recordAccess.mockResolvedValue(undefined);
});

describe("checkInMood — guards and validation", () => {
  it("rejects signed-out and non-client callers without touching the db", async () => {
    h.getSession.mockResolvedValue(null);
    expect(await checkInMood({ score: 3 })).toEqual({ ok: false, error: "unauthorized" });
    h.getSession.mockResolvedValue({ user: { id: "t", role: "therapist" } });
    expect(await checkInMood({ score: 3 })).toEqual({ ok: false, error: "unauthorized" });
    expect(h.findClient).not.toHaveBeenCalled();
    expect(h.insert).not.toHaveBeenCalled();
  });

  it("fails with unauthorized when the client profile row is missing", async () => {
    h.findClient.mockResolvedValue(undefined);
    expect(await checkInMood({ score: 3 })).toEqual({ ok: false, error: "unauthorized" });
    expect(h.insert).not.toHaveBeenCalled();
  });

  it.each([
    ["score below the 1–5 scale", { score: 0 }],
    ["score above the 1–5 scale", { score: 6 }],
    ["fractional score", { score: 3.5 }],
    ["stringly-typed score", { score: "3" }],
    ["note over 1000 chars", { score: 3, note: "x".repeat(1001) }],
  ])("rejects %s", async (_label, input) => {
    const res = await checkInMood(input as Parameters<typeof checkInMood>[0]);
    expect(res).toEqual({ ok: false, error: "invalid" });
    expect(h.insert).not.toHaveBeenCalled();
  });

  it("accepts both ends of the scale", async () => {
    expect(await checkInMood({ score: 1 })).toEqual({ ok: true });
    expect(await checkInMood({ score: 5 })).toEqual({ ok: true });
  });

  it("accepts a note at the exact 1000-char cap and stores it encrypted", async () => {
    const note = "n".repeat(1000);
    expect(await checkInMood({ score: 3, note })).toEqual({ ok: true });
    expect(h.insertValues.mock.calls[0][0].noteEncrypted).toBe(enc(note));
  });
});

describe("checkInMood — encryption at rest", () => {
  it("stores the note only through encrypt() — plaintext never reaches the row", async () => {
    const note = "hard week after the move";
    const res = await checkInMood({ score: 2, note });
    expect(res).toEqual({ ok: true });
    expect(h.insert).toHaveBeenCalledWith(moodEntries);
    const values = h.insertValues.mock.calls[0][0];
    expect(h.encrypt).toHaveBeenCalledWith(note);
    expect(values.noteEncrypted).toBe(enc(note));
    expect(values.clientId).toBe("cl_1");
    expect(values.score).toBe(2);
    // The serialized row must not leak the plaintext anywhere.
    expect(JSON.stringify(values)).not.toContain("hard week");
  });

  it("stores null (not an encrypted empty string) when the note is absent or blank", async () => {
    await checkInMood({ score: 4 });
    expect(h.insertValues.mock.calls[0][0].noteEncrypted).toBeNull();
    await checkInMood({ score: 4, note: "   " }); // trims to ""
    expect(h.insertValues.mock.calls[1][0].noteEncrypted).toBeNull();
    expect(h.encrypt).not.toHaveBeenCalled();
  });
});

describe("addGoal", () => {
  it.each([
    ["empty title", { title: "" }],
    ["whitespace-only title", { title: "   " }],
    ["title over 200 chars", { title: "x".repeat(201) }],
  ])("rejects %s", async (_label, input) => {
    expect(await addGoal(input)).toEqual({ ok: false, error: "invalid" });
    expect(h.insert).not.toHaveBeenCalled();
  });

  it("stores the goal title encrypted, keyed to the session's client", async () => {
    const res = await addGoal({ title: "Sleep before midnight" });
    expect(res).toEqual({ ok: true });
    expect(h.insert).toHaveBeenCalledWith(goals);
    const values = h.insertValues.mock.calls[0][0];
    expect(values.titleEncrypted).toBe(enc("Sleep before midnight"));
    expect(values.clientId).toBe("cl_1");
    expect(JSON.stringify(values)).not.toContain("Sleep before midnight");
    expect(h.revalidatePath).toHaveBeenCalledWith("/progress");
  });

  it("accepts a title at the exact 200-char cap", async () => {
    const title = "g".repeat(200);
    expect(await addGoal({ title })).toEqual({ ok: true });
    expect(h.insertValues.mock.calls[0][0].titleEncrypted).toBe(enc(title));
  });

  it("rejects non-clients", async () => {
    h.getSession.mockResolvedValue(null);
    expect(await addGoal({ title: "x" })).toEqual({ ok: false, error: "unauthorized" });
  });
});

describe("toggleGoal", () => {
  it("rejects a malformed goal id before looking anything up", async () => {
    expect(await toggleGoal({ goalId: "not-a-uuid" })).toEqual({ ok: false, error: "invalid" });
    expect(h.findGoal).not.toHaveBeenCalled();
  });

  it("treats another client's goal as not found — ownership is in the query", async () => {
    h.findGoal.mockResolvedValue(undefined);
    expect(await toggleGoal({ goalId: GOAL_ID })).toEqual({ ok: false, error: "invalid" });
    expect(h.update).not.toHaveBeenCalled();
  });

  it("completes an active goal, stamping completedAt", async () => {
    h.findGoal.mockResolvedValue({ id: GOAL_ID, clientId: "cl_1", status: "active" });
    expect(await toggleGoal({ goalId: GOAL_ID })).toEqual({ ok: true });
    expect(h.update).toHaveBeenCalledWith(goals);
    const set = h.updateSet.mock.calls[0][0];
    expect(set.status).toBe("done");
    expect(set.completedAt).toBeInstanceOf(Date);
  });

  it("reopens a done goal, clearing completedAt", async () => {
    h.findGoal.mockResolvedValue({ id: GOAL_ID, clientId: "cl_1", status: "done" });
    expect(await toggleGoal({ goalId: GOAL_ID })).toEqual({ ok: true });
    const set = h.updateSet.mock.calls[0][0];
    expect(set.status).toBe("active");
    expect(set.completedAt).toBeNull();
  });
});

describe("setProgressSharing", () => {
  it.each([["string flag", "true"], ["numeric flag", 1], ["missing flag", undefined]])(
    "rejects a %s",
    async (_label, share) => {
      const res = await setProgressSharing(
        { share } as unknown as Parameters<typeof setProgressSharing>[0]
      );
      expect(res).toEqual({ ok: false, error: "invalid" });
      expect(h.update).not.toHaveBeenCalled();
    }
  );

  it.each([true, false])("persists share=%s on the client profile", async (share) => {
    expect(await setProgressSharing({ share })).toEqual({ ok: true });
    expect(h.update).toHaveBeenCalledWith(clientProfiles);
    const set = h.updateSet.mock.calls[0][0];
    expect(set.shareProgressWithTherapist).toBe(share);
    expect(set.updatedAt).toBeInstanceOf(Date);
    expect(h.revalidatePath).toHaveBeenCalledWith("/progress");
  });

  it("rejects non-clients", async () => {
    h.getSession.mockResolvedValue({ user: { id: "t", role: "therapist" } });
    expect(await setProgressSharing({ share: true })).toEqual({ ok: false, error: "unauthorized" });
  });
});

describe("getMoodEntries / getGoals — decryption at the read edge", () => {
  it("decrypts notes and passes null notes through", async () => {
    const t1 = new Date("2026-07-20T10:00:00Z");
    const t2 = new Date("2026-07-21T10:00:00Z");
    h.findMoods.mockResolvedValue([
      { id: "m2", score: 4, noteEncrypted: enc("better today"), createdAt: t2 },
      { id: "m1", score: 2, noteEncrypted: null, createdAt: t1 },
    ]);
    expect(await getMoodEntries("cl_1")).toEqual([
      { id: "m2", score: 4, note: "better today", createdAt: t2 },
      { id: "m1", score: 2, note: null, createdAt: t1 },
    ]);
    expect(h.decrypt).toHaveBeenCalledTimes(1);
  });

  it("decrypts every goal title", async () => {
    const t = new Date("2026-07-01T00:00:00Z");
    h.findGoals.mockResolvedValue([
      { id: "g1", titleEncrypted: enc("Walk daily"), status: "active", createdAt: t },
      { id: "g2", titleEncrypted: enc("Call mom"), status: "done", createdAt: t },
    ]);
    expect(await getGoals("cl_1")).toEqual([
      { id: "g1", title: "Walk daily", status: "active", createdAt: t },
      { id: "g2", title: "Call mom", status: "done", createdAt: t },
    ]);
  });
});

describe("getSharedProgress — consent gate and audit trail", () => {
  const OPTS = { therapistId: "tp_1", therapistUserId: "user_t", clientId: "cl_1" };

  const clientRow = (over: Partial<{ selectedTherapistId: string | null; share: boolean }> = {}) => ({
    profile: {
      id: "cl_1",
      selectedTherapistId: over.selectedTherapistId ?? "tp_1",
      shareProgressWithTherapist: over.share ?? true,
    },
    name: "Client Name",
  });

  it("returns null for an unknown client and records nothing in the audit log", async () => {
    h.selectWhere.mockResolvedValue([]);
    expect(await getSharedProgress(OPTS)).toBeNull();
    expect(h.recordAccess).not.toHaveBeenCalled();
    expect(h.findMoods).not.toHaveBeenCalled();
  });

  it("refuses a therapist the client did not select — no data, no audit entry", async () => {
    h.selectWhere.mockResolvedValue([clientRow({ selectedTherapistId: "tp_other" })]);
    expect(await getSharedProgress(OPTS)).toBeNull();
    expect(h.recordAccess).not.toHaveBeenCalled();
    expect(h.findMoods).not.toHaveBeenCalled();
  });

  it("refuses when sharing is off (the default) even for the selected therapist", async () => {
    h.selectWhere.mockResolvedValue([clientRow({ share: false })]);
    expect(await getSharedProgress(OPTS)).toBeNull();
    expect(h.recordAccess).not.toHaveBeenCalled();
  });

  it("returns decrypted progress and audit-logs the access before reading the data", async () => {
    h.selectWhere.mockResolvedValue([clientRow()]);
    const t = new Date("2026-07-25T09:00:00Z");
    h.findMoods.mockResolvedValue([
      { id: "m1", score: 3, noteEncrypted: enc("okay"), createdAt: t },
    ]);
    h.findGoals.mockResolvedValue([
      { id: "g1", titleEncrypted: enc("Journal"), status: "active", createdAt: t },
    ]);

    const res = await getSharedProgress(OPTS);
    expect(res).toEqual({
      clientName: "Client Name",
      moods: [{ id: "m1", score: 3, note: "okay", createdAt: t }],
      goals: [{ id: "g1", title: "Journal", status: "active", createdAt: t }],
    });
    expect(h.recordAccess).toHaveBeenCalledTimes(1);
    expect(h.recordAccess).toHaveBeenCalledWith({
      actorUserId: "user_t",
      action: "progress.view",
      subjectClientId: "cl_1",
    });
    // Audit entry is written before the sensitive rows are read.
    expect(h.recordAccess.mock.invocationCallOrder[0]).toBeLessThan(
      h.findMoods.mock.invocationCallOrder[0]
    );
  });
});

describe("getTherapistClients", () => {
  it("returns the accepted-match client list as selected", async () => {
    const rows = [
      { clientId: "cl_1", name: "A", sharing: true },
      { clientId: "cl_2", name: "B", sharing: false },
    ];
    h.selectWhere.mockResolvedValue(rows);
    expect(await getTherapistClients("tp_1")).toEqual(rows);
  });
});
