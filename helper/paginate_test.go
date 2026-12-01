package helper

import (
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestPaginate(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE TABLE items (id INTEGER PRIMARY KEY, name TEXT)`).Error; err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 25; i++ {
		db.Exec(`INSERT INTO items (id, name) VALUES (?, ?)`, i, "item")
	}

	type item struct {
		ID   int64
		Name string
	}

	p1, err := Paginate[item](db.Table("items").Order("id asc"), 1, 10)
	if err != nil {
		t.Fatalf("Paginate failed: %v", err)
	}
	if p1.Total != 25 || p1.LastPage != 3 || len(p1.Data) != 10 || !p1.HasMore || p1.From != 1 || p1.To != 10 {
		t.Fatalf("unexpected page 1 metadata: %+v", p1)
	}

	p3, err := Paginate[item](db.Table("items").Order("id asc"), 3, 10)
	if err != nil {
		t.Fatalf("Paginate page 3 failed: %v", err)
	}
	if len(p3.Data) != 5 || p3.HasMore || p3.From != 21 || p3.To != 25 {
		t.Fatalf("unexpected page 3 metadata: %+v", p3)
	}
}
