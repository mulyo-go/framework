package logger

import (
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestLoggerConcurrencyAndRequestID(t *testing.T) {
	SetDir(t.TempDir())
	SetConsole(false)
	defer Close()

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			SetLevel(LevelDebug)
			Infof("concurrent log %d", idx)
		}(i)
	}
	wg.Wait()

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("request_id", 12345) // non-string must not panic
	if id := RequestID(c); id != "" {
		t.Fatalf("expected empty string for non-string request_id, got %q", id)
	}
	c.Set("request_id", "req-abc")
	if id := RequestID(c); id != "req-abc" {
		t.Fatalf("expected req-abc, got %q", id)
	}
}
