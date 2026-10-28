package billing

import (
	"context"
	"errors"
	"strings"

	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/platform/crypto"
	"gorm.io/gorm"
)

// Setting keys from roadmap section 8.1.
const (
	KeyStripeEnabled       = "gateways.stripe.enabled"
	KeyPayPalEnabled       = "gateways.paypal.enabled"
	KeyManualEnabled       = "gateways.manual.enabled"
	KeyDefaultGateway      = "gateways.default"
	KeyStripeSecretKey     = "gateways.stripe.secret_key"
	KeyStripeWebhookSecret = "gateways.stripe.webhook_secret"
	KeyPayPalClientID      = "gateways.paypal.client_id"
	KeyPayPalClientSecret  = "gateways.paypal.client_secret"
	KeyPayPalWebhookID     = "gateways.paypal.webhook_id"
	KeyPayPalEnv           = "gateways.paypal.env"
	KeyManualEmail         = "payments.manual_email"
	KeyManualWhatsApp      = "payments.manual_whatsapp"
	KeyManualDetails       = "payments.manual_details"
)

// Env is the bootstrap configuration. A setting the admin saved wins over it.
type Env struct {
	StripeSecretKey     string
	StripeWebhookSecret string
	StripeCareProductID string
	PayPalClientID      string
	PayPalClientSecret  string
	PayPalWebhookID     string
	PayPalEnv           string
	ManualEmail         string
	ManualWhatsApp      string
	ManualDetails       string
}

// StripeCredentials are what the Stripe gateway needs. Do not log a value.
type StripeCredentials struct {
	SecretKey     string
	WebhookSecret string
	CareProductID string
}

// PayPalCredentials are what the PayPal gateway needs. Do not log a value.
type PayPalCredentials struct {
	ClientID     string
	ClientSecret string
	WebhookID    string
	// Live is false for the sandbox, which is the default.
	Live bool
}

// CredentialSource resolves gateway credentials at call time, so a secret the
// admin saves takes effect without a restart.
type CredentialSource interface {
	Stripe(ctx context.Context) (StripeCredentials, error)
	PayPal(ctx context.Context) (PayPalCredentials, error)
}

// Store reads system_settings first and the environment second. Secrets are
// kept encrypted with the app cipher and only ever decrypted here.
type Store struct {
	DBSettings
	cipher *crypto.Cipher
	env    Env
}

// NewStore binds the database, the cipher, and the environment bootstrap.
func NewStore(db *gorm.DB, cipher *crypto.Cipher, env Env) *Store {
	return &Store{DBSettings: DBSettings{DB: db}, cipher: cipher, env: env}
}

// SecretSource says where an effective secret comes from.
type SecretSource string

const (
	// SourceNone means no value anywhere.
	SourceNone SecretSource = ""
	// SourceSettings means the admin saved it.
	SourceSettings SecretSource = "settings"
	// SourceEnv means the environment bootstrap supplies it.
	SourceEnv SecretSource = "env"
)

// envFor is the environment fallback for a key.
func (s *Store) envFor(key string) string {
	switch key {
	case KeyStripeSecretKey:
		return s.env.StripeSecretKey
	case KeyStripeWebhookSecret:
		return s.env.StripeWebhookSecret
	case KeyPayPalClientID:
		return s.env.PayPalClientID
	case KeyPayPalClientSecret:
		return s.env.PayPalClientSecret
	case KeyPayPalWebhookID:
		return s.env.PayPalWebhookID
	case KeyPayPalEnv:
		return s.env.PayPalEnv
	case KeyManualEmail:
		return s.env.ManualEmail
	case KeyManualWhatsApp:
		return s.env.ManualWhatsApp
	case KeyManualDetails:
		return s.env.ManualDetails
	}
	return ""
}

// Secret returns the effective secret: the saved override, else the environment.
// An override that cannot be decrypted is treated as unset.
func (s *Store) Secret(ctx context.Context, key string) (string, SecretSource, error) {
	var row model.SystemSetting
	err := s.DB.WithContext(ctx).Select("key", "value_encrypted").Where("key = ?", key).Take(&row).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return "", SourceNone, err
	}
	if err == nil && row.ValueEncrypted != nil && *row.ValueEncrypted != "" {
		if plain, derr := s.cipher.Decrypt(*row.ValueEncrypted); derr == nil && strings.TrimSpace(plain) != "" {
			return strings.TrimSpace(plain), SourceSettings, nil
		}
	}
	if v := strings.TrimSpace(s.envFor(key)); v != "" {
		return v, SourceEnv, nil
	}
	return "", SourceNone, nil
}

// Text returns the effective non-secret string: the saved override, else the environment.
func (s *Store) Text(ctx context.Context, key string) (string, error) {
	v, found, err := s.String(ctx, key)
	if err != nil {
		return "", err
	}
	if found && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v), nil
	}
	return strings.TrimSpace(s.envFor(key)), nil
}

// Stripe resolves the Stripe credentials.
func (s *Store) Stripe(ctx context.Context) (StripeCredentials, error) {
	key, _, err := s.Secret(ctx, KeyStripeSecretKey)
	if err != nil {
		return StripeCredentials{}, err
	}
	hook, _, err := s.Secret(ctx, KeyStripeWebhookSecret)
	if err != nil {
		return StripeCredentials{}, err
	}
	return StripeCredentials{SecretKey: key, WebhookSecret: hook, CareProductID: strings.TrimSpace(s.env.StripeCareProductID)}, nil
}

// PayPal resolves the PayPal credentials. The environment is sandbox unless it is live.
func (s *Store) PayPal(ctx context.Context) (PayPalCredentials, error) {
	id, err := s.Text(ctx, KeyPayPalClientID)
	if err != nil {
		return PayPalCredentials{}, err
	}
	secret, _, err := s.Secret(ctx, KeyPayPalClientSecret)
	if err != nil {
		return PayPalCredentials{}, err
	}
	hook, _, err := s.Secret(ctx, KeyPayPalWebhookID)
	if err != nil {
		return PayPalCredentials{}, err
	}
	env, err := s.Text(ctx, KeyPayPalEnv)
	if err != nil {
		return PayPalCredentials{}, err
	}
	return PayPalCredentials{ClientID: id, ClientSecret: secret, WebhookID: hook, Live: strings.EqualFold(env, "live")}, nil
}

// StaticCredentials is a fixed credential set, for tests and one-off tools.
type StaticCredentials struct {
	StripeCreds StripeCredentials
	PayPalCreds PayPalCredentials
}

// Stripe returns the fixed Stripe credentials.
func (c StaticCredentials) Stripe(context.Context) (StripeCredentials, error) {
	return c.StripeCreds, nil
}

// PayPal returns the fixed PayPal credentials.
func (c StaticCredentials) PayPal(context.Context) (PayPalCredentials, error) {
	return c.PayPalCreds, nil
}
