package migration

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/mulyo-go/framework/database/schema"
	"gorm.io/gorm"
)

func TestMigratorRunRollbackAndFresh(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}

	// Create an orphaned table to verify Fresh() drops all tables
	if err := db.Exec(`CREATE TABLE legacy_orphan (id INTEGER PRIMARY KEY)`).Error; err != nil {
		t.Fatal(err)
	}

	Register("2026_01_01_000001_create_notes_table",
		func(tx *gorm.DB) error {
			return schema.Create(tx, "notes", func(tbl *schema.Blueprint) {
				tbl.ID()
				tbl.String("title", 150)
			})
		},
		func(tx *gorm.DB) error {
			return schema.DropIfExists(tx, "notes")
		},
	)

	m := New(db)
	if err := m.RunPending(); err != nil {
		t.Fatalf("RunPending failed: %v", err)
	}
	if !schema.HasTable(db, "notes") {
		t.Fatal("expected notes table after RunPending")
	}

	if err := m.Fresh(); err != nil {
		t.Fatalf("Fresh failed: %v", err)
	}
	if schema.HasTable(db, "legacy_orphan") {
		t.Fatal("expected legacy_orphan table to be dropped by Fresh()")
	}
	if !schema.HasTable(db, "notes") {
		t.Fatal("expected notes table to be recreated by Fresh()")
	}

	if err := m.Rollback(); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if schema.HasTable(db, "notes") {
		t.Fatal("expected notes table to be dropped after Rollback")
	}
}
