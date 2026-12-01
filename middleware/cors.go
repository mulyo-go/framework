package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/mulyo-go/framework/config"
)

// CORSConfig configures Cross-Origin Resource Sharing behavior.
type CORSConfig struct {
	AllowedOrigins   []string
	AllowedMethods   string
	AllowedHeaders   string
	AllowCredentials bool
	MaxAge           string
}

// DefaultCORSConfig returns sensible defaults, reading CORS_ALLOWED_ORIGINS and APP_URL from env.
func DefaultCORSConfig() CORSConfig {
	appURL := strings.TrimRight(config.Env("APP_URL", "http://localhost:8080"), "/")
	origins := []string{
		appURL,
		"http://localhost:8080",
		"http://localhost:3000",
		"http://127.0.0.1:8080",
	}
	if extra := strings.TrimSpace(config.Env("CORS_ALLOWED_ORIGINS", "")); extra != "" {
		for _, item := range strings.Split(extra, ",") {
			if trimmed := strings.TrimRight(strings.TrimSpace(item), "/"); trimmed != "" {
				origins = append(origins, trimmed)
			}
		}
	}
	return CORSConfig{
		AllowedOrigins:   origins,
		AllowedMethods:   "GET, POST, PUT, PATCH, DELETE, OPTIONS",
		AllowedHeaders:   "Origin, Content-Type, Accept, Authorization, X-CSRF-Token, X-Request-ID",
		AllowCredentials: true,
		MaxAge:           "43200",
	}
}

// CORS returns a Gin middleware handling CORS headers and preflight OPTIONS requests.
func CORS(cfg ...CORSConfig) gin.HandlerFunc {
	c := DefaultCORSConfig()
	if len(cfg) > 0 {
		if len(cfg[0].AllowedOrigins) > 0 {
			c.AllowedOrigins = cfg[0].AllowedOrigins
		}
		if cfg[0].AllowedMethods != "" {
			c.AllowedMethods = cfg[0].AllowedMethods
		}
		if cfg[0].AllowedHeaders != "" {
			c.AllowedHeaders = cfg[0].AllowedHeaders
		}
		if cfg[0].MaxAge != "" {
			c.MaxAge = cfg[0].MaxAge
		}
		c.AllowCredentials = cfg[0].AllowCredentials
	}

	return func(ctx *gin.Context) {
		origin := ctx.GetHeader("Origin")
		allowed := false
		for _, o := range c.AllowedOrigins {
			if o == "*" || (origin != "" && strings.EqualFold(o, origin)) {
				allowed = true
				break
			}
		}

		if allowed && origin != "" {
			ctx.Header("Access-Control-Allow-Origin", origin)
		} else if len(c.AllowedOrigins) > 0 {
			ctx.Header("Access-Control-Allow-Origin", c.AllowedOrigins[0])
		}

		ctx.Header("Access-Control-Allow-Methods", c.AllowedMethods)
		ctx.Header("Access-Control-Allow-Headers", c.AllowedHeaders)
		if c.AllowCredentials {
			ctx.Header("Access-Control-Allow-Credentials", "true")
		}
		ctx.Header("Access-Control-Max-Age", c.MaxAge)

		if ctx.Request.Method == http.MethodOptions {
			ctx.AbortWithStatus(http.StatusNoContent)
			return
		}
		ctx.Next()
	}
}
