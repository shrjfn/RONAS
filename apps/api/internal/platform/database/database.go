// Package database opens PostgreSQL with GORM.
// Schema changes belong in internal/migrations. Do not call AutoMigrate here.
package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/ronas/api/internal/platform/logging"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// DB is a GORM handle. It does not store the connection URL.
type DB struct {
	gorm *gorm.DB
}

// Open connects lazily. A refused database still returns a handle so /healthz
// can answer 503. The error from a bad URL is redacted before it is returned.
func Open(databaseURL string) (*DB, error) {
	gdb, err := gorm.Open(postgres.Open(databaseURL), &gorm.Config{
		DisableAutomaticPing: true,
		Logger:               gormlogger.Discard,
	})
	if err != nil {
		return nil, fmt.Errorf("open database: %s", logging.RedactString(err.Error(), dsnSecrets(databaseURL)))
	}
	sqlDB, err := gdb.DB()
	if err != nil {
		return nil, errors.New("open database")
	}
	sqlDB.SetMaxOpenConns(10)
	sqlDB.SetMaxIdleConns(2)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)
	sqlDB.SetConnMaxIdleTime(5 * time.Minute)
	return &DB{gorm: gdb}, nil
}

// Ping runs SELECT 1. The error is for the caller to log as a stable code.
// Callers must not write it to an HTTP body.
func (d *DB) Ping(ctx context.Context) error {
	if d == nil || d.gorm == nil {
		return errors.New("database unavailable")
	}
	var one int
	err := d.gorm.WithContext(ctx).Raw("SELECT 1").Row().Scan(&one)
	if err != nil {
		return errors.New("database unavailable")
	}
	if one != 1 {
		return errors.New("database unavailable")
	}
	return nil
}

// Gorm returns the query handle. Only internal/migrations may call AutoMigrate.
func (d *DB) Gorm() *gorm.DB {
	if d == nil {
		return nil
	}
	return d.gorm
}

// SQL returns the underlying pool. It is the same pool GORM holds.
func (d *DB) SQL() (*sql.DB, error) {
	if d == nil || d.gorm == nil {
		return nil, errors.New("database unavailable")
	}
	return d.gorm.DB()
}

// Close releases the pool.
func (d *DB) Close() error {
	if d == nil || d.gorm == nil {
		return nil
	}
	sqlDB, err := d.gorm.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

func dsnSecrets(databaseURL string) []string {
	secrets := []string{databaseURL}
	u, err := url.Parse(databaseURL)
	if err != nil || u.User == nil {
		return secrets
	}
	if pass, ok := u.User.Password(); ok && pass != "" {
		secrets = append(secrets, pass)
	}
	if name := u.User.Username(); name != "" {
		secrets = append(secrets, name)
	}
	host := u.Host
	if host != "" {
		secrets = append(secrets, host)
	}
	// Keep the raw URL even when url.Parse succeeds but the driver reprints it.
	if strings.TrimSpace(databaseURL) != "" {
		secrets = append(secrets, strings.TrimSpace(databaseURL))
	}
	return secrets
}
