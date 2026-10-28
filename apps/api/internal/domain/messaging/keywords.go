package messaging

import "regexp"

// Patterns copied from src/features/messaging/crisis-keywords.ts.
// The English pattern is case-insensitive. Do not add word boundaries:
// the current expressions over-match some benign phrases, and that is locked.
var crisisPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)suicid|kill(ing)? (myself|me)|end(ing)? (my|it all)|self[- ]?harm|hurt(ing)? (myself|my self)|harm(ing)? myself|don'?t want to (live|be alive)|no reason to live|overdose`),
	regexp.MustCompile(`\x{062e}\x{0648}\x{062f}\x{06a9}\x{0634}\x{06cc}|\x{062e}\x{0648}\x{062f}\x{06a9}\x{0634}\x{064a}|\x{0628}\x{0647} \x{0632}\x{0646}\x{062f}\x{06af}\x{06cc}\x{0645} \x{067e}\x{0627}\x{06cc}\x{0627}\x{0646}|\x{0646}\x{0645}\x{06cc}\x{200c}?\x{062e}\x{0648}\x{0627}(\x{0647}\x{0645}|\x{0645}) \x{0632}\x{0646}\x{062f}\x{0647}|\x{062e}\x{0648}\x{062f}(\x{0645} \x{0631}\x{0648}|\x{0645}\x{0648}) \x{0628}\x{06a9}\x{0634}\x{0645}|\x{0628}\x{0645}\x{06cc}\x{0631}\x{0645} \x{0628}\x{0647}\x{062a}\x{0631}\x{0647}|\x{0622}\x{0633}\x{06cc}\x{0628} \x{0628}\x{0647} \x{062e}\x{0648}\x{062f}|\x{062e}\x{0648}\x{062f}\x{0632}\x{0646}\x{06cc}`),
}

// MatchesCrisisKeywords is the deterministic Persian and English screen.
func MatchesCrisisKeywords(text string) bool {
	for _, p := range crisisPatterns {
		if p.MatchString(text) {
			return true
		}
	}
	return false
}
