package db_test

import (
	"io/fs"
	"regexp"
	"testing"

	"github.com/google/uuid"
	"github.com/pressly/goose/v3"

	"gitlab.rand0m.me/share/katalog/backend/internal/db"
	"gitlab.rand0m.me/share/katalog/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/katalog/backend/migrations"
)

type widget struct {
	db.Model
	Name string
}

func TestModelAssignsV7ID(t *testing.T) {
	t.Parallel()
	gdb := dbtest.New(t)
	if err := gdb.Exec(`CREATE TABLE widgets (id uuid PRIMARY KEY, name text NOT NULL,
		created_at timestamptz NOT NULL, updated_at timestamptz NOT NULL)`).Error; err != nil {
		t.Fatal(err)
	}

	w := widget{Name: "fresh"}
	if err := gdb.Create(&w).Error; err != nil {
		t.Fatal(err)
	}
	if w.ID == uuid.Nil || w.ID.Version() != 7 {
		t.Fatalf("ID = %v (version %d), want a UUIDv7", w.ID, w.ID.Version())
	}

	preset := uuid.New()
	p := widget{Model: db.Model{ID: preset}, Name: "preset"}
	if err := gdb.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	var got widget
	if err := gdb.First(&got, "name = ?", "preset").Error; err != nil {
		t.Fatal(err)
	}
	if got.ID != preset {
		t.Fatalf("stored ID = %v, want preset %v", got.ID, preset)
	}
}

func TestMigrateIsIdempotent(t *testing.T) {
	t.Parallel()
	gdb := dbtest.New(t) // already migrated once
	sqlDB, err := gdb.DB()
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := db.Migrate(t.Context(), sqlDB); err != nil {
			t.Fatal(err)
		}
	}
	var versions int64
	if err := gdb.Raw(`SELECT count(*) FROM goose_db_version WHERE version_id > 0`).Scan(&versions).Error; err != nil {
		t.Fatal(err)
	}
	files, err := fs.Glob(migrations.FS, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	if versions != int64(len(files)) {
		t.Fatalf("applied migrations = %d, want %d", versions, len(files))
	}
}

func TestInstanceSettingsExists(t *testing.T) {
	t.Parallel()
	gdb := dbtest.New(t)
	if !gdb.Migrator().HasTable("instance_settings") {
		t.Fatal("instance_settings missing after dbtest.New")
	}
}

func TestDatabaseNameFitsLimit(t *testing.T) {
	t.Parallel()
	got := dbtest.DatabaseName("TestEnsureSeeded/keeps stored " + string(make([]byte, 100)))
	if len(got) > 63 {
		t.Fatalf("len(%q) = %d, want <= 63", got, len(got))
	}
	if a, b := dbtest.DatabaseName("TestX"), dbtest.DatabaseName("TestX"); a == b {
		t.Fatalf("database names not unique: %q", a)
	}
}

// TestKataShortIDBackfill: katas from before 00011 end with distinct, well-formed short ids.
func TestKataShortIDBackfill(t *testing.T) {
	t.Parallel()
	gdb := dbtest.New(t)
	sqlDB, err := gdb.DB()
	if err != nil {
		t.Fatal(err)
	}
	p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.DownTo(t.Context(), 10); err != nil {
		t.Fatal(err)
	}
	const n = 200
	if err := gdb.Exec(`INSERT INTO repositories (id, name, kind, visibility, created_at, updated_at)
		SELECT gen_random_uuid(), 'kata-' || i, 'kata', 'signed_in', now(), now() FROM generate_series(1, ?) i`, n).Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Exec(`INSERT INTO katas (id, created_at, updated_at) SELECT id, now(), now() FROM repositories`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(t.Context(), sqlDB); err != nil {
		t.Fatal(err)
	}
	var ids []string
	if err := gdb.Raw(`SELECT short_id FROM katas`).Scan(&ids).Error; err != nil {
		t.Fatal(err)
	}
	re, seen := regexp.MustCompile(`^[0-9abcdefghjkmnpqrstvwxyz]{8}$`), map[string]bool{}
	for _, id := range ids {
		if !re.MatchString(id) || seen[id] {
			t.Fatalf("short id %q malformed or repeated", id)
		}
		seen[id] = true
	}
	if len(seen) != n {
		t.Fatalf("%d short ids, want %d", len(seen), n)
	}
}
