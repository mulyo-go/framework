package auth

import (
	"net/http"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/mulyo-go/framework/gbr"
	"github.com/mulyo-go/framework/i18n"
)

// GateFunc evaluates whether user is authorized to perform an ability.
type GateFunc func(c *gin.Context, user *UserInfo, args ...interface{}) bool

var (
	gateMu sync.RWMutex
	gates  = make(map[string]GateFunc)
)

// DefineGate registers a named authorization ability callback.
func DefineGate(ability string, fn GateFunc) {
	gateMu.Lock()
	gates[ability] = fn
	gateMu.Unlock()
}

// Allows checks whether the current user is permitted for the given ability.
func Allows(c *gin.Context, ability string, args ...interface{}) bool {
	gateMu.RLock()
	fn, exists := gates[ability]
	gateMu.RUnlock()
	if !exists || fn == nil {
		return false
	}
	u, ok := User(c)
	if !ok {
		return false
	}
	return fn(c, u, args...)
}

// Denies returns true when the current user is not permitted for the ability.
func Denies(c *gin.Context, ability string, args ...interface{}) bool {
	return !Allows(c, ability, args...)
}

// Can returns a middleware that aborts with 403 Forbidden if the user lacks the ability.
func Can(ability string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if Denies(c, ability) {
			if isAPIRequest(c) {
				c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
					"status":  "error",
					"code":    http.StatusForbidden,
					"message": i18n.T(i18n.Locale(c), "auth.forbidden"),
				})
				return
			}
			gbr.RenderError(c, http.StatusForbidden)
			c.Abort()
			return
		}
		c.Next()
	}
}

// WireGBR connects the GBR @can / @cannot directives to auth.Allows.
func WireGBR() {
	gbr.SetCanChecker(func(c *gin.Context, permission string) bool {
		return Allows(c, permission)
	})
}
