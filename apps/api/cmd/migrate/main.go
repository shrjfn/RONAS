// Command migrate brings the database schema up to date and exits.
package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/ronas/api/internal/migrations"
	"github.com/ronas/api/internal/platform/config"
	"github.com/ronas/api/internal/platform/database"
	"github.com/ronas/api/internal/platform/logging"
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
		log.Error("migrate", slog.String("code", "db_unavailable"), slog.String("detail", err.Error()))
		return 1
	}
	defer db.Close()

	if err := migrations.Up(context.Background(), db.Gorm()); err != nil {
		log.Error("migrate", slog.String("code", "migrate_failed"), slog.String("detail", err.Error()))
		return 1
	}
	log.Info("migrations applied")
	return 0
}
