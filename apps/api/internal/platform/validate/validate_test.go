package validate_test

import (
	"strings"
	"testing"

	"github.com/ronas/api/internal/platform/validate"
)

func TestTimezone(t *testing.T) {
	for _, tz := range []string{"UTC", "Europe/London", "America/Los_Angeles", "Asia/Dubai", "Asia/Tehran", "Etc/GMT+1"} {
		if !validate.Timezone(tz) {
			t.Errorf("%q should resolve", tz)
		}
	}
	for _, tz := range []string{"", "Local", "Mars/Olympus", "europe/nowhere", "../etc/passwd", "/etc/passwd", strings.Repeat("a", 65), "Europe/London\x00"} {
		if validate.Timezone(tz) {
			t.Errorf("%q should not resolve", tz)
		}
	}
}

func TestE164(t *testing.T) {
	for _, ok := range []string{"+447700900123", "+12025550123", "+98912345678"} {
		if !validate.E164(ok) {
			t.Errorf("%q", ok)
		}
	}
	for _, bad := range []string{"", "447700900123", "+0447700900123", "+1234567", "+1234567890123456", "+44 7700 900123", "+٤٤٧٧٠٠٩٠٠١٢٣"} {
		if validate.E164(bad) {
			t.Errorf("%q should be rejected", bad)
		}
	}
}

func TestJSLenCountsUTF16Units(t *testing.T) {
	if validate.JSLen("abc") != 3 || validate.JSLen("\u0627\u0636") != 2 {
		t.Fatal("bmp length")
	}
	if validate.JSLen("\U0001F600") != 2 {
		t.Fatal("astral characters are two UTF-16 units")
	}
	if !validate.Len(strings.Repeat("\U0001F600", 60), 1, 120) || validate.Len(strings.Repeat("\U0001F600", 61), 1, 120) {
		t.Fatal("limit boundary")
	}
}
