package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

const (
	credentialProvider = "credential"
	resetPrefix        = "password-reset:"
	emailPrefix        = "email-verify:"
	resetTTL           = time.Hour
	emailTTL           = 24 * time.Hour
	backupCodeCount    = 10
	minPasswordRunes   = 8
)

func trimName(name string) string {
	return strings.TrimSpace(name)
}

func hashSecret(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func newRaw() (string, error) {
	var buf [32]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf[:]), nil
}

func passwordOK(pw string) bool {
	return utf8.RuneCountInString(pw) >= minPasswordRunes
}

func coerceRole(role string) string {
	if strings.TrimSpace(role) == "therapist" {
		return "therapist"
	}
	return "client"
}

func normalizeEmail(email string) (string, bool) {
	email = strings.ToLower(strings.TrimSpace(email))
	if len(email) < 3 || len(email) > 320 || strings.ContainsAny(email, " \t\r\n") {
		return "", false
	}
	at := strings.IndexByte(email, '@')
	if at <= 0 || at != strings.LastIndexByte(email, '@') || at == len(email)-1 {
		return "", false
	}
	return email, true
}

func userIDFromIdentifier(identifier, prefix string) (uuid.UUID, bool) {
	rest, ok := strings.CutPrefix(identifier, prefix)
	if !ok {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(rest)
	if err != nil {
		return uuid.Nil, false
	}
	return id, true
}

func normalizeBackup(code string) string {
	code = strings.ToLower(strings.TrimSpace(code))
	code = strings.ReplaceAll(code, "-", "")
	code = strings.ReplaceAll(code, " ", "")
	return code
}

func newBackupCodes() (plain []string, stored string, err error) {
	plain = make([]string, backupCodeCount)
	hashes := make([]string, backupCodeCount)
	for i := range plain {
		var buf [10]byte
		if _, err = rand.Read(buf[:]); err != nil {
			return nil, "", err
		}
		hexed := hex.EncodeToString(buf[:])
		parts := make([]string, 0, len(hexed)/4)
		for n := 0; n < len(hexed); n += 4 {
			parts = append(parts, hexed[n:n+4])
		}
		plain[i] = strings.Join(parts, "-")
		hashes[i] = hashSecret(normalizeBackup(plain[i]))
	}
	body, err := json.Marshal(hashes)
	if err != nil {
		return nil, "", err
	}
	return plain, string(body), nil
}

func matchBackup(stored, code string) (int, []string, bool) {
	normalized := normalizeBackup(code)
	if normalized == "" {
		return -1, nil, false
	}
	var hashes []string
	if err := json.Unmarshal([]byte(stored), &hashes); err != nil {
		return -1, nil, false
	}
	want := hashSecret(normalized)
	found := -1
	for i, hash := range hashes {
		if len(hash) == len(want) && subtle.ConstantTimeCompare([]byte(hash), []byte(want)) == 1 {
			found = i
		}
	}
	if found < 0 {
		return -1, hashes, false
	}
	return found, hashes, true
}
