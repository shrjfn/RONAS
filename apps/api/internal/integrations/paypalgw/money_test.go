package paypalgw

import "testing"

func TestToDecimal(t *testing.T) {
	cases := map[int64]string{1: "0.01", 9: "0.09", 50: "0.50", 100: "1.00", 12900: "129.00", 12905: "129.05", 500000: "5000.00"}
	for cents, want := range cases {
		got, err := ToDecimal(cents)
		if err != nil || got != want {
			t.Errorf("ToDecimal(%d) = %q, %v; want %q", cents, got, err, want)
		}
	}
	for _, bad := range []int64{0, -1, -12900} {
		if _, err := ToDecimal(bad); err == nil {
			t.Errorf("ToDecimal(%d) accepted", bad)
		}
	}
}

func TestFromDecimal(t *testing.T) {
	ok := map[string]int64{"129": 12900, "129.5": 12950, "129.50": 12950, "0.01": 1, "0.1": 10, "1000.00": 100000, " 12.30 ": 1230}
	for in, want := range ok {
		got, err := FromDecimal(in)
		if err != nil || got != want {
			t.Errorf("FromDecimal(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	// A fractional cent is rejected, not rounded.
	for _, bad := range []string{"", ".", "1.", ".5", "12.345", "12.001", "-1.00", "+1.00", "1e2", "1,00", "abc", "1.0.0", "9999999999999999.00"} {
		if _, err := FromDecimal(bad); err == nil {
			t.Errorf("FromDecimal(%q) accepted", bad)
		}
	}
}

func TestRoundTrip(t *testing.T) {
	for cents := int64(1); cents < 5000; cents += 7 {
		s, err := ToDecimal(cents)
		if err != nil {
			t.Fatal(err)
		}
		back, err := FromDecimal(s)
		if err != nil || back != cents {
			t.Fatalf("round trip %d -> %q -> %d, %v", cents, s, back, err)
		}
	}
}
