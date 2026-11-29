// Package dbtest gives each test its own migrated PostgreSQL database.
//
// The migrations run once per migration set into a template database, katalog_tmpl_<hash of
// migrations/*.sql>; each test then gets a copy of it (CREATE DATABASE … TEMPLATE …), dropped on
// cleanup. Copying a template takes milliseconds, so tests may run in parallel. Test processes
// (one per package) start concurrently: the template is built under a PostgreSQL advisory lock,
// under a temporary name renamed into place only when complete, so a crashed build never leaves
// a half-migrated template behind.
package dbtest

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/db"
	"gitlab.rand0m.me/share/katalog/backend/migrations"
)

// templateLock is the advisory lock key serialising template builds across test processes.
const templateLock = 0x6b61745f746d706c // "kat_tmpl"

var (
	unsafe = regexp.MustCompile(`[^a-z0-9_]`)

	setupOnce sync.Once
	setupErr  error
	base      *url.URL // KATALOG_TEST_DATABASE_URL
	admin     *sql.DB  // to the database of base: creates and drops the test databases
	template  string
)

// New returns a connection to a fresh, migrated database of its own, dropped on cleanup.
// It skips the test when KATALOG_TEST_DATABASE_URL is not set.
func New(t testing.TB) *gorm.DB {
	t.Helper()
	raw := os.Getenv("KATALOG_TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("KATALOG_TEST_DATABASE_URL not set")
	}
	setupOnce.Do(func() { setupErr = setup(raw) })
	if setupErr != nil {
		t.Fatalf("dbtest: %v", setupErr)
	}

	name := DatabaseName(t.Name())
	if err := retryInUse(func() error {
		_, err := admin.Exec(`CREATE DATABASE "` + name + `" TEMPLATE "` + template + `"`)
		return err
	}); err != nil {
		t.Fatalf("dbtest: create database: %v", err)
	}
	t.Cleanup(func() {
		// FORCE ends connections a test left open (a hub still reconnecting, say).
		if _, err := admin.Exec(`DROP DATABASE "` + name + `" WITH (FORCE)`); err != nil {
			t.Errorf("dbtest: drop database: %v", err)
		}
	})

	gdb, err := db.Open(urlFor(name), slog.LevelWarn)
	if err != nil {
		t.Fatalf("dbtest: open: %v", err)
	}
	t.Cleanup(func() { closeDB(t, gdb) }) // runs before the drop above (cleanups are LIFO)
	return gdb
}

// URL is the connection URL of gdb's database, for tests that open connections of their own (an
// events.Hub listening there, say): LISTEN/NOTIFY and sessions are per database.
func URL(t testing.TB, gdb *gorm.DB) string {
	t.Helper()
	var name string
	if err := gdb.Raw(`SELECT current_database()`).Scan(&name).Error; err != nil {
		t.Fatalf("dbtest: %v", err)
	}
	return urlFor(name)
}

// DatabaseName turns a test name into a unique database name within PostgreSQL's 63-byte limit:
// "t_" + sanitized lowercase name (cut to fit) + "_" + 6 random hex digits.
func DatabaseName(testName string) string {
	b := make([]byte, 3)
	_, _ = rand.Read(b) // crypto/rand.Read never fails
	name := unsafe.ReplaceAllString(strings.ToLower(testName), "_")
	const maxName = 63 - len("t_") - len("_") - 6
	if len(name) > maxName {
		name = name[:maxName]
	}
	return "t_" + name + "_" + hex.EncodeToString(b)
}

func urlFor(name string) string {
	u := *base
	u.Path = "/" + name
	return u.String()
}

// setup connects to the base database and makes sure the template for the current migrations exists.
func setup(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("parse KATALOG_TEST_DATABASE_URL: %w", err)
	}
	base = u
	hash, err := migrationsHash()
	if err != nil {
		return err
	}
	template = "katalog_tmpl_" + hash

	gdb, err := db.Open(raw, slog.LevelWarn)
	if err != nil {
		return fmt.Errorf("open: %w", err)
	}
	if admin, err = gdb.DB(); err != nil {
		return err
	}
	admin.SetMaxOpenConns(4)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	conn, err := admin.Conn(ctx) // the advisory lock belongs to this session
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	if _, err := conn.ExecContext(ctx, `SELECT pg_advisory_lock($1)`, templateLock); err != nil {
		return fmt.Errorf("lock: %w", err)
	}
	defer func() { _, _ = conn.ExecContext(context.Background(), `SELECT pg_advisory_unlock($1)`, templateLock) }()

	var exists bool
	if err := conn.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)`, template).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return nil
	}
	return build(ctx, conn)
}

// build migrates a new database under a temporary name and renames it to template. The caller
// holds the advisory lock, so leftovers of crashed builds can be dropped.
func build(ctx context.Context, conn *sql.Conn) error {
	rows, err := conn.QueryContext(ctx, `SELECT datname FROM pg_database WHERE datname LIKE 'katalog_tmpl_%\_build\_%'`)
	if err != nil {
		return err
	}
	var stale []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return err
		}
		stale = append(stale, n)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, n := range stale {
		if _, err := conn.ExecContext(ctx, `DROP DATABASE IF EXISTS "`+n+`" WITH (FORCE)`); err != nil {
			return fmt.Errorf("drop stale %s: %w", n, err)
		}
	}

	b := make([]byte, 3)
	_, _ = rand.Read(b)
	tmp := template + "_build_" + hex.EncodeToString(b)
	if _, err := conn.ExecContext(ctx, `CREATE DATABASE "`+tmp+`"`); err != nil {
		return fmt.Errorf("create template: %w", err)
	}
	gdb, err := db.Open(urlFor(tmp), slog.LevelWarn)
	if err != nil {
		return fmt.Errorf("open template: %w", err)
	}
	sqlDB, err := gdb.DB()
	if err != nil {
		return err
	}
	err = db.Migrate(ctx, sqlDB)
	_ = sqlDB.Close()
	if err != nil {
		return err
	}
	// A closed connection's backend may linger a moment: retry while the database is in use.
	if err := retryInUse(func() error {
		_, err := conn.ExecContext(ctx, `ALTER DATABASE "`+tmp+`" RENAME TO "`+template+`"`)
		return err
	}); err != nil {
		return fmt.Errorf("rename template: %w", err)
	}
	// No connections: CREATE DATABASE … TEMPLATE refuses a source anyone is connected to.
	if _, err := conn.ExecContext(ctx, `ALTER DATABASE "`+template+`" WITH IS_TEMPLATE true ALLOW_CONNECTIONS false`); err != nil {
		return fmt.Errorf("mark template: %w", err)
	}
	return nil
}

// migrationsHash identifies the migration set: a changed or added migration gets a new template.
func migrationsHash() (string, error) {
	h := sha256.New()
	entries, err := fs.ReadDir(migrations.FS, ".") // sorted by name
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		b, err := fs.ReadFile(migrations.FS, e.Name())
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "%s %d\n", e.Name(), len(b))
		h.Write(b)
	}
	return hex.EncodeToString(h.Sum(nil))[:16], nil
}

// retryInUse runs f again while PostgreSQL reports the database in use by another session
// (SQLSTATE 55006), for up to 10 s.
func retryInUse(f func() error) error {
	deadline := time.Now().Add(10 * time.Second)
	for {
		err := f()
		var pgErr *pgconn.PgError
		if err == nil || !errors.As(err, &pgErr) || pgErr.Code != "55006" || time.Now().After(deadline) {
			return err
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func closeDB(t testing.TB, gdb *gorm.DB) {
	if sqlDB, err := gdb.DB(); err == nil {
		_ = sqlDB.Close()
	} else {
		t.Errorf("dbtest: %v", err)
	}
}
