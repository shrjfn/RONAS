package crypto_test

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/ronas/api/internal/platform/crypto"
)

// Fixtures were produced by the body of encrypt() in src/lib/crypto.ts run under
// Node: createCipheriv("aes-256-gcm", sha256(secret), randomIv), then
// "v1:" + base64(iv | authTag | ciphertext).
const (
	fixtureKey        = "fixture-data-encryption-key"
	fixtureCiphertext = "v1:VBC38o4mOKMi7GGvO04FrGF0Zhp/QnaMBOOBN34cxl1l6NvWw4Hm9I5l2dS9nqRF0W+OrDIrZDs2IpXSylclCa0IyaSXnxY9bOmsNyQ="
	fixturePlaintext  = "\u0627\u0636\u0637\u0631\u0627\u0628 note: I feel anxious about the move."

	devCiphertext = "v1:uVrJ5rIl8tLQrs0PfBKLnpjIAyEYrJYlLBq6pctAlGvJD5Rf1eKLeg=="
	devPlaintext  = "dev key note"
)

func TestRoundTripWithKnownKey(t *testing.T) {
	c, err := crypto.New("a-known-test-key", true)
	if err != nil {
		t.Fatal(err)
	}
	for _, plain := range []string{"", "x", fixturePlaintext, strings.Repeat("n", 2000)} {
		stored, err := c.Encrypt(plain)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(stored, "v1:") {
			t.Fatalf("prefix: %q", stored[:3])
		}
		got, err := c.Decrypt(stored)
		if err != nil || got != plain {
			t.Fatalf("round trip failed: %v", err)
		}
	}
	a, _ := c.Encrypt("same")
	b, _ := c.Encrypt("same")
	if a == b {
		t.Fatal("IV was reused")
	}
}

func TestLayoutIsIVThenTagThenCiphertext(t *testing.T) {
	const key = "layout-key"
	c, err := crypto.New(key, true)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := c.Encrypt("hello layout")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, "v1:"))
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != 12+16+len("hello layout") {
		t.Fatalf("payload length %d", len(raw))
	}
	sum := sha256.Sum256([]byte(key))
	block, _ := aes.NewCipher(sum[:])
	gcm, _ := cipher.NewGCM(block)
	iv, tag, ct := raw[:12], raw[12:28], raw[28:]
	plain, err := gcm.Open(nil, iv, append(append([]byte{}, ct...), tag...), nil)
	if err != nil || string(plain) != "hello layout" {
		t.Fatalf("independent open failed: %v", err)
	}
}

func TestDecryptsNodeFixture(t *testing.T) {
	c, err := crypto.New(fixtureKey, true)
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.Decrypt(fixtureCiphertext)
	if err != nil {
		t.Fatal(err)
	}
	if got != fixturePlaintext {
		t.Fatalf("fixture plaintext mismatch")
	}
	other, _ := crypto.New("another-key", true)
	if _, err := other.Decrypt(fixtureCiphertext); !errors.Is(err, crypto.ErrCiphertext) {
		t.Fatalf("wrong key: %v", err)
	}
}

func TestDevFallbackKey(t *testing.T) {
	c, err := crypto.New("", false)
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.Decrypt(devCiphertext)
	if err != nil || got != devPlaintext {
		t.Fatalf("dev fixture: %v", err)
	}
	explicit, _ := crypto.New(crypto.DevKeyMaterial, true)
	stored, _ := c.Encrypt("shared")
	if got, err := explicit.Decrypt(stored); err != nil || got != "shared" {
		t.Fatal("dev fallback is not the roshan-dev-only-key material")
	}
}

func TestProductionFailsClosedWithoutKey(t *testing.T) {
	if _, err := crypto.New("", true); !errors.Is(err, crypto.ErrKeyRequired) {
		t.Fatalf("got %v", err)
	}
}

func TestDecryptRejects(t *testing.T) {
	c, _ := crypto.New("reject-key", true)
	stored, _ := c.Encrypt("secret note")
	raw, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, "v1:"))
	flipped := append([]byte{}, raw...)
	flipped[len(flipped)-1] ^= 0x01
	short := base64.StdEncoding.EncodeToString(raw[:20])

	cases := map[string]struct {
		in   string
		want error
	}{
		"no prefix":    {strings.TrimPrefix(stored, "v1:"), crypto.ErrVersion},
		"other prefix": {"v2:" + strings.TrimPrefix(stored, "v1:"), crypto.ErrVersion},
		"empty":        {"", crypto.ErrVersion},
		"bad base64":   {"v1:***", crypto.ErrCiphertext},
		"short":        {"v1:" + short, crypto.ErrCiphertext},
		"tampered":     {"v1:" + base64.StdEncoding.EncodeToString(flipped), crypto.ErrCiphertext},
	}
	for name, tc := range cases {
		if _, err := c.Decrypt(tc.in); !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v want %v", name, err, tc.want)
		}
	}
}
