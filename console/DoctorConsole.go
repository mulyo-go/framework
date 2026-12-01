package console

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/mulyo-go/framework/config"
)

type DoctorConsole struct{}

func init() {
	Register(&DoctorConsole{})
}

func (c *DoctorConsole) Name() string        { return "doctor" }
func (c *DoctorConsole) Aliases() []string   { return nil }
func (c *DoctorConsole) Usage() string       { return "" }
func (c *DoctorConsole) Description() string { return "diagnose project configuration and framework health" }

func (c *DoctorConsole) Run(args []string) error {
	fmt.Println("=== Mulyo Go Doctor ===")
	fmt.Printf("  Go Runtime       : %s (%s/%s)\n", runtime.Version(), runtime.GOOS, runtime.GOARCH)

	warnings := 0

	// 1. Check go.mod
	if data, err := os.ReadFile("go.mod"); err != nil {
		fmt.Println("  ❌ go.mod         : not found in current directory")
		warnings++
	} else {
		modText := string(data)
		fmt.Printf("  ✅ Framework      : %s\n", detectFrameworkVersion())
		if strings.Contains(modText, "replace github.com/mulyo-go/framework") {
			fmt.Println("  ⚠️  go.mod         : local 'replace github.com/mulyo-go/framework' is active (remove before production release)")
			warnings++
		}
	}

	// 2. Check .env vs .env.example
	_, envErr := os.Stat(".env")
	if envErr != nil {
		fmt.Println("  ⚠️  .env           : missing (copy .env.example to .env)")
		warnings++
	} else {
		fmt.Println("  ✅ .env           : present")
		if exData, err := os.ReadFile(".env.example"); err == nil {
			envData, _ := os.ReadFile(".env")
			missing := findMissingEnvKeys(string(exData), string(envData))
			if len(missing) > 0 {
				fmt.Printf("  ⚠️  .env keys      : missing keys from .env.example: %s\n", strings.Join(missing, ", "))
				warnings++
			}
		}
	}

	// 3. Check legacy sico_session mismatch
	if authBytes, err := os.ReadFile(filepath.Join("app", "Http", "Middleware", "auth.go")); err == nil {
		if strings.Contains(string(authBytes), `"sico_session"`) {
			config.Load()
			if config.Env("SESSION_COOKIE_NAME", "") != "sico_session" {
				fmt.Println("  ⚠️  Session Cookie : auth.go uses 'sico_session' but SESSION_COOKIE_NAME != sico_session")
				warnings++
			}
		}
	}

	// 4. Check DB & Redis
	config.Load()
	fmt.Println("--------------------------------------------------")
	config.CheckConnectionsStatus()
	fmt.Println("--------------------------------------------------")

	if warnings == 0 {
		fmt.Println("✅ No configuration warnings detected.")
	} else {
		fmt.Printf("⚠️  Completed with %d warning(s).\n", warnings)
	}
	return nil
}

func findMissingEnvKeys(exampleContent, envContent string) []string {
	existing := make(map[string]bool)
	for _, line := range strings.Split(envContent, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if idx := strings.Index(line, "="); idx > 0 {
			existing[strings.TrimSpace(line[:idx])] = true
		}
	}
	var missing []string
	for _, line := range strings.Split(exampleContent, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if idx := strings.Index(line, "="); idx > 0 {
			k := strings.TrimSpace(line[:idx])
			if !existing[k] {
				missing = append(missing, k)
			}
		}
	}
	return missing
}
