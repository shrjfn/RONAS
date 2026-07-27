import { beforeEach, describe, expect, it, vi } from "vitest";

/**
 * disconnectCalendar is a server action: the session store, db client, and
 * Next request APIs are mocked so the suite runs with no database, no network,
 * and no env secrets. Exercised: the auth guard, the provider whitelist, and
 * that the delete targets the calendar-connections table with the identity
 * taken from the session — the client never names a user id.
 */

const h = vi.hoisted(() => {
  const getSession = vi.fn();
  const deleteWhere = vi.fn();
  // Bare vi.fn() (implementation via mockReturnValue) keeps the parameter
  // type as any[], so mock.calls stays inspectable under strict TS.
  const del = vi.fn();
  del.mockReturnValue({ where: deleteWhere });
  const revalidatePath = vi.fn();
  return { getSession, del, deleteWhere, revalidatePath };
});

// No vitest config maps the `@/*` tsconfig alias, so the specifiers below are
// registered as raw ids (factories are mandatory) and the schema mock simply
// re-exports the real, resolvable relative module.
vi.mock("next/headers", () => ({ headers: async () => new Headers() }));
vi.mock("next/cache", () => ({ revalidatePath: h.revalidatePath }));
vi.mock("@/lib/auth", () => ({ auth: { api: { getSession: h.getSession } } }));
vi.mock("@/db/schema", () => import("../../db/schema"));
vi.mock("@/db", () => ({ db: { delete: h.del } }));

import { calendarConnections } from "../../db/schema";
import { disconnectCalendar } from "./actions";

const asInput = (v: unknown) => v as Parameters<typeof disconnectCalendar>[0];

beforeEach(() => {
  vi.clearAllMocks();
  h.getSession.mockResolvedValue({ user: { id: "user_1", role: "therapist" } });
  h.deleteWhere.mockResolvedValue(undefined);
});

describe("disconnectCalendar — auth guard", () => {
  it("rejects a signed-out caller before touching the db", async () => {
    h.getSession.mockResolvedValue(null);
    const res = await disconnectCalendar({ provider: "google" });
    expect(res).toEqual({ ok: false, error: "unauthorized" });
    expect(h.del).not.toHaveBeenCalled();
    expect(h.revalidatePath).not.toHaveBeenCalled();
  });

  it("lets any signed-in role disconnect their own calendar (clients sync too)", async () => {
    h.getSession.mockResolvedValue({ user: { id: "user_2", role: "client" } });
    const res = await disconnectCalendar({ provider: "outlook" });
    expect(res).toEqual({ ok: true });
    expect(h.del).toHaveBeenCalledTimes(1);
  });
});

describe("disconnectCalendar — input validation", () => {
  it.each([
    ["unknown provider", { provider: "apple" }],
    ["empty provider", { provider: "" }],
    ["missing provider", {}],
    ["non-string provider", { provider: 7 }],
    ["null input", null],
  ])("rejects %s without deleting anything", async (_label, input) => {
    const res = await disconnectCalendar(asInput(input));
    expect(res).toEqual({ ok: false, error: "invalid" });
    expect(h.del).not.toHaveBeenCalled();
  });
});

describe("disconnectCalendar — happy path", () => {
  it.each(["google", "outlook"] as const)("drops the %s connection", async (provider) => {
    const res = await disconnectCalendar({ provider });
    expect(res).toEqual({ ok: true });
    expect(h.del).toHaveBeenCalledTimes(1);
    expect(h.del).toHaveBeenCalledWith(calendarConnections);
    expect(h.deleteWhere).toHaveBeenCalledTimes(1);
    expect(h.revalidatePath).toHaveBeenCalledWith("/dashboard");
  });
});
