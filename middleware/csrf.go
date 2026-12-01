package middleware

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// CSRFConfig configures CSRF protection middleware.
type CSRFConfig struct {
	CookieName  string
	TTL         time.Duration
	Secure      bool
	ExemptPaths []string
}

var (
	defaultCSRFExemptMu    sync.RWMutex
	defaultCSRFExemptPaths = []string{
		"/api/",
		"/public/",
		"/asset/",
		"/assets/",
		"/storage/",
		"/favicon.ico",
	}
)

// AddCSRFExemptPath registers additional path prefixes globally exempted from CSRF checks.
func AddCSRFExemptPath(paths ...string) {
	defaultCSRFExemptMu.Lock()
	defer defaultCSRFExemptMu.Unlock()
	defaultCSRFExemptPaths = append(defaultCSRFExemptPaths, paths...)
}

// CSRF protects state-changing requests with a double-submit CSRF cookie/token.
func CSRF(cfg ...CSRFConfig) gin.HandlerFunc {
	c := CSRFConfig{
		CookieName: "csrf_token",
		TTL:        2 * time.Hour,
	}
	if len(cfg) > 0 {
		if cfg[0].CookieName != "" {
			c.CookieName = cfg[0].CookieName
		}
		if cfg[0].TTL > 0 {
			c.TTL = cfg[0].TTL
		}
		c.Secure = cfg[0].Secure
		c.ExemptPaths = cfg[0].ExemptPaths
	}

	return func(ctx *gin.Context) {
		lowerPath := strings.ToLower(ctx.Request.URL.Path)

		defaultCSRFExemptMu.RLock()
		for _, p := range defaultCSRFExemptPaths {
			if strings.HasPrefix(lowerPath, strings.ToLower(p)) {
				defaultCSRFExemptMu.RUnlock()
				ctx.Next()
				return
			}
		}
		defaultCSRFExemptMu.RUnlock()

		for _, p := range c.ExemptPaths {
			if strings.HasPrefix(lowerPath, strings.ToLower(p)) {
				ctx.Next()
				return
			}
		}

		token, _ := ctx.Cookie(c.CookieName)
		if token == "" || len(token) != 64 {
			token = generateCSRFToken()
			ctx.SetCookie(c.CookieName, token, int(c.TTL.Seconds()), "/", "", c.Secure, false)
		}

		if ctx.Request.Method == http.MethodGet || ctx.Request.Method == http.MethodHead || ctx.Request.Method == http.MethodOptions {
			ctx.Set("csrf_token", token)
			ctx.Header("X-CSRF-Token", token)
			ctx.Next()
			return
		}

		submitted := ctx.PostForm("_token")
		if submitted == "" {
			submitted = ctx.GetHeader("X-CSRF-Token")
		}

		if submitted == "" || token == "" || subtle.ConstantTimeCompare([]byte(submitted), []byte(token)) != 1 {
			ctx.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"error":   "Invalid CSRF token",
				"message": "Invalid CSRF token",
			})
			return
		}

		ctx.Set("csrf_token", token)
		ctx.Next()
	}
}

func generateCSRFToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
