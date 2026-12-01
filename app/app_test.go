package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAppKernelDIHealthAndShutdown(t *testing.T) {
	application := New()
	application.UseDefaultMiddleware().RegisterHealth()

	application.Bind("greeting", "hello-mulyo")
	if val, ok := application.Make("greeting"); !ok || val != "hello-mulyo" {
		t.Fatalf("expected DI greeting=hello-mulyo, got %v (ok=%v)", val, ok)
	}

	hookRan := false
	application.OnShutdown(func(ctx context.Context) error {
		hookRan = true
		return nil
	})

	w := httptest.NewRecorder()
	application.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/health/live", nil))
	if w.Code != 200 {
		t.Fatalf("expected 200 on /health/live, got %d", w.Code)
	}

	if err := application.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown failed: %v", err)
	}
	if !hookRan {
		t.Fatal("expected shutdown hook to run")
	}
}
