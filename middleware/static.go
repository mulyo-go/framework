package middleware

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/mulyo-go/framework/config"
)

// StaticConfig configures static and embedded asset serving.
type StaticConfig struct {
	WebFS        embed.FS
	HasWebFS     bool
	PublicSubdir string // default: "Web/Public"
	DiskPublic   string // default: "./Web/Public"
	StorageDir   string // default: "./storage/public"
}

type embeddedAsset struct {
	body         []byte
	gzipBody     []byte
	contentType  string
	etag         string
	compressible bool
}

var embeddedAssetCache sync.Map

// StaticCache sets cache-control headers for static asset routes.
func StaticCache() gin.HandlerFunc {
	return func(c *gin.Context) {
		p := c.Request.URL.Path
		if !strings.HasPrefix(p, "/asset/") && !strings.HasPrefix(p, "/assets/") && !strings.HasPrefix(p, "/public/") {
			c.Next()
			return
		}

		if gin.Mode() == gin.ReleaseMode {
			if c.Request.URL.Query().Has("v") {
				c.Header("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				c.Header("Cache-Control", "public, max-age=3600")
			}
		} else {
			c.Header("Cache-Control", "no-cache, no-store, must-revalidate")
			c.Header("Pragma", "no-cache")
			c.Header("Expires", "0")
		}

		c.Header("Vary", "Accept-Encoding")
		c.Next()
	}
}

// SkipStaticMiddleware marks static requests to bypass rate limiting.
func SkipStaticMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		p := c.Request.URL.Path
		if strings.HasPrefix(p, "/asset/") || strings.HasPrefix(p, "/assets/") ||
			strings.HasPrefix(p, "/public/") || strings.HasPrefix(p, "/storage/") {
			c.Set("skip_rate_limit", true)
		}
		c.Next()
	}
}

// RegisterStatic mounts static asset routes (disk or embedded FS) and ./storage/public uploads.
func RegisterStatic(r *gin.Engine, cfg StaticConfig) {
	if cfg.PublicSubdir == "" {
		cfg.PublicSubdir = "Web/Public"
	}
	if cfg.DiskPublic == "" {
		cfg.DiskPublic = "./Web/Public"
	}
	if cfg.StorageDir == "" {
		cfg.StorageDir = "./storage/public"
	}

	diskMode := config.Env("DISK_MODE", "false") == "true"
	if diskMode || !cfg.HasWebFS {
		r.Use(StaticCache())
		registerDiskStatic(r, cfg.DiskPublic)
	} else {
		if sub, err := fs.Sub(cfg.WebFS, cfg.PublicSubdir); err == nil {
			if err := registerEmbeddedStatic(r, sub); err != nil {
				r.Use(StaticCache())
				registerDiskStatic(r, cfg.DiskPublic)
			}
		} else {
			r.Use(StaticCache())
			registerDiskStatic(r, cfg.DiskPublic)
		}
	}

	_ = os.MkdirAll(cfg.StorageDir, 0755)
	r.GET("/storage", diskStaticHandler(cfg.StorageDir))
	r.GET("/storage/*filepath", diskStaticHandler(cfg.StorageDir))
	r.HEAD("/storage", diskStaticHandler(cfg.StorageDir))
	r.HEAD("/storage/*filepath", diskStaticHandler(cfg.StorageDir))

	faviconHandler := func(c *gin.Context) {
		if data, err := os.ReadFile(path.Join(cfg.DiskPublic, "favicon.ico")); err == nil {
			c.Header("Cache-Control", "public, max-age=31536000, immutable")
			c.Data(http.StatusOK, "image/x-icon", data)
			return
		}
		if cfg.HasWebFS {
			if data, err := fs.ReadFile(cfg.WebFS, path.Join(cfg.PublicSubdir, "favicon.ico")); err == nil {
				c.Header("Cache-Control", "public, max-age=31536000, immutable")
				c.Data(http.StatusOK, "image/x-icon", data)
				return
			}
		}
		c.Status(http.StatusNotFound)
	}
	r.GET("/favicon.ico", faviconHandler)
	r.HEAD("/favicon.ico", faviconHandler)
}

func registerDiskStatic(r *gin.Engine, publicDir string) {
	assetHandler := diskStaticHandlerWithFallbacks(path.Join(publicDir, "assets"), publicDir)
	for _, prefix := range []string{"asset", "assets"} {
		r.GET("/"+prefix, assetHandler)
		r.GET("/"+prefix+"/*filepath", assetHandler)
		r.HEAD("/"+prefix, assetHandler)
		r.HEAD("/"+prefix+"/*filepath", assetHandler)
	}

	r.GET("/public", diskStaticHandler(publicDir))
	r.GET("/public/*filepath", diskStaticHandler(publicDir))
	r.HEAD("/public", diskStaticHandler(publicDir))
	r.HEAD("/public/*filepath", diskStaticHandler(publicDir))

	for _, folder := range []string{"css", "js", "images", "pdf"} {
		dir := path.Join(publicDir, folder)
		r.GET("/"+folder, diskStaticHandler(dir))
		r.GET("/"+folder+"/*filepath", diskStaticHandler(dir))
		r.HEAD("/"+folder, diskStaticHandler(dir))
		r.HEAD("/"+folder+"/*filepath", diskStaticHandler(dir))
	}
}

func registerEmbeddedStatic(r *gin.Engine, publicFS fs.FS) error {
	assetsFS, _ := fs.Sub(publicFS, "assets")
	var roots []fs.FS
	if assetsFS != nil {
		roots = append(roots, assetsFS)
	}
	roots = append(roots, publicFS)
	assetHandler := embeddedStaticHandlerWithFallbacks(roots...)

	for _, prefix := range []string{"asset", "assets"} {
		r.GET("/"+prefix, assetHandler)
		r.GET("/"+prefix+"/*filepath", assetHandler)
		r.HEAD("/"+prefix, assetHandler)
		r.HEAD("/"+prefix+"/*filepath", assetHandler)
	}

	r.GET("/public", embeddedStaticHandler(publicFS))
	r.GET("/public/*filepath", embeddedStaticHandler(publicFS))
	r.HEAD("/public", embeddedStaticHandler(publicFS))
	r.HEAD("/public/*filepath", embeddedStaticHandler(publicFS))

	for _, folder := range []string{"css", "js", "images", "pdf"} {
		if subFS, err := fs.Sub(publicFS, folder); err == nil {
			r.GET("/"+folder, embeddedStaticHandler(subFS))
			r.GET("/"+folder+"/*filepath", embeddedStaticHandler(subFS))
			r.HEAD("/"+folder, embeddedStaticHandler(subFS))
			r.HEAD("/"+folder+"/*filepath", embeddedStaticHandler(subFS))
		}
	}
	return nil
}

func diskStaticHandler(dir string) gin.HandlerFunc {
	return func(c *gin.Context) {
		relativePath := sanitizeStaticPath(c.Param("filepath"))
		if relativePath == "" {
			c.Status(http.StatusNotFound)
			return
		}
		fullPath := path.Join(dir, relativePath)
		info, err := os.Stat(fullPath)
		if err != nil || info.IsDir() {
			c.Status(http.StatusNotFound)
			return
		}
		c.File(fullPath)
	}
}

func diskStaticHandlerWithFallbacks(dirs ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		relativePath := sanitizeStaticPath(c.Param("filepath"))
		if relativePath == "" {
			c.Status(http.StatusNotFound)
			return
		}
		for _, dir := range dirs {
			fullPath := path.Join(dir, relativePath)
			if info, err := os.Stat(fullPath); err == nil && !info.IsDir() {
				c.File(fullPath)
				return
			}
		}
		c.Status(http.StatusNotFound)
	}
}

func embeddedStaticHandler(root fs.FS) gin.HandlerFunc {
	return embeddedStaticHandlerWithFallbacks(root)
}

func embeddedStaticHandlerWithFallbacks(roots ...fs.FS) gin.HandlerFunc {
	return func(c *gin.Context) {
		relativePath := sanitizeStaticPath(c.Param("filepath"))
		if relativePath == "" {
			c.Status(http.StatusNotFound)
			return
		}
		for _, root := range roots {
			if root == nil {
				continue
			}
			if asset, err := loadEmbeddedAsset(root, relativePath); err == nil {
				setStaticHeaders(c, asset)
				if c.GetHeader("If-None-Match") == asset.etag {
					c.Status(http.StatusNotModified)
					return
				}
				body := asset.body
				if asset.compressible && strings.Contains(c.GetHeader("Accept-Encoding"), "gzip") && len(asset.gzipBody) > 0 {
					c.Header("Content-Encoding", "gzip")
					body = asset.gzipBody
				}
				c.Header("Content-Length", fmt.Sprintf("%d", len(body)))
				if c.Request.Method == http.MethodHead {
					c.Status(http.StatusOK)
					return
				}
				c.Data(http.StatusOK, asset.contentType, body)
				return
			}
		}
		c.Status(http.StatusNotFound)
	}
}

func loadEmbeddedAsset(root fs.FS, relativePath string) (*embeddedAsset, error) {
	cacheKey := fmt.Sprintf("%p:%s", root, relativePath)
	if cached, ok := embeddedAssetCache.Load(cacheKey); ok {
		return cached.(*embeddedAsset), nil
	}
	body, err := fs.ReadFile(root, relativePath)
	if err != nil {
		return nil, err
	}
	contentType := detectContentType(relativePath, body)
	compressible := isCompressibleAsset(relativePath, contentType)
	sum := sha256.Sum256(body)
	asset := &embeddedAsset{
		body:         body,
		contentType:  contentType,
		etag:         fmt.Sprintf(`"%x"`, sum[:8]),
		compressible: compressible,
	}
	if compressible {
		asset.gzipBody = gzipBytes(body)
	}
	embeddedAssetCache.Store(cacheKey, asset)
	return asset, nil
}

func setStaticHeaders(c *gin.Context, asset *embeddedAsset) {
	if c.Request.URL.Query().Has("v") {
		c.Header("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		c.Header("Cache-Control", "public, max-age=3600")
	}
	c.Header("ETag", asset.etag)
	c.Header("Vary", "Accept-Encoding")
	c.Header("Content-Type", asset.contentType)
}

func sanitizeStaticPath(filePath string) string {
	filePath = strings.TrimPrefix(filePath, "/")
	filePath = strings.ReplaceAll(filePath, "\\", "/")
	if filePath == "" {
		return ""
	}
	cleanPath := path.Clean(filePath)
	if cleanPath == "." || strings.HasPrefix(cleanPath, "../") {
		return ""
	}
	return cleanPath
}

func detectContentType(filePath string, body []byte) string {
	ext := strings.ToLower(path.Ext(filePath))
	switch ext {
	case ".css":
		return "text/css; charset=utf-8"
	case ".js":
		return "application/javascript; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".json", ".map":
		return "application/json; charset=utf-8"
	}
	if contentType := mime.TypeByExtension(ext); contentType != "" {
		return contentType
	}
	return http.DetectContentType(body)
}

func isCompressibleAsset(filePath, contentType string) bool {
	ext := strings.ToLower(path.Ext(filePath))
	switch ext {
	case ".css", ".js", ".html", ".svg", ".json", ".txt", ".xml", ".map":
		return true
	}
	return strings.HasPrefix(contentType, "text/") ||
		strings.Contains(contentType, "javascript") ||
		strings.Contains(contentType, "json") ||
		strings.Contains(contentType, "xml") ||
		strings.Contains(contentType, "svg")
}

func gzipBytes(body []byte) []byte {
	var buffer bytes.Buffer
	writer, err := gzip.NewWriterLevel(&buffer, gzip.BestSpeed)
	if err != nil {
		return nil
	}
	if _, err := writer.Write(body); err != nil {
		_ = writer.Close()
		return nil
	}
	if err := writer.Close(); err != nil {
		return nil
	}
	if buffer.Len() >= len(body) {
		return nil
	}
	return buffer.Bytes()
}
