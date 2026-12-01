package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestCORSPreflightAndAllowedOrigin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(CORS(CORSConfig{
		AllowedOrigins: []string{"https://app.example.com"},
		AllowedMethods: "GET, POST",
	}))
	r.GET("/ping", func(c *gin.Context) { c.String(200, "pong") })

	req := httptest.NewRequest(http.MethodOptions, "/ping", nil)
	req.Header.Set("Origin", "https://app.example.com")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", w.Code)
	}
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "https://app.example.com" {
		t.Fatalf("expected origin header, got %q", got)
	}
}

func TestSecurityHeadersCSPNonceAndRequestID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(RequestID())
	r.Use(SecurityHeaders())
	r.GET("/test", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"nonce":      CSPNonce(c),
			"request_id": c.GetString("request_id"),
		})
	})

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/test", nil))

	if w.Code != 200 {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if w.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatal("missing X-Frame-Options")
	}
	if w.Header().Get("X-Request-ID") == "" {
		t.Fatal("missing X-Request-ID")
	}
	var body map[string]string
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if body["nonce"] == "" || body["request_id"] == "" {
		t.Fatalf("expected nonce and request_id, got %+v", body)
	}
}

func TestCSRFProtectionAndExempt(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(CSRF())
	r.POST("/submit", func(c *gin.Context) { c.String(200, "ok") })
	r.POST("/api/webhook", func(c *gin.Context) { c.String(200, "ok") })

	// Blocked without token
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, httptest.NewRequest(http.MethodPost, "/submit", nil))
	if w1.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without CSRF token, got %d", w1.Code)
	}

	// API path exempted
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, httptest.NewRequest(http.MethodPost, "/api/webhook", nil))
	if w2.Code != http.StatusOK {
		t.Fatalf("expected 200 for exempt /api/ path, got %d", w2.Code)
	}
}

func TestRateLimiterBlocksExcessAndCloses(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rl := NewRateLimiter(2, time.Minute)
	defer rl.Close()

	r := gin.New()
	r.Use(rl.Middleware())
	r.GET("/", func(c *gin.Context) { c.String(200, "ok") })

	for i := 0; i < 2; i++ {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
		if w.Code != 200 {
			t.Fatalf("request %d expected 200, got %d", i+1, w.Code)
		}
	}

	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, httptest.NewRequest(http.MethodGet, "/", nil))
	if w3.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on 3rd request, got %d", w3.Code)
	}
}

func TestMaintenanceModeWithSecretBypass(t *testing.T) {
	gin.SetMode(gin.TestMode)
	downFile := filepath.Join(t.TempDir(), "down")
	payload, _ := json.Marshal(MaintenancePayload{
		Message: "Upgrading DB",
		Secret:  "vip-token",
	})
	if err := os.WriteFile(downFile, payload, 0644); err != nil {
		t.Fatal(err)
	}

	r := gin.New()
	r.Use(MaintenanceMode(downFile))
	r.GET("/", func(c *gin.Context) { c.String(200, "live") })

	// Blocked without secret
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, httptest.NewRequest(http.MethodGet, "/", nil))
	if w1.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", w1.Code)
	}

	// Allowed with secret
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, httptest.NewRequest(http.MethodGet, "/?secret=vip-token", nil))
	if w2.Code != http.StatusOK {
		t.Fatalf("expected 200 with bypass secret, got %d", w2.Code)
	}
}
