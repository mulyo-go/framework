package console

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExecuteExitCodes(t *testing.T) {
	if code := Execute([]string{"help"}); code != 0 {
		t.Fatalf("expected exit code 0 for help, got %d", code)
	}
	if code := Execute([]string{"definitely-unknown-command"}); code != 1 {
		t.Fatalf("expected exit code 1 for unknown command, got %d", code)
	}
}

func TestMakeModelRefusesOverwriteWithoutForce(t *testing.T) {
	tmpDir := t.TempDir()
	origDir, _ := os.Getwd()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatalf("chdir failed: %v", err)
	}
	defer func() { _ = os.Chdir(origDir) }()

	cmd := &MakeModelConsole{}
	if err := cmd.Run([]string{"Product", "-m", "Shop"}); err != nil {
		t.Fatalf("first Run failed: %v", err)
	}
	if err := cmd.Run([]string{"Product", "-m", "Shop"}); err == nil {
		t.Fatal("expected error when overwriting existing model without --force")
	}
	if err := cmd.Run([]string{"Product", "-m", "Shop", "--force"}); err != nil {
		t.Fatalf("Run with --force failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join("Module", "Shop", "Model", "Product.go")); err != nil {
		t.Fatalf("expected model file to exist: %v", err)
	}
}
