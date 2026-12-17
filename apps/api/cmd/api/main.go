// Command api loads configuration, migrates, and serves health plus identity routes.
package main

import (
	"context"
	"errors"
	"github.com/ronas/api/internal/platform/alerting"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ronas/api/internal/account"
	"github.com/ronas/api/internal/acl"
	"github.com/ronas/api/internal/admin"
	"github.com/ronas/api/internal/audit"
	"github.com/ronas/api/internal/auth"
	"github.com/ronas/api/internal/billing"
	"github.com/ronas/api/internal/bookings"
	"github.com/ronas/api/internal/calendar"
	"github.com/ronas/api/internal/care"
	"github.com/ronas/api/internal/consent"
	"github.com/ronas/api/internal/documents"
	"github.com/ronas/api/internal/domain/messaging"
	"github.com/ronas/api/internal/email"
	"github.com/ronas/api/internal/groups"
	"github.com/ronas/api/internal/integrations/anthropic"
	"github.com/ronas/api/internal/integrations/paypalgw"
	"github.com/ronas/api/internal/integrations/stripegw"
	"github.com/ronas/api/internal/matches"
	"github.com/ronas/api/internal/migrations"
	"github.com/ronas/api/internal/notify"
	"github.com/ronas/api/internal/payments"
	"github.com/ronas/api/internal/platform/config"
	"github.com/ronas/api/internal/platform/crypto"
	"github.com/ronas/api/internal/platform/database"
	"github.com/ronas/api/internal/platform/httpserver"
	"github.com/ronas/api/internal/platform/logging"
	"github.com/ronas/api/internal/privacy"
	"github.com/ronas/api/internal/reminders"
	"github.com/ronas/api/internal/safety"
	"github.com/ronas/api/internal/superadmin"
	"github.com/ronas/api/internal/video"
	"gorm.io/gorm"
)

func main() {
	os.Exit(run())
}

func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		logging.New(os.Stderr).Error("config", slog.String("code", "config_invalid"), slog.String("detail", err.Error()))
		return 1
	}
	log := logging.New(os.Stdout, cfg.Secrets()...)
	if err := cfg.ValidateAuth(); err != nil {
		log.Error("config", slog.String("code", "config_invalid"), slog.String("detail", err.Error()))
		return 1
	}

	db, err := connect(ctx, log, cfg.DatabaseURL)
	if err != nil {
		log.Error("startup", slog.String("code", "db_unavailable"), slog.String("detail", err.Error()))
		return 1
	}
	defer db.Close()

	if code := ensureSuperAdmin(ctx, log, db.Gorm(), cfg); code != 0 {
		return code
	}

	identity, err := auth.NewService(db.Gorm(), cfg.JWTAccessSecret, cfg.JWTRefreshSecret, log)
	if err != nil {
		log.Error("startup", slog.String("code", "auth_invalid"), slog.String("detail", err.Error()))
		return 1
	}
	cipher, err := crypto.New(cfg.DataEncryptionKey, cfg.IsProduction())
	if err != nil {
		log.Error("startup", slog.String("code", "encryption_key_missing"))
		return 1
	}
	// One client serves both optional model calls. With no key the model is never called.
	var model *anthropic.Client
	if cfg.AnthropicAPIKey != "" {
		model = anthropic.New(cfg.AnthropicAPIKey, "")
	}
	accountOpts := account.Options{Cipher: cipher, Log: log, AnthropicKey: cfg.AnthropicAPIKey, ClassifierModel: cfg.ClassifierModel}
	matchOpts := matches.Options{APIKey: cfg.AnthropicAPIKey, Model: cfg.MatchingModel, Log: log}
	if model != nil {
		accountOpts.Classifier = model
		matchOpts.Ranker = model
	}
	profiles, err := account.NewService(db.Gorm(), accountOpts)
	if err != nil {
		log.Error("startup", slog.String("code", "account_invalid"))
		return 1
	}
	matcher, err := matches.NewService(db.Gorm(), matchOpts)
	if err != nil {
		log.Error("startup", slog.String("code", "matches_invalid"))
		return 1
	}
	vettingAdmin, err := admin.NewService(db.Gorm(), log)
	if err != nil {
		log.Error("startup", slog.String("code", "admin_invalid"))
		return 1
	}

	// With no DAILY_API_KEY the provider makes no call: rooms are skipped and a
	// token request answers with the dev payload.
	rooms := video.NewDaily(cfg.DailyAPIKey)

	// Credentials resolve at call time: a gateway setting the admin saved wins,
	// the environment is the fallback. Secrets are decrypted only inside the store.
	creds := billing.NewStore(db.Gorm(), cipher, billing.Env{
		StripeSecretKey: cfg.StripeSecretKey, StripeWebhookSecret: cfg.StripeWebhookSecret, StripeCareProductID: cfg.StripeCareProductID,
		PayPalClientID: cfg.PayPalClientID, PayPalClientSecret: cfg.PayPalClientSecret, PayPalWebhookID: cfg.PayPalWebhookID, PayPalEnv: cfg.PayPalEnv,
		ManualEmail: cfg.ManualPaymentEmail, ManualDetails: cfg.ManualPaymentDetails,
	})
	// Outside production an enabled gateway with no credentials falls back to dev,
	// which confirms without a charge, as the current app does with no Stripe key.
	// Production has no such fallback: it is gateway_unavailable.
	registry := billing.NewRegistry(billing.DBSettings{DB: db.Gorm()}, !cfg.IsProduction())
	registry.Register(billing.Dev{})
	// Manual transfer is offered only once a real contact channel or bank
	// details are configured; the placeholders never reach a client.
	registry.Register(billing.Manual{Ready: creds.ManualConfigured})
	registry.Register(stripegw.New(creds))
	registry.Register(paypalgw.New(creds, paypalgw.WithPlanStore(billing.PlanStore{DB: db.Gorm()})))
	ledger := billing.NewDBLedger(db.Gorm(), nil)

	aclService := acl.NewService(db.Gorm())
	vettingAdmin.BindDependencies(aclService, registry, ledger)

	// Calendar sync and the personal feed. A provider with no client id and secret
	// is not configured: its start route answers not_configured and never redirects.
	cal, err := calendar.NewService(calendar.Options{
		DB: db.Gorm(), Cipher: cipher, BaseURL: cfg.AppBaseURL, Log: log,
		Providers: calendar.DefaultProviders(cfg.GoogleClientID, cfg.GoogleClientSecret, cfg.MicrosoftClientID, cfg.MicrosoftClientSecret),
	})
	if err != nil {
		log.Error("startup", slog.String("code", "calendar_invalid"))
		return 1
	}
	// Resend and Twilio sit behind notify.Notifier. With a key left empty the
	// provider sends nothing and reports success.
	notifier := notify.Sender{
		Email:        notify.Resend{APIKey: cfg.ResendAPIKey, From: cfg.ResendFrom},
		SMS:          notify.Twilio{AccountSID: cfg.TwilioAccountSID, AuthToken: cfg.TwilioAuthToken, From: cfg.TwilioFromNumber},
		Env:          email.Env{BaseURL: cfg.AppBaseURL},
		SupportEmail: cfg.SupportEmail,
		SafetyEmail:  cfg.SafetyAlertEmail,
		SafetyPhone:  cfg.SafetyAlertPhone,
	}
	// A crisis flag opens a safety follow-up and alerts staff (audit J-04).
	safetySvc := safety.New(db.Gorm(), notifier, cfg.AppBaseURL, log, nil)
	consents := consent.New(db.Gorm(), log, nil)
	profiles.SetSafety(safetySvc)
	pay, err := payments.New(payments.Options{
		DB: db.Gorm(), Registry: registry, Ledger: ledger, Settings: creds, Rooms: rooms, Calendar: cal, Log: log, BaseURL: cfg.AppBaseURL,
	})
	if err != nil {
		log.Error("startup", slog.String("code", "payments_invalid"))
		return 1
	}
	scheduling, err := bookings.NewService(db.Gorm(), bookings.Options{
		Registry: registry, Ledger: ledger, Rooms: rooms, Payouts: pay, Calendar: cal, BaseURL: cfg.AppBaseURL, Log: log,
	})
	if err != nil {
		log.Error("startup", slog.String("code", "bookings_invalid"))
		return 1
	}
	pay.BindSeries(scheduling)
	// The matches list offers non-matching therapists who have open time.
	matcher.BindOpenTimes(scheduling)
	careSvc, err := care.NewService(db.Gorm(), care.Options{
		Cipher: cipher, Rooms: rooms, Notifier: notifier, BaseURL: cfg.AppBaseURL,
		AnthropicKey: cfg.AnthropicAPIKey, ClassifierModel: cfg.ClassifierModel, Classifier: classifier(model), Log: log,
		Safety: safetySvc,
	})
	if err != nil {
		log.Error("startup", slog.String("code", "care_invalid"))
		return 1
	}
	defer careSvc.Flush()
	groupSvc, err := groups.NewService(db.Gorm(), groups.Options{Registry: registry, Rooms: rooms, BaseURL: cfg.AppBaseURL, Log: log})
	if err != nil {
		log.Error("startup", slog.String("code", "groups_invalid"))
		return 1
	}
	// The scheduled run sends the 24h and 1h reminders, completes elapsed
	// sessions, then runs the auto-subscription sweep.
	reminderSvc, err := reminders.New(reminders.Options{
		DB: db.Gorm(), Notifier: notifier, BaseURL: cfg.AppBaseURL, Log: log,
		Sweep: func(ctx context.Context, now time.Time) (int, error) {
			res, err := pay.SweepAutoSubscriptions(ctx, now)
			return res.Activated, err
		},
	})
	if err != nil {
		log.Error("startup", slog.String("code", "reminders_invalid"))
		return 1
	}
	adminSettings := billing.NewAdminSettings(db.Gorm(), creds, cipher, nil)
	// PayPal sends no checkout-expired event, so unpaid PayPal holds are released
	// by sweep. Stripe holds end with its own webhook.
	go sweepHolds(ctx, log, pay)
	// The same run is also GET /api/cron/reminders; both are idempotent, so an
	// outside scheduler calling the route does no harm.
	go runSchedule(ctx, log, reminderSvc)

	identity.SetMailer(notifier, cfg.AppBaseURL)
	eraser := privacy.New(db.Gorm(), cipher, consents, identity, log, nil)
	vettingAdmin.SetEraser(eraser)
	identityHandler := auth.NewHandler(identity, cfg.SecureCookies())
	parse := identityHandler.Parser()
	log.Info("listening", slog.String("addr", cfg.HTTPAddr))
	// Server-error-rate alert (audit F-43): content-free, to OPS_ALERT_EMAIL or
	// the support address; always an "alert" log line.
	opsTo := cfg.OpsAlertEmail
	if opsTo == "" {
		opsTo = cfg.SupportEmail
	}
	var sendAlert alerting.Send
	if opsTo != "" {
		sendAlert = func(ctx context.Context, subject, text string) error {
			return notifier.Email.SendEmail(ctx, notify.Mail{To: opsTo, Subject: subject, Text: text})
		}
	}
	errorRate := alerting.New(alerting.Options{Send: sendAlert, Log: log})
	handler := httpserver.New(log, db, httpserver.Options{
		CORSOrigin: cfg.APICorsOrigin,
		OnResponse: errorRate.Record,
		Mount: func(r *gin.Engine) {
			// Registered first so it wraps every admin route below (audit G-17).
			r.Use(audit.Mutations(db.Gorm(), log, nil))
			identityHandler.Mount(r)
			account.NewHandler(profiles, parse, consents.RequireHealthData()).Mount(r)
			matches.NewHandler(matcher, parse).Mount(r)
			admin.NewHandler(vettingAdmin, parse, aclService).Mount(r)
			bookings.NewHandler(scheduling, parse).Mount(r)
			care.NewHandler(careSvc, parse, aclService, consents.RequireHealthData()).Mount(r)
			consent.NewHandler(consents, parse).Mount(r)
			privacy.NewHandler(eraser, parse, cfg.SecureCookies()).Mount(r)
			safety.NewHandler(safetySvc, parse, aclService).Mount(r)
			documents.NewHandler(documents.New(db.Gorm(), cipher, log, nil), parse, aclService).Mount(r)
			audit.NewHandler(db.Gorm(), parse, aclService).Mount(r)
			groups.NewHandler(groupSvc, parse).Mount(r)
			payments.NewHandler(pay, adminSettings, registry, parse, aclService).Mount(r)
			calendar.NewHandler(cal, parse, cfg.SecureCookies()).Mount(r)
			reminders.NewHandler(reminderSvc, cfg.CronSecret).Mount(r)
			email.Gallery{Env: email.Env{BaseURL: cfg.AppBaseURL}, Production: cfg.IsProduction()}.Mount(r)
		},
	})
	if err := httpserver.Run(ctx, cfg.HTTPAddr, handler); err != nil {
		log.Error("server", slog.String("code", "listen_failed"), slog.String("detail", err.Error()))
		return 1
	}
	return 0
}

// classifier is the crisis screen's model client. A nil model stays a nil
// interface, so a missing key never becomes a non-nil interface holding nil.
func classifier(model *anthropic.Client) messaging.Classifier {
	if model == nil {
		return nil
	}
	return model
}

// runSchedule runs reminders, session completion, and the auto-subscription
// sweep every few minutes until shutdown. Nothing in Compose calls the cron
// route, so without this no reminder was ever sent.
func runSchedule(ctx context.Context, log *slog.Logger, svc *reminders.Service) {
	tick := time.NewTicker(5 * time.Minute)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if _, err := svc.Run(ctx); err != nil {
				log.Warn("reminders", slog.String("code", "scheduled_run_failed"))
			}
		}
	}
}

// sweepHolds releases abandoned PayPal checkouts and unpaid bank transfers past
// their pay-by time every few minutes until shutdown.
func sweepHolds(ctx context.Context, log *slog.Logger, pay *payments.Service) {
	tick := time.NewTicker(5 * time.Minute)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if _, err := pay.SweepAbandonedHolds(ctx, bookings.CheckoutHoldTTL); err != nil {
				log.Warn("payments", slog.String("code", "hold_sweep_failed"))
			}
			if _, err := pay.SweepUnpaidTransfers(ctx); err != nil {
				log.Warn("payments", slog.String("code", "transfer_sweep_failed"))
			}
		}
	}
}

// ensureSuperAdmin creates or re-syncs the protected account from the
// environment. Missing variables skip it; invalid ones stop the API, because a
// half-configured owner account is worse than none.
func ensureSuperAdmin(ctx context.Context, log *slog.Logger, db *gorm.DB, cfg config.Config) int {
	res, err := superadmin.EnsureWith(ctx, db, cfg.SuperAdminEmail, cfg.SuperAdminPassword,
		superadmin.Options{ResetTwoFactor: cfg.SuperAdminResetTwoFactor})
	switch {
	case err == nil:
		log.Info("super admin ready", slog.Bool("created", res.Created), slog.Bool("updated", res.Updated))
		return 0
	case errors.Is(err, superadmin.ErrNotConfigured):
		log.Warn("startup", slog.String("code", "super_admin_not_configured"))
		return 0
	case errors.Is(err, superadmin.ErrEmailInvalid),
		errors.Is(err, superadmin.ErrPasswordShort),
		errors.Is(err, superadmin.ErrEmailTaken):
		log.Error("startup", slog.String("code", "super_admin_invalid"), slog.String("detail", err.Error()))
		return 1
	default:
		log.Error("startup", slog.String("code", "super_admin_failed"))
		return 1
	}
}

func connect(ctx context.Context, log *slog.Logger, databaseURL string) (*database.DB, error) {
	var last error
	for attempt := 1; attempt <= 15; attempt++ {
		db, err := database.Open(databaseURL)
		if err == nil {
			if migErr := migrations.Up(ctx, db.Gorm()); migErr != nil {
				_ = db.Close()
				err = migErr
			} else {
				return db, nil
			}
		}
		last = err
		log.Warn("database", slog.String("code", "db_not_ready"), slog.Int("attempt", attempt))
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
	if last == nil {
		last = errors.New("database unavailable")
	}
	return nil, last
}
