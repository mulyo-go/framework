package middleware

import (
	"crypto/rand"
	"encoding/base64"
	"net/http"

	"github.com/gin-gonic/gin"
)

// SecurityHeadersConfig configures HTTP security response headers.
type SecurityHeadersConfig struct {
	FrameOptions       string
	ContentTypeOptions string
	XSSProtection      string
	ReferrerPolicy     string
	EnableCSPNonce     bool
}

// DefaultSecurityHeadersConfig returns baseline security header defaults.
func DefaultSecurityHeadersConfig() SecurityHeadersConfig {
	return SecurityHeadersConfig{
		FrameOptions:       "DENY",
		ContentTypeOptions: "nosniff",
		XSSProtection:      "1; mode=block",
		ReferrerPolicy:     "strict-origin-when-cross-origin",
		EnableCSPNonce:     true,
	}
}

// SecurityHeaders attaches standard security headers and an optional per-request CSP nonce.
func SecurityHeaders(cfg ...SecurityHeadersConfig) gin.HandlerFunc {
	c := DefaultSecurityHeadersConfig()
	if len(cfg) > 0 {
		c = cfg[0]
	}

	return func(ctx *gin.Context) {
		if c.FrameOptions != "" {
			ctx.Header("X-Frame-Options", c.FrameOptions)
		}
		if c.ContentTypeOptions != "" {
			ctx.Header("X-Content-Type-Options", c.ContentTypeOptions)
		}
		if c.XSSProtection != "" {
			ctx.Header("X-XSS-Protection", c.XSSProtection)
		}
		if c.ReferrerPolicy != "" {
			ctx.Header("Referrer-Policy", c.ReferrerPolicy)
		}
		if ctx.Request.TLS != nil {
			ctx.Header("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		if c.EnableCSPNonce {
			nonce := generateNonce()
			ctx.Set("csp_nonce", nonce)
		}
		ctx.Next()
	}
}

// CSPNonce retrieves the per-request CSP nonce if SecurityHeaders generated one.
func CSPNonce(c *gin.Context) string {
	if v, ok := c.Get("csp_nonce"); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func generateNonce() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return ""
	}
	return base64.RawStdEncoding.EncodeToString(b)
}

// RequestID ensures every request has an X-Request-ID header and "request_id" context key.
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader("X-Request-ID")
		if id == "" {
			b := make([]byte, 12)
			_, _ = rand.Read(b)
			id = base64.RawURLEncoding.EncodeToString(b)
		}
		c.Set("request_id", id)
		c.Header("X-Request-ID", id)
		c.Next()
	}
}

// Recovery recovers from panics, rendering debug/500 HTML or JSON based on Accept header.
func Recovery(onHTMLPanic ...func(c *gin.Context, rec interface{})) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if rec := recover(); rec != nil {
				if len(onHTMLPanic) > 0 && onHTMLPanic[0] != nil {
					onHTMLPanic[0](c, rec)
					if c.IsAborted() {
						return
					}
				}
				c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
					"status":  "error",
					"code":    http.StatusInternalServerError,
					"message": "Internal Server Error",
				})
			}
		}()
		c.Next()
	}
}
