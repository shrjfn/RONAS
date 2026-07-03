import "server-only";
import Anthropic from "@anthropic-ai/sdk";

/**
 * Crisis-language detection for client free-text (product safety policy).
 * Two layers: a deterministic keyword screen (fa/en) that always runs, and
 * an optional claude-haiku classification for phrasing the keywords miss.
 *
 * FAIL OPEN: any uncertainty or error in the model layer returns true so the
 * emergency-resources component is surfaced. The result only ever adds a
 * safety banner — it never blocks the message from being sent.
 */

import { matchesCrisisKeywords } from "./crisis-keywords";

const CLASSIFIER_MODEL = process.env.CLASSIFIER_MODEL ?? "claude-haiku-4-5";

export async function detectCrisisLanguage(text: string): Promise<boolean> {
  if (matchesCrisisKeywords(text)) return true;
  if (!process.env.ANTHROPIC_API_KEY) return false;

  try {
    const client = new Anthropic();
    const response = await client.messages.create({
      model: CLASSIFIER_MODEL,
      max_tokens: 16,
      system:
        'Classify whether a message (Persian or English) from a therapy-platform client contains crisis language: suicidal ideation, self-harm, intent to harm, or acute danger. Reply with exactly {"crisis": true} or {"crisis": false}. When uncertain, answer true.',
      messages: [{ role: "user", content: text.slice(0, 2000) }],
    });
    const block = response.content.find((b) => b.type === "text");
    if (!block || block.type !== "text") return true; // fail open
    const parsed = JSON.parse(block.text) as { crisis?: boolean };
    return parsed.crisis !== false;
  } catch {
    return true; // fail open — show resources when uncertain
  }
}
