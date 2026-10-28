// Package password hashes credentials with argon2id.
// The encoded hash is what account.password stores. It is not a token claim.
package password

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	algorithm = "argon2id"
	timeCost  = uint32(2)
	memoryKiB = uint32(19 * 1024)
	threads   = uint8(1)
	saltLen   = 16
	keyLen    = 32
)

// ErrEmpty is returned when Hash is asked to hash an empty password.
var ErrEmpty = errors.New("password is empty")

var (
	errHash   = errors.New("password hash is invalid")
	errParams = errors.New("password hash parameters are not allowed")
)

// Hash returns a PHC argon2id string with a fresh salt.
func Hash(plain string) (string, error) {
	if plain == "" {
		return "", ErrEmpty
	}
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("password salt: %w", err)
	}
	sum := argon2.IDKey([]byte(plain), salt, timeCost, memoryKiB, threads, keyLen)
	return encode(memoryKiB, timeCost, threads, salt, sum), nil
}

// Verify reports whether plain matches a hash produced by Hash.
// A malformed hash is an error. A well-formed hash of a different password is false.
func Verify(encoded, plain string) (bool, error) {
	mem, time, parallelism, salt, sum, err := decode(encoded)
	if err != nil {
		return false, err
	}
	got := argon2.IDKey([]byte(plain), salt, time, mem, parallelism, uint32(len(sum)))
	if subtle.ConstantTimeCompare(got, sum) != 1 {
		return false, nil
	}
	return true, nil
}

func encode(memory, time uint32, parallelism uint8, salt, sum []byte) string {
	enc := base64.RawStdEncoding
	return fmt.Sprintf("$%s$v=%d$m=%d,t=%d,p=%d$%s$%s",
		algorithm, argon2.Version, memory, time, parallelism,
		enc.EncodeToString(salt), enc.EncodeToString(sum))
}

func decode(encoded string) (memory, time uint32, parallelism uint8, salt, sum []byte, err error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != algorithm {
		return 0, 0, 0, nil, nil, errHash
	}
	version, err := strconv.Atoi(strings.TrimPrefix(parts[2], "v="))
	if err != nil || version != argon2.Version || !strings.HasPrefix(parts[2], "v=") {
		return 0, 0, 0, nil, nil, errHash
	}
	var mem64, time64, par64 uint64
	if _, scanErr := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &mem64, &time64, &par64); scanErr != nil {
		return 0, 0, 0, nil, nil, errHash
	}
	if mem64 == 0 || mem64 > 512*1024 || time64 == 0 || time64 > 10 || par64 == 0 || par64 > 8 {
		return 0, 0, 0, nil, nil, errParams
	}
	enc := base64.RawStdEncoding
	salt, err = enc.DecodeString(parts[4])
	if err != nil || len(salt) < saltLen || len(salt) > 64 {
		return 0, 0, 0, nil, nil, errHash
	}
	sum, err = enc.DecodeString(parts[5])
	if err != nil || len(sum) != keyLen {
		return 0, 0, 0, nil, nil, errHash
	}
	return uint32(mem64), uint32(time64), uint8(par64), salt, sum, nil
}
