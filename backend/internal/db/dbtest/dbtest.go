// Package dbtest gives each test its own migrated PostgreSQL schema.
package dbtest

import (
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/db"
)

var unsafe = regexp.MustCompile(`[^a-z0-9_]`)

// New returns a connection whose search_path is a fresh, migrated schema dropped on cleanup.
// It skips the test when KATALOG_TEST_DATABASE_URL is not set.
func New(t testing.TB) *gorm.DB {
	t.Helper()
	base := os.Getenv("KATALOG_TEST_DATABASE_URL")
	if base == "" {
		t.Skip("KATALOG_TEST_DATABASE_URL not set")
	}

	schema := SchemaName(t.Name())
	admin := open(t, base)
	if err := admin.Exec(`CREATE SCHEMA "` + schema + `"`).Error; err != nil {
		t.Fatalf("dbtest: create schema: %v", err)
	}
	t.Cleanup(func() {
		if err := admin.Exec(`DROP SCHEMA "` + schema + `" CASCADE`).Error; err != nil {
			t.Errorf("dbtest: drop schema: %v", err)
		}
		closeDB(t, admin)
	})

	u, err := url.Parse(base)
	if err != nil {
		t.Fatalf("dbtest: parse KATALOG_TEST_DATABASE_URL: %v", err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()

	gdb := open(t, u.String())
	t.Cleanup(func() { closeDB(t, gdb) }) // runs before the drop above (cleanups are LIFO)
	sqlDB, err := gdb.DB()
	if err != nil {
		t.Fatalf("dbtest: %v", err)
	}
	if err := db.Migrate(t.Context(), sqlDB); err != nil {
		t.Fatalf("dbtest: %v", err)
	}
	return gdb
}

// SchemaName turns a test name into a unique schema name within PostgreSQL's 63-byte limit:
// "t_" + sanitized lowercase name (cut to fit) + "_" + 6 random hex digits.
func SchemaName(testName string) string {
	b := make([]byte, 3)
	_, _ = rand.Read(b) // crypto/rand.Read never fails
	name := unsafe.ReplaceAllString(strings.ToLower(testName), "_")
	const maxName = 63 - len("t_") - len("_") - 6
	if len(name) > maxName {
		name = name[:maxName]
	}
	return "t_" + name + "_" + hex.EncodeToString(b)
}

func open(t testing.TB, url string) *gorm.DB {
	t.Helper()
	gdb, err := db.Open(url, slog.LevelWarn)
	if err != nil {
		t.Fatalf("dbtest: open: %v", err)
	}
	return gdb
}

func closeDB(t testing.TB, gdb *gorm.DB) {
	if sqlDB, err := gdb.DB(); err == nil {
		_ = sqlDB.Close()
	} else {
		t.Errorf("dbtest: %v", err)
	}
}
