// Command seed applies migrations, then inserts dev therapists, one admin, and gateway defaults.
package main

import (
	"context"
	"errors"
	"log/slog"
	"os"

	"github.com/ronas/api/internal/migrations"
	"github.com/ronas/api/internal/platform/config"
	"github.com/ronas/api/internal/platform/database"
	"github.com/ronas/api/internal/platform/logging"
	"github.com/ronas/api/internal/seed"
)

func main() {
	os.Exit(run())
}

func run() int {
	cfg, err := config.Load()
	if err != nil {
		logging.New(os.Stderr).Error("config", slog.String("code", "config_invalid"), slog.String("detail", err.Error()))
		return 1
	}
	log := logging.New(os.Stdout, cfg.Secrets()...)

	db, err := database.Open(cfg.DatabaseURL)
	if err != nil {
		log.Error("seed", slog.String("code", "db_unavailable"), slog.String("detail", err.Error()))
		return 1
	}
	defer db.Close()

	if err := migrations.Up(context.Background(), db.Gorm()); err != nil {
		log.Error("seed", slog.String("code", "migrate_failed"), slog.String("detail", err.Error()))
		return 1
	}

	result, err := seed.Run(context.Background(), db.Gorm(), cfg.SeedAdminEmail, cfg.SeedAdminPassword)
	if err != nil {
		if safeSeedError(err) {
			log.Error("seed", slog.String("code", "seed_invalid"), slog.String("detail", err.Error()))
		} else {
			log.Error("seed", slog.String("code", "seed_failed"))
		}
		return 1
	}
	log.Info("seed complete",
		slog.Int("users_inserted", result.UsersInserted),
		slog.Int("availability_inserted", result.AvailabilityInserted),
		slog.Int("settings_inserted", result.SettingsInserted),
	)
	return 0
}

func safeSeedError(err error) bool {
	return errors.Is(err, seed.ErrAdminUnset) ||
		errors.Is(err, seed.ErrAdminEmailInvalid) ||
		errors.Is(err, seed.ErrAdminPasswordShort) ||
		errors.Is(err, seed.ErrAdminEmailConflict)
}
