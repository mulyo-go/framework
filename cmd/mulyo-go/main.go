package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
)

const fallbackVersion = "v1.2.0"

func currentCLIVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		if v := info.Main.Version; v != "" && v != "(devel)" {
			return v
		}
	}
	return fallbackVersion
}

func main() {
	if len(os.Args) <= 1 {
		printBanner()
		printHelp()
		return
	}

	arg := strings.TrimSpace(os.Args[1])

	switch arg {
	case "version", "-v", "--version":
		fmt.Printf("Mulyo Go CLI %s\n", currentCLIVersion())
		return
	case "help", "-h", "--help", "-H":
		printBanner()
		printHelp()
		return
	case "self-update", "update":
		selfUpdate(os.Args[2:])
		return
	case "upgrade":
		if isMulyoProject() {
			upgradeProject(os.Args[2:])
			return
		}
		fmt.Println("❌ 'mulyo-go upgrade' must be run inside a Mulyo Go project directory (with go.mod and main.go).")
		fmt.Println("💡 To update the global CLI itself, run: mulyo-go self-update")
		os.Exit(1)
	case "new":
		if len(os.Args) <= 2 {
			fmt.Println("Error: Project name is required.")
			fmt.Println("Example: mulyo-go new my-app")
			return
		}
		createNewProject(os.Args[2])
		return
	case "dev":
		if isMulyoProject() {
			runHotReload(os.Args[2:])
			return
		}
		printBanner()
		fmt.Println("Error: 'dev' command can only be executed inside a Mulyo Go project.")
		return
	default:
		if isMulyoProject() {
			if arg == "serve" || arg == "server" {
				if hasHotReloadFlag(os.Args[2:]) {
					runHotReload(filterHotReloadFlags(os.Args[2:]))
					return
				}
			}
			runInProject(os.Args[1:])
			return
		}

		printBanner()
		fmt.Printf("Command '%s' is unknown or executed outside a Mulyo Go project.\n\n", arg)
		printHelp()
	}
}

func printBanner() {
	fmt.Println("  __  __       _              ____        ")
	fmt.Println(" |  \\/  |_   _| |_   _  ___   / ___| ___  ")
	fmt.Println(" | |\\/| | | | | | | | |/ _ \\ | |  _ / _ \\ ")
	fmt.Println(" | |  | | |_| | | |_| | (_) || |_| | (_) |")
	fmt.Println(" |_|  |_|\\__,_|_|\\__, |\\___/  \\____|\\___/ ")
	fmt.Println("                 |___/                    ")
	fmt.Printf(" Mulyo Go Framework CLI Tool (%s)\n\n", currentCLIVersion())
}

func printHelp() {
	fmt.Println("Usage:")
	fmt.Println("  mulyo-go <command> [options] [arguments]")
	fmt.Println()
	fmt.Println("CLI Commands:")
	fmt.Println("  self-update [--to=<version>]                           - Update mulyo-go CLI binary")
	fmt.Println("  upgrade [--check|--dry-run|--to=<version>]             - Upgrade project framework with build check & auto-rollback")
	fmt.Println("  version / -v                                           - Display mulyo-go CLI version")
	fmt.Println("  new <project-name>                                     - Create a new project from starter kit")
	fmt.Println()
	fmt.Println("Development Commands (inside project):")
	fmt.Println("  serve [-p <port>] [--watch|--debug|-w|-d]              - Start HTTP server (optional: hot-reload)")
	fmt.Println("  dev [-p <port>]                                        - Start server in hot-reload mode (Air)")
	fmt.Println("  about                                                  - Display project & driver summary")
	fmt.Println("  doctor                                                 - Diagnose project configuration & connections")
	fmt.Println("  down / up                                              - Toggle maintenance mode")
	fmt.Println("  cache:clear                                            - Flush application cache")
	fmt.Println("  make:module <ModuleName>                               - Scaffold a new module directory structure (Controller, Model, Views)")
	fmt.Println("  make:controller <Name> [-m <Module>] [--resource]      - Create a new controller")
	fmt.Println("  make:model <Name> [-m <Module>] [-t <table>] [-mig]    - Create a GORM struct model")
	fmt.Println("  make:migration <Name> [-db <conn>]                     - Create a new database migration file")
	fmt.Println("  make:middleware <Name>                                 - Create a new HTTP middleware")
	fmt.Println("  make:command <Name>                                    - Create a custom terminal CLI command")
	fmt.Println("  make:seeder <Name>                                     - Create a new database seeder")
	fmt.Println("  migrate [-db <name>] [--rollback] [--status] [--fresh] - Run database migrations")
	fmt.Println("  db:seed [-db <name>] [-class <SeederName>]             - Run database seeders")
	fmt.Println("  route:list                                             - Display all registered routes & controllers")
	fmt.Println()
}

func hasHotReloadFlag(args []string) bool {
	for _, a := range args {
		a = strings.ToLower(strings.TrimSpace(a))
		if a == "--watch" || a == "-w" || a == "--debug" || a == "-debug" || a == "-d" || a == "--dev" || a == "-dev" {
			return true
		}
	}
	return false
}

func filterHotReloadFlags(args []string) []string {
	var clean []string
	for _, a := range args {
		lower := strings.ToLower(strings.TrimSpace(a))
		if lower != "--watch" && lower != "-w" && lower != "--debug" && lower != "-debug" && lower != "-d" && lower != "--dev" && lower != "-dev" {
			clean = append(clean, a)
		}
	}
	return clean
}

func extractPort(args []string) string {
	for i := 0; i < len(args); i++ {
		a := strings.TrimSpace(args[i])
		if a == "-p" || a == "--port" {
			if i+1 < len(args) {
				return strings.TrimSpace(args[i+1])
			}
		} else if strings.HasPrefix(a, "-p=") || strings.HasPrefix(a, "--port=") {
			return strings.TrimSpace(strings.SplitN(a, "=", 2)[1])
		}
	}
	return ""
}

func runHotReload(extraArgs []string) {
	fmt.Println("🔥 Starting server in hot-reload mode (live reloading)...")
	airPath, err := exec.LookPath("air")
	if err != nil {
		fmt.Println("📦 'air' live-reloader not found in PATH. Installing automatically...")
		installCmd := exec.Command("go", "install", "github.com/air-verse/air@latest")
		installCmd.Stdout = os.Stdout
		installCmd.Stderr = os.Stderr
		if err := installCmd.Run(); err != nil {
			fmt.Printf("❌ Failed to install 'air': %v\n", err)
			fmt.Println("💡 Falling back to standard server runner without hot-reload...")
			runInProject(append([]string{"serve"}, extraArgs...))
			return
		}
		airPath, err = exec.LookPath("air")
		if err != nil {
			if gopath := os.Getenv("GOPATH"); gopath != "" {
				p := filepath.Join(gopath, "bin", "air.exe")
				if _, err := os.Stat(p); err == nil {
					airPath = p
				}
			}
			if airPath == "" {
				if home, err := os.UserHomeDir(); err == nil {
					p := filepath.Join(home, "go", "bin", "air.exe")
					if _, err := os.Stat(p); err == nil {
						airPath = p
					}
				}
			}
		}
	}
	ensureAirConfig()

	airExec := "air"
	if airPath != "" {
		airExec = airPath
	}

	airArgs := append([]string{"--", "serve"}, extraArgs...)
	cmd := exec.Command(airExec, airArgs...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin

	portVal := extractPort(extraArgs)
	if portVal != "" {
		cleanPort := strings.TrimPrefix(portVal, ":")
		cmd.Env = append(os.Environ(), "APP_PORT="+cleanPort, "PORT="+cleanPort)
	}

	if err := cmd.Run(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			os.Exit(exitErr.ExitCode())
		}
		os.Exit(1)
	}
}

func ensureAirConfig() {
	if _, err := os.Stat(".air.toml"); err == nil {
		return
	}
	binPath := "./tmp/main"
	if runtime.GOOS == "windows" {
		binPath = "./tmp/main.exe"
	}
	defaultAirToml := fmt.Sprintf("[build]\n  cmd = \"go build -o %s .\"\n  bin = %q\n  args_bin = [\"serve\"]\n  delay = 1000\n  exclude_dir = [\"tmp\", \"storage\", \"vendor\", \"node_modules\", \".git\", \"Web\"]\n  include_ext = [\"go\", \"toml\", \"html\"]\n  kill_on_error = true\n", binPath, binPath)
	_ = os.WriteFile(".air.toml", []byte(defaultAirToml), 0644)
	fmt.Println("📄 Configuration file '.air.toml' created successfully.")
}

func parseToFlag(args []string) (target string, checkOnly bool, dryRun bool) {
	for _, a := range args {
		a = strings.TrimSpace(a)
		if a == "--check" {
			checkOnly = true
		} else if a == "--dry-run" {
			dryRun = true
		} else if strings.HasPrefix(a, "--to=") {
			target = strings.TrimSpace(strings.TrimPrefix(a, "--to="))
		}
	}
	return target, checkOnly, dryRun
}

func resolveLatestFrameworkVersion() (string, error) {
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Version}}", "github.com/mulyo-go/framework@latest").Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func currentProjectFrameworkVersion() string {
	data, err := os.ReadFile("go.mod")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "require "))
		if strings.HasPrefix(line, "github.com/mulyo-go/framework ") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				return fields[1]
			}
		}
	}
	return ""
}

func selfUpdate(args []string) {
	target, _, _ := parseToFlag(args)
	cur := currentCLIVersion()
	if target == "" {
		latest, err := resolveLatestFrameworkVersion()
		if err == nil && latest != "" {
			target = latest
		} else {
			target = "latest"
		}
	}
	if target == cur {
		fmt.Printf("✅ Mulyo Go CLI is already at %s.\n", cur)
		return
	}
	fmt.Printf("🔄 Updating Mulyo Go CLI (%s -> %s)...\n", cur, target)
	pkg := "github.com/mulyo-go/framework/cmd/mulyo-go@" + target
	fmt.Printf("📦 Running: go install %s\n", pkg)
	cmd := exec.Command("go", "install", pkg)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Printf("❌ Failed to update CLI: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("\n✅ Mulyo Go CLI updated successfully!")
	fmt.Println("Type 'mulyo-go version' to verify.")
}

func upgradeProject(args []string) {
	target, checkOnly, dryRun := parseToFlag(args)
	current := currentProjectFrameworkVersion()
	if current == "" {
		fmt.Println("❌ github.com/mulyo-go/framework not found in go.mod.")
		os.Exit(1)
	}

	if target == "" {
		fmt.Println("🔍 Checking latest framework version...")
		latest, err := resolveLatestFrameworkVersion()
		if err != nil || latest == "" {
			fmt.Printf("❌ Failed to query latest version: %v\n", err)
			os.Exit(1)
		}
		target = latest
	}

	fmt.Printf("  Current version : %s\n", current)
	fmt.Printf("  Target version  : %s\n", target)

	if current == target {
		fmt.Println("✅ Project is already using the target framework version.")
		return
	}
	if checkOnly || dryRun {
		fmt.Printf("ℹ️  Upgrade available: %s -> %s (no changes made).\n", current, target)
		return
	}

	goModBackup, err := os.ReadFile("go.mod")
	if err != nil {
		fmt.Printf("❌ Failed to read go.mod: %v\n", err)
		os.Exit(1)
	}
	goSumBackup, hasGoSum := readOptionalFile("go.sum")

	restore := func() {
		_ = os.WriteFile("go.mod", goModBackup, 0644)
		if hasGoSum {
			_ = os.WriteFile("go.sum", goSumBackup, 0644)
		}
		fmt.Println("↩️  Rolled back go.mod and go.sum.")
	}

	pkg := "github.com/mulyo-go/framework@" + target
	fmt.Printf("📦 Running: go get %s\n", pkg)
	getCmd := exec.Command("go", "get", pkg)
	getCmd.Stdout = os.Stdout
	getCmd.Stderr = os.Stderr
	if err := getCmd.Run(); err != nil {
		restore()
		os.Exit(1)
	}

	tidyCmd := exec.Command("go", "mod", "tidy")
	tidyCmd.Stdout = os.Stdout
	tidyCmd.Stderr = os.Stderr
	if err := tidyCmd.Run(); err != nil {
		restore()
		os.Exit(1)
	}

	fmt.Println("🔨 Verifying project compilation (go build ./...)...")
	buildCmd := exec.Command("go", "build", "./...")
	buildCmd.Stdout = os.Stdout
	buildCmd.Stderr = os.Stderr
	if err := buildCmd.Run(); err != nil {
		fmt.Println("❌ Build failed after upgrade!")
		restore()
		os.Exit(1)
	}

	fmt.Printf("\n✅ Upgraded github.com/mulyo-go/framework: %s -> %s\n", current, target)
}

func readOptionalFile(path string) ([]byte, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	return data, true
}

func isMulyoProject() bool {
	if _, err := os.Stat("go.mod"); err == nil {
		if _, err := os.Stat("main.go"); err == nil {
			return true
		}
	}
	return false
}

func runInProject(args []string) {
	cmdArgs := append([]string{"run", "."}, args...)
	cmd := exec.Command("go", cmdArgs...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	if err := cmd.Run(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			os.Exit(exitErr.ExitCode())
		}
		os.Exit(1)
	}
}

func createNewProject(projectName string) {
	targetDir := filepath.Clean(projectName)
	if _, err := os.Stat(targetDir); err == nil {
		fmt.Printf("❌ Directory '%s' already exists. Please choose another name.\n", targetDir)
		os.Exit(1)
	}
	fmt.Printf("🚀 Creating new project '%s' from Mulyo Starter Kit...\n", projectName)
	repoURL := "https://github.com/mulyo-go/mulyo-go.git"
	cmd := exec.Command("git", "clone", "--depth=1", repoURL, targetDir)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Printf("❌ Failed to clone repository: %v\n", err)
		os.Exit(1)
	}
	_ = os.RemoveAll(filepath.Join(targetDir, ".git"))

	newModule := sanitizeModuleName(filepath.Base(targetDir))
	if newModule != "" && newModule != "mulyo-go" {
		if err := rewriteProjectModule(targetDir, "mulyo-go", newModule); err != nil {
			fmt.Printf("⚠️  Warning: failed to update module name: %v\n", err)
		}
	}

	envPath := filepath.Join(targetDir, ".env")
	envExamplePath := filepath.Join(targetDir, ".env.example")
	if _, err := os.Stat(envPath); os.IsNotExist(err) {
		if data, err := os.ReadFile(envExamplePath); err == nil {
			_ = os.WriteFile(envPath, data, 0644)
		}
	}

	tidyCmd := exec.Command("go", "mod", "tidy")
	tidyCmd.Dir = targetDir
	tidyCmd.Stdout = os.Stdout
	tidyCmd.Stderr = os.Stderr
	if err := tidyCmd.Run(); err != nil {
		fmt.Printf("⚠️  Warning: 'go mod tidy' failed: %v\n", err)
	}

	fmt.Println("\n✅ Project created successfully!")
	fmt.Printf("Next steps:\n  cd %s\n  mulyo-go serve\n\n", projectName)
}

func sanitizeModuleName(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	var b strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		} else if r == ' ' {
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-_.")
}

func rewriteProjectModule(rootDir, oldMod, newMod string) error {
	goModPath := filepath.Join(rootDir, "go.mod")
	if data, err := os.ReadFile(goModPath); err == nil {
		updated := strings.Replace(string(data), "module "+oldMod, "module "+newMod, 1)
		if err := os.WriteFile(goModPath, []byte(updated), 0644); err != nil {
			return err
		}
	}

	oldImport := `"` + oldMod + `/`
	newImport := `"` + newMod + `/`
	return filepath.WalkDir(rootDir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if filepath.Ext(p) != ".go" {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		content := string(data)
		if strings.Contains(content, oldImport) {
			content = strings.ReplaceAll(content, oldImport, newImport)
			return os.WriteFile(p, []byte(content), 0644)
		}
		return nil
	})
}