package console

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type MakeMiddlewareConsole struct{}

func init() {
	Register(&MakeMiddlewareConsole{})
}

func (c *MakeMiddlewareConsole) Name() string {
	return "make:middleware"
}

func (c *MakeMiddlewareConsole) Aliases() []string {
	return []string{"make-middleware"}
}

func (c *MakeMiddlewareConsole) Usage() string {
	return "<NamaMiddleware> (contoh: CheckApiKey)"
}

func (c *MakeMiddlewareConsole) Description() string {
	return "create a new middleware file in app/Http/Middleware"
}

func (c *MakeMiddlewareConsole) Run(args []string) error {
	var name string
	var force bool
	for _, a := range args {
		a = strings.TrimSpace(a)
		if a == "--force" || a == "-f" {
			force = true
		} else if !strings.HasPrefix(a, "-") && name == "" {
			name = a
		}
	}
	if name == "" {
		PrintCommandHelp(c.Name())
		return fmt.Errorf("middleware name is required (contoh: mulyo-go make:middleware CheckRole)")
	}

	dir := filepath.Join("app", "Http", "Middleware")
	_ = os.MkdirAll(dir, 0755)

	filePath := filepath.Join(dir, strings.ToLower(name)+".go")
	if !force {
		if _, err := os.Stat(filePath); err == nil {
			return fmt.Errorf("file middleware sudah ada: %s (gunakan --force untuk menimpa)", filePath)
		}
	}

	template := fmt.Sprintf(`package middleware

import (
	"github.com/gin-gonic/gin"
)

// %s custom middleware
func %s() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Logika sebelum request diproses
		// Contoh: c.GetHeader("X-Api-Key")

		c.Next()

		// Logika setelah request selesai diproses
	}
}
`, name, name)

	if err := os.WriteFile(filePath, []byte(template), 0644); err != nil {
		return fmt.Errorf("gagal menulis file middleware: %w", err)
	}

	fmt.Printf("✅ Successfully created middleware: %s\n", filePath)
	return nil
}
