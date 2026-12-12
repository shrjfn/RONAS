package onboarding

import "testing"

func TestCountries(t *testing.T) {
	if len(Countries) != 250 {
		t.Fatalf("got %d codes, want 249 ISO codes plus XK", len(Countries))
	}
	seen := map[string]bool{}
	for _, c := range Countries {
		if len(c) != 2 || c[0] < 'A' || c[0] > 'Z' || c[1] < 'A' || c[1] > 'Z' || seen[c] {
			t.Fatalf("bad or duplicate code %q", c)
		}
		seen[c] = true
	}
	for in, want := range map[string]string{"de": "DE", " ir ": "IR", "GB": "GB", "xk": "XK"} {
		if got, ok := NormalizeCountry(in); !ok || got != want {
			t.Errorf("%q: %q %v", in, got, ok)
		}
	}
	for _, in := range []string{"", "D", "DEU", "UK", "SU", "YU", "EU", "ZZ", "1A"} {
		if _, ok := NormalizeCountry(in); ok {
			t.Errorf("%q accepted", in)
		}
	}
}
