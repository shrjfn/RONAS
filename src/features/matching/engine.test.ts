import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { therapistProfiles, user } from "../../db/schema";
import { findMatches, type MatchCandidate } from "./engine";

// ---------------------------------------------------------------------------
// Mocks — no database, no network, no env secrets.
// ---------------------------------------------------------------------------

type ProfileRow = {
  profile: {
    id: string;
    nameFa: string | null;
    headline: string | null;
    headlineFa: string | null;
    bio: string | null;
    bioFa: string | null;
    specialties: string[];
    dialects: string[];
    sessionPriceCents: number;
    currency: string;
    timezone: string;
    vettingStatus: string;
  };
  name: string;
};

const h = vi.hoisted(() => {
  const state = { rows: [] as unknown[] };
  const where = vi.fn(() => Promise.resolve(state.rows));
  const innerJoin = vi.fn(() => ({ where }));
  const create = vi.fn();
  return { state, where, innerJoin, create };
});

vi.mock("server-only", () => ({}));

// There is no vitest config wiring the `@/*` tsconfig alias, so the aliased
// imports inside engine.ts are redirected here (to the real modules where the
// real values matter).
vi.mock("@/db/schema", async () => await import("../../db/schema"));
vi.mock("@/features/onboarding/constants", async () => await import("../onboarding/constants"));

vi.mock("@/db", () => ({
  db: {
    select: () => ({
      from: () => ({
        innerJoin: h.innerJoin,
      }),
    }),
  },
}));

// engine.ts only imports `eq` from drizzle-orm; tag its args so the test can
// assert exactly which WHERE clause the candidate query was built with.
vi.mock("drizzle-orm", () => ({
  eq: (left: unknown, right: unknown) => ({ __eq: [left, right] }),
}));

vi.mock("@anthropic-ai/sdk", () => ({
  default: class MockAnthropic {
    messages = { create: h.create };
  },
}));

// ---------------------------------------------------------------------------
// Fixtures
// ---------------------------------------------------------------------------

type Needs = Parameters<typeof findMatches>[0];

const baseNeeds: Needs = {
  concerns: ["anxiety"],
  preferredDialect: "farsi",
  budgetTier: "standard", // max 6500 cents
  timezone: "Europe/London",
};

function match(over: Partial<Needs> = {}) {
  return findMatches({ ...baseNeeds, ...over });
}

function row(over: Partial<ProfileRow["profile"]> & { name?: string } = {}): ProfileRow {
  const { name, ...profile } = over;
  return {
    name: name ?? "Dr. Test",
    profile: {
      id: "t-default",
      nameFa: null,
      headline: null,
      headlineFa: null,
      bio: null,
      bioFa: null,
      specialties: ["anxiety"],
      dialects: ["farsi"],
      sessionPriceCents: 5000,
      currency: "USD",
      timezone: "Europe/Berlin",
      vettingStatus: "approved",
      ...profile,
    },
  };
}

function setRows(...rows: ProfileRow[]) {
  h.state.rows = rows;
}

function claudeReturnsText(text: string) {
  h.create.mockResolvedValue({ content: [{ type: "text", text }] });
}

function claudeRanks(rankedIds: string[]) {
  claudeReturnsText(JSON.stringify({ rankedIds }));
}

function ids(candidates: MatchCandidate[]) {
  return candidates.map((c) => c.therapistId);
}

beforeEach(() => {
  h.state.rows = [];
  h.where.mockClear();
  h.innerJoin.mockClear();
  h.create.mockReset();
  // The re-rank must stay off unless a test opts in (empty string is falsy).
  vi.stubEnv("ANTHROPIC_API_KEY", "");
});

afterEach(() => {
  vi.unstubAllEnvs();
});

// ---------------------------------------------------------------------------
// Deterministic eligibility filter — the safety boundary
// ---------------------------------------------------------------------------

describe("findMatches — eligibility filter", () => {
  it("queries only vetting-approved therapists, joined to their user record", async () => {
    await match();
    expect(h.where).toHaveBeenCalledTimes(1);
    expect(h.where).toHaveBeenCalledWith({
      __eq: [therapistProfiles.vettingStatus, "approved"],
    });
    expect(h.innerJoin).toHaveBeenCalledWith(user, {
      __eq: [therapistProfiles.userId, user.id],
    });
  });

  it("excludes therapists who do not offer the preferred dialect, regardless of fit", async () => {
    setRows(
      // Perfect specialty + timezone + price fit — but wrong dialect.
      row({
        id: "wrong-dialect",
        dialects: ["english"],
        specialties: ["anxiety"],
        timezone: "Europe/London",
        sessionPriceCents: 100,
      }),
      row({ id: "right-dialect", specialties: [] })
    );
    const result = await match();
    expect(ids(result)).toEqual(["right-dialect"]);
  });

  it("excludes therapists priced above the tier max; the boundary price is allowed", async () => {
    setRows(
      row({ id: "at-max", sessionPriceCents: 6500 }),
      row({ id: "over-max", sessionPriceCents: 6501 })
    );
    const result = await match({ budgetTier: "standard" });
    expect(ids(result)).toEqual(["at-max"]);
  });

  it("applies each budget tier's own price ceiling", async () => {
    setRows(row({ id: "mid-price", sessionPriceCents: 4500 }));
    expect(ids(await match({ budgetTier: "reduced" }))).toEqual(["mid-price"]); // max 5000
    expect(ids(await match({ budgetTier: "sliding" }))).toEqual([]); // max 4000
  });

  it("returns an empty list when there are no approved therapists", async () => {
    setRows();
    await expect(match()).resolves.toEqual([]);
  });

  it("returns an empty list (and never calls Claude) when every candidate is filtered out", async () => {
    vi.stubEnv("ANTHROPIC_API_KEY", "test-key");
    setRows(
      row({ id: "a", dialects: ["dari"] }),
      row({ id: "b", sessionPriceCents: 99_999 })
    );
    await expect(match()).resolves.toEqual([]);
    expect(h.create).not.toHaveBeenCalled();
  });
});

// ---------------------------------------------------------------------------
// Scoring and ranking
// ---------------------------------------------------------------------------

describe("findMatches — scoring", () => {
  it("scores overlap + 0.5 timezone bonus + price bonus", async () => {
    setRows(
      row({
        id: "t1",
        specialties: ["anxiety", "migration", "grief"],
        timezone: "Asia/Tehran",
        sessionPriceCents: 5200,
      })
    );
    const [only] = await match({
      concerns: ["anxiety", "migration"],
      timezone: "Asia/Tehran",
    });
    // 2 shared concerns + 0.5 tz + ((6500 - 5200) / 6500) / 4 = 2.55
    expect(only.score).toBeCloseTo(2.55, 10);
    expect(only.sharedConcerns).toEqual(["anxiety", "migration"]);
  });

  it("lists sharedConcerns as the intersection only, in specialty order", async () => {
    setRows(row({ id: "t1", specialties: ["grief", "migration", "anxiety"] }));
    const [only] = await match({ concerns: ["anxiety", "migration"] });
    expect(only.sharedConcerns).toEqual(["migration", "anxiety"]);
  });

  it("specialty overlap always dominates timezone and price bonuses", async () => {
    setRows(
      // One shared concern with the best possible bonuses (~1.75 max).
      row({
        id: "one-overlap-perfect-bonuses",
        specialties: ["anxiety"],
        timezone: "Europe/London",
        sessionPriceCents: 1,
      }),
      // Two shared concerns, worst bonuses (score 2).
      row({
        id: "two-overlap-no-bonuses",
        specialties: ["anxiety", "depression"],
        timezone: "Asia/Dubai",
        sessionPriceCents: 6500,
      })
    );
    const result = await match({ concerns: ["anxiety", "depression"] });
    expect(ids(result)).toEqual(["two-overlap-no-bonuses", "one-overlap-perfect-bonuses"]);
  });

  it("breaks equal-overlap ties in favor of the client's timezone", async () => {
    setRows(
      row({ id: "far", timezone: "Asia/Tehran" }),
      row({ id: "near", timezone: "Europe/London" })
    );
    const result = await match({ timezone: "Europe/London" });
    expect(ids(result)).toEqual(["near", "far"]);
  });

  it("breaks equal-overlap, equal-timezone ties in favor of the cheaper therapist", async () => {
    setRows(
      row({ id: "pricey", sessionPriceCents: 6000 }),
      row({ id: "cheap", sessionPriceCents: 3000 })
    );
    const result = await match();
    expect(ids(result)).toEqual(["cheap", "pricey"]);
  });

  it("keeps database order for exact score ties (stable sort)", async () => {
    setRows(row({ id: "t1" }), row({ id: "t2" }), row({ id: "t3" }));
    const result = await match();
    expect(ids(result)).toEqual(["t1", "t2", "t3"]);
  });

  it("still returns candidates (bonus-only scores) when the client lists no concerns", async () => {
    setRows(
      row({ id: "far", timezone: "Asia/Dubai", sessionPriceCents: 6500 }),
      row({ id: "near", timezone: "Europe/London", sessionPriceCents: 6500 })
    );
    const result = await match({ concerns: [] });
    expect(ids(result)).toEqual(["near", "far"]);
    expect(result[0].sharedConcerns).toEqual([]);
    expect(result[0].score).toBeCloseTo(0.5, 10);
  });

  it("maps the full profile through, keeping money as integer minor units + currency", async () => {
    setRows(
      row({
        id: "t1",
        name: "Dr. Roya",
        nameFa: "دکتر رؤیا",
        headline: "Anxiety specialist",
        headlineFa: "متخصص اضطراب",
        bio: "bio-en",
        bioFa: "bio-fa",
        specialties: ["anxiety", "grief"],
        dialects: ["farsi", "english"],
        sessionPriceCents: 5400,
        currency: "EUR",
        timezone: "Asia/Dubai",
      })
    );
    const [only] = await match();
    expect(only).toMatchObject({
      therapistId: "t1",
      name: "Dr. Roya",
      nameFa: "دکتر رؤیا",
      headline: "Anxiety specialist",
      headlineFa: "متخصص اضطراب",
      bio: "bio-en",
      bioFa: "bio-fa",
      specialties: ["anxiety", "grief"],
      dialects: ["farsi", "english"],
      sessionPriceCents: 5400,
      currency: "EUR",
      timezone: "Asia/Dubai",
    });
    expect(Number.isInteger(only.sessionPriceCents)).toBe(true);
  });
});

// ---------------------------------------------------------------------------
// Claude re-rank — may only reorder the pre-filtered list, and fails open
// ---------------------------------------------------------------------------

describe("findMatches — Claude re-rank", () => {
  const twoCandidates = () =>
    setRows(
      row({ id: "a", specialties: ["anxiety", "grief"] }), // higher score
      row({ id: "b", specialties: ["anxiety"] })
    );

  it("skips the API entirely when no key is configured", async () => {
    twoCandidates();
    const result = await match({ concerns: ["anxiety", "grief"] });
    expect(ids(result)).toEqual(["a", "b"]);
    expect(h.create).not.toHaveBeenCalled();
  });

  it("skips the API when fewer than two candidates remain", async () => {
    vi.stubEnv("ANTHROPIC_API_KEY", "test-key");
    setRows(row({ id: "solo" }));
    expect(ids(await match())).toEqual(["solo"]);
    expect(h.create).not.toHaveBeenCalled();
  });

  it("applies a valid permutation returned by Claude", async () => {
    vi.stubEnv("ANTHROPIC_API_KEY", "test-key");
    twoCandidates();
    claudeRanks(["b", "a"]);
    const result = await match({ concerns: ["anxiety", "grief"] });
    expect(ids(result)).toEqual(["b", "a"]);
    // The original candidate objects pass through untouched, and the model's
    // order wins even though "b" scored strictly lower deterministically —
    // i.e. the engine must not re-sort by score after the re-rank.
    expect(result[0].score).toBeLessThan(result[1].score);
    expect(result[0].sharedConcerns).toEqual(["anxiety"]);
    expect(result[1].sharedConcerns).toEqual(["anxiety", "grief"]);
  });

  it("never lets Claude introduce a therapist that failed the deterministic filter", async () => {
    vi.stubEnv("ANTHROPIC_API_KEY", "test-key");
    setRows(
      row({ id: "a" }),
      row({ id: "b" }),
      // Ineligible: wrong dialect — filtered before ranking.
      row({ id: "unlicensed", dialects: ["english"] })
    );
    // Claude tries to smuggle the filtered-out id back in (right length).
    claudeRanks(["unlicensed", "a"]);
    const result = await match();
    expect(ids(result)).toEqual(["a", "b"]); // deterministic order kept
    expect(ids(result)).not.toContain("unlicensed");
  });

  it("rejects a too-long ranking even when every id in it is valid", async () => {
    vi.stubEnv("ANTHROPIC_API_KEY", "test-key");
    twoCandidates();
    // All ids pass the membership check — only the length check can reject
    // this, so the test isolates it (membership alone is covered elsewhere).
    claudeRanks(["b", "a", "b"]);
    expect(ids(await match({ concerns: ["anxiety", "grief"] }))).toEqual(["a", "b"]);
  });

  it("rejects a ranking that drops a candidate", async () => {
    vi.stubEnv("ANTHROPIC_API_KEY", "test-key");
    twoCandidates();
    claudeRanks(["b"]);
    expect(ids(await match({ concerns: ["anxiety", "grief"] }))).toEqual(["a", "b"]);
  });

  // BUG (src/features/matching/engine.ts:142): the permutation check only
  // verifies length and set membership, not uniqueness. rankedIds = ["a", "a"]
  // for candidates {a, b} passes (length 2 === set size 2, every id known) and
  // the engine returns [a, a] — duplicating one eligible therapist and silently
  // dropping another. Correct behavior: reject non-permutations and fall back
  // to the deterministic order ["a", "b"].
  it.fails("rejects a ranking containing duplicate ids (currently accepted)", async () => {
    vi.stubEnv("ANTHROPIC_API_KEY", "test-key");
    twoCandidates();
    claudeRanks(["a", "a"]);
    const result = await match({ concerns: ["anxiety", "grief"] });
    expect(ids(result)).toEqual(["a", "b"]);
  });

  it("fails open to the deterministic order when the API call throws", async () => {
    vi.stubEnv("ANTHROPIC_API_KEY", "test-key");
    twoCandidates();
    h.create.mockRejectedValue(new Error("network down"));
    expect(ids(await match({ concerns: ["anxiety", "grief"] }))).toEqual(["a", "b"]);
  });

  it("fails open when the response has no text block", async () => {
    vi.stubEnv("ANTHROPIC_API_KEY", "test-key");
    twoCandidates();
    h.create.mockResolvedValue({ content: [] });
    expect(ids(await match({ concerns: ["anxiety", "grief"] }))).toEqual(["a", "b"]);
  });

  it("fails open when the response text is not valid JSON", async () => {
    vi.stubEnv("ANTHROPIC_API_KEY", "test-key");
    twoCandidates();
    claudeReturnsText("sorry, I cannot rank these");
    expect(ids(await match({ concerns: ["anxiety", "grief"] }))).toEqual(["a", "b"]);
  });

  it("fails open when the JSON parses but rankedIds is missing or not an array", async () => {
    vi.stubEnv("ANTHROPIC_API_KEY", "test-key");
    twoCandidates();

    // Wrong key: rankedIds is undefined.
    claudeReturnsText(JSON.stringify({ rankings: ["b", "a"] }));
    expect(ids(await match({ concerns: ["anxiety", "grief"] }))).toEqual(["a", "b"]);

    // A string whose .length equals the candidate count sneaks past the
    // length comparison; the .every TypeError must still fail open.
    claudeReturnsText(JSON.stringify({ rankedIds: "ba" }));
    expect(ids(await match({ concerns: ["anxiety", "grief"] }))).toEqual(["a", "b"]);
  });

  it("sends only concerns + dialect for the client, and only pre-filtered candidates", async () => {
    vi.stubEnv("ANTHROPIC_API_KEY", "test-key");
    const longBio = "x".repeat(1000);
    setRows(
      row({ id: "a", bio: longBio, bioFa: longBio }),
      row({ id: "b" }),
      row({ id: "filtered-out", dialects: ["dari"] })
    );
    claudeRanks(["a", "b"]);
    await match({ timezone: "America/Los_Angeles" });

    expect(h.create).toHaveBeenCalledTimes(1);
    const request = h.create.mock.calls[0][0] as {
      model: string;
      max_tokens: number;
      messages: { content: string }[];
    };
    expect(request.model).toBe(process.env.MATCHING_MODEL ?? "claude-sonnet-5");
    expect(request.max_tokens).toBe(1024);

    const payload = JSON.parse(request.messages[0].content) as {
      client: Record<string, unknown>;
      candidates: Record<string, unknown>[];
    };
    // No client PII: no timezone, no budget, no name — concerns + dialect only.
    expect(Object.keys(payload.client).sort()).toEqual(["concerns", "dialect"]);
    expect(JSON.stringify(payload)).not.toContain("America/Los_Angeles");
    // Ineligible therapists are not even shown to the model.
    expect(payload.candidates.map((c) => c.id)).toEqual(["a", "b"]);
    // Bios are truncated before leaving the platform.
    expect((payload.candidates[0].bio as string).length).toBe(500);
    expect((payload.candidates[0].bioFa as string).length).toBe(500);
    // Candidate names and prices are not part of the ranking payload.
    expect(payload.candidates[0]).not.toHaveProperty("name");
    expect(payload.candidates[0]).not.toHaveProperty("sessionPriceCents");
  });

  // MATCHING_MODEL is read once at module load, so this needs a fresh module
  // instance. Kept last: resetModules re-evaluates the (real) schema module,
  // and earlier tests assert identity against the original schema objects.
  it("honors the MATCHING_MODEL env override", async () => {
    vi.stubEnv("ANTHROPIC_API_KEY", "test-key");
    vi.stubEnv("MATCHING_MODEL", "claude-haiku-4-5");
    vi.resetModules();
    const fresh = await import("./engine");
    twoCandidates();
    claudeRanks(["b", "a"]);
    await fresh.findMatches({ ...baseNeeds, concerns: ["anxiety", "grief"] });
    expect(h.create).toHaveBeenCalledTimes(1);
    expect((h.create.mock.calls[0][0] as { model: string }).model).toBe("claude-haiku-4-5");
  });
});
