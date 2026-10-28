package seed_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/ronas/api/internal/seed"
)

func TestRunValidatesAdminBeforeDatabase(t *testing.T) {
	_, err := seed.Run(context.Background(), nil, "", "")
	if !errors.Is(err, seed.ErrAdminUnset) {
		t.Fatalf("empty admin: %v", err)
	}
	_, err = seed.Run(context.Background(), nil, "not-an-email", "password1234")
	if !errors.Is(err, seed.ErrAdminEmailInvalid) {
		t.Fatalf("bad email: %v", err)
	}
	_, err = seed.Run(context.Background(), nil, "admin@example.com", "short")
	if !errors.Is(err, seed.ErrAdminPasswordShort) {
		t.Fatalf("short password: %v", err)
	}
	_, err = seed.Run(context.Background(), nil, "leila.farahani@example.com", "password1234")
	if !errors.Is(err, seed.ErrAdminEmailConflict) {
		t.Fatalf("therapist email: %v", err)
	}
}

func TestReadmeDocumentsTherapistPassword(t *testing.T) {
	body, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), seed.DevTherapistPassword) {
		t.Fatal("apps/api/README.md must document the seeded therapist password")
	}
}
