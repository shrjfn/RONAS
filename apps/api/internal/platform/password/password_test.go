package password_test

import (
	"strings"
	"testing"

	"github.com/ronas/api/internal/platform/password"
)

func TestHashAndVerify(t *testing.T) {
	const plain = "password1234"
	encoded, err := password.Hash(plain)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(encoded, "$argon2id$") {
		t.Fatalf("hash %q is not argon2id", encoded)
	}
	if strings.Contains(encoded, plain) {
		t.Fatal("hash contains the password")
	}
	ok, err := password.Verify(encoded, plain)
	if err != nil || !ok {
		t.Fatalf("verify = %v, %v", ok, err)
	}
	ok, err = password.Verify(encoded, "password1235")
	if err != nil || ok {
		t.Fatalf("wrong password verify = %v, %v", ok, err)
	}
	other, err := password.Hash(plain)
	if err != nil {
		t.Fatal(err)
	}
	if other == encoded {
		t.Fatal("two hashes of the same password reused a salt")
	}
}

func TestHashRejectsEmpty(t *testing.T) {
	if _, err := password.Hash(""); err == nil {
		t.Fatal("expected empty password to be rejected")
	}
}

func TestVerifyRejectsMalformed(t *testing.T) {
	if _, err := password.Verify("not-a-hash", "password1234"); err == nil {
		t.Fatal("expected a malformed hash to error")
	}
}
