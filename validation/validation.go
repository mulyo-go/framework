package validation

import (
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/mulyo-go/framework/config"
	"github.com/mulyo-go/framework/i18n"
	"gorm.io/gorm"
)

var (
	engine     = validator.New()
	identRe    = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)
)

func init() {
	engine.RegisterTagNameFunc(func(fld reflect.StructField) string {
		for _, tag := range []string{"form", "json"} {
			if name := strings.SplitN(fld.Tag.Get(tag), ",", 2)[0]; name != "" && name != "-" {
				return name
			}
		}
		return strings.ToLower(fld.Name)
	})
}

// Validate binds request data into dst and validates it using validator/v10.
// On failure, responds with 422 JSON for API requests or flashes errors + old input and redirects back for web requests.
func Validate(c *gin.Context, dst interface{}) (map[string]string, bool) {
	oldInput := captureFormInput(c)

	if err := c.ShouldBind(dst); err != nil {
		var valErrs validator.ValidationErrors
		if errors.As(err, &valErrs) {
			errs := formatValidationErrors(i18n.Locale(c), valErrs)
			respondValidationFailure(c, errs, oldInput)
			return errs, false
		}
		errs := map[string]string{"_error": err.Error()}
		respondValidationFailure(c, errs, oldInput)
		return errs, false
	}

	if err := engine.Struct(dst); err != nil {
		var valErrs validator.ValidationErrors
		if errors.As(err, &valErrs) {
			errs := formatValidationErrors(i18n.Locale(c), valErrs)
			respondValidationFailure(c, errs, oldInput)
			return errs, false
		}
		errs := map[string]string{"_error": err.Error()}
		respondValidationFailure(c, errs, oldInput)
		return errs, false
	}

	return nil, true
}

func formatValidationErrors(locale string, valErrs validator.ValidationErrors) map[string]string {
	errs := make(map[string]string, len(valErrs))
	for _, fe := range valErrs {
		field := fe.Field()
		if _, exists := errs[field]; exists {
			continue
		}
		key := "validation." + fe.Tag()
		msg := i18n.T(locale, key, map[string]string{
			"field": field,
			"param": fe.Param(),
		})
		if msg == key {
			msg = i18n.T(locale, "validation.failed")
		}
		errs[field] = msg
	}
	return errs
}

func respondValidationFailure(c *gin.Context, errs map[string]string, oldInput map[string]string) {
	if isAPIRequest(c) {
		c.AbortWithStatusJSON(http.StatusUnprocessableEntity, gin.H{
			"status":  "error",
			"code":    http.StatusUnprocessableEntity,
			"message": i18n.T(i18n.Locale(c), "validation.failed"),
			"errors":  errs,
		})
		return
	}

	sess := config.StartSession(c)
	sess.SetFlash("errors", errs)
	if len(oldInput) > 0 {
		sess.SetFlash("old", oldInput)
	}
	for _, v := range errs {
		sess.FlashError(v)
		break
	}

	target := "/"
	if ref := strings.TrimSpace(c.Request.Header.Get("Referer")); ref != "" && isSafeRedirect(c, ref) {
		target = ref
	}
	c.Redirect(http.StatusFound, target)
	c.Abort()
}

func captureFormInput(c *gin.Context) map[string]string {
	if c == nil || c.Request == nil {
		return nil
	}
	ct := strings.ToLower(c.GetHeader("Content-Type"))
	if strings.Contains(ct, "application/json") {
		return nil
	}
	_ = c.Request.ParseForm()
	old := make(map[string]string)
	for k, vals := range c.Request.PostForm {
		lower := strings.ToLower(k)
		if lower == "_token" || strings.Contains(lower, "password") {
			continue
		}
		if len(vals) > 0 {
			old[k] = vals[0]
		}
	}
	return old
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

func isSafeRedirect(c *gin.Context, raw string) bool {
	if strings.HasPrefix(raw, "//") {
		return false
	}
	if strings.HasPrefix(raw, "/") {
		return true
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	return strings.EqualFold(u.Host, c.Request.Host)
}

// Unique checks whether value does not yet exist in table.column (optionally excluding exceptID).
func Unique(db *gorm.DB, table, column string, value interface{}, exceptID ...interface{}) bool {
	if db == nil || !identRe.MatchString(table) || !identRe.MatchString(column) {
		return false
	}
	q := db.Table(table).Where(column+" = ?", value)
	if len(exceptID) > 0 && exceptID[0] != nil && exceptID[0] != "" {
		q = q.Where("id != ?", exceptID[0])
	}
	var count int64
	if err := q.Count(&count).Error; err != nil {
		return false
	}
	return count == 0
}

// Exists checks whether value exists in table.column.
func Exists(db *gorm.DB, table, column string, value interface{}) bool {
	if db == nil || !identRe.MatchString(table) || !identRe.MatchString(column) {
		return false
	}
	var count int64
	if err := db.Table(table).Where(column+" = ?", value).Count(&count).Error; err != nil {
		return false
	}
	return count > 0
}
