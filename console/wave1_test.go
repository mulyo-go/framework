package console

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mulyo-go/framework/middleware"
)

func TestDownAndUpCommands(t *testing.T) {
	tmpDir := t.TempDir()
	origDir, _ := os.Getwd()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(origDir) }()

	down := &DownConsole{}
	if err := down.Run([]string{"-message", "Deploying", "-secret", "abc"}); err != nil {
		t.Fatalf("down failed: %v", err)
	}
	if _, err := os.Stat(filepath.FromSlash(middleware.MaintenanceFile)); err != nil {
		t.Fatalf("expected maintenance file to exist: %v", err)
	}

	up := &UpConsole{}
	if err := up.Run(nil); err != nil {
		t.Fatalf("up failed: %v", err)
	}
	if _, err := os.Stat(filepath.FromSlash(middleware.MaintenanceFile)); !os.IsNotExist(err) {
		t.Fatal("expected maintenance file to be removed after up")
	}
}

func TestCacheClearAndAboutCommands(t *testing.T) {
	if err := (&CacheClearConsole{}).Run(nil); err != nil {
		t.Fatalf("cache:clear failed: %v", err)
	}
	if err := (&AboutConsole{}).Run(nil); err != nil {
		t.Fatalf("about failed: %v", err)
	}
}
