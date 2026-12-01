package mulyotest

import (
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/mulyo-go/framework/auth"
	"github.com/mulyo-go/framework/config"
	"gorm.io/gorm"
)

func TestFluentAssertionsActingAsAndRefreshDatabase(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mc := config.NewMemoryCache()
	defer mc.Close()
	config.Cache = mc

	r := gin.New()
	r.GET("/hello", func(c *gin.Context) {
		c.JSON(200, gin.H{"message": "Hello World"})
	})
	r.GET("/me", auth.RequireToken(), func(c *gin.Context) {
		u, _ := auth.User(c)
		c.JSON(200, gin.H{"email": u.Email})
	})

	tc := New(t, r)
	tc.Get("/hello").AssertOK().AssertJSON("message", "Hello World").AssertSee("Hello")

	tc.ActingAs(auth.UserInfo{ID: 1, Name: "Admin", Email: "admin@example.com", Role: "admin"}).
		Get("/me").
		AssertOK().
		AssertJSON("email", "admin@example.com")

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	db.Exec(`CREATE TABLE items (id INTEGER PRIMARY KEY, name TEXT)`)

	RefreshDatabase(t, db, func(tx *gorm.DB) {
		tx.Exec(`INSERT INTO items (id, name) VALUES (1, 'temp')`)
	})

	var count int64
	db.Table("items").Count(&count)
	if count != 0 {
		t.Fatalf("expected RefreshDatabase rollback to leave 0 rows, got %d", count)
	}
}
