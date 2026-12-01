package health

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/mulyo-go/framework/config"
)

func TestHealthEndpoints(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("DB_CONNECTIONS", "health_mem")
	t.Setenv("DB_HEALTH_MEM_DRIVER", "sqlite")
	t.Setenv("DB_HEALTH_MEM_PATH", ":memory:")
	config.InitDatabases()

	r := gin.New()
	Register(r)

	wLive := httptest.NewRecorder()
	r.ServeHTTP(wLive, httptest.NewRequest(http.MethodGet, "/health/live", nil))
	if wLive.Code != 200 || !strings.Contains(wLive.Body.String(), `"status":"ok"`) {
		t.Fatalf("unexpected /health/live: %d %s", wLive.Code, wLive.Body.String())
	}

	wReady := httptest.NewRecorder()
	r.ServeHTTP(wReady, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
	if wReady.Code != 200 || !strings.Contains(wReady.Body.String(), `"db:health_mem":"up"`) {
		t.Fatalf("unexpected /health/ready: %d %s", wReady.Code, wReady.Body.String())
	}
}
