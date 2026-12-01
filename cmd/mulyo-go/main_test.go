package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSanitizeModuleName(t *testing.T) {
	if got := sanitizeModuleName("My Awesome App"); got != "my-awesome-app" {
		t.Fatalf("unexpected module name: %q", got)
	}
	if got := sanitizeModuleName("  shop_api  "); got != "shop_api" {
		t.Fatalf("unexpected module name: %q", got)
	}
}

func TestRewriteProjectModule(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module mulyo-go\n\ngo 1.26.5\n"), 0644); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(dir, "bootstrap")
	_ = os.MkdirAll(sub, 0755)
	if err := os.WriteFile(filepath.Join(sub, "app.go"), []byte("package bootstrap\nimport \"mulyo-go/routes\"\n"), 0644); err != nil {
		t.Fatal(err)
	}

	if err := rewriteProjectModule(dir, "mulyo-go", "acme-app"); err != nil {
		t.Fatalf("rewriteProjectModule failed: %v", err)
	}

	modData, _ := os.ReadFile(filepath.Join(dir, "go.mod"))
	if !strings.Contains(string(modData), "module acme-app") {
		t.Fatalf("expected module acme-app in go.mod, got:\n%s", string(modData))
	}
	appData, _ := os.ReadFile(filepath.Join(sub, "app.go"))
	if !strings.Contains(string(appData), `"acme-app/routes"`) {
		t.Fatalf("expected acme-app/routes import, got:\n%s", string(appData))
	}
}

func TestParseToFlagAndFrameworkVersion(t *testing.T) {
	target, check, dry := parseToFlag([]string{"--check", "--to=v1.2.1"})
	if target != "v1.2.1" || !check || dry {
		t.Fatalf("unexpected flags: target=%q check=%v dry=%v", target, check, dry)
	}

	tmp := t.TempDir()
	orig, _ := os.Getwd()
	_ = os.Chdir(tmp)
	defer func() { _ = os.Chdir(orig) }()

	_ = os.WriteFile("go.mod", []byte("module demo\nrequire github.com/mulyo-go/framework v1.2.0\n"), 0644)
	if v := currentProjectFrameworkVersion(); v != "v1.2.0" {
		t.Fatalf("expected v1.2.0, got %q", v)
	}
}
