// Package jwt signs and checks HMAC-SHA256 tokens.
// Access, refresh, and the two-factor challenge use different typ values.
// A password hash is never a claim.
package jwt

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/ronas/api/internal/domain/roles"
)

const (
	// TypAccess is the access-token typ claim.
	TypAccess = "access"
	// TypRefresh is the refresh-token typ claim.
	TypRefresh = "refresh"
	// TypChallenge is the sign-in two-factor challenge typ claim.
	TypChallenge = "2fa"

	// AccessTTL is the access-token lifetime.
	AccessTTL = 15 * time.Minute
	// RefreshTTL is the refresh-token lifetime.
	RefreshTTL = 7 * 24 * time.Hour
	// ChallengeTTL is the two-factor challenge lifetime.
	ChallengeTTL = 5 * time.Minute

	minSecretLen = 32
)

// ErrToken means the token is missing, expired, signed with the wrong key, or the wrong typ.
var ErrToken = errors.New("token rejected")

// Access is a verified access token. TwoFactor is the twoFactor claim.
type Access struct {
	UserID    uuid.UUID
	Role      string
	TwoFactor bool
	JTI       string
}

// Refresh is a verified refresh token.
type Refresh struct {
	UserID uuid.UUID
	JTI    string
}

// Challenge is a verified typ=2fa token.
type Challenge struct {
	UserID uuid.UUID
	JTI    string
}

// Issuer signs tokens. The two secrets must differ.
type Issuer struct {
	access  []byte
	refresh []byte
}

type accessClaims struct {
	Role      string `json:"role"`
	TwoFactor bool   `json:"twoFactor"`
	Typ       string `json:"typ"`
	jwt.RegisteredClaims
}

type refreshClaims struct {
	Typ string `json:"typ"`
	jwt.RegisteredClaims
}

type challengeClaims struct {
	Typ string `json:"typ"`
	jwt.RegisteredClaims
}

// New returns an issuer. Secrets shorter than 32 characters, or equal secrets, are rejected.
// The error text does not include the secrets.
func New(accessSecret, refreshSecret string) (*Issuer, error) {
	if len(accessSecret) < minSecretLen || len(refreshSecret) < minSecretLen || accessSecret == refreshSecret {
		return nil, errors.New("jwt secrets must be at least 32 characters and must differ")
	}
	return &Issuer{access: []byte(accessSecret), refresh: []byte(refreshSecret)}, nil
}

// SignAccess issues an access token. Claims are sub, role, twoFactor, typ, iat, exp, and jti.
func (i *Issuer) SignAccess(userID uuid.UUID, role string, twoFactor bool, now time.Time) (string, error) {
	if !roles.Valid(role) {
		return "", errors.New("role rejected")
	}
	jti := uuid.NewString()
	claims := accessClaims{
		Role:      role,
		TwoFactor: twoFactor,
		Typ:       TypAccess,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID.String(),
			ID:        jti,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(AccessTTL)),
		},
	}
	return sign(claims, i.access)
}

// SignRefresh issues a refresh token and returns the expiry stored with the jti hash.
func (i *Issuer) SignRefresh(userID uuid.UUID, jti string, now time.Time) (string, time.Time, error) {
	if userID == uuid.Nil || jti == "" {
		return "", time.Time{}, ErrToken
	}
	exp := jwt.NewNumericDate(now.Add(RefreshTTL))
	claims := refreshClaims{
		Typ: TypRefresh,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID.String(),
			ID:        jti,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: exp,
		},
	}
	signed, err := sign(claims, i.refresh)
	if err != nil {
		return "", time.Time{}, err
	}
	return signed, exp.Time.UTC(), nil
}

// SignChallenge issues the 5-minute typ=2fa token accepted only by two-factor verify.
func (i *Issuer) SignChallenge(userID uuid.UUID, now time.Time) (string, error) {
	if userID == uuid.Nil {
		return "", ErrToken
	}
	claims := challengeClaims{
		Typ: TypChallenge,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID.String(),
			ID:        uuid.NewString(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ChallengeTTL)),
		},
	}
	return sign(claims, i.access)
}

// ParseAccess verifies an access token with the access secret.
func (i *Issuer) ParseAccess(raw string) (Access, error) {
	var claims accessClaims
	if err := parse(raw, &claims, i.access); err != nil {
		return Access{}, ErrToken
	}
	if claims.Typ != TypAccess {
		return Access{}, ErrToken
	}
	id, err := uuid.Parse(claims.Subject)
	if err != nil || claims.ID == "" || !knownRole(claims.Role) {
		return Access{}, ErrToken
	}
	return Access{UserID: id, Role: claims.Role, TwoFactor: claims.TwoFactor, JTI: claims.ID}, nil
}

// ParseRefresh verifies a refresh token with the refresh secret.
func (i *Issuer) ParseRefresh(raw string) (Refresh, error) {
	var claims refreshClaims
	if err := parse(raw, &claims, i.refresh); err != nil {
		return Refresh{}, ErrToken
	}
	if claims.Typ != TypRefresh {
		return Refresh{}, ErrToken
	}
	id, err := uuid.Parse(claims.Subject)
	if err != nil || claims.ID == "" {
		return Refresh{}, ErrToken
	}
	return Refresh{UserID: id, JTI: claims.ID}, nil
}

// ParseChallenge verifies a typ=2fa token. An access token is rejected.
func (i *Issuer) ParseChallenge(raw string) (Challenge, error) {
	var claims challengeClaims
	if err := parse(raw, &claims, i.access); err != nil {
		return Challenge{}, ErrToken
	}
	if claims.Typ != TypChallenge {
		return Challenge{}, ErrToken
	}
	id, err := uuid.Parse(claims.Subject)
	if err != nil || claims.ID == "" {
		return Challenge{}, ErrToken
	}
	return Challenge{UserID: id, JTI: claims.ID}, nil
}

func knownRole(role string) bool { return roles.Valid(role) }

func sign(claims jwt.Claims, secret []byte) (string, error) {
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(secret)
	if err != nil {
		return "", errors.New("token rejected")
	}
	return signed, nil
}

func parse(raw string, claims jwt.Claims, secret []byte) error {
	parsed, err := jwt.ParseWithClaims(raw, claims, func(token *jwt.Token) (any, error) {
		if token.Method != jwt.SigningMethodHS256 {
			return nil, ErrToken
		}
		return secret, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
	if err != nil || parsed == nil || !parsed.Valid {
		return ErrToken
	}
	return nil
}
