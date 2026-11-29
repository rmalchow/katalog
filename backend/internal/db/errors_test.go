package db_test

import (
	"errors"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/db"
	"gitlab.rand0m.me/share/katalog/backend/internal/db/dbtest"
)

func TestUniqueViolation(t *testing.T) {
	t.Parallel()
	gdb := dbtest.New(t)
	if err := gdb.Exec(`CREATE TABLE uniq (name text CONSTRAINT uniq_name_key UNIQUE)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Exec(`INSERT INTO uniq VALUES ('a')`).Error; err != nil {
		t.Fatal(err)
	}
	err := gdb.Exec(`INSERT INTO uniq VALUES ('a')`).Error
	if c, ok := db.UniqueViolation(err); !ok || c != "uniq_name_key" {
		t.Fatalf("got %q, %v", c, ok)
	}
	// a different PostgreSQL error (undefined table) and a plain error are not unique violations
	if _, ok := db.UniqueViolation(gdb.Exec(`INSERT INTO nope VALUES (1)`).Error); ok {
		t.Fatal("undefined table reported as unique violation")
	}
	if _, ok := db.UniqueViolation(errors.New("x")); ok {
		t.Fatal("plain error reported as unique violation")
	}
}
