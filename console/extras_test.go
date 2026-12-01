package console

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExtraScaffoldGenerators(t *testing.T) {
	tmpDir := t.TempDir()
	origDir, _ := os.Getwd()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(origDir) }()

	cases := []struct {
		cmd  Command
		arg  string
		path string
	}{
		{&MakeJobConsole{}, "Invoice", filepath.Join("app", "Jobs", "InvoiceJob.go")},
		{&MakeMailConsole{}, "Welcome", filepath.Join("app", "Mail", "WelcomeMail.go")},
		{&MakeEventConsole{}, "OrderPaid", filepath.Join("app", "Events", "OrderPaidEvent.go")},
		{&MakePolicyConsole{}, "Post", filepath.Join("app", "Policies", "PostPolicy.go")},
		{&MakeFactoryConsole{}, "User", filepath.Join("database", "factories", "UserFactory.go")},
	}

	for _, tc := range cases {
		if err := tc.cmd.Run([]string{tc.arg}); err != nil {
			t.Fatalf("%s failed: %v", tc.cmd.Name(), err)
		}
		if _, err := os.Stat(tc.path); err != nil {
			t.Fatalf("%s did not create %s: %v", tc.cmd.Name(), tc.path, err)
		}
		if err := tc.cmd.Run([]string{tc.arg}); err == nil {
			t.Fatalf("%s should refuse overwrite without --force", tc.cmd.Name())
		}
		if err := tc.cmd.Run([]string{tc.arg, "--force"}); err != nil {
			t.Fatalf("%s --force failed: %v", tc.cmd.Name(), err)
		}
	}
}
