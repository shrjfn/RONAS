"use server";

import { z } from "zod";
import { and, count, eq } from "drizzle-orm";
import { headers } from "next/headers";
import { revalidatePath } from "next/cache";
import { auth } from "@/lib/auth";
import { db } from "@/db";
import {
  clientProfiles,
  groupMemberships,
  groupSessions,
  therapistProfiles,
  therapyGroups,
} from "@/db/schema";
import { createGroupRoom } from "@/lib/daily";
import { getStripe } from "@/lib/stripe";
import { computePayoutSplit } from "@/features/payments/fees";
import { getLocale } from "next-intl/server";

const GROUP_TRACKS = ["anxiety", "depression", "relationships", "migration"] as const;

async function requireApprovedTherapist() {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "therapist") return null;
  const therapist = await db.query.therapistProfiles.findFirst({
    where: and(
      eq(therapistProfiles.userId, session.user.id),
      eq(therapistProfiles.vettingStatus, "approved")
    ),
  });
  return therapist ?? null;
}

const createGroupSchema = z.object({
  track: z.enum(GROUP_TRACKS),
  title: z.string().trim().min(3).max(120),
  titleFa: z.string().trim().max(120).optional(),
  description: z.string().trim().max(1000).optional(),
  descriptionFa: z.string().trim().max(1000).optional(),
  capacity: z.number().int().min(2).max(12).default(8),
  // one-time enrollment fee, minor units; 0 = free
  priceCents: z.number().int().min(0).max(50000).default(0),
  // ordered multi-week program outline (PRD 4.7 program tracks)
  curriculum: z
    .array(
      z.object({
        title: z.string().trim().min(1).max(200),
        titleFa: z.string().trim().max(200).nullable(),
      })
    )
    .max(16)
    .default([]),
});

/** Only approved therapists facilitate groups (PRD 4.7). */
export async function createGroup(input: z.infer<typeof createGroupSchema>) {
  const therapist = await requireApprovedTherapist();
  if (!therapist) return { ok: false as const, error: "unauthorized" as const };
  const parsed = createGroupSchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };

  const [created] = await db
    .insert(therapyGroups)
    .values({
      facilitatorId: therapist.id,
      track: parsed.data.track,
      title: parsed.data.title,
      titleFa: parsed.data.titleFa || null,
      description: parsed.data.description || null,
      descriptionFa: parsed.data.descriptionFa || null,
      capacity: parsed.data.capacity,
      priceCents: parsed.data.priceCents,
      currency: therapist.currency,
      curriculum: parsed.data.curriculum,
    })
    .returning({ id: therapyGroups.id });

  revalidatePath("/groups");
  return { ok: true as const, groupId: created.id };
}

const scheduleSchema = z.object({
  groupId: z.string().uuid(),
  // UTC instant, epoch ms — the form converts from the facilitator's zone
  startsAtMs: z.number().int().positive(),
  durationMin: z.number().int().min(30).max(120).default(60),
});

export async function scheduleGroupSession(input: z.infer<typeof scheduleSchema>) {
  const therapist = await requireApprovedTherapist();
  if (!therapist) return { ok: false as const, error: "unauthorized" as const };
  const parsed = scheduleSchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };
  if (parsed.data.startsAtMs <= Date.now()) {
    return { ok: false as const, error: "invalid" as const };
  }

  const group = await db.query.therapyGroups.findFirst({
    where: and(
      eq(therapyGroups.id, parsed.data.groupId),
      eq(therapyGroups.facilitatorId, therapist.id)
    ),
  });
  if (!group) return { ok: false as const, error: "unauthorized" as const };

  const startsAt = new Date(parsed.data.startsAtMs);
  let videoRoomUrl: string | null = null;
  try {
    const room = await createGroupRoom({ startsAt, durationMin: parsed.data.durationMin });
    videoRoomUrl = room?.url ?? null;
  } catch {
    // The session page explains when video is unavailable; never log details.
    videoRoomUrl = null;
  }

  await db.insert(groupSessions).values({
    groupId: group.id,
    startsAt,
    durationMin: parsed.data.durationMin,
    videoRoomUrl,
  });

  revalidatePath(`/groups/${group.id}`);
  revalidatePath("/groups");
  return { ok: true as const };
}

const joinSchema = z.object({ groupId: z.string().uuid() });

const ENROLLMENT_TTL_MIN = 30; // unpaid enrollments expire and free the seat

/**
 * Join an open group; capacity is enforced here (pending enrollments hold a
 * seat). Paid groups go through Stripe Checkout — the membership activates
 * via the webhook; free groups activate immediately.
 */
export async function joinGroup(input: z.infer<typeof joinSchema>) {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "client") {
    return { ok: false as const, error: "unauthorized" as const };
  }
  const parsed = joinSchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };

  const client = await db.query.clientProfiles.findFirst({
    where: eq(clientProfiles.userId, session.user.id),
  });
  if (!client) return { ok: false as const, error: "no_profile" as const };

  const group = await db.query.therapyGroups.findFirst({
    where: and(eq(therapyGroups.id, parsed.data.groupId), eq(therapyGroups.isOpen, true)),
  });
  if (!group) return { ok: false as const, error: "invalid" as const };

  const existing = await db.query.groupMemberships.findFirst({
    where: and(
      eq(groupMemberships.groupId, group.id),
      eq(groupMemberships.clientId, client.id)
    ),
  });
  if (existing?.status === "active") return { ok: true as const };

  const [{ members }] = await db
    .select({ members: count() })
    .from(groupMemberships)
    .where(eq(groupMemberships.groupId, group.id));
  if (!existing && members >= group.capacity) {
    return { ok: false as const, error: "full" as const };
  }

  const stripe = getStripe();
  // Free group (or Stripe not configured in dev): activate immediately.
  if (group.priceCents === 0 || !stripe) {
    if (existing) {
      await db
        .update(groupMemberships)
        .set({ status: "active" })
        .where(eq(groupMemberships.id, existing.id));
    } else {
      await db
        .insert(groupMemberships)
        .values({ groupId: group.id, clientId: client.id, status: "active" });
    }
    revalidatePath("/groups");
    revalidatePath(`/groups/${group.id}`);
    return { ok: true as const };
  }

  // Paid enrollment: hold the seat pending and send to Checkout. The
  // facilitator is paid via destination charge once Connect is onboarded.
  const [membership] = existing
    ? [existing]
    : await db
        .insert(groupMemberships)
        .values({ groupId: group.id, clientId: client.id, status: "pending" })
        .returning();

  const facilitator = await db.query.therapistProfiles.findFirst({
    where: eq(therapistProfiles.id, group.facilitatorId),
  });
  const split = computePayoutSplit(group.priceCents);
  const locale = await getLocale();
  const origin = process.env.BETTER_AUTH_URL ?? "http://localhost:3000";
  try {
    const checkout = await stripe.checkout.sessions.create({
      mode: "payment",
      customer_email: session.user.email,
      line_items: [
        {
          quantity: 1,
          price_data: {
            currency: group.currency.toLowerCase(),
            unit_amount: group.priceCents,
            product_data: { name: "Group program enrollment" },
          },
        },
      ],
      metadata: { groupMembershipId: membership.id },
      payment_intent_data: {
        metadata: { groupMembershipId: membership.id },
        ...(facilitator?.payoutsEnabled && facilitator.stripeAccountId
          ? {
              transfer_data: { destination: facilitator.stripeAccountId },
              application_fee_amount: split.platformFeeCents,
            }
          : {}),
      },
      expires_at: Math.floor(Date.now() / 1000) + ENROLLMENT_TTL_MIN * 60,
      success_url: `${origin}/${locale}/groups/${group.id}?enrolled=1`,
      cancel_url: `${origin}/${locale}/groups`,
    });
    await db
      .update(groupMemberships)
      .set({ stripeCheckoutSessionId: checkout.id })
      .where(eq(groupMemberships.id, membership.id));
    return { ok: true as const, checkoutUrl: checkout.url! };
  } catch {
    // Couldn't start payment — release the held seat. No details logged.
    if (!existing) {
      await db.delete(groupMemberships).where(eq(groupMemberships.id, membership.id));
    }
    return { ok: false as const, error: "payment_failed" as const };
  }
}

export async function leaveGroup(input: z.infer<typeof joinSchema>) {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session || session.user.role !== "client") {
    return { ok: false as const, error: "unauthorized" as const };
  }
  const parsed = joinSchema.safeParse(input);
  if (!parsed.success) return { ok: false as const, error: "invalid" as const };

  const client = await db.query.clientProfiles.findFirst({
    where: eq(clientProfiles.userId, session.user.id),
  });
  if (!client) return { ok: false as const, error: "no_profile" as const };

  await db
    .delete(groupMemberships)
    .where(
      and(
        eq(groupMemberships.groupId, parsed.data.groupId),
        eq(groupMemberships.clientId, client.id)
      )
    );

  revalidatePath("/groups");
  revalidatePath(`/groups/${parsed.data.groupId}`);
  return { ok: true as const };
}
