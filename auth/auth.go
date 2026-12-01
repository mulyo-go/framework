package auth

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/mulyo-go/framework/config"
	"github.com/mulyo-go/framework/helper"
	"github.com/mulyo-go/framework/i18n"
	"gorm.io/gorm"
)

// UserInfo represents an authenticated user attached to session or request context.
type UserInfo struct {
	ID    int64                  `json:"id"`
	Name  string                 `json:"name"`
	Email string                 `json:"email"`
	Role  string                 `json:"role"`
	Extra map[string]interface{} `json:"extra,omitempty"`
}

// Login establishes a web session for the given user and regenerates the session ID.
func Login(c *gin.Context, u UserInfo) {
	c.Set("user_id", u.ID)
	c.Set("user_name", u.Name)
	c.Set("user_email", u.Email)
	c.Set("user_role", u.Role)

	if config.Session != nil {
		sess := config.StartSession(c)
		sess.Regenerate()
		sess.Set("is_login", true)
		sess.Set("user_id", u.ID)
		sess.Set("user_name", u.Name)
		sess.Set("user_email", u.Email)
		sess.Set("user_role", u.Role)
	}
}

// Logout terminates the current web session.
func Logout(c *gin.Context) {
	if config.Session != nil {
		sess := config.StartSession(c)
		sess.Destroy()
	}
}

// Check returns true if the current request has an authenticated user.
func Check(c *gin.Context) bool {
	return ID(c) > 0
}

// ID returns the authenticated user's ID, or 0 if guest.
func ID(c *gin.Context) int64 {
	if c == nil {
		return 0
	}
	if v, ok := c.Get("user_id"); ok {
		if id := toInt64(v); id > 0 {
			return id
		}
	}
	if config.Session != nil {
		sess := config.StartSession(c)
		if isLogin, _ := sess.Get("is_login").(bool); isLogin {
			return toInt64(sess.Get("user_id"))
		}
	}
	return 0
}

// User returns the authenticated UserInfo from request context or session.
func User(c *gin.Context) (*UserInfo, bool) {
	if c == nil {
		return nil, false
	}
	if uid, ok := c.Get("user_id"); ok {
		if id := toInt64(uid); id > 0 {
			name, _ := c.GetString("user_name"), true
			email, _ := c.GetString("user_email"), true
			role, _ := c.GetString("user_role"), true
			_ = name
			return &UserInfo{
				ID:    id,
				Name:  c.GetString("user_name"),
				Email: email,
				Role:  role,
			}, true
		}
	}
	if config.Session != nil {
		sess := config.StartSession(c)
		if isLogin, _ := sess.Get("is_login").(bool); isLogin {
			if id := toInt64(sess.Get("user_id")); id > 0 {
				name, _ := sess.Get("user_name").(string)
				email, _ := sess.Get("user_email").(string)
				role, _ := sess.Get("user_role").(string)
				return &UserInfo{
					ID:    id,
					Name:  name,
					Email: email,
					Role:  role,
				}, true
			}
		}
	}
	return nil, false
}

// Attempt verifies email + password against the "users" table and logs the user in on success.
func Attempt(c *gin.Context, db *gorm.DB, emailOrUsername, password string) (*UserInfo, error) {
	if db == nil {
		return nil, errors.New("database connection is nil")
	}
	var row struct {
		ID       int64
		Name     string
		Email    string
		Role     string
		Password string
	}
	err := db.Table("users").
		Select("id, name, email, role, password").
		Where("email = ?", emailOrUsername).
		Take(&row).Error
	if err != nil {
		return nil, errors.New(i18n.T(i18n.Locale(c), "auth.failed"))
	}
	if !helper.CheckPassword(password, row.Password) {
		return nil, errors.New(i18n.T(i18n.Locale(c), "auth.failed"))
	}
	u := UserInfo{
		ID:    row.ID,
		Name:  row.Name,
		Email: row.Email,
		Role:  row.Role,
	}
	Login(c, u)
	return &u, nil
}

// Require protects routes so only authenticated session users may proceed.
func Require(loginURL ...string) gin.HandlerFunc {
	target := "/auth/login"
	if len(loginURL) > 0 && loginURL[0] != "" {
		target = loginURL[0]
	}

	return func(c *gin.Context) {
		u, ok := User(c)
		if !ok {
			if isAPIRequest(c) {
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
					"status":  "error",
					"code":    http.StatusUnauthorized,
					"message": i18n.T(i18n.Locale(c), "auth.unauthorized"),
				})
				return
			}
			c.Redirect(http.StatusFound, target)
			c.Abort()
			return
		}
		c.Set("user_id", u.ID)
		c.Set("user_name", u.Name)
		c.Set("user_email", u.Email)
		c.Set("user_role", u.Role)
		c.Next()
	}
}

// Guest redirects authenticated users away from guest-only routes (e.g. login/register).
func Guest(redirectURL ...string) gin.HandlerFunc {
	target := "/"
	if len(redirectURL) > 0 && redirectURL[0] != "" {
		target = redirectURL[0]
	}
	return func(c *gin.Context) {
		if Check(c) {
			c.Redirect(http.StatusFound, target)
			c.Abort()
			return
		}
		c.Next()
	}
}

func isAPIRequest(c *gin.Context) bool {
	if c == nil || c.Request == nil {
		return false
	}
	accept := strings.ToLower(c.GetHeader("Accept"))
	return strings.HasPrefix(c.Request.URL.Path, "/api/") ||
		strings.Contains(accept, "application/json") ||
		strings.EqualFold(c.GetHeader("X-Requested-With"), "XMLHttpRequest")
}

func toInt64(v interface{}) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case uint:
		return int64(n)
	case float64:
		return int64(n)
	default:
		return 0
	}
}
