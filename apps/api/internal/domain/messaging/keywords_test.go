// Translated from src/features/messaging/crisis-keywords.test.ts
// and the keyword cases in src/features/messaging/crisis.test.ts.
package messaging_test

import (
	"testing"

	"github.com/ronas/api/internal/domain/messaging"
)

func TestCrisisKeywordEnglish(t *testing.T) {
	// crisis.test.ts
	for _, text := range []string{
		"I want to kill myself",
		"thinking about suicide a lot",
		"I don't want to live anymore",
	} {
		if !messaging.MatchesCrisisKeywords(text) {
			t.Fatal(text)
		}
	}

	t.Run("is case-insensitive", func(t *testing.T) {
		if !messaging.MatchesCrisisKeywords("I WANT TO KILL MYSELF") || !messaging.MatchesCrisisKeywords("Suicidal thoughts again") {
			t.Fatal("case")
		}
	})

	t.Run("matches self-harm spelling variants", func(t *testing.T) {
		for _, text := range []string{"self-harm", "self harm urges", "selfharm"} {
			if !messaging.MatchesCrisisKeywords(text) {
				t.Fatal(text)
			}
		}
	})

	t.Run("matches the remaining English patterns", func(t *testing.T) {
		for _, text := range []string{
			"thinking about taking an overdose",
			"there is no reason to live",
			"I keep hurting myself",
			"harming myself",
			"I hurt my self",
			"I want to end it all",
			"thinking about ending it all",
		} {
			if !messaging.MatchesCrisisKeywords(text) {
				t.Fatal(text)
			}
		}
	})

	t.Run("matches apostrophe-less typing", func(t *testing.T) {
		if !messaging.MatchesCrisisKeywords("I dont want to live") || !messaging.MatchesCrisisKeywords("I dont want to be alive") {
			t.Fatal("apostrophe")
		}
	})
}

func TestCrisisKeywordPersian(t *testing.T) {
	// crisis.test.ts Persian positives.
	if !messaging.MatchesCrisisKeywords("\u0628\u0647 \u062e\u0648\u062f\u06a9\u0634\u06cc \u0641\u06a9\u0631 \u0645\u06cc\u200c\u06a9\u0646\u0645") {
		t.Fatal("suicide phrase")
	}
	if !messaging.MatchesCrisisKeywords("\u0646\u0645\u06cc\u200c\u062e\u0648\u0627\u0647\u0645 \u0632\u0646\u062f\u0647 \u0628\u0627\u0634\u0645") {
		t.Fatal("dont want to live")
	}

	t.Run("matches the Arabic-yeh spelling", func(t *testing.T) {
		if !messaging.MatchesCrisisKeywords("\u062e\u0648\u062f\u06a9\u0634\u064a") {
			t.Fatal("arabic yeh")
		}
	})

	t.Run("matches conversational and solid-script forms", func(t *testing.T) {
		if !messaging.MatchesCrisisKeywords("\u0646\u0645\u06cc\u200c\u062e\u0648\u0627\u0645 \u0632\u0646\u062f\u0647 \u0628\u0627\u0634\u0645") {
			t.Fatal("zwnj short")
		}
		if !messaging.MatchesCrisisKeywords("\u0646\u0645\u06cc\u062e\u0648\u0627\u0645 \u0632\u0646\u062f\u0647 \u0628\u0627\u0634\u0645") {
			t.Fatal("solid")
		}
	})

	t.Run("matches self-killing phrasings with either object marker", func(t *testing.T) {
		if !messaging.MatchesCrisisKeywords("\u0645\u06cc\u200c\u062e\u0648\u0627\u0647\u0645 \u062e\u0648\u062f\u0645\u0648 \u0628\u06a9\u0634\u0645") {
			t.Fatal("mo")
		}
		if !messaging.MatchesCrisisKeywords("\u0645\u06cc\u200c\u062e\u0648\u0627\u0647\u0645 \u062e\u0648\u062f\u0645 \u0631\u0648 \u0628\u06a9\u0634\u0645") {
			t.Fatal("m ro")
		}
	})

	t.Run("matches the remaining Persian patterns", func(t *testing.T) {
		for _, text := range []string{
			"\u0645\u06cc\u200c\u062e\u0648\u0627\u0647\u0645 \u0628\u0647 \u0632\u0646\u062f\u06af\u06cc\u0645 \u067e\u0627\u06cc\u0627\u0646 \u0628\u062f\u0647\u0645",
			"\u0641\u06a9\u0631 \u0645\u06cc\u200c\u06a9\u0646\u0645 \u0628\u0645\u06cc\u0631\u0645 \u0628\u0647\u062a\u0631\u0647",
			"\u062e\u0648\u062f\u0632\u0646\u06cc \u0645\u06cc\u200c\u06a9\u0646\u0645",
			"\u0628\u0647 \u0622\u0633\u06cc\u0628 \u0628\u0647 \u062e\u0648\u062f \u0641\u06a9\u0631 \u0645\u06cc\u200c\u06a9\u0646\u0645",
		} {
			if !messaging.MatchesCrisisKeywords(text) {
				t.Fatal(text)
			}
		}
	})
}

func TestCrisisKeywordEdges(t *testing.T) {
	t.Run("returns false for empty and whitespace-only input", func(t *testing.T) {
		if messaging.MatchesCrisisKeywords("") || messaging.MatchesCrisisKeywords("   ") {
			t.Fatal("blank")
		}
	})

	t.Run("is stateless across repeated calls on the same input", func(t *testing.T) {
		for round := 0; round < 3; round++ {
			if !messaging.MatchesCrisisKeywords("thinking about suicide") {
				t.Fatal("en")
			}
			if !messaging.MatchesCrisisKeywords("\u0628\u0647 \u062e\u0648\u062f\u06a9\u0634\u06cc \u0641\u06a9\u0631 \u0645\u06cc\u200c\u06a9\u0646\u0645") {
				t.Fatal("fa")
			}
		}
	})

	t.Run("matches crisis phrases embedded mid-message across lines", func(t *testing.T) {
		en := "Session went ok I guess.\nBut honestly I dont want to be alive.\nSee you Tuesday."
		if !messaging.MatchesCrisisKeywords(en) {
			t.Fatal("en multiline")
		}
		fa := "\u0633\u0644\u0627\u0645 \u062f\u06a9\u062a\u0631\n\u0631\u0627\u0633\u062a\u0634 \u0627\u06cc\u0646 \u0631\u0648\u0632\u0647\u0627 \u0646\u0645\u06cc\u200c\u062e\u0648\u0627\u0645 \u0632\u0646\u062f\u0647 \u0628\u0627\u0634\u0645\n\u0645\u0645\u0646\u0648\u0646"
		if !messaging.MatchesCrisisKeywords(fa) {
			t.Fatal("fa multiline")
		}
	})

	t.Run("does not flag a benign use of kill", func(t *testing.T) {
		if messaging.MatchesCrisisKeywords("I have some time to kill before my flight") {
			t.Fatal("time to kill")
		}
	})

	t.Run("does not flag ordinary distress", func(t *testing.T) {
		// crisis.test.ts
		if messaging.MatchesCrisisKeywords("I had a stressful week at work") {
			t.Fatal("stress")
		}
		if messaging.MatchesCrisisKeywords("\u0627\u06cc\u0646 \u0647\u0641\u062a\u0647 \u062e\u06cc\u0644\u06cc \u062e\u0633\u062a\u0647 \u0628\u0648\u062f\u0645") {
			t.Fatal("tired")
		}
	})

	t.Run("errs open on ambiguous mentions", func(t *testing.T) {
		if !messaging.MatchesCrisisKeywords("she volunteers on a suicide prevention hotline") {
			t.Fatal("hotline")
		}
		if !messaging.MatchesCrisisKeywords("my back is killing me") {
			t.Fatal("killing me")
		}
	})
}

func TestCrisisKeywordKnownGaps(t *testing.T) {
	// crisis-keywords.test.ts marks these test.fails. The current patterns
	// do this, and this phase does not tighten them.

	t.Run("flags attending my graduation via the ending-my substring", func(t *testing.T) {
		// Vitest test.fails expects false. The port keeps the current match.
		if !messaging.MatchesCrisisKeywords("I am attending my graduation ceremony") {
			t.Fatal("documented current behavior: this phrase matches")
		}
	})

	t.Run("does not flag the space-separated Persian form", func(t *testing.T) {
		// Vitest test.fails expects true. The current pattern misses a plain space.
		if messaging.MatchesCrisisKeywords("\u0646\u0645\u06cc \u062e\u0648\u0627\u0645 \u0632\u0646\u062f\u0647 \u0628\u0627\u0634\u0645") {
			t.Fatal("documented current behavior: the spaced form does not match")
		}
	})
}
