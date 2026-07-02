import "server-only";
import Anthropic from "@anthropic-ai/sdk";
import { eq } from "drizzle-orm";
import { db } from "@/db";
import { therapistProfiles, user } from "@/db/schema";
import { TIER_MAX_PRICE_CENTS, type BudgetTier } from "@/features/onboarding/constants";

export type MatchCandidate = {
  therapistId: string;
  name: string;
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
  score: number;
  sharedConcerns: string[];
};

type ClientNeeds = {
  concerns: string[];
  preferredDialect: string;
  budgetTier: BudgetTier;
  timezone: string;
};

/**
 * Deterministic filter + score. This is the safety boundary: only approved
 * therapists whose dialect and price fit the client are ever candidates.
 * The optional Claude re-rank below can reorder this list, never extend it.
 * (Jurisdiction/licensing enforcement happens again at booking time.)
 */
export async function findMatches(needs: ClientNeeds): Promise<MatchCandidate[]> {
  const rows = await db
    .select({
      profile: therapistProfiles,
      name: user.name,
    })
    .from(therapistProfiles)
    .innerJoin(user, eq(therapistProfiles.userId, user.id))
    .where(eq(therapistProfiles.vettingStatus, "approved"));

  const maxPrice = TIER_MAX_PRICE_CENTS[needs.budgetTier];

  const candidates = rows
    .filter(({ profile }) => profile.dialects.includes(needs.preferredDialect))
    .filter(({ profile }) => profile.sessionPriceCents <= maxPrice)
    .map(({ profile, name }) => {
      const sharedConcerns = profile.specialties.filter((s) => needs.concerns.includes(s));
      // Simple transparent scoring: specialty overlap dominates; cheaper and
      // timezone-closer therapists break ties.
      const tzBonus = profile.timezone === needs.timezone ? 0.5 : 0;
      const priceBonus = (maxPrice - profile.sessionPriceCents) / maxPrice / 4;
      const score = sharedConcerns.length + tzBonus + priceBonus;
      return {
        therapistId: profile.id,
        name,
        nameFa: profile.nameFa,
        headline: profile.headline,
        headlineFa: profile.headlineFa,
        bio: profile.bio,
        bioFa: profile.bioFa,
        specialties: profile.specialties,
        dialects: profile.dialects,
        sessionPriceCents: profile.sessionPriceCents,
        currency: profile.currency,
        timezone: profile.timezone,
        score,
        sharedConcerns,
      };
    })
    .sort((a, b) => b.score - a.score);

  return rerankWithClaude(needs, candidates);
}

// Model per CLAUDE.md stack decision; override with MATCHING_MODEL if needed.
const MATCHING_MODEL = process.env.MATCHING_MODEL ?? "claude-sonnet-5";

/**
 * Optional Claude re-rank for cultural/linguistic nuance. Operates strictly on
 * the pre-filtered candidate IDs — it can only reorder, never add or remove.
 * Fails open: any error (no API key, network, bad output) returns the
 * deterministic order unchanged. No client PII is sent — concerns only.
 */
async function rerankWithClaude(
  needs: ClientNeeds,
  candidates: MatchCandidate[]
): Promise<MatchCandidate[]> {
  if (!process.env.ANTHROPIC_API_KEY || candidates.length < 2) return candidates;

  try {
    const client = new Anthropic();
    const response = await client.messages.create({
      model: MATCHING_MODEL,
      max_tokens: 1024,
      system:
        "You rank therapists for a Persian-diaspora therapy platform. Rank ONLY the given candidate ids by fit to the client's concerns, considering cultural and linguistic nuance in the profiles. Return every id exactly once.",
      messages: [
        {
          role: "user",
          content: JSON.stringify({
            client: { concerns: needs.concerns, dialect: needs.preferredDialect },
            candidates: candidates.map((c) => ({
              id: c.therapistId,
              headline: c.headline,
              headlineFa: c.headlineFa,
              bio: c.bio?.slice(0, 500),
              bioFa: c.bioFa?.slice(0, 500),
              specialties: c.specialties,
              dialects: c.dialects,
            })),
          }),
        },
      ],
      output_config: {
        format: {
          type: "json_schema",
          schema: {
            type: "object",
            properties: {
              rankedIds: { type: "array", items: { type: "string" } },
            },
            required: ["rankedIds"],
            additionalProperties: false,
          },
        },
      },
    });

    const block = response.content.find((b) => b.type === "text");
    if (!block || block.type !== "text") return candidates;
    const { rankedIds } = JSON.parse(block.text) as { rankedIds: string[] };

    // Accept the ordering only if it is a permutation of our candidate set.
    const ids = new Set(candidates.map((c) => c.therapistId));
    if (rankedIds.length !== ids.size || !rankedIds.every((id) => ids.has(id))) {
      return candidates;
    }
    const byId = new Map(candidates.map((c) => [c.therapistId, c]));
    return rankedIds.map((id) => byId.get(id)!);
  } catch {
    // Fail open to the deterministic ranking; never surface matching errors.
    return candidates;
  }
}
