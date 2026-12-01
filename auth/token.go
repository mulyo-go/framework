package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/mulyo-go/framework/config"
	"github.com/mulyo-go/framework/i18n"
)

func tokenCache() config.CacheStore {
	if config.Cache == nil {
		config.Cache = config.NewMemoryCache()
	}
	return config.Cache
}

func hashToken(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

// IssueToken generates a random Bearer token, stores its SHA-256 hash, and returns the plain token once.
func IssueToken(u UserInfo, ttl time.Duration) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	plain := "mulyo_" + hex.EncodeToString(b)
	hashed := hashToken(plain)

	payload, err := json.Marshal(u)
	if err != nil {
		return "", err
	}
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	if err := tokenCache().Set("auth_token:"+hashed, string(payload), ttl); err != nil {
		return "", err
	}
	return plain, nil
}

// ValidateToken verifies a Bearer token and returns the associated UserInfo.
func ValidateToken(plain string) (*UserInfo, bool) {
	plain = strings.TrimSpace(plain)
	if plain == "" {
		return nil, false
	}
	raw, ok := tokenCache().Get("auth_token:" + hashToken(plain))
	if !ok {
		return nil, false
	}
	str, ok := raw.(string)
	if !ok {
		return nil, false
	}
	var u UserInfo
	if err := json.Unmarshal([]byte(str), &u); err != nil {
		return nil, false
	}
	return &u, true
}

// RevokeToken invalidates an issued Bearer token.
func RevokeToken(plain string) error {
	plain = strings.TrimSpace(plain)
	if plain == "" {
		return nil
	}
	return tokenCache().Delete("auth_token:" + hashToken(plain))
}

// RequireToken protects API routes using Authorization: Bearer <token>.
func RequireToken() gin.HandlerFunc {
	return func(c *gin.Context) {
		header := strings.TrimSpace(c.GetHeader("Authorization"))
		if !strings.HasPrefix(strings.ToLower(header), "bearer ") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"status":  "error",
				"code":    http.StatusUnauthorized,
				"message": i18n.T(i18n.Locale(c), "auth.unauthorized"),
			})
			return
		}
		token := strings.TrimSpace(header[7:])
		u, ok := ValidateToken(token)
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"status":  "error",
				"code":    http.StatusUnauthorized,
				"message": i18n.T(i18n.Locale(c), "auth.unauthorized"),
			})
			return
		}
		c.Set("user_id", u.ID)
		c.Set("user_name", u.Name)
		c.Set("user_email", u.Email)
		c.Set("user_role", u.Role)
		c.Set("auth_token", token)
		c.Next()
	}
}
