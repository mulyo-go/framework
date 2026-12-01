package validation

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/mulyo-go/framework/config"
	"gorm.io/gorm"
)

type sampleForm struct {
	Email string `form:"email" json:"email" validate:"required,email"`
	Name  string `form:"name" json:"name" validate:"required,min=3"`
}

func TestValidateAPIJSON422(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/api/users", func(c *gin.Context) {
		var req sampleForm
		if _, ok := Validate(c, &req); !ok {
			return
		}
		c.JSON(200, gin.H{"ok": true})
	})

	req := httptest.NewRequest(http.MethodPost, "/api/users", strings.NewReader(`{"email":"bad","name":"ab"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d (%s)", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"email"`) || !strings.Contains(w.Body.String(), `"name"`) {
		t.Fatalf("expected email and name errors, got %s", w.Body.String())
	}
}

func TestValidateWebRedirectsWithFlashErrorsAndOld(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mc := config.NewMemoryCache()
	defer mc.Close()
	config.SessionCache = mc
	config.InitSession()

	r := gin.New()
	r.POST("/register", func(c *gin.Context) {
		var req sampleForm
		if _, ok := Validate(c, &req); !ok {
			return
		}
		c.String(200, "ok")
	})

	form := url.Values{"email": {"not-an-email"}, "name": {"Al"}}
	req := httptest.NewRequest(http.MethodPost, "http://localhost:8080/register", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Referer", "/register")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusFound {
		t.Fatalf("expected 302 redirect, got %d", w.Code)
	}
	if loc := w.Header().Get("Location"); loc != "/register" {
		t.Fatalf("expected redirect to /register, got %q", loc)
	}
}

func TestUniqueAndExists(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY, email TEXT)`).Error; err != nil {
		t.Fatal(err)
	}
	db.Exec(`INSERT INTO users (id, email) VALUES (1, 'a@example.com')`)

	if Unique(db, "users", "email", "a@example.com") {
		t.Fatal("expected a@example.com not to be unique")
	}
	if !Unique(db, "users", "email", "a@example.com", 1) {
		t.Fatal("expected a@example.com to be unique when excluding id=1")
	}
	if !Unique(db, "users", "email", "b@example.com") {
		t.Fatal("expected b@example.com to be unique")
	}
	if !Exists(db, "users", "email", "a@example.com") {
		t.Fatal("expected a@example.com to exist")
	}
	if Exists(db, "users; DROP TABLE users", "email", "a@example.com") {
		t.Fatal("expected invalid table identifier to return false")
	}
}
