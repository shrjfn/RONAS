import { beforeEach, describe, expect, it, vi } from "vitest";
import { buildIcsFeed, ensureCalendarToken, getFeedBookings } from "./calendar";

// calendar.ts is a server module: neutralize the "server-only" guard and the
// database client so the pure ICS logic and the query orchestration can run
// as units (no db, no network, no env).
vi.mock("server-only", () => ({}));

const h = vi.hoisted(() => {
  const updateWhere = vi.fn(() => Promise.resolve());
  const updateSet = vi.fn(() => ({ where: updateWhere }));
  const update = vi.fn(() => ({ set: updateSet }));
  return {
    therapistFindFirst: vi.fn(),
    clientFindFirst: vi.fn(),
    userFindFirst: vi.fn(),
    bookingsFindMany: vi.fn(),
    updateWhere,
    updateSet,
    update,
  };
});

vi.mock("@/db", () => ({
  db: {
    query: {
      therapistProfiles: { findFirst: h.therapistFindFirst },
      clientProfiles: { findFirst: h.clientFindFirst },
      user: { findFirst: h.userFindFirst },
      bookings: { findMany: h.bookingsFindMany },
    },
    update: h.update,
  },
}) as unknown as typeof import("@/db"));

// Column markers keep the where-clauses inspectable without a live schema.
vi.mock("@/db/schema", () => ({
  bookings: {
    status: "bookings.status",
    startsAt: "bookings.startsAt",
    therapistId: "bookings.therapistId",
    clientId: "bookings.clientId",
  },
  therapistProfiles: { userId: "therapistProfiles.userId" },
  clientProfiles: { userId: "clientProfiles.userId" },
  user: { id: "user.id" },
}) as unknown as typeof import("@/db/schema"));

vi.mock("drizzle-orm", () => ({
  eq: (col: unknown, val: unknown) => ({ op: "eq", col, val }),
  gte: (col: unknown, val: unknown) => ({ op: "gte", col, val }),
  inArray: (col: unknown, val: unknown) => ({ op: "inArray", col, val }),
  and: (...c: unknown[]) => ({ op: "and", c }),
}) as unknown as typeof import("drizzle-orm"));

const SESSION = { id: "bk_1", startsAt: new Date("2026-03-03T17:00:00Z"), durationMin: 50 };

describe("buildIcsFeed — structure", () => {
  it("wraps events in a VCALENDAR envelope with the required properties", () => {
    const feed = buildIcsFeed([SESSION]);
    const lines = feed.split("\r\n");
    expect(lines[0]).toBe("BEGIN:VCALENDAR");
    expect(lines).toContain("VERSION:2.0");
    expect(lines).toContain("PRODID:-//RONAS//Sessions//EN");
    expect(lines).toContain("CALSCALE:GREGORIAN");
    expect(lines).toContain("X-WR-CALNAME:RONAS");
    expect(feed.endsWith("END:VCALENDAR\r\n")).toBe(true);
  });

  it("uses CRLF line endings exclusively (RFC 5545)", () => {
    const feed = buildIcsFeed([SESSION, { ...SESSION, id: "bk_2" }]);
    const lines = feed.split("\r\n");
    expect(lines.some((l) => l.includes("\n") || l.includes("\r"))).toBe(false);
  });

  it("emits one balanced VEVENT per booking, in input order", () => {
    const feed = buildIcsFeed([
      { id: "a", startsAt: new Date("2026-03-03T17:00:00Z"), durationMin: 50 },
      { id: "b", startsAt: new Date("2026-03-10T16:00:00Z"), durationMin: 50 },
    ]);
    const uids = feed.split("\r\n").filter((l) => l.startsWith("UID:"));
    expect(uids).toEqual(["UID:a@ronas", "UID:b@ronas"]);
    expect(feed.match(/BEGIN:VEVENT/g)).toHaveLength(2);
    expect(feed.match(/END:VEVENT/g)).toHaveLength(2);
  });

  it("produces a valid empty calendar when there are no sessions", () => {
    const feed = buildIcsFeed([]);
    expect(feed).not.toContain("VEVENT");
    expect(feed.startsWith("BEGIN:VCALENDAR\r\n")).toBe(true);
    expect(feed.endsWith("END:VCALENDAR\r\n")).toBe(true);
  });

  it("never leaks health context: every summary is the neutral label", () => {
    const feed = buildIcsFeed([SESSION, { ...SESSION, id: "bk_2" }]);
    const summaries = feed.split("\r\n").filter((l) => l.startsWith("SUMMARY"));
    expect(summaries).toEqual(["SUMMARY:RONAS session", "SUMMARY:RONAS session"]);
  });
});

describe("buildIcsFeed — UTC handling", () => {
  it("renders DTSTART/DTEND as UTC instants in basic format", () => {
    const feed = buildIcsFeed([SESSION]);
    expect(feed).toContain("DTSTART:20260303T170000Z");
    expect(feed).toContain("DTEND:20260303T175000Z"); // 50 minutes later
  });

  it("computes DTEND across a midnight boundary", () => {
    const feed = buildIcsFeed([
      { id: "x", startsAt: new Date("2026-03-03T23:30:00Z"), durationMin: 50 },
    ]);
    expect(feed).toContain("DTSTART:20260303T233000Z");
    expect(feed).toContain("DTEND:20260304T002000Z");
  });

  it("strips sub-second precision from timestamps", () => {
    const feed = buildIcsFeed([
      { id: "x", startsAt: new Date("2026-03-03T17:00:00.789Z"), durationMin: 50 },
    ]);
    expect(feed).toContain("DTSTART:20260303T170000Z");
    expect(feed).not.toContain(".789");
    expect(feed).not.toContain("789Z");
  });

  it("stamps DTSTAMP from the current time, in UTC", () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date("2026-03-15T08:30:00Z"));
    try {
      const feed = buildIcsFeed([SESSION]);
      expect(feed).toContain("DTSTAMP:20260315T083000Z");
    } finally {
      vi.useRealTimers();
    }
  });

  it("keeps a session spanning a DST transition as fixed UTC instants", () => {
    // 01:30 PST on Sun 2026-03-08 (09:30Z) — the wall clock jumps to 03:00
    // mid-session, but the ICS feed stores absolute UTC, so the duration
    // stays exactly 50 minutes of real time.
    const feed = buildIcsFeed([
      { id: "dst", startsAt: new Date("2026-03-08T09:30:00Z"), durationMin: 50 },
    ]);
    expect(feed).toContain("DTSTART:20260308T093000Z");
    expect(feed).toContain("DTEND:20260308T102000Z");
  });
});

describe("getFeedBookings", () => {
  const now = new Date("2026-03-10T12:00:00Z");

  beforeEach(() => {
    h.therapistFindFirst.mockReset();
    h.clientFindFirst.mockReset();
    h.userFindFirst.mockReset();
    h.bookingsFindMany.mockReset();
    h.update.mockClear();
    h.updateSet.mockClear();
    h.updateWhere.mockClear();
  });

  it("returns [] for a therapist without a profile, without querying bookings", async () => {
    h.therapistFindFirst.mockResolvedValue(undefined);
    await expect(getFeedBookings("u1", "therapist", now)).resolves.toEqual([]);
    expect(h.bookingsFindMany).not.toHaveBeenCalled();
    expect(h.clientFindFirst).not.toHaveBeenCalled();
  });

  it("queries a therapist's confirmed/completed bookings since 7 days ago", async () => {
    h.therapistFindFirst.mockResolvedValue({ id: "tp1" });
    const rows = [{ id: "b1" }];
    h.bookingsFindMany.mockResolvedValue(rows);

    await expect(getFeedBookings("u1", "therapist", now)).resolves.toBe(rows);

    expect(h.therapistFindFirst).toHaveBeenCalledWith({
      where: { op: "eq", col: "therapistProfiles.userId", val: "u1" },
    });
    expect(h.bookingsFindMany).toHaveBeenCalledWith({
      where: {
        op: "and",
        c: [
          { op: "eq", col: "bookings.therapistId", val: "tp1" },
          { op: "inArray", col: "bookings.status", val: ["confirmed", "completed"] },
          // Exactly 7 x 24h before `now` — a UTC-instant lookback, no zone math.
          { op: "gte", col: "bookings.startsAt", val: new Date("2026-03-03T12:00:00Z") },
        ],
      },
    });
  });

  it("routes unknown roles through the client branch, never the therapist one", async () => {
    // The source treats every non-"therapist" role as a client feed owner; a
    // regression to an exact role match would silently drop e.g. admin users.
    h.clientFindFirst.mockResolvedValue(undefined);
    await expect(getFeedBookings("u3", "admin", now)).resolves.toEqual([]);
    expect(h.therapistFindFirst).not.toHaveBeenCalled();
    expect(h.clientFindFirst).toHaveBeenCalledWith({
      where: { op: "eq", col: "clientProfiles.userId", val: "u3" },
    });
  });

  it("returns [] for a client without a profile, without querying bookings", async () => {
    h.clientFindFirst.mockResolvedValue(undefined);
    await expect(getFeedBookings("u2", "client", now)).resolves.toEqual([]);
    expect(h.bookingsFindMany).not.toHaveBeenCalled();
    expect(h.therapistFindFirst).not.toHaveBeenCalled();
  });

  it("queries by client profile for any non-therapist role", async () => {
    h.clientFindFirst.mockResolvedValue({ id: "cp1" });
    const rows = [{ id: "b2" }];
    h.bookingsFindMany.mockResolvedValue(rows);

    await expect(getFeedBookings("u2", "client", now)).resolves.toBe(rows);

    expect(h.clientFindFirst).toHaveBeenCalledWith({
      where: { op: "eq", col: "clientProfiles.userId", val: "u2" },
    });
    expect(h.bookingsFindMany).toHaveBeenCalledWith({
      where: {
        op: "and",
        c: [
          { op: "eq", col: "bookings.clientId", val: "cp1" },
          { op: "inArray", col: "bookings.status", val: ["confirmed", "completed"] },
          { op: "gte", col: "bookings.startsAt", val: new Date("2026-03-03T12:00:00Z") },
        ],
      },
    });
  });
});

describe("ensureCalendarToken", () => {
  beforeEach(() => {
    h.userFindFirst.mockReset();
    h.update.mockClear();
    h.updateSet.mockClear();
    h.updateWhere.mockClear();
  });

  it("returns the existing token without rewriting it", async () => {
    h.userFindFirst.mockResolvedValue({ calendarToken: "tok-existing" });
    await expect(ensureCalendarToken("u1")).resolves.toBe("tok-existing");
    expect(h.update).not.toHaveBeenCalled();
  });

  it("mints a 48-char hex token on first use and persists it for that user", async () => {
    h.userFindFirst.mockResolvedValue({ calendarToken: null });
    const token = await ensureCalendarToken("u1");
    expect(token).toMatch(/^[0-9a-f]{48}$/); // 24 random bytes, hex-encoded
    expect(h.updateSet).toHaveBeenCalledWith({ calendarToken: token });
    expect(h.updateWhere).toHaveBeenCalledWith({ op: "eq", col: "user.id", val: "u1" });
  });

  it("still mints and persists when the user row is missing entirely", async () => {
    h.userFindFirst.mockResolvedValue(undefined);
    const token = await ensureCalendarToken("ghost");
    expect(token).toMatch(/^[0-9a-f]{48}$/);
    expect(h.updateSet).toHaveBeenCalledWith({ calendarToken: token });
    expect(h.updateWhere).toHaveBeenCalledWith({ op: "eq", col: "user.id", val: "ghost" });
  });

  it("mints unpredictable tokens — successive mints differ", async () => {
    h.userFindFirst.mockResolvedValue({ calendarToken: null });
    const a = await ensureCalendarToken("u1");
    const b = await ensureCalendarToken("u1");
    expect(a).not.toBe(b);
  });
});
