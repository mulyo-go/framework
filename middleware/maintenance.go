package middleware

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
)

const MaintenanceFile = "storage/framework/down"

// MaintenancePayload stores metadata for maintenance mode.
type MaintenancePayload struct {
	Message string `json:"message"`
	Secret  string `json:"secret,omitempty"`
}

// MaintenanceMode blocks incoming requests with 503 when storage/framework/down exists,
// unless a matching ?secret= or X-Maintenance-Secret or bypass cookie is provided.
func MaintenanceMode(customFile ...string) gin.HandlerFunc {
	downPath := MaintenanceFile
	if len(customFile) > 0 && customFile[0] != "" {
		downPath = customFile[0]
	}

	return func(c *gin.Context) {
		data, err := os.ReadFile(filepath.FromSlash(downPath))
		if err != nil {
			c.Next()
			return
		}

		var payload MaintenancePayload
		if err := json.Unmarshal(data, &payload); err != nil {
			payload.Message = "Service Unavailable — Application is in maintenance mode."
		}
		if payload.Message == "" {
			payload.Message = "Service Unavailable — Application is in maintenance mode."
		}

		if payload.Secret != "" {
			if c.Query("secret") == payload.Secret || c.GetHeader("X-Maintenance-Secret") == payload.Secret {
				c.SetCookie("mulyo_maintenance_bypass", payload.Secret, 3600, "/", "", false, true)
				c.Next()
				return
			}
			if cookie, err := c.Cookie("mulyo_maintenance_bypass"); err == nil && cookie == payload.Secret {
				c.Next()
				return
			}
		}

		accept := c.GetHeader("Accept")
		if strings.HasPrefix(c.Request.URL.Path, "/api/") || strings.Contains(accept, "application/json") {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{
				"status":  "maintenance",
				"code":    http.StatusServiceUnavailable,
				"message": payload.Message,
			})
			return
		}

		c.Header("Retry-After", "60")
		c.Data(http.StatusServiceUnavailable, "text/html; charset=utf-8", []byte(
			"<!DOCTYPE html><html><head><meta charset='utf-8'><title>503 Maintenance</title>"+
				"<style>body{font-family:system-ui,sans-serif;display:flex;align-items:center;justify-content:center;min-height:100vh;margin:0;background:#f8fafc;color:#1e293b}"+
				".box{text-align:center;padding:2rem;max-width:480px}</style></head>"+
				"<body><div class='box'><h1>503</h1><p>"+payload.Message+"</p></div></body></html>",
		))
		c.Abort()
	}
}
