// Package crypto is at-rest encryption for client content.
//
// The layout is the one src/lib/crypto.ts writes, so an old row can be read later:
// key = SHA-256(UTF-8 secret); 12-byte random IV; AES-256-GCM with a 16-byte tag;
// stored as "v1:" + base64(IV || tag || ciphertext) with standard base64.
// Go's GCM Seal returns ciphertext || tag, so the tag is moved in front on the
// way out and back behind on the way in.
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
)

const (
	// Prefix marks the only ciphertext version this package reads.
	Prefix = "v1:"
	// DevKeyMaterial is the key string used when the secret is empty and the
	// process is not production. It matches src/lib/crypto.ts.
	DevKeyMaterial = "roshan-dev-only-key"

	ivSize  = 12
	tagSize = 16
)

var (
	// ErrKeyRequired means production started without DATA_ENCRYPTION_KEY.
	ErrKeyRequired = errors.New("DATA_ENCRYPTION_KEY is required in production")
	// ErrVersion means the stored string does not start with "v1:".
	ErrVersion = errors.New("unknown ciphertext version")
	// ErrCiphertext means the stored string is malformed or fails authentication.
	// It never carries the plaintext or the key.
	ErrCiphertext = errors.New("invalid ciphertext")
)

// Cipher encrypts and decrypts strings with one derived key.
type Cipher struct {
	aead cipher.AEAD
}

// New derives the key. An empty secret is allowed only when production is false,
// and then the dev key material is used. Production fails closed.
func New(secret string, production bool) (*Cipher, error) {
	if secret == "" {
		if production {
			return nil, ErrKeyRequired
		}
		secret = DevKeyMaterial
	}
	sum := sha256.Sum256([]byte(secret))
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithNonceSize(block, ivSize)
	if err != nil {
		return nil, err
	}
	if aead.Overhead() != tagSize {
		return nil, errors.New("unexpected gcm tag size")
	}
	return &Cipher{aead: aead}, nil
}

// Encrypt returns "v1:" + base64(IV || tag || ciphertext) with a fresh random IV.
func (c *Cipher) Encrypt(plaintext string) (string, error) {
	iv := make([]byte, ivSize)
	if _, err := rand.Read(iv); err != nil {
		return "", err
	}
	sealed := c.aead.Seal(nil, iv, []byte(plaintext), nil)
	ct := sealed[:len(sealed)-tagSize]
	tag := sealed[len(sealed)-tagSize:]
	raw := make([]byte, 0, ivSize+tagSize+len(ct))
	raw = append(raw, iv...)
	raw = append(raw, tag...)
	raw = append(raw, ct...)
	return Prefix + base64.StdEncoding.EncodeToString(raw), nil
}

// Decrypt rejects any string without the "v1:" prefix, malformed base64, a short
// payload, or a failed authentication tag.
func (c *Cipher) Decrypt(stored string) (string, error) {
	if !strings.HasPrefix(stored, Prefix) {
		return "", ErrVersion
	}
	raw, err := base64.StdEncoding.DecodeString(stored[len(Prefix):])
	if err != nil || len(raw) < ivSize+tagSize {
		return "", ErrCiphertext
	}
	iv := raw[:ivSize]
	tag := raw[ivSize : ivSize+tagSize]
	ct := raw[ivSize+tagSize:]
	sealed := make([]byte, 0, len(ct)+tagSize)
	sealed = append(sealed, ct...)
	sealed = append(sealed, tag...)
	plain, err := c.aead.Open(nil, iv, sealed, nil)
	if err != nil {
		return "", ErrCiphertext
	}
	return string(plain), nil
}
