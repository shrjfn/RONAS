import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { Column, Param, SQL, StringChunk } from "drizzle-orm";
import { clientProfiles } from "../../db/schema";
import { CARE_PLAN, subscriptionPriceForTier } from "./pricing";

/**
 * auto-subscription.ts decides when the monthly plan takes over from prepaid
 * packages. The eligibility *rule* itself is pure (packages.ts, tested
 * there); these tests cover the decision flow around it: every gate returns
 * the right verdict, consent is a hard stop before any Stripe traffic, the
 * one-time activation claim happens before the charge and is rolled back on
 * failure, and the subscription is created with the client's sliding-scale
 * price in integer minor units.
 */

type Row = Record<string, unknown>;
type WriteCall = { table: unknown; values: Row; where?: unknown };

const h = vi.hoisted(() => {
  const state = {
    /** what getStripe() hands back; null = Stripe not configured */
    stripe: null as unknown,
    findFirst: vi.fn<() => Promise<Row | undefined>>(async () => undefined),
    /** queued `.returning()` results, one per update() call in order */
    updateReturns: [] as Row[][],
    updates: [] as WriteCall[],
    /** rows returned by db.select().from().where() (sweep candidates) */
    selectRows: [] as { id: string }[],
    selectCalls: 0,
    /** where-conditions passed to db.select(), to inspect the candidate filter */
    selectWheres: [] as unknown[],
    getClientSubscription: vi.fn<(clientId: string) => Promise<Row | undefined>>(
      async () => undefined
    ),
    getDeliveredSessionCount: vi.fn<(clientId: string, now?: Date) => Promise<number>>(
      async () => 0
    ),
    getPackageCredits: vi.fn<(clientId: string, now?: Date) => Promise<{ remaining: number }>>(
      async () => ({ remaining: 0 })
    ),
    reset() {
      state.stripe = null;
      state.findFirst.mockReset();
      state.findFirst.mockResolvedValue(undefined);
      state.updateReturns = [];
      state.updates = [];
      state.selectRows = [];
      state.selectCalls = 0;
      state.selectWheres = [];
      state.getClientSubscription.mockReset();
      state.getClientSubscription.mockResolvedValue(undefined);
      state.getDeliveredSessionCount.mockReset();
      state.getDeliveredSessionCount.mockResolvedValue(0);
      state.getPackageCredits.mockReset();
      state.getPackageCredits.mockResolvedValue({ remaining: 0 });
    },
  };
  return state;
});

vi.mock("server-only", () => ({}));
vi.mock("@/db/schema", () => import("../../db/schema"));
vi.mock("@/lib/stripe", () => ({ getStripe: () => h.stripe }));
vi.mock("./queries", () => ({
  getClientSubscription: h.getClientSubscription,
  getDeliveredSessionCount: h.getDeliveredSessionCount,
  getPackageCredits: h.getPackageCredits,
}));
vi.mock("@/db", () => ({
  db: {
    query: {
      clientProfiles: {
        findFirst: (...args: unknown[]) =>
          (h.findFirst as unknown as (...a: unknown[]) => Promise<Row | undefined>)(...args),
      },
    },
    update(table: unknown) {
      const call: WriteCall = { table, values: {} };
      return {
        set(values: Row) {
          call.values = values;
          return {
            where(condition: unknown) {
              call.where = condition;
              h.updates.push(call);
              const rows = h.updateReturns.shift() ?? [];
              return {
                returning: async () => rows,
                then(
                  onFulfilled?: ((value: Row[]) => unknown) | null,
                  onRejected?: ((reason: unknown) => unknown) | null
                ) {
                  return Promise.resolve(rows).then(onFulfilled, onRejected);
                },
              };
            },
          };
        },
      };
    },
    select() {
      h.selectCalls += 1;
      return {
        from: () => ({
          where: async (condition: unknown) => {
            h.selectWheres.push(condition);
            return h.selectRows;
          },
        }),
      };
    },
  },
}));

import { maybeActivateAutoSubscription, sweepAutoSubscriptions } from "./auto-subscription";

function sqlParams(node: unknown): unknown[] {
  if (node instanceof SQL) return node.queryChunks.flatMap(sqlParams);
  if (node instanceof Param) return [node.value];
  if (Array.isArray(node)) return node.flatMap(sqlParams);
  if (typeof node === "number" || typeof node === "boolean" || typeof node === "string") {
    return [node];
  }
  return [];
}

/**
 * Rendered shape of a drizzle SQL tree — column names and operators, params
 * as `?`. `isNull(...)` binds no params, so the at-most-once claim guard is
 * invisible to sqlParams and must be asserted on the rendered text.
 */
function sqlText(node: unknown): string {
  if (node instanceof SQL) return node.queryChunks.map(sqlText).join("");
  if (node instanceof StringChunk) return node.value.join("");
  if (node instanceof Param) return "?";
  if (node instanceof Column) return node.name;
  // raw values interpolated into a sql`` template stay primitive chunks
  if (typeof node === "number" || typeof node === "boolean" || typeof node === "string") {
    return "?";
  }
  return "";
}

function clientRow(over: Row = {}): Row {
  return {
    id: "cp_1",
    budgetTier: "standard",
    autoRenewOptIn: true,
    autoSubscriptionActivatedAt: null,
    stripeCustomerId: "cus_1",
    ...over,
  };
}

/** A Stripe fake where everything succeeds; individual tests break pieces. */
function fakeStripe() {
  return {
    products: {
      retrieve: vi.fn(async (id: string) => ({ id })),
      create: vi.fn(async (params: Row) => params),
    },
    customers: {
      retrieve: vi.fn(async () => ({
        deleted: false,
        invoice_settings: { default_payment_method: "pm_1" },
      })),
    },
    paymentMethods: {
      list: vi.fn(async () => ({ data: [] as { id: string }[] })),
    },
    subscriptions: {
      create: vi.fn(async (params: Row) => ({ id: "sub_1", ...params })),
    },
  };
}

const NOW = new Date("2026-07-27T09:00:00Z");

/** Baseline: fully eligible client, working Stripe, claim succeeds. */
function armEligible(stripe = fakeStripe()) {
  h.stripe = stripe;
  h.findFirst.mockResolvedValue(clientRow());
  h.getDeliveredSessionCount.mockResolvedValue(4);
  h.getPackageCredits.mockResolvedValue({ remaining: 0 });
  h.getClientSubscription.mockResolvedValue(undefined);
  h.updateReturns = [[{ id: "cp_1" }]];
  return stripe;
}

beforeEach(() => {
  h.reset();
});

afterEach(() => {
  vi.unstubAllEnvs();
});

describe("maybeActivateAutoSubscription — gates", () => {
  it("is not_configured without Stripe, before any database work", async () => {
    h.stripe = null;
    expect(await maybeActivateAutoSubscription("cp_1", NOW)).toBe("not_configured");
    expect(h.findFirst).not.toHaveBeenCalled();
  });

  it("is not_eligible for an unknown client", async () => {
    h.stripe = fakeStripe();
    h.findFirst.mockResolvedValue(undefined);
    expect(await maybeActivateAutoSubscription("cp_1", NOW)).toBe("not_eligible");
  });

  it("treats missing consent as a hard stop — no Stripe call, no claim", async () => {
    const stripe = armEligible();
    h.findFirst.mockResolvedValue(clientRow({ autoRenewOptIn: false }));
    expect(await maybeActivateAutoSubscription("cp_1", NOW)).toBe("not_eligible");
    expect(stripe.customers.retrieve).not.toHaveBeenCalled();
    expect(stripe.subscriptions.create).not.toHaveBeenCalled();
    expect(h.updates).toHaveLength(0);
  });

  it("waits until a full package worth of sessions has been delivered", async () => {
    const stripe = armEligible();
    h.getDeliveredSessionCount.mockResolvedValue(3);
    expect(await maybeActivateAutoSubscription("cp_1", NOW)).toBe("not_eligible");
    expect(stripe.subscriptions.create).not.toHaveBeenCalled();
  });

  it("waits while the client still holds prepaid credits", async () => {
    const stripe = armEligible();
    h.getPackageCredits.mockResolvedValue({ remaining: 1 });
    expect(await maybeActivateAutoSubscription("cp_1", NOW)).toBe("not_eligible");
    expect(stripe.subscriptions.create).not.toHaveBeenCalled();
  });

  it("never doubles up on an existing subscription", async () => {
    const stripe = armEligible();
    h.getClientSubscription.mockResolvedValue({ id: "sub_existing", status: "past_due" });
    expect(await maybeActivateAutoSubscription("cp_1", NOW)).toBe("not_eligible");
    expect(stripe.subscriptions.create).not.toHaveBeenCalled();
  });

  it("never re-activates a client whose activation already ran", async () => {
    const stripe = armEligible();
    h.findFirst.mockResolvedValue(
      clientRow({ autoSubscriptionActivatedAt: new Date("2026-06-01T00:00:00Z") })
    );
    expect(await maybeActivateAutoSubscription("cp_1", NOW)).toBe("not_eligible");
    expect(stripe.subscriptions.create).not.toHaveBeenCalled();
  });

  it("is no_customer when the client has no Stripe customer yet", async () => {
    armEligible();
    h.findFirst.mockResolvedValue(clientRow({ stripeCustomerId: null }));
    expect(await maybeActivateAutoSubscription("cp_1", NOW)).toBe("no_customer");
  });
});

describe("maybeActivateAutoSubscription — payment method", () => {
  it("is no_payment_method with no default card and no saved cards", async () => {
    const stripe = armEligible();
    stripe.customers.retrieve.mockResolvedValue({
      deleted: false,
      invoice_settings: { default_payment_method: undefined as unknown as string },
    });
    expect(await maybeActivateAutoSubscription("cp_1", NOW)).toBe("no_payment_method");
    expect(stripe.subscriptions.create).not.toHaveBeenCalled();
    // nothing was claimed, so the client can still subscribe manually
    expect(h.updates).toHaveLength(0);
  });

  it("is no_payment_method when the customer lookup fails outright", async () => {
    const stripe = armEligible();
    stripe.customers.retrieve.mockRejectedValue(new Error("stripe down"));
    expect(await maybeActivateAutoSubscription("cp_1", NOW)).toBe("no_payment_method");
  });

  it("uses the default payment method, whether Stripe returns it as id or object", async () => {
    const stripe = armEligible();
    expect(await maybeActivateAutoSubscription("cp_1", NOW)).toBe("activated");
    expect(stripe.subscriptions.create.mock.calls[0][0].default_payment_method).toBe("pm_1");

    h.reset();
    const stripe2 = armEligible();
    stripe2.customers.retrieve.mockResolvedValue({
      deleted: false,
      invoice_settings: {
        default_payment_method: { id: "pm_expanded" } as unknown as string,
      },
    });
    expect(await maybeActivateAutoSubscription("cp_1", NOW)).toBe("activated");
    expect(stripe2.subscriptions.create.mock.calls[0][0].default_payment_method).toBe(
      "pm_expanded"
    );
  });

  it("falls back to the first saved card when a live customer has no default", async () => {
    const stripe = armEligible();
    stripe.customers.retrieve.mockResolvedValue({
      deleted: false,
      invoice_settings: { default_payment_method: undefined as unknown as string },
    });
    stripe.paymentMethods.list.mockResolvedValue({ data: [{ id: "pm_card" }] });
    expect(await maybeActivateAutoSubscription("cp_1", NOW)).toBe("activated");
    expect(stripe.subscriptions.create.mock.calls[0][0].default_payment_method).toBe("pm_card");
  });

  it("falls back to the first saved card for a deleted customer record", async () => {
    const stripe = armEligible();
    stripe.customers.retrieve.mockResolvedValue({ deleted: true } as unknown as {
      deleted: boolean;
      invoice_settings: { default_payment_method: string };
    });
    stripe.paymentMethods.list.mockResolvedValue({ data: [{ id: "pm_card" }] });
    expect(await maybeActivateAutoSubscription("cp_1", NOW)).toBe("activated");
    expect(stripe.subscriptions.create.mock.calls[0][0].default_payment_method).toBe("pm_card");
  });
});

describe("maybeActivateAutoSubscription — claim and activation", () => {
  it("claims the activation once, then creates the plan off-session", async () => {
    const stripe = armEligible();
    // snapshot how many updates had landed at the moment Stripe was charged
    let updatesWhenCharged = -1;
    stripe.subscriptions.create.mockImplementation(async (params: Row) => {
      updatesWhenCharged = h.updates.length;
      return { id: "sub_1", ...params };
    });
    expect(await maybeActivateAutoSubscription("cp_1", NOW)).toBe("activated");

    // the claim is stamped with `now` on the client's row before any charge
    expect(h.updates).toHaveLength(1);
    expect(updatesWhenCharged).toBe(1);
    const claim = h.updates[0];
    expect(claim.table).toBe(clientProfiles);
    expect(claim.values.autoSubscriptionActivatedAt).toBe(NOW);
    expect(sqlParams(claim.where)).toContain("cp_1");
    // the conditional guard IS the at-most-once guarantee: the claim only
    // lands while no activation timestamp exists yet
    expect(sqlText(claim.where)).toContain("auto_subscription_activated_at is null");

    expect(stripe.subscriptions.create).toHaveBeenCalledTimes(1);
    const params = stripe.subscriptions.create.mock.calls[0][0];
    expect(params.customer).toBe("cus_1");
    expect(params.off_session).toBe(true);
    expect(params.payment_behavior).toBe("error_if_incomplete");
    expect(params.metadata).toEqual({
      clientProfileId: "cp_1",
      plan: CARE_PLAN.id,
      source: "package_auto_renew",
    });
    const item = (params.items as Row[])[0];
    expect(item.quantity).toBe(1);
    const priceData = item.price_data as Row;
    expect(priceData.currency).toBe("usd");
    expect(priceData.recurring).toEqual({ interval: "month" });
    // standard tier pays the full plan price, in integer minor units
    expect(priceData.unit_amount).toBe(12_900);
    expect(Number.isInteger(priceData.unit_amount)).toBe(true);
  });

  it("bills the client's sliding-scale price, not the list price", async () => {
    const cases: [string, number][] = [
      ["reduced", 10_320], // 12900 − ⌈20%⌉
      ["sliding", 7_740], // 12900 − ⌈40%⌉
    ];
    for (const [tier, expected] of cases) {
      h.reset();
      const stripe = armEligible();
      h.findFirst.mockResolvedValue(clientRow({ budgetTier: tier }));
      expect(await maybeActivateAutoSubscription("cp_1", NOW)).toBe("activated");
      const item = (stripe.subscriptions.create.mock.calls[0][0].items as Row[])[0];
      expect((item.price_data as Row).unit_amount).toBe(expected);
      expect(expected).toBe(subscriptionPriceForTier(tier as "reduced" | "sliding"));
    }
  });

  it("stops without charging when a concurrent pass already claimed the activation", async () => {
    const stripe = armEligible();
    h.updateReturns = [[]]; // conditional update matched zero rows
    expect(await maybeActivateAutoSubscription("cp_1", NOW)).toBe("not_eligible");
    expect(stripe.subscriptions.create).not.toHaveBeenCalled();
    expect(h.updates).toHaveLength(1); // the claim attempt only, no rollback
  });

  it("reuses the existing Stripe product without creating another", async () => {
    const stripe = armEligible();
    await maybeActivateAutoSubscription("cp_1", NOW);
    expect(stripe.products.retrieve).toHaveBeenCalledTimes(1);
    expect(stripe.products.create).not.toHaveBeenCalled();
  });

  it("creates the product on first use, honouring STRIPE_CARE_PRODUCT_ID", async () => {
    vi.stubEnv("STRIPE_CARE_PRODUCT_ID", "prod_care_test");
    const stripe = armEligible();
    stripe.products.retrieve.mockRejectedValue(new Error("No such product"));
    expect(await maybeActivateAutoSubscription("cp_1", NOW)).toBe("activated");
    expect(stripe.products.retrieve).toHaveBeenCalledWith("prod_care_test");
    expect(stripe.products.create).toHaveBeenCalledWith({
      id: "prod_care_test",
      name: `RONAS Care — ${CARE_PLAN.sessionsPerPeriod} sessions / month`,
    });
    const item = (stripe.subscriptions.create.mock.calls[0][0].items as Row[])[0];
    expect((item.price_data as Row).product).toBe("prod_care_test");
  });

  it("releases the claim when Stripe rejects the subscription", async () => {
    const stripe = armEligible();
    stripe.subscriptions.create.mockRejectedValue(new Error("card_declined"));
    expect(await maybeActivateAutoSubscription("cp_1", NOW)).toBe("failed");

    // claim, then the compensating release so a later attempt can retry
    expect(h.updates).toHaveLength(2);
    const rollback = h.updates[1];
    expect(rollback.table).toBe(clientProfiles);
    expect(rollback.values.autoSubscriptionActivatedAt).toBeNull();
    expect(sqlParams(rollback.where)).toContain("cp_1");
  });

  it("also rolls back when ensuring the product fails entirely", async () => {
    const stripe = armEligible();
    stripe.products.retrieve.mockRejectedValue(new Error("api down"));
    stripe.products.create.mockRejectedValue(new Error("api down"));
    expect(await maybeActivateAutoSubscription("cp_1", NOW)).toBe("failed");
    expect(stripe.subscriptions.create).not.toHaveBeenCalled();
    expect(h.updates).toHaveLength(2);
    expect(h.updates[1].values.autoSubscriptionActivatedAt).toBeNull();
  });
});

describe("sweepAutoSubscriptions", () => {
  it("does nothing without Stripe configured", async () => {
    h.stripe = null;
    expect(await sweepAutoSubscriptions(NOW)).toEqual({ checked: 0, activated: 0 });
    expect(h.selectCalls).toBe(0);
  });

  it("checks every opted-in candidate and counts only real activations", async () => {
    const stripe = armEligible();
    h.selectRows = [{ id: "cp_a" }, { id: "cp_b" }];
    h.findFirst
      .mockResolvedValueOnce(clientRow({ id: "cp_a" }))
      .mockResolvedValueOnce(clientRow({ id: "cp_b" }));
    // cp_a finished their package; cp_b is only two sessions in
    h.getDeliveredSessionCount.mockImplementation(async (clientId: string) =>
      clientId === "cp_a" ? 4 : 2
    );
    h.updateReturns = [[{ id: "cp_a" }]];

    expect(await sweepAutoSubscriptions(NOW)).toEqual({ checked: 2, activated: 1 });
    expect(stripe.subscriptions.create).toHaveBeenCalledTimes(1);
    expect(stripe.subscriptions.create.mock.calls[0][0].metadata).toMatchObject({
      clientProfileId: "cp_a",
    });

    // the candidate query only sweeps consenting, never-activated clients —
    // dropping either condition would re-examine (and re-bill-check) everyone
    expect(h.selectWheres).toHaveLength(1);
    const filter = sqlText(h.selectWheres[0]);
    expect(filter).toContain("auto_renew_opt_in = ?");
    expect(sqlParams(h.selectWheres[0])).toContain(true);
    expect(filter).toContain("auto_subscription_activated_at is null");
  });

  it("reports zero activations when every candidate fails a gate", async () => {
    const stripe = armEligible();
    h.selectRows = [{ id: "cp_a" }];
    h.findFirst.mockResolvedValue(clientRow({ id: "cp_a" }));
    h.getPackageCredits.mockResolvedValue({ remaining: 2 });
    expect(await sweepAutoSubscriptions(NOW)).toEqual({ checked: 1, activated: 0 });
    expect(stripe.subscriptions.create).not.toHaveBeenCalled();
  });
});
