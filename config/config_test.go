package config

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestSessionConsistentIDAndLifecycle(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mc := NewMemoryCache()
	defer mc.Close()

	SessionCache = mc
	InitSession()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)

	sess := StartSession(c)
	id1 := sess.ID()
	if id1 == "" {
		t.Fatal("expected non-empty session ID")
	}

	sess.Set("user_id", 42)
	sess.Set("role", "admin")

	// Must keep the same session ID across multiple Set() calls on first request
	if sess.ID() != id1 {
		t.Fatalf("session ID changed from %q to %q", id1, sess.ID())
	}
	if cookies := w.Result().Cookies(); len(cookies) != 1 {
		t.Fatalf("expected exactly 1 Set-Cookie header, got %d", len(cookies))
	}

	// Regenerate changes ID and preserves session data
	sess.Regenerate()
	id2 := sess.ID()
	if id2 == id1 || id2 == "" {
		t.Fatalf("expected new session ID after Regenerate, got %q", id2)
	}
	if _, exists := mc.Get("session:" + id1); exists {
		t.Fatal("expected old session ID to be deleted from cache after Regenerate")
	}
	if _, exists := mc.Get("session:" + id2); !exists {
		t.Fatal("expected new session ID to exist in cache after Regenerate")
	}

	// Destroy deletes from cache
	sess.Destroy()
	if _, exists := mc.Get("session:" + id2); exists {
		t.Fatal("expected session to be deleted from cache after Destroy")
	}
}

func TestSessionFlashNilManagerNoPanic(t *testing.T) {
	gs := &GinSession{data: map[string]interface{}{"flash:success": "ok"}}
	if v := gs.GetFlash("success"); v != "ok" {
		t.Fatalf("expected ok, got %v", v)
	}
	gs2 := &GinSession{data: map[string]interface{}{"flash:error": "bad"}}
	flashes := gs2.GetFlashes()
	if flashes["error"] != "bad" {
		t.Fatalf("expected bad, got %v", flashes["error"])
	}
}

func TestRedisOptInSkipsWhenUnconfigured(t *testing.T) {
	t.Setenv("REDIS_ENABLED", "")
	t.Setenv("REDIS_HOST", "")
	t.Setenv("REDIS_SESSION_HOST", "")
	t.Setenv("REDIS_SEC_HOST", "")
	t.Setenv("REDIS_CSRF_HOST", "")

	InitRedis()
	if RedisClient != nil || RedisSessionClient != nil || RedisSecClient != nil || RedisCSRFClient != nil {
		t.Fatal("expected all redis clients to be nil when not configured")
	}
}

func TestAddPublicModulesAndPaths(t *testing.T) {
	AddPublicModules("Blog-Public")
	if !isPublicRoute("blog_public", "/blog_public/post") {
		t.Fatal("expected blog_public to be recognized as public module")
	}
	AddPublicPaths("/webhooks/")
	if !isPublicRoute("billing", "/webhooks/stripe") {
		t.Fatal("expected /webhooks/stripe to be recognized as public path")
	}
}
