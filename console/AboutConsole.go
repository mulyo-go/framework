package console

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/mulyo-go/framework/config"
	"github.com/mulyo-go/framework/middleware"
)

type AboutConsole struct{}

func init() {
	Register(&AboutConsole{})
}

func (c *AboutConsole) Name() string        { return "about" }
func (c *AboutConsole) Aliases() []string   { return nil }
func (c *AboutConsole) Usage() string       { return "" }
func (c *AboutConsole) Description() string { return "display basic information about the application" }

func (c *AboutConsole) Run(args []string) error {
	config.Load()

	fwVer := detectFrameworkVersion()
	maint := "LIVE"
	if _, err := os.Stat(filepath.FromSlash(middleware.MaintenanceFile)); err == nil {
		maint = "MAINTENANCE"
	}

	cacheDriver := "memory"
	if config.RedisClient != nil {
		cacheDriver = "redis"
	}

	sessionDriver := "memory"
	if config.RedisSessionClient != nil {
		sessionDriver = "redis"
	}

	dbConns := strings.TrimSpace(config.Env("DB_CONNECTIONS", ""))
	if dbConns == "" {
		dbConns = "(none)"
	}

	fmt.Println("=== Environment ===")
	fmt.Printf("  Application Name  : %s\n", config.Env("APP_NAME", "Mulyo Go"))
	fmt.Printf("  Environment       : %s\n", config.Env("APP_ENV", "local"))
	fmt.Printf("  Debug Mode        : %s\n", config.Env("DEBUG", "false"))
	fmt.Printf("  Routing Mode      : %s\n", config.RoutingMode())
	fmt.Printf("  Maintenance Mode  : %s\n", maint)
	fmt.Printf("  Go Version        : %s\n", runtime.Version())
	fmt.Printf("  Framework Version : %s\n", fwVer)
	fmt.Println()
	fmt.Println("=== Drivers ===")
	fmt.Printf("  DB Connections    : %s (default: %s)\n", dbConns, config.DefaultDBName())
	fmt.Printf("  Cache Driver      : %s\n", cacheDriver)
	fmt.Printf("  Session Driver    : %s\n", sessionDriver)
	return nil
}

func detectFrameworkVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, dep := range info.Deps {
			if dep.Path == "github.com/mulyo-go/framework" {
				if dep.Replace != nil && dep.Replace.Version != "" {
					return dep.Replace.Version + " (replaced)"
				}
				if dep.Version != "" {
					return dep.Version
				}
			}
		}
	}
	if data, err := os.ReadFile("go.mod"); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "github.com/mulyo-go/framework ") {
				fields := strings.Fields(line)
				if len(fields) >= 2 {
					return fields[1]
				}
			}
		}
	}
	return "dev"
}
