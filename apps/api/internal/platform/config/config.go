// Package config loads process configuration once from the environment.
package config

import (
	"bufio"
	"errors"
	"net/url"
	"os"
	"strings"
)

const (
	defaultHTTPAddr        = ":8090"
	defaultMatchingModel   = "claude-sonnet-5"
	defaultClassifierModel = "claude-haiku-4-5"
)

// Config is the environment of the API process. The zero value is not useful;
// call Load. Do not log a Config value: several fields are secrets.
type Config struct {
	DatabaseURL           string
	HTTPAddr              string
	AppEnv                string
	AppBaseURL            string
	APICorsOrigin         string
	JWTAccessSecret       string
	JWTRefreshSecret      string
	DataEncryptionKey     string
	CronSecret            string
	StripeSecretKey       string
	StripeWebhookSecret   string
	StripeCareProductID   string
	PayPalClientID        string
	PayPalClientSecret    string
	PayPalWebhookID       string
	PayPalEnv             string
	DailyAPIKey           string
	ResendAPIKey          string
	ResendFrom            string
	TwilioAccountSID      string
	TwilioAuthToken       string
	TwilioFromNumber      string
	AnthropicAPIKey       string
	MatchingModel         string
	ClassifierModel       string
	GoogleClientID        string
	GoogleClientSecret    string
	MicrosoftClientID     string
	MicrosoftClientSecret string
	ManualPaymentEmail    string
	ManualPaymentDetails  string
	SupportEmail          string
	// SafetyAlertEmail and SafetyAlertPhone receive the crisis-flag alert.
	// An empty email falls back to SupportEmail.
	SafetyAlertEmail string
	SafetyAlertPhone string
	// OpsAlertEmail receives the server-error-rate alert. Empty falls back to
	// SupportEmail; both empty leaves the alert in the logs only.
	OpsAlertEmail     string
	SeedAdminEmail    string
	SeedAdminPassword string
	// SuperAdminEmail and SuperAdminPassword define the one protected account the API
	// creates and keeps in sync at startup. No UI action can change that account.
	SuperAdminEmail    string
	SuperAdminPassword string
	// SuperAdminResetTwoFactor removes the super admin's two-factor factor at
	// startup (SUPER_ADMIN_RESET_TWO_FACTOR=true). Unset it after one restart.
	SuperAdminResetTwoFactor bool
}

// Load reads .env from the working directory when it exists, then the
// environment. A variable already set in the environment is left unchanged.
// DATABASE_URL is required. The returned error does not include its value.
func Load() (Config, error) {
	loadDotEnv(".env")
	cfg := Config{
		DatabaseURL:              os.Getenv("DATABASE_URL"),
		HTTPAddr:                 envDefault("HTTP_ADDR", defaultHTTPAddr),
		AppEnv:                   strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV"))),
		AppBaseURL:               strings.TrimSpace(os.Getenv("APP_BASE_URL")),
		APICorsOrigin:            strings.TrimSpace(os.Getenv("API_CORS_ORIGIN")),
		JWTAccessSecret:          os.Getenv("JWT_ACCESS_SECRET"),
		JWTRefreshSecret:         os.Getenv("JWT_REFRESH_SECRET"),
		DataEncryptionKey:        os.Getenv("DATA_ENCRYPTION_KEY"),
		CronSecret:               os.Getenv("CRON_SECRET"),
		StripeSecretKey:          os.Getenv("STRIPE_SECRET_KEY"),
		StripeWebhookSecret:      os.Getenv("STRIPE_WEBHOOK_SECRET"),
		StripeCareProductID:      strings.TrimSpace(os.Getenv("STRIPE_CARE_PRODUCT_ID")),
		PayPalClientID:           os.Getenv("PAYPAL_CLIENT_ID"),
		PayPalClientSecret:       os.Getenv("PAYPAL_CLIENT_SECRET"),
		PayPalWebhookID:          os.Getenv("PAYPAL_WEBHOOK_ID"),
		PayPalEnv:                strings.TrimSpace(os.Getenv("PAYPAL_ENV")),
		DailyAPIKey:              os.Getenv("DAILY_API_KEY"),
		ResendAPIKey:             os.Getenv("RESEND_API_KEY"),
		ResendFrom:               strings.TrimSpace(os.Getenv("RESEND_FROM")),
		TwilioAccountSID:         os.Getenv("TWILIO_ACCOUNT_SID"),
		TwilioAuthToken:          os.Getenv("TWILIO_AUTH_TOKEN"),
		TwilioFromNumber:         strings.TrimSpace(os.Getenv("TWILIO_FROM_NUMBER")),
		AnthropicAPIKey:          os.Getenv("ANTHROPIC_API_KEY"),
		MatchingModel:            envDefault("MATCHING_MODEL", defaultMatchingModel),
		ClassifierModel:          envDefault("CLASSIFIER_MODEL", defaultClassifierModel),
		GoogleClientID:           os.Getenv("GOOGLE_CLIENT_ID"),
		GoogleClientSecret:       os.Getenv("GOOGLE_CLIENT_SECRET"),
		MicrosoftClientID:        os.Getenv("MICROSOFT_CLIENT_ID"),
		MicrosoftClientSecret:    os.Getenv("MICROSOFT_CLIENT_SECRET"),
		ManualPaymentEmail:       strings.TrimSpace(os.Getenv("MANUAL_PAYMENT_EMAIL")),
		ManualPaymentDetails:     os.Getenv("MANUAL_PAYMENT_DETAILS"),
		SupportEmail:             strings.TrimSpace(os.Getenv("SUPPORT_EMAIL")),
		SafetyAlertEmail:         strings.TrimSpace(os.Getenv("SAFETY_ALERT_EMAIL")),
		SafetyAlertPhone:         strings.TrimSpace(os.Getenv("SAFETY_ALERT_PHONE")),
		OpsAlertEmail:            strings.TrimSpace(os.Getenv("OPS_ALERT_EMAIL")),
		SeedAdminEmail:           strings.TrimSpace(os.Getenv("SEED_ADMIN_EMAIL")),
		SeedAdminPassword:        os.Getenv("SEED_ADMIN_PASSWORD"),
		SuperAdminEmail:          strings.TrimSpace(os.Getenv("SUPER_ADMIN_EMAIL")),
		SuperAdminPassword:       os.Getenv("SUPER_ADMIN_PASSWORD"),
		SuperAdminResetTwoFactor: strings.EqualFold(strings.TrimSpace(os.Getenv("SUPER_ADMIN_RESET_TWO_FACTOR")), "true"),
	}
	if strings.TrimSpace(cfg.DatabaseURL) == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	return cfg, nil
}

// localDevSecrets are the JWT secrets deploy/docker-compose.yml falls back to
// so a laptop can start the stack with no .env. They are public, so production
// refuses them: a host that forgot to set its own secrets fails at startup
// instead of signing sessions with a known key.
var localDevSecrets = []string{
	"local-dev-access-secret-0123456789abcd",
	"local-dev-refresh-secret-0123456789ab",
}

// ValidateAuth rejects missing, short, or identical HMAC secrets, and in
// production also the public local-development defaults.
// The error text does not include either secret.
func (c Config) ValidateAuth() error {
	if len(c.JWTAccessSecret) < 32 || len(c.JWTRefreshSecret) < 32 || c.JWTAccessSecret == c.JWTRefreshSecret {
		return errors.New("JWT_ACCESS_SECRET and JWT_REFRESH_SECRET must each be at least 32 characters and must differ")
	}
	if c.IsProduction() {
		for _, dev := range localDevSecrets {
			if c.JWTAccessSecret == dev || c.JWTRefreshSecret == dev {
				return errors.New("JWT secrets must not be the local development defaults when APP_ENV=production")
			}
		}
	}
	return nil
}

// IsProduction is false only when APP_ENV says "development" or "test".
// Anything else, an empty or misspelt value included, is production: the
// no-charge dev gateway, the public dev encryption key, the email gallery,
// and the dev JWT secrets stay off unless a machine asks for them by name.
// Production refuses to start without DATA_ENCRYPTION_KEY.
func (c Config) IsProduction() bool {
	switch c.AppEnv {
	case "development", "test":
		return false
	default:
		return true
	}
}

// SecureCookies reports whether auth cookies must be marked Secure.
// That follows the public origin scheme, not the inbound request.
func (c Config) SecureCookies() bool {
	u, err := url.Parse(strings.TrimSpace(c.AppBaseURL))
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Scheme, "https")
}

// Secrets returns literals the logger must scrub. Short values are omitted by
// the logger itself.
func (c Config) Secrets() []string {
	secrets := []string{
		c.DatabaseURL,
		c.JWTAccessSecret,
		c.JWTRefreshSecret,
		c.DataEncryptionKey,
		c.CronSecret,
		c.StripeSecretKey,
		c.StripeWebhookSecret,
		c.PayPalClientSecret,
		c.PayPalWebhookID,
		c.DailyAPIKey,
		c.ResendAPIKey,
		c.ResendFrom,
		c.TwilioAccountSID,
		c.TwilioAuthToken,
		c.TwilioFromNumber,
		c.AnthropicAPIKey,
		c.GoogleClientSecret,
		c.MicrosoftClientSecret,
		c.ManualPaymentEmail,
		c.ManualPaymentDetails,
		c.SupportEmail,
		c.SafetyAlertEmail,
		c.SafetyAlertPhone,
		c.OpsAlertEmail,
		c.SeedAdminEmail,
		c.SeedAdminPassword,
		c.SuperAdminEmail,
		c.SuperAdminPassword,
	}
	if pass := passwordFromURL(c.DatabaseURL); pass != "" {
		secrets = append(secrets, pass)
	}
	out := make([]string, 0, len(secrets))
	for _, secret := range secrets {
		if len(secret) >= 8 {
			out = append(out, secret)
		}
	}
	return out
}

func envDefault(key, fallback string) string {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	return v
}

func passwordFromURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.User == nil {
		return ""
	}
	pass, ok := u.User.Password()
	if !ok {
		return ""
	}
	return pass
}

func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		if _, exists := os.LookupEnv(key); exists {
			continue
		}
		val = strings.TrimSpace(val)
		if len(val) >= 2 {
			quote := val[0]
			if (quote == '"' || quote == '\'') && val[len(val)-1] == quote {
				val = val[1 : len(val)-1]
			}
		}
		_ = os.Setenv(key, val)
	}
}
