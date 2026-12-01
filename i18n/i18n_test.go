package i18n

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestTranslationsAndLoadDir(t *testing.T) {
	if got := T("id", "validation.required", map[string]string{"field": "email"}); got != "email wajib diisi." {
		t.Fatalf("unexpected id translation: %q", got)
	}
	if got := T("en", "validation.min", map[string]string{"field": "password", "param": "6"}); got != "The password must be at least 6 characters." {
		t.Fatalf("unexpected en translation: %q", got)
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "id.json"), []byte(`{"greeting":{"hello":"Halo :name"}}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := LoadDir(dir); err != nil {
		t.Fatalf("LoadDir failed: %v", err)
	}
	if got := T("id", "greeting.hello", map[string]string{"name": "Mulyo"}); got != "Halo Mulyo" {
		t.Fatalf("expected Halo Mulyo, got %q", got)
	}
}

func TestLocaleMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(Middleware())
	r.GET("/", func(c *gin.Context) {
		c.String(200, Locale(c))
	})

	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, httptest.NewRequest(http.MethodGet, "/?lang=en", nil))
	if w1.Body.String() != "en" {
		t.Fatalf("expected en from ?lang=en, got %q", w1.Body.String())
	}

	w2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodGet, "/", nil)
	req2.Header.Set("Accept-Language", "en-US,en;q=0.9")
	r.ServeHTTP(w2, req2)
	if w2.Body.String() != "en" {
		t.Fatalf("expected en from Accept-Language, got %q", w2.Body.String())
	}
}
