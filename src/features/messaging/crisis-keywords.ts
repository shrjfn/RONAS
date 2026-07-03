/**
 * Deterministic crisis-keyword screen (fa/en). Pure module so it can be
 * unit-tested; the server-side classifier in ./crisis.ts layers on top.
 */

const CRISIS_PATTERNS: RegExp[] = [
  // English
  /suicid|kill(ing)? (myself|me)|end(ing)? (my|it all)|self[- ]?harm|hurt(ing)? (myself|my self)|harm(ing)? myself|don'?t want to (live|be alive)|no reason to live|overdose/i,
  // Persian
  /خودکشی|خودکشي|به زندگیم پایان|نمی‌?خوا(هم|م) زنده|خود(م رو|مو) بکشم|بمیرم بهتره|آسیب به خود|خودزنی/,
];

export function matchesCrisisKeywords(text: string): boolean {
  return CRISIS_PATTERNS.some((p) => p.test(text));
}
