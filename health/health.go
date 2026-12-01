package health

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/mulyo-go/framework/config"
)

// Register mounts /health/live and /health/ready endpoints on the Gin router.
func Register(r *gin.Engine) {
	r.GET("/health/live", Live)
	r.GET("/health/ready", Ready)
}

// Live reports basic process liveness.
func Live(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status": "ok",
	})
}

// Ready checks configured database and Redis connections and returns 200 or 503.
func Ready(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()

	checks := make(map[string]string)
	healthy := true

	for name, db := range config.GetAllDBs() {
		if db == nil {
			checks["db:"+name] = "down"
			healthy = false
			continue
		}
		sqlDB, err := db.DB()
		if err != nil || sqlDB.PingContext(ctx) != nil {
			checks["db:"+name] = "down"
			healthy = false
		} else {
			checks["db:"+name] = "up"
		}
	}

	if config.RedisClient != nil {
		if err := config.RedisClient.Ping(ctx).Err(); err != nil {
			checks["redis:cache"] = "down"
			healthy = false
		} else {
			checks["redis:cache"] = "up"
		}
	}

	status := http.StatusOK
	statusText := "ready"
	if !healthy {
		status = http.StatusServiceUnavailable
		statusText = "degraded"
	}

	c.JSON(status, gin.H{
		"status": statusText,
		"checks": checks,
	})
}
