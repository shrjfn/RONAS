// Translated from src/features/onboarding/constants.test.ts.
// Catalog checks read apps/web/messages/en.json and fa.json, same keys the Vitest file asserts.
package onboarding_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/ronas/api/internal/domain/onboarding"
)

var stableID = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("caller")
	}
	dir := filepath.Dir(file)
	for i := 0; i < 8; i++ {
		if _, err := os.Stat(filepath.Join(dir, "apps", "web", "messages", "en.json")); err == nil {
			return dir
		}
		dir = filepath.Dir(dir)
	}
	t.Fatal("apps/web/messages/en.json not found")
	return ""
}

type budgetCopy struct {
	Label  string `json:"label"`
	Detail string `json:"detail"`
}

type onboardingCatalog struct {
	Concerns   map[string]string     `json:"concerns"`
	Dialects   map[string]string     `json:"dialects"`
	Budget     map[string]budgetCopy `json:"budget"`
	Approaches map[string]budgetCopy `json:"approaches"`
}

func TestApproaches(t *testing.T) {
	seen := map[string]bool{}
	for _, a := range onboarding.Approaches {
		if a == "" || a != strings.ToLower(a) || seen[a] {
			t.Fatalf("bad or duplicate approach %q", a)
		}
		seen[a] = true
	}
	if onboarding.MaxApproaches < 1 || onboarding.MaxApproaches > len(onboarding.Approaches) {
		t.Fatal(onboarding.MaxApproaches)
	}
	expected := sortedCopy(onboarding.Approaches)
	for _, locale := range []string{"en", "fa"} {
		cat := loadCatalog(t, locale).Approaches
		if !reflect.DeepEqual(sortedKeys(cat), expected) {
			t.Fatalf("%s approaches %v, want %v", locale, sortedKeys(cat), expected)
		}
		for _, a := range onboarding.Approaches {
			if strings.TrimSpace(cat[a].Label) == "" || strings.TrimSpace(cat[a].Detail) == "" {
				t.Fatalf("%s: %s needs a label and an explanation", locale, a)
			}
		}
	}
}

func loadCatalog(t *testing.T, locale string) onboardingCatalog {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(repoRoot(t), "apps", "web", "messages", locale+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var root struct {
		Onboarding onboardingCatalog `json:"Onboarding"`
	}
	if err := json.Unmarshal(body, &root); err != nil {
		t.Fatal(err)
	}
	return root.Onboarding
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func sortedCopy(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}

func toPersianDigits(n int) string {
	persian := []rune("\u06f0\u06f1\u06f2\u06f3\u06f4\u06f5\u06f6\u06f7\u06f8\u06f9")
	s := strconv.Itoa(n)
	var b strings.Builder
	for _, r := range s {
		b.WriteRune(persian[r-'0'])
	}
	return b.String()
}

func TestConcerns(t *testing.T) {
	if len(onboarding.Concerns) == 0 {
		t.Fatal("empty")
	}
	seen := map[string]struct{}{}
	for _, c := range onboarding.Concerns {
		if _, ok := seen[c]; ok {
			t.Fatal("duplicate", c)
		}
		seen[c] = struct{}{}
		if !stableID.MatchString(c) {
			t.Fatal(c)
		}
	}

	en := loadCatalog(t, "en")
	fa := loadCatalog(t, "fa")
	expected := sortedCopy(onboarding.Concerns)
	if !reflect.DeepEqual(sortedKeys(en.Concerns), expected) || !reflect.DeepEqual(sortedKeys(fa.Concerns), expected) {
		t.Fatalf("en %v fa %v", sortedKeys(en.Concerns), sortedKeys(fa.Concerns))
	}
	for _, c := range onboarding.Concerns {
		if strings.TrimSpace(en.Concerns[c]) == "" || strings.TrimSpace(fa.Concerns[c]) == "" {
			t.Fatal("empty label", c)
		}
	}
}

func TestDialects(t *testing.T) {
	if !reflect.DeepEqual(sortedCopy(onboarding.Dialects), []string{"dari", "english", "farsi"}) {
		t.Fatal(onboarding.Dialects)
	}
	seen := map[string]struct{}{}
	for _, d := range onboarding.Dialects {
		seen[d] = struct{}{}
	}
	if len(seen) != len(onboarding.Dialects) {
		t.Fatal("duplicate dialect")
	}
	en := loadCatalog(t, "en")
	fa := loadCatalog(t, "fa")
	expected := sortedCopy(onboarding.Dialects)
	if !reflect.DeepEqual(sortedKeys(en.Dialects), expected) || !reflect.DeepEqual(sortedKeys(fa.Dialects), expected) {
		t.Fatal("catalog keys")
	}
	for _, d := range onboarding.Dialects {
		if strings.TrimSpace(en.Dialects[d]) == "" || strings.TrimSpace(fa.Dialects[d]) == "" {
			t.Fatal(d)
		}
	}
}

func TestBudgetTiersAndCaps(t *testing.T) {
	if !reflect.DeepEqual(onboarding.BudgetTiers, []string{"standard", "reduced", "sliding"}) {
		t.Fatal(onboarding.BudgetTiers)
	}
	if !reflect.DeepEqual(sortedKeys(onboarding.TierMaxPriceCents), sortedCopy(onboarding.BudgetTiers)) {
		t.Fatal("cap keys")
	}
	for _, tier := range onboarding.BudgetTiers {
		cents := onboarding.TierMaxPriceCents[tier]
		if cents <= 0 {
			t.Fatal(tier, cents)
		}
	}
	if onboarding.TierMaxPriceCents["standard"] != 5000 || onboarding.TierMaxPriceCents["reduced"] != 4000 || onboarding.TierMaxPriceCents["sliding"] != 3000 {
		t.Fatal(onboarding.TierMaxPriceCents)
	}
	if !(onboarding.TierMaxPriceCents["standard"] > onboarding.TierMaxPriceCents["reduced"] && onboarding.TierMaxPriceCents["reduced"] > onboarding.TierMaxPriceCents["sliding"]) {
		t.Fatal("order")
	}

	en := loadCatalog(t, "en")
	fa := loadCatalog(t, "fa")
	expected := sortedCopy(onboarding.BudgetTiers)
	if !reflect.DeepEqual(sortedKeys(en.Budget), expected) || !reflect.DeepEqual(sortedKeys(fa.Budget), expected) {
		t.Fatal("budget keys")
	}
	for _, tier := range onboarding.BudgetTiers {
		cents := onboarding.TierMaxPriceCents[tier]
		if cents%100 != 0 {
			t.Fatal("not whole dollars")
		}
		dollars := int(cents / 100)
		if strings.TrimSpace(en.Budget[tier].Label) == "" || strings.TrimSpace(fa.Budget[tier].Label) == "" {
			t.Fatal("label", tier)
		}
		if !strings.Contains(en.Budget[tier].Detail, "$"+strconv.Itoa(dollars)) {
			t.Fatal(en.Budget[tier].Detail)
		}
		if !strings.Contains(fa.Budget[tier].Detail, toPersianDigits(dollars)) {
			t.Fatal(fa.Budget[tier].Detail)
		}
	}
}

func TestSpecialtiesAliasConcerns(t *testing.T) {
	if &onboarding.Specialties[0] != &onboarding.Concerns[0] {
		t.Fatal("specialties is not the concerns vocabulary")
	}
	if !reflect.DeepEqual(onboarding.Specialties, onboarding.Concerns) {
		t.Fatal("values")
	}
}
