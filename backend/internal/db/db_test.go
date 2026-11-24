package db_test

import (
	"io/fs"
	"testing"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/db"
	"gitlab.rand0m.me/share/katalog/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/katalog/backend/migrations"
)

type widget struct {
	db.Model
	Name string
}

func TestModelAssignsV7ID(t *testing.T) {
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
	gdb := dbtest.New(t)
	if !gdb.Migrator().HasTable("instance_settings") {
		t.Fatal("instance_settings missing after dbtest.New")
	}
}

func TestSchemaNameFitsLimit(t *testing.T) {
	got := dbtest.SchemaName("TestEnsureSeeded/keeps stored " + string(make([]byte, 100)))
	if len(got) > 63 {
		t.Fatalf("len(%q) = %d, want <= 63", got, len(got))
	}
	if a, b := dbtest.SchemaName("TestX"), dbtest.SchemaName("TestX"); a == b {
		t.Fatalf("schema names not unique: %q", a)
	}
}
