package i18n

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
)

var (
	mu            sync.RWMutex
	defaultLocale = "id"
	translations  = map[string]map[string]string{
		"id": {
			"auth.failed":            "Email/username atau password salah.",
			"auth.unauthorized":      "Silakan login terlebih dahulu.",
			"auth.forbidden":         "Anda tidak memiliki izin untuk mengakses halaman ini.",
			"validation.required":    ":field wajib diisi.",
			"validation.email":       ":field harus berupa alamat email yang valid.",
			"validation.min":         ":field minimal :param karakter.",
			"validation.max":         ":field maksimal :param karakter.",
			"validation.len":         ":field harus :param karakter.",
			"validation.numeric":     ":field harus berupa angka.",
			"validation.url":         ":field harus berupa URL yang valid.",
			"validation.uuid":        ":field harus berupa UUID yang valid.",
			"validation.oneof":       ":field harus salah satu dari: :param.",
			"validation.unique":      ":field sudah digunakan.",
			"validation.exists":      ":field tidak ditemukan.",
			"validation.failed":      "Data yang dikirim tidak valid.",
		},
		"en": {
			"auth.failed":            "These credentials do not match our records.",
			"auth.unauthorized":      "Authentication is required.",
			"auth.forbidden":         "You do not have permission to perform this action.",
			"validation.required":    "The :field field is required.",
			"validation.email":       "The :field must be a valid email address.",
			"validation.min":         "The :field must be at least :param characters.",
			"validation.max":         "The :field may not be greater than :param characters.",
			"validation.len":         "The :field must be :param characters.",
			"validation.numeric":     "The :field must be a number.",
			"validation.url":         "The :field must be a valid URL.",
			"validation.uuid":        "The :field must be a valid UUID.",
			"validation.oneof":       "The :field must be one of: :param.",
			"validation.unique":      "The :field has already been taken.",
			"validation.exists":      "The selected :field is invalid.",
			"validation.failed":      "The given data was invalid.",
		},
	}
)

// SetDefaultLocale sets the fallback locale (e.g. "id" or "en").
func SetDefaultLocale(locale string) {
	locale = strings.ToLower(strings.TrimSpace(locale))
	if locale == "" {
		return
	}
	mu.Lock()
	defaultLocale = locale
	mu.Unlock()
}

// DefaultLocale returns the configured fallback locale.
func DefaultLocale() string {
	mu.RLock()
	defer mu.RUnlock()
	return defaultLocale
}

// Register adds or merges translation key-value pairs for a locale.
func Register(locale string, messages map[string]string) {
	locale = strings.ToLower(strings.TrimSpace(locale))
	if locale == "" || len(messages) == 0 {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	if translations[locale] == nil {
		translations[locale] = make(map[string]string)
	}
	for k, v := range messages {
		translations[locale][k] = v
	}
}

// LoadDir loads *.json translation files from a directory (e.g. "lang").
func LoadDir(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return err
		}
		locale := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		if err := loadJSONBytes(locale, data); err != nil {
			return err
		}
	}
	return nil
}

// LoadFS loads *.json translation files from an embedded or virtual fs.FS.
func LoadFS(fsys fs.FS, subdir string) error {
	target := fsys
	if subdir != "" && subdir != "." {
		sub, err := fs.Sub(fsys, subdir)
		if err != nil {
			return err
		}
		target = sub
	}
	entries, err := fs.ReadDir(target, ".")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".json") {
			continue
		}
		data, err := fs.ReadFile(target, entry.Name())
		if err != nil {
			return err
		}
		locale := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		if err := loadJSONBytes(locale, data); err != nil {
			return err
		}
	}
	return nil
}

func loadJSONBytes(locale string, data []byte) error {
	var raw map[string]interface{}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	flat := make(map[string]string)
	flattenMap("", raw, flat)
	Register(locale, flat)
	return nil
}

func flattenMap(prefix string, src map[string]interface{}, dst map[string]string) {
	for k, v := range src {
		fullKey := k
		if prefix != "" {
			fullKey = prefix + "." + k
		}
		switch val := v.(type) {
		case map[string]interface{}:
			flattenMap(fullKey, val, dst)
		default:
			dst[fullKey] = fmt.Sprintf("%v", val)
		}
	}
}

// T translates a key for the given locale, replacing :placeholder params.
func T(locale, key string, params ...map[string]string) string {
	locale = strings.ToLower(strings.TrimSpace(locale))

	mu.RLock()
	defLoc := defaultLocale
	var msg string
	if m, ok := translations[locale]; ok {
		msg = m[key]
	}
	if msg == "" && locale != defLoc {
		if m, ok := translations[defLoc]; ok {
			msg = m[key]
		}
	}
	mu.RUnlock()

	if msg == "" {
		msg = key
	}

	if len(params) > 0 && params[0] != nil {
		for k, v := range params[0] {
			msg = strings.ReplaceAll(msg, ":"+k, v)
		}
	}
	return msg
}

// Middleware detects locale from ?lang=, cookie "mulyo_locale", or Accept-Language header.
func Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		loc := strings.TrimSpace(c.Query("lang"))
		if loc != "" {
			loc = normalizeLocale(loc)
			c.SetCookie("mulyo_locale", loc, 30*24*3600, "/", "", false, false)
		} else if cookie, err := c.Cookie("mulyo_locale"); err == nil && cookie != "" {
			loc = normalizeLocale(cookie)
		} else if accept := c.GetHeader("Accept-Language"); accept != "" {
			loc = parseAcceptLanguage(accept)
		}
		if loc == "" {
			loc = DefaultLocale()
		}
		c.Set("locale", loc)
		c.Next()
	}
}

// Locale returns the active request locale from Gin context.
func Locale(c *gin.Context) string {
	if c != nil {
		if v, ok := c.Get("locale"); ok {
			if s, ok := v.(string); ok && s != "" {
				return s
			}
		}
	}
	return DefaultLocale()
}

func normalizeLocale(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if idx := strings.IndexAny(s, "-_"); idx > 0 {
		s = s[:idx]
	}
	return s
}

func parseAcceptLanguage(header string) string {
	parts := strings.Split(header, ",")
	for _, part := range parts {
		lang := strings.TrimSpace(strings.SplitN(part, ";", 2)[0])
		norm := normalizeLocale(lang)
		mu.RLock()
		_, exists := translations[norm]
		mu.RUnlock()
		if exists {
			return norm
		}
	}
	return ""
}
