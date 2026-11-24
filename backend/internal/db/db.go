// Package db opens the PostgreSQL connection, applies migrations and holds the shared model base.
package db

import (
	"log/slog"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Open connects to PostgreSQL (gorm.Open pings, so an unreachable database is an error).
// Slow queries (over 200 ms) and errors log as warnings; at debug level every statement is logged.
func Open(url string, level slog.Level) (*gorm.DB, error) {
	logLevel := logger.Warn
	if level <= slog.LevelDebug {
		logLevel = logger.Info
	}
	return gorm.Open(postgres.Open(url), &gorm.Config{
		Logger: logger.NewSlogLogger(slog.Default(), logger.Config{
			SlowThreshold:             200 * time.Millisecond,
			IgnoreRecordNotFoundError: true,
			LogLevel:                  logLevel,
		}),
	})
}
