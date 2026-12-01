package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/mulyo-go/framework/config"
	"github.com/mulyo-go/framework/helper"
	"gorm.io/gorm"
)

func TestWebSessionAuthAttemptRequireAndGate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mc := config.NewMemoryCache()
	defer mc.Close()
	config.SessionCache = mc
	config.InitSession()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT, email TEXT, role TEXT, password TEXT)`).Error; err != nil {
		t.Fatal(err)
	}
	hash, _ := helper.HashPassword("secret123")
	db.Exec(`INSERT INTO users (name, email, role, password) VALUES (?, ?, ?, ?)`, "Budi", "budi@example.com", "admin", hash)

	DefineGate("manage-users", func(c *gin.Context, u *UserInfo, args ...interface{}) bool {
		return u != nil && u.Role == "admin"
	})
	WireGBR()

	r := gin.New()
	r.POST("/login", func(c *gin.Context) {
		u, err := Attempt(c, db, "budi@example.com", "secret123")
		if err != nil {
			c.String(401, err.Error())
			return
		}
		c.JSON(200, u)
	})
	r.GET("/admin", Require(), Can("manage-users"), func(c *gin.Context) {
		c.String(200, "welcome-admin")
	})

	// 1. Protected route redirects when guest
	wGuest := httptest.NewRecorder()
	r.ServeHTTP(wGuest, httptest.NewRequest(http.MethodGet, "/admin", nil))
	if wGuest.Code != http.StatusFound {
		t.Fatalf("expected 302 redirect for guest, got %d", wGuest.Code)
	}

	// 2. Login via Attempt
	wLogin := httptest.NewRecorder()
	r.ServeHTTP(wLogin, httptest.NewRequest(http.MethodPost, "/login", nil))
	if wLogin.Code != 200 {
		t.Fatalf("expected 200 on Attempt, got %d (%s)", wLogin.Code, wLogin.Body.String())
	}
	cookies := wLogin.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("expected session cookie after login")
	}

	// 3. Access protected route + Gate with session cookie
	wAdmin := httptest.NewRecorder()
	reqAdmin := httptest.NewRequest(http.MethodGet, "/admin", nil)
	for _, ck := range cookies {
		reqAdmin.AddCookie(ck)
	}
	r.ServeHTTP(wAdmin, reqAdmin)
	if wAdmin.Code != 200 || wAdmin.Body.String() != "welcome-admin" {
		t.Fatalf("expected 200 welcome-admin, got %d %q", wAdmin.Code, wAdmin.Body.String())
	}
}

func TestBearerTokenGuard(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mc := config.NewMemoryCache()
	defer mc.Close()
	config.Cache = mc

	tok, err := IssueToken(UserInfo{ID: 7, Name: "Sari", Email: "sari@example.com", Role: "user"}, time.Hour)
	if err != nil || tok == "" {
		t.Fatalf("IssueToken failed: %v", err)
	}

	r := gin.New()
	r.GET("/api/me", RequireToken(), func(c *gin.Context) {
		u, _ := User(c)
		c.JSON(200, u)
	})

	// Missing token -> 401
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, httptest.NewRequest(http.MethodGet, "/api/me", nil))
	if w1.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", w1.Code)
	}

	// Valid token -> 200
	w2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req2.Header.Set("Authorization", "Bearer "+tok)
	r.ServeHTTP(w2, req2)
	if w2.Code != 200 {
		t.Fatalf("expected 200 with valid token, got %d", w2.Code)
	}

	// Revoke -> 401
	_ = RevokeToken(tok)
	w3 := httptest.NewRecorder()
	req3 := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req3.Header.Set("Authorization", "Bearer "+tok)
	r.ServeHTTP(w3, req3)
	if w3.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after RevokeToken, got %d", w3.Code)
	}
}
