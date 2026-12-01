package schema

import (
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestCompileCreateWithForeignKeyAndJSON(t *testing.T) {
	b := NewBlueprint("posts", false)
	b.ID()
	b.BigInteger("user_id")
	b.String("title", 200).NotNull()
	b.JSON("meta").Nullable()
	b.Decimal("price", 12, 2).Default(0)
	b.SoftDeletes()
	b.Foreign("user_id").References("id").On("users").OnDelete("CASCADE").OnUpdate("CASCADE")

	stmts := CompileCreate("postgres", b)
	if len(stmts) == 0 {
		t.Fatal("expected CREATE TABLE statement")
	}
	sql := stmts[0]
	if !strings.Contains(sql, `"meta" JSONB NULL`) {
		t.Fatalf("expected JSONB column in postgres SQL, got:\n%s", sql)
	}
	if !strings.Contains(sql, `FOREIGN KEY ("user_id") REFERENCES "users"("id") ON DELETE CASCADE ON UPDATE CASCADE`) {
		t.Fatalf("expected FOREIGN KEY clause, got:\n%s", sql)
	}

	// Execute on real SQLite :memory:
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := Create(db, "users", func(tbl *Blueprint) {
		tbl.ID()
		tbl.String("name", 100)
	}); err != nil {
		t.Fatalf("create users failed: %v", err)
	}
	if err := Create(db, "posts", func(tbl *Blueprint) {
		tbl.ID()
		tbl.BigInteger("user_id")
		tbl.JSON("meta").Nullable()
		tbl.SoftDeletes()
		tbl.Foreign("user_id").References("id").On("users").OnDelete("CASCADE")
	}); err != nil {
		t.Fatalf("create posts failed: %v", err)
	}
	if !HasTable(db, "posts") || !HasColumn(db, "posts", "meta") {
		t.Fatal("expected posts table and meta column to exist")
	}
}
